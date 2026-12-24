// Package httpcheck is the `http` check verb: it sends one request from where the check runs and compares the
// answer (D-VERB-8).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package httpcheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/matchers"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed cue.mod schema
var module embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewVerbServer("github.com/opencharly/plugin-http", module, "schema", "http", observe)
}

// input is #HttpCheck. Its two forms are one Go type here, because the generated one is a plain map.
type input struct {
	URL            spec.Url                         `json:"url"`
	Endpoint       spec.Name                        `json:"endpoint"`
	RequestMethod  string                           `json:"request_method"`
	Status         int                              `json:"status"`
	Body           spec.Matcher                     `json:"body"`
	Header         map[spec.HeaderName]spec.Matcher `json:"header"`
	RequestBody    spec.Text                        `json:"request_body"`
	AllowInsecure  bool                             `json:"allow_insecure"`
	FollowRedirect *bool                            `json:"follow_redirect"`
	CAFile         spec.AbsPath                     `json:"ca_file"`
}

func observe(ctx context.Context, check *sdk.VerbCheck, in input) (spec.CheckOutput, error) {
	address, err := in.address(check)
	if err != nil {
		return spec.CheckOutput{}, err
	}
	request, err := http.NewRequestWithContext(ctx, strings.ToUpper(in.RequestMethod), address.String(), strings.NewReader(string(in.RequestBody)))
	if err != nil {
		return spec.CheckOutput{}, callerror.Errorf("invalid", "%s", err)
	}
	to := transport{check, in}
	client := http.Client{Transport: &http.Transport{DialContext: to.dial, DialTLSContext: to.dialTLS, DisableKeepAlives: true}}
	if in.FollowRedirect != nil && !*in.FollowRedirect {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	asked := fmt.Sprintf("%s %s", request.Method, address.Redacted())
	response, err := client.Do(request)
	if err := ctx.Err(); err != nil {
		return spec.CheckOutput{}, err
	}
	if unasked := (*callerror.Error)(nil); errors.As(err, &unasked) {
		return spec.CheckOutput{}, unasked // the server could not be asked, which is no answer of the server
	}
	if err != nil {
		return kit.Failf("%s: no answer: %s", asked, err), nil
	}
	defer func() { _ = response.Body.Close() }()
	seen := fmt.Sprintf("%s: status %d", asked, response.StatusCode)

	if in.Status != 0 && response.StatusCode != in.Status {
		return kit.Failf("%s: expected %d", seen, in.Status), nil
	}
	for _, name := range slices.Sorted(maps.Keys(in.Header)) {
		if err := matchers.Match(strings.Join(response.Header.Values(string(name)), ", "), in.Header[name]); err != nil {
			return kit.Failf("%s: header %s: %s", seen, name, err), nil
		}
	}
	if in.Body.Op != "" {
		body, err := io.ReadAll(response.Body)
		if err := ctx.Err(); err != nil {
			return spec.CheckOutput{}, err
		}
		if err != nil {
			return kit.Failf("%s: the body ends early: %s", seen, err), nil
		}
		if err := matchers.Match(string(body), in.Body); err != nil {
			return kit.Failf("%s: body: %s", seen, err), nil
		}
	}
	return kit.Observe(seen), nil
}

// address is the URL the check asks for: its own, or the one the endpoint's fields make.
func (in input) address(check *sdk.VerbCheck) (*url.URL, error) {
	if in.URL != "" {
		address, err := url.Parse(string(in.URL))
		if err != nil || address.Host == "" || address.Scheme != "http" && address.Scheme != "https" {
			return nil, callerror.Errorf("invalid", "the url is no http or https address")
		}
		return address, nil
	}
	endpoint, err := check.Endpoint(in.Endpoint)
	if err != nil {
		return nil, err
	}
	if endpoint.Protocol != "http" || endpoint.Transport != "tcp" {
		return nil, callerror.Errorf("invalid", "the endpoint %s speaks %q over %s, and an http check needs http over tcp", in.Endpoint, endpoint.Protocol, endpoint.Transport)
	}
	host := net.JoinHostPort(string(endpoint.Host), strconv.Itoa(int(endpoint.Port)))
	return &url.URL{Scheme: "http", Host: host, Path: string(endpoint.Path)}, nil
}

// transport opens the connections of one check, those of a redirect among them, from the check's venue.
type transport struct {
	check *sdk.VerbCheck
	in    input
}

func (t transport) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, service, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(service, 10, 16)
	if err != nil {
		return nil, err
	}
	reached, err := t.check.Forward(ctx, spec.Hostname(host), spec.Port(port))
	if err != nil {
		return nil, err
	}
	return (&net.Dialer{Timeout: t.check.DialTimeout()}).DialContext(ctx, network, reached)
}

func (t transport) dialTLS(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	config := &tls.Config{ServerName: host, InsecureSkipVerify: t.in.AllowInsecure}
	if !t.in.AllowInsecure {
		if config.RootCAs, err = t.authorities(ctx); err != nil {
			return nil, err
		}
	}
	conn, err := t.dial(ctx, network, address)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, t.check.DialTimeout())
	defer cancel()
	secured := tls.Client(conn, config)
	if err := secured.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return secured, nil
}

// bundles are the files the distributions keep their certificate authorities in; crypto/x509 looks for the same.
const bundles = "/etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/ca-bundle.pem " +
	"/etc/pki/tls/cacert.pem /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem /etc/ssl/cert.pem"

// authorities are those a program of the venue trusts: the ones of ca_file, else the venue's own. A venue may
// have none, and then trusts no server.
func (t transport) authorities(ctx context.Context) (*x509.CertPool, error) {
	script := "for f in " + bundles + `; do if [ -e "$f" ]; then exec cat "$f"; fi; done`
	if t.in.CAFile != "" {
		script = "cat " + shellquote.ShellQuote(string(t.in.CAFile))
	}
	stdout, stderr, exit, err := t.check.Run(ctx, script)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, callerror.Errorf("unavailable", "the certificate authorities cannot be read: %s", strings.TrimSpace(stderr))
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(stdout)) && t.in.CAFile != "" {
		return nil, callerror.Errorf("invalid", "%s holds no certificate", t.in.CAFile)
	}
	return pool, nil
}
