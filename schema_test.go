package httpcheck

import (
	"testing"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesAnAddressOrAnEndpoint(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#HttpCheck": {
		`{"url":"http://127.0.0.1:8080/health","status":200}`: true,
		`{"endpoint":"page","body":{"contains":"hello"}}`:     true,
		`{"url":"https://a.b/","request_method":"post","request_body":"ping","follow_redirect":false,"ca_file":"/ca.pem","allow_insecure":true}`: true,
		`{"endpoint":"page","header":{"Content-Type":{"contains":"html"}}}`:                                                                      true,
		`{"url":"http://a/","endpoint":"page"}`:                                        false,
		`{"status":200}`:                                                               false,
		`{"url":"127.0.0.1:8080"}`:                                                     false,
		`{"url":"http://a/","request_method":"GET"}`:                                   false,
		`{"url":"http://a/","status":"200"}`:                                           false,
		`{"url":"http://a/","status":0}`:                                               false,
		`{"url":"http://a/","status":99}`:                                              false,
		`{"url":"http://a/","status":600}`:                                             false,
		`{"url":"http://a/","status":100}`:                                             true,
		`{"url":"http://a/","status":599}`:                                             true,
		`{"url":"http://a/","body":{"json":{"path":"state","match":{"equals":"ok"}}}}`: true,
		`{"url":"http://a/","body":{"json":{"path":"state","equals":"ok"}}}`:           false,
		`{"url":"http://a/","body":"hello"}`:                                           false,
		`{"url":"http://a/","header":[{"contains":"html"}]}`:                           false,
		`{"url":"http://a/","ca_file":"ca.pem"}`:                                       false,
		`"http://a/"`:                                                                  false,
		`{"url":"http://a/","phase":"ready"}`:                                          false,
		`{"http":{"url":"http://a/"}}`:                                                 false,
	}})
}

// The verb asks core for `forward` (to reach the server) and `exec` (to read the place's trusted
// authorities under https), and its schema says so (D-VENUE-2, D-SCH-10).
func TestTheVerbNeedsForwardAndExec(t *testing.T) {
	v, err := sdk.NewSchemaValidator(module, "schema")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate("#HttpAccess", []string{"forward", "exec"}); err != nil {
		t.Fatalf("#HttpAccess does not say forward and exec: %v", err)
	}
	for _, wrong := range [][]string{{}, {"forward"}, {"exec"}, {"exec", "forward"}, {"forward", "exec", "display"}} {
		if v.Validate("#HttpAccess", wrong) == nil {
			t.Errorf("#HttpAccess takes %v", wrong)
		}
	}
}
