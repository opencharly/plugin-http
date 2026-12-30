package httpcheck

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
)

type check = map[string]any

// site answers what the checks below ask for.
func site() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", fmt.Sprintf("%s %s %s", r.Method, r.Host, body))
		w.Header().Add("X-Twice", "a")
		w.Header().Add("X-Twice", "b")
		_, _ = fmt.Fprint(w, `{"path": "`+r.URL.Path+`"}`)
	})
	mux.HandleFunc("/none", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "gone", http.StatusNotFound) })
	mux.Handle("/moved", http.RedirectHandler("/new", http.StatusFound))
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://other.internal:81/there", http.StatusFound)
	})
	mux.HandleFunc("/cut", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = fmt.Fprint(w, "half")
	})
	return mux
}

// secured is the site over https. A refused certificate is what some tests want, so nobody logs it.
func secured() *httptest.Server {
	server := httptest.NewUnstartedServer(site())
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	return server
}

func ask(t *testing.T, plugin pb.CharlyClient, input, with check) (said string, passed bool, failed string) {
	t.Helper()
	asked := check{"request_method": "get"}
	for k, v := range input {
		asked[k] = v
	}
	seen, failed := plugintest.Check(t.Context(), t, plugin, "http", asked, with)
	return seen.Stdout + seen.Stderr, seen.ExitStatus == 0, failed
}

func TestTheAnswerOfAServerOfTheVenueIsCompared(t *testing.T) {
	server := httptest.NewServer(site())
	defer server.Close()
	venue := plugintest.NewVenue("")
	// Only the venue knows these names, and only forward reaches them.
	for _, name := range []string{"web.internal:80", "other.internal:81", "web.internal:7000"} {
		venue.Listen(name, server.Listener.Addr().String())
	}
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	endpoint := check{"endpoint": check{
		"page":  check{"port": 7000, "host": "web.internal", "transport": "tcp", "protocol": "http", "path": "/page"},
		"plain": check{"port": 7000, "host": "web.internal", "transport": "tcp", "protocol": "http"},
		"rpc":   check{"port": 7000, "host": "web.internal", "transport": "tcp", "protocol": "grpc"},
		"bare":  check{"port": 7000, "host": "web.internal", "transport": "tcp"},
		"udp":   check{"port": 7000, "host": "web.internal", "transport": "udp", "protocol": "http"},
	}}
	const web = "http://web.internal"
	for _, c := range []struct {
		input check
		want  string // "" passes, and any other text is what the failed check or its error says
	}{
		{check{"url": web}, ""},
		{check{"url": web + "/x", "status": 200, "body": check{"equals": `{"path": "/x"}`}}, ""},
		{check{"url": web + "/x", "body": check{"json": check{"path": "path", "match": check{"equals": "/x"}}}}, ""},
		{check{"url": web + "/x", "body": check{"json": check{"path": "path", "match": check{"equals": "/y"}}}}, "body: json"},
		{check{"url": web + "/x", "body": check{"contains": "/y"}}, "status 200: body: "},
		{check{"url": web + "/none", "status": 404, "body": check{"contains": "gone"}}, ""},
		{check{"url": web + "/none", "status": 200}, "GET http://web.internal/none: status 404: expected 200"},
		{check{"url": web, "header": check{"x-seen": check{"equals": "GET web.internal"}, "X-Twice": check{"equals": "a, b"}}}, ""},
		{check{"url": web, "header": check{"X-Seen": check{"contains": "GET"}, "X-Never": check{"equals": "sent"}}}, "header X-Never: "},
		{check{"url": web, "request_method": "post", "request_body": "ping", "header": check{"X-Seen": check{"equals": "POST web.internal ping"}}}, ""},
		{check{"url": web, "request_method": "head", "body": check{"equals": ""}}, ""},
		{check{"url": web + "/moved", "body": check{"contains": "/new"}}, ""},
		{check{"url": web + "/moved", "follow_redirect": true, "status": 200}, ""},
		{check{"url": web + "/moved", "follow_redirect": false, "status": 302, "header": check{"Location": check{"equals": "/new"}}}, ""},
		{check{"url": web + "/away", "header": check{"X-Seen": check{"contains": "other.internal:81"}}}, ""},
		{check{"url": web + "/cut", "status": 200}, ""},
		{check{"url": web + "/cut", "body": check{"not": check{"contains": "whole"}}}, "the body ends early"},
		{check{"url": "http://user:hidden@web.internal/", "status": 404}, "http://user:xxxxx@web.internal/"},
		{check{"endpoint": "page", "body": check{"contains": "/page"}, "header": check{"X-Seen": check{"contains": "web.internal:7000"}}}, ""},
		{check{"endpoint": "plain", "body": check{"contains": `"/"`}}, ""},
		{check{"endpoint": "rpc"}, `invalid: the endpoint rpc speaks "grpc"`},
		{check{"endpoint": "bare"}, "invalid: the endpoint bare speaks"},
		{check{"endpoint": "udp"}, "invalid: the endpoint udp speaks"},
		{check{"endpoint": "nosuch"}, "invalid: "},
		{check{}, "invalid: check input: #HttpCheck: "},
		{check{"url": web, "endpoint": "page"}, "invalid: check input: #HttpCheck: "},
		{check{"url": "ftp://web.internal/"}, "invalid: the url is no http"},
		{check{"url": "http:///x"}, "invalid: the url is no http"},
	} {
		said, passed, failed := ask(t, plugin, c.input, endpoint)
		if passed != (c.want == "") && failed == "" || c.want == "" && failed != "" || !strings.Contains(said+failed, c.want) {
			t.Errorf("%v: %q, error %q; want %q", c.input, said, failed, c.want)
		}
	}
	if asked := venue.Asked(); len(asked) != 0 {
		t.Errorf("a request without https ran %+v in the venue", asked)
	}
}

