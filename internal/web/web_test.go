package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/arnaudmorin/openstacg/internal/cli"
	_ "github.com/arnaudmorin/openstacg/internal/svc/all"
)

const port = 4242

type fake struct {
	mu     sync.Mutex
	bodies map[string]string
}

func setup(t *testing.T) (*Server, *fake) {
	t.Helper()
	f := &fake{bodies: map[string]string{}}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies[r.Method+" "+r.URL.Path] = string(b)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v2.1/flavors/detail":
			w.Write([]byte(`{"flavors": [{"id": "f1", "name": "small", "vcpus": 1, "ram": 512, "disk": 1}]}`))
		case "POST /v2.1/os-keypairs":
			w.Write([]byte(`{"keypair": {"name": "k", "type": "ssh", "fingerprint": "fp"}}`))
		case "PUT /ct/a//b c", "HEAD /ct":
			w.WriteHeader(201)
		case "GET /ct/a//b c":
			w.Write([]byte("data"))
		case "POST /v2/workflows":
			w.Write([]byte(`{"workflows": [{"id": "w1", "name": "hello"}]}`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"itemNotFound": {"message": "nothing here", "code": 404}}`))
		}
	}))
	t.Cleanup(api.Close)
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); strings.HasPrefix(k, "OS_") {
			t.Setenv(k, "")
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r, err := cli.NewRunner([]string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", api.URL, "--os-project-id", "p1"})
	if err != nil {
		t.Fatal(err)
	}
	return New(r, port), f
}

func do(s *Server, method, target, body string, h map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "127.0.0.1:4242"
	for k, v := range h {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w
}

func authed(s *Server) map[string]string {
	return map[string]string{"Cookie": s.cookie + "=" + s.token, "X-Openstacg": "1"}
}

func TestAuth(t *testing.T) {
	s, _ := setup(t)
	if w := do(s, "GET", "/", "", nil); w.Code != 401 {
		t.Fatalf("no cookie: %d", w.Code)
	}
	if w := do(s, "GET", "/?token=nope", "", nil); w.Code != 401 {
		t.Fatalf("bad token: %d", w.Code)
	}
	w := do(s, "GET", "/?token="+s.token, "", nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatalf("token: %d %v", w.Code, w.Header())
	}
	cookie := map[string]string{"Cookie": s.cookie + "=" + s.token}
	if w := do(s, "GET", "/", "", cookie); w.Code != 200 || !strings.Contains(w.Body.String(), "<!DOCTYPE html>") {
		t.Fatalf("index: %d", w.Code)
	}
	if w := do(s, "GET", "/api/whoami", "", cookie); w.Code != 403 {
		t.Fatalf("no header: %d", w.Code)
	}
	req := httptest.NewRequest("GET", "/api/whoami", nil)
	req.Host = "evil.example:4242"
	for k, v := range authed(s) {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("foreign host: %d", rec.Code)
	}
	w = do(s, "GET", "/api/whoami", "", authed(s))
	var who map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &who) != nil || who["projectId"] != "p1" {
		t.Fatalf("whoami: %d %s", w.Code, w.Body)
	}
}

func TestRun(t *testing.T) {
	s, f := setup(t)
	w := do(s, "POST", "/api/run", `{"argv": ["flavor", "list"]}`, authed(s))
	var res struct {
		Code int
		Data []map[string]any
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Code != 0 || len(res.Data) != 1 || res.Data[0]["Name"] != "small" {
		t.Fatalf("flavor list: %d %s", w.Code, w.Body)
	}
	w = do(s, "POST", "/api/run", `{"argv": ["keypair", "create", "k"], "files": {"public-key": "ssh-ed25519 AAAA me"}}`, authed(s))
	if !strings.Contains(w.Body.String(), `"code":0`) || !strings.Contains(f.bodies["POST /v2.1/os-keypairs"], "ssh-ed25519 AAAA me") {
		t.Fatalf("keypair create: %s / %q", w.Body, f.bodies["POST /v2.1/os-keypairs"])
	}
	w = do(s, "POST", "/api/run", `{"argv": ["workflow", "create", "<file>", "--public"], "files": {"<file>": "version: '2.0'"}}`, authed(s))
	if !strings.Contains(w.Body.String(), `"code":0`) || !strings.Contains(f.bodies["POST /v2/workflows"], "version: '2.0'") {
		t.Fatalf("workflow create: %s / %v", w.Body, f.bodies)
	}
	w = do(s, "POST", "/api/run", `{"argv": ["console", "connect", "x"]}`, authed(s))
	if !strings.Contains(w.Body.String(), `"code":2`) {
		t.Fatalf("console connect: %s", w.Body)
	}
	w = do(s, "GET", "/api/activity", "", authed(s))
	if !strings.Contains(w.Body.String(), `"argv":["flavor","list"]`) {
		t.Fatalf("activity: %s", w.Body)
	}
}

func TestProxy(t *testing.T) {
	s, _ := setup(t)
	w := do(s, "GET", "/api/os/compute/flavors/detail", "", authed(s))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"small"`) {
		t.Fatalf("flavors: %d %s", w.Code, w.Body)
	}
	w = do(s, "GET", "/api/os/compute/nope", "", authed(s))
	if w.Code != 404 || !strings.Contains(w.Body.String(), "nothing here") {
		t.Fatalf("404: %d %s", w.Code, w.Body)
	}
}

func TestObjects(t *testing.T) {
	s, f := setup(t)
	const q = "?container=ct&name=a%2F%2Fb+c"
	big := strings.Repeat("x", 9<<20)
	if w := do(s, "PUT", "/api/objects/swift/upload"+q, big, authed(s)); w.Code != 204 || f.bodies["PUT /ct/a//b c"] != big {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	link := map[string]string{"Cookie": s.cookie + "=" + s.token}
	if w := do(s, "GET", "/api/objects/swift/download"+q, "", link); w.Code != 403 {
		t.Fatalf("download from elsewhere: %d", w.Code)
	}
	link["Sec-Fetch-Site"] = "same-origin"
	w := do(s, "GET", "/api/objects/swift/download"+q, "", link)
	if w.Code != 200 || w.Body.String() != "data" || w.Header().Get("Content-Disposition") != `attachment; filename="b c"` {
		t.Fatalf("download: %d %s %v", w.Code, w.Body, w.Header())
	}
	if w := do(s, "PUT", "/api/objects/swift/upload"+q, "x", link); w.Code != 403 {
		t.Fatalf("upload without the header: %d", w.Code)
	}
}