func TestAServerThatDoesNotAnswerFailsTheCheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))

	// It takes connections and never speaks, so the handshake must end by itself.
	said, passed, failed := ask(t, plugin, check{"url": "https://" + address, "allow_insecure": true}, check{"dial_timeout": "200ms"})
	if passed || failed != "" || !strings.Contains(said, "no answer") {
		t.Errorf("a silent server: %q, error %q", said, failed)
	}
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	said, passed, failed = ask(t, plugin, check{"url": "http://" + address}, nil)
	if passed || failed != "" || !strings.Contains(said, "no answer") {
		t.Errorf("no server: %q, error %q", said, failed)
	}
}

func TestACertificateIsJudgedAsInTheVenue(t *testing.T) {
	server := secured()
	defer server.Close()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	authority := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	known := write("it's known.pem", authority)
	venue := plugintest.NewVenue("")
	venue.Listen("example.com:443", server.Listener.Addr().String()) // the name in the certificate
	venue.Listen("wrong.internal:443", server.Listener.Addr().String())
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	for _, c := range []struct {
		input check
		want  string
	}{
		{check{"url": "https://example.com/", "ca_file": known, "header": check{"X-Seen": check{"contains": "example.com"}}}, ""},
		{check{"url": "https://example.com/"}, "no answer: "}, // the venue's own authorities do not know it
		{check{"url": "https://example.com/", "allow_insecure": true}, ""},
		{check{"url": "https://wrong.internal/", "ca_file": known}, "no answer: "},
		{check{"url": "https://wrong.internal/", "ca_file": known, "allow_insecure": true}, ""},
		{check{"url": "https://example.com/", "ca_file": filepath.Join(dir, "absent.pem")}, "unavailable: the certificate authorities cannot be read"},
		{check{"url": "https://example.com/", "ca_file": write("empty.pem", "nothing")}, "invalid: "},
	} {
		said, passed, failed := ask(t, plugin, c.input, check{"run_as": "daemon"})
		if passed != (c.want == "") && failed == "" || c.want == "" && failed != "" || !strings.Contains(said+failed, c.want) {
			t.Errorf("%v: %q, error %q; want %q", c.input, said, failed, c.want)
		}
	}
	for _, asked := range venue.Asked() {
		if asked.Run_as != "daemon" || asked.Identity != "" {
			t.Errorf("the venue was asked for %+v, want a command as daemon in the check's own venue", asked)
		}
	}
	if _, passed, _ := ask(t, plugin, check{"url": "https://example.com/", "allow_insecure": true}, nil); !passed || len(venue.Asked()) != 0 {
		t.Error("a check that trusts every certificate read the venue's authorities")
	}
}

// The programs of a venue find its authorities in a file below /etc. The test gives the venue a cat that prints
// another content for it. A venue without authorities trusts no server, as a program there would.
func TestTheVenuesOwnAuthoritiesAreTrusted(t *testing.T) {
	server := secured()
	defer server.Close()
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	venue := plugintest.NewVenue("")
	venue.Listen("example.com:443", server.Listener.Addr().String())
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	for authorities, trusted := range map[string]bool{
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})): true,
		"": false,
	} {
		script := "#!/bin/sh\ncase \"$1\" in /etc/*) echo '" + authorities + "';; esac\n"
		if err := os.WriteFile(filepath.Join(bin, "cat"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		if said, passed, failed := ask(t, plugin, check{"url": "https://example.com/"}, nil); passed != trusted || failed != "" {
			t.Errorf("trusted %v: %q, error %q", trusted, said, failed)
		}
	}
}

// The binary that carries the plugin lives longer than the check.
func TestNoConnectionOutlivesTheCheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))
	const page = "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"
	for _, c := range []struct {
		scheme, answer string
		passes         bool
	}{{"http", page, true}, {"https", page, false}, {"https", "", false}} {
		ended := make(chan error, 1)
		go func() {
			conn, err := ln.Accept()
			if err == nil {
				_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				// The request comes first: a client drops an answer that arrives before it asked.
				_, _ = conn.Read(make([]byte, 4096))
				_, _ = io.WriteString(conn, c.answer)
				_, err = io.Copy(io.Discard, conn) // ends without an error when the other side closes
			}
			ended <- err
		}()
		_, passed, failed := ask(t, plugin, check{"url": c.scheme + "://" + ln.Addr().String(), "allow_insecure": true}, check{"dial_timeout": "200ms"})
		if passed != c.passes || failed != "" {
			t.Errorf("%+v: passed %v, error %q", c, passed, failed)
		}
		if err := <-ended; err != nil {
			t.Errorf("%s: the connection is still open: %s", c.scheme, err)
		}
	}
}

func TestThePluginAnswersAnErrorWhenItMayNotAsk(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue("venue shell does not serve forward"))
	for _, url := range []string{"http://127.0.0.1/", "https://127.0.0.1/"} {
		if said, _, failed := ask(t, plugin, check{"url": url}, nil); !strings.HasPrefix(failed, "invalid: ") {
			t.Errorf("%s: %q, error %q", url, said, failed)
		}
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "port", check{"url": "http://a/"}, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
}

// A cancelled call stops the request where it runs and answers cancelled, never a failed verdict
// (D-PROTO-8). The request is bound to the check's context, so the server sees it end.
func TestACancelledCheckStopsTheRequest(t *testing.T) {
	for name, path := range map[string]string{"before the answer": "/hold", "while the body is read": "/body"} {
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			stopped := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if path == "/body" {
					w.Header().Set("Content-Length", "100")
					_, _ = fmt.Fprint(w, "half")
					w.(http.Flusher).Flush()
				}
				close(started)
				<-r.Context().Done()
				close(stopped)
			}))
			defer server.Close()
			venue := plugintest.NewVenue("")
			venue.Listen("web.internal:80", server.Listener.Addr().String())
			plugin := plugintest.Start(t, "./cmd/serve", venue)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan string, 1)
			go func() {
				input := check{"url": "http://web.internal" + path, "body": check{"equals": "whole"}}
				_, failed := plugintest.Check(ctx, t, plugin, "http", input, nil)
				done <- failed
			}()
			<-started
			cancel()
			failed := <-done
			if !strings.HasPrefix(failed, "cancelled: ") {
				t.Errorf("a cancelled check answered %q, want cancelled", failed)
			}
			select {
			case <-stopped:
			case <-time.After(10 * time.Second):
				t.Errorf("the request kept running after the call was cancelled")
			}
		})
	}
}
