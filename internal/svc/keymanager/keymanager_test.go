package keymanager

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

const (
	id1 = "11111111-1111-1111-1111-111111111111"
	id2 = "22222222-2222-2222-2222-222222222222"
	pid = "44444444444444444444444444444444"
)

type req struct{ method, path, query, body, accept, ct, ce, mv string }

func fakeBarbican(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		p := strings.TrimPrefix(r.URL.Path, "/v1")
		mu.Lock()
		got = append(got, req{r.Method, p, r.URL.RawQuery, string(b), r.Header.Get("Accept"),
			r.Header.Get("Content-Type"), r.Header.Get("Content-Encoding"), r.Header.Get("OpenStack-API-Version")})
		mu.Unlock()
		switch {
		case strings.HasSuffix(p, "/payload"):
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write([]byte{0, 1, 2, 0xff})
			return
		case r.Method == "POST" && p == "/secrets":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"secret_ref":"` + srv.URL + `/v1/secrets/` + id1 + `"}`))
			return
		case r.Method == "POST" && p == "/orders":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"order_ref":"` + srv.URL + `/v1/orders/` + id1 + `"}`))
			return
		case r.Method == "GET" && strings.HasSuffix(p, "/acl"):
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"read":{"users":["u1","u2"],"project-access":true}}`))
			return
		case r.Method == "GET" && p == "/secrets" && r.URL.Query().Get("name") != "":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"secrets":[{"name":"s1","secret_ref":"` + srv.URL + `/v1/secrets/` + id2 + `"},{"name":"s10","secret_ref":"x/secrets/` + id1 + `"}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []req { mu.Lock(); defer mu.Unlock(); return append([]req(nil), got...) }
}

func runCLI(t *testing.T, endpoint string, argv []string) int {
	t.Helper()
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); strings.HasPrefix(k, "OS_") {
			t.Setenv(k, "")
		}
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	devnull, _ := os.Open(os.DevNull)
	stdout := os.Stdout
	os.Stdout = devnull
	defer func() { os.Stdout = stdout; devnull.Close() }()
	g := []string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", endpoint}
	return cli.Main(append(g, argv...))
}

func jsonEq(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func TestRequests(t *testing.T) {
	sec, ctr := "http://h/v1/secrets/"+id1, "http://h/v1/containers/"+id1
	cases := []struct {
		argv []string
		want []req // body "" means no body; query/accept/ct/ce compared when set
	}{
		{[]string{"secret", "list", "-n", "a", "-b", "256", "--acl-only", "--sort", "created:desc"},
			[]req{{method: "GET", path: "/secrets", query: "acl_only=true&bits=256&limit=10&name=a&offset=0&sort=created%3Adesc"}}},
		{[]string{"secret", "get", sec}, []req{{method: "GET", path: "/secrets/" + id1}}},
		{[]string{"secret", "get", "s1"}, []req{{method: "GET", path: "/secrets", query: "limit=100&name=s1"}, {method: "GET", path: "/secrets/" + id2}}},
		{[]string{"secret", "get", "-p", id1}, []req{{method: "GET", path: "/secrets/" + id1 + "/payload", accept: "text/plain"}}},
		{[]string{"secret", "get", "-p", "-t", "application/octet-stream", id1}, []req{{method: "GET", path: "/secrets/" + id1 + "/payload", accept: "application/octet-stream"}}},
		{[]string{"secret", "store", "-n", "n1", "-p", "abc"}, []req{
			{method: "POST", path: "/secrets", body: `{"name":"n1","algorithm":"aes","mode":"cbc","bit_length":256,"secret_type":"opaque","payload":"YWJj","payload_content_type":"application/octet-stream","payload_content_encoding":"base64"}`},
			{method: "GET", path: "/secrets/" + id1}}},
		{[]string{"secret", "store", "-p", "abc", "-t", "text/plain", "-s", "passphrase"}, []req{
			{method: "POST", path: "/secrets", body: `{"algorithm":"aes","mode":"cbc","bit_length":256,"secret_type":"passphrase","payload":"abc","payload_content_type":"text/plain"}`}}},
		{[]string{"secret", "update", "-t", "application/octet-stream", "-e", "base64", id1, "YWJj"},
			[]req{{method: "PUT", path: "/secrets/" + id1, body: "YWJj", ct: "application/octet-stream", ce: "base64"}}},
		{[]string{"secret", "update", id1, "abc"}, []req{{method: "PUT", path: "/secrets/" + id1, body: "abc", ct: "text/plain"}}},
		{[]string{"secret", "delete", "-f", id1, id2}, []req{{method: "DELETE", path: "/secrets/" + id1, query: "force=true"}, {method: "DELETE", path: "/secrets/" + id2, query: "force=true"}}},
		{[]string{"secret", "migrate", id1, "--secret-store", "http://h/v1/secret-stores/" + id2}, []req{{method: "PUT", path: "/secrets/" + id1 + "/secret-store/" + id2, mv: "key-manager latest"}}},
		{[]string{"secret", "consumer", "create", id1, "-s", "image", "-t", "image", "-i", id2},
			[]req{{method: "POST", path: "/secrets/" + id1 + "/consumers", body: `{"service":"image","resource_type":"image","resource_id":"` + id2 + `"}`}}},
		{[]string{"secret", "consumer", "delete", id1, "-s", "image", "-t", "image", "-i", id2},
			[]req{{method: "DELETE", path: "/secrets/" + id1 + "/consumers", body: `{"service":"image","resource_type":"image","resource_id":"` + id2 + `"}`}}},
		{[]string{"secret", "consumer", "list", id1, "-l", "5"}, []req{{method: "GET", path: "/secrets/" + id1 + "/consumers", query: "limit=5&offset=0"}}},
		{[]string{"secret", "metadata", "get", id1}, []req{{method: "GET", path: "/secrets/" + id1 + "/metadata"}}},
		{[]string{"secret", "metadata", "get", id1, "k"}, []req{{method: "GET", path: "/secrets/" + id1 + "/metadata/k"}}},
		{[]string{"secret", "metadata", "set", id1, "--property", "a=1"}, []req{{method: "PUT", path: "/secrets/" + id1 + "/metadata", body: `{"metadata":{"a":"1"}}`}}},
		{[]string{"secret", "metadata", "create", id1, "k", "v"}, []req{{method: "POST", path: "/secrets/" + id1 + "/metadata/", body: `{"key":"k","value":"v"}`}}},
		{[]string{"secret", "metadata", "update", id1, "k", "v"}, []req{{method: "PUT", path: "/secrets/" + id1 + "/metadata/k", body: `{"key":"k","value":"v"}`}}},
		{[]string{"secret", "metadata", "delete", id1, "k"}, []req{{method: "DELETE", path: "/secrets/" + id1 + "/metadata/k"}}},
		{[]string{"secret", "container", "list", "-t", "rsa"}, []req{{method: "GET", path: "/containers", query: "limit=10&offset=0&type=rsa"}}},
		{[]string{"secret", "container", "get", ctr}, []req{{method: "GET", path: "/containers/" + id1}}},
		{[]string{"secret", "container", "delete", id1}, []req{{method: "DELETE", path: "/containers/" + id1}}},
		{[]string{"secret", "container", "add", "secret", id1, id2, "-n", "k"},
			[]req{{method: "POST", path: "/containers/" + id1 + "/secrets", body: `{"name":"k","secret_ref":"SRV/v1/secrets/` + id2 + `"}`}}},
		{[]string{"secret", "container", "remove", "secret", id1, sec},
			[]req{{method: "DELETE", path: "/containers/" + id1 + "/secrets", body: `{"secret_ref":"` + sec + `"}`}}},
		{[]string{"secret", "container", "consumer", "create", id1, "-n", "c", "-u", "http://u"},
			[]req{{method: "POST", path: "/containers/" + id1 + "/consumers", body: `{"name":"c","URL":"http://u"}`}}},
		{[]string{"secret", "container", "consumer", "delete", id1, "-n", "c", "-u", "http://u"},
			[]req{{method: "DELETE", path: "/containers/" + id1 + "/consumers", body: `{"name":"c","URL":"http://u"}`}}},
		{[]string{"secret", "container", "consumer", "list", id1}, []req{{method: "GET", path: "/containers/" + id1 + "/consumers", query: "limit=10&offset=0"}}},
		{[]string{"secret", "order", "create", "key", "-n", "k"}, []req{
			{method: "POST", path: "/orders", body: `{"type":"key","meta":{"name":"k","algorithm":"aes","bit_length":256,"mode":"cbc","payload_content_type":"application/octet-stream"}}`},
			{method: "GET", path: "/orders/" + id1}}},
		{[]string{"secret", "order", "create", "asymmetric", "-a", "rsa", "-b", "2048", "--pass-phrase", "x"}, []req{
			{method: "POST", path: "/orders", body: `{"type":"asymmetric","meta":{"algorithm":"rsa","bit_length":2048,"pass_phrase":"x","payload_content_type":"application/octet-stream"}}`}}},
		{[]string{"secret", "order", "get", "http://h/v1/orders/" + id2}, []req{{method: "GET", path: "/orders/" + id2}}},
		{[]string{"secret", "order", "delete", id2}, []req{{method: "DELETE", path: "/orders/" + id2}}},
		{[]string{"secret", "order", "list"}, []req{{method: "GET", path: "/orders", query: "limit=10&offset=0"}}},
		{[]string{"acl", "get", ctr}, []req{{method: "GET", path: "/containers/" + id1 + "/acl"}}},
		{[]string{"acl", "submit", sec, "-u", "u9", "--no-project-access"},
			[]req{{method: "PUT", path: "/secrets/" + id1 + "/acl", body: `{"read":{"users":["u9"],"project-access":false}}`}, {method: "GET", path: "/secrets/" + id1 + "/acl"}}},
		{[]string{"acl", "submit", sec}, []req{{method: "PUT", path: "/secrets/" + id1 + "/acl", body: `{"read":{"users":[]}}`}}},
		{[]string{"acl", "delete", id1}, []req{{method: "DELETE", path: "/secrets/" + id1 + "/acl"}}},
		{[]string{"acl", "user", "add", sec, "-u", "u2", "-u", "u3"},
			[]req{{method: "GET", path: "/secrets/" + id1 + "/acl"}, {method: "PATCH", path: "/secrets/" + id1 + "/acl", body: `{"read":{"users":["u1","u2","u3"]}}`}}},
		{[]string{"acl", "user", "remove", ctr, "-u", "u1", "--project-access"},
			[]req{{method: "GET", path: "/containers/" + id1 + "/acl"}, {method: "PATCH", path: "/containers/" + id1 + "/acl", body: `{"read":{"users":["u2"],"project-access":true}}`}}},
		{[]string{"acl", "user", "add", sec, "--no-project-access"}, []req{{method: "PATCH", path: "/secrets/" + id1 + "/acl", body: `{"read":{"project-access":false}}`}}},
		{[]string{"ca", "list", "-n", "x"}, []req{{method: "GET", path: "/cas", query: "limit=10&name=x&offset=0"}}},
		{[]string{"ca", "get", "http://h/v1/cas/" + id1}, []req{{method: "GET", path: "/cas/" + id1}}},
		{[]string{"secret", "quota", "show"}, []req{{method: "GET", path: "/quotas"}}},
		{[]string{"secret", "quota", "show", "--project", pid}, []req{{method: "GET", path: "/project-quotas/" + pid}}},
		{[]string{"secret", "quota", "list"}, []req{{method: "GET", path: "/project-quotas", query: "limit=10&offset=0"}}},
		{[]string{"secret", "quota", "set", pid, "--secrets", "5", "--cas", "-1"}, []req{{method: "PUT", path: "/project-quotas/" + pid, body: `{"project_quotas":{"secrets":5,"cas":-1}}`}}},
		{[]string{"secret", "quota", "delete", pid}, []req{{method: "DELETE", path: "/project-quotas/" + pid}}},
		{[]string{"secret", "store", "list"}, []req{{method: "GET", path: "/secret-stores", mv: "key-manager latest"}}},
		{[]string{"secret", "store", "get", id1}, []req{{method: "GET", path: "/secret-stores/" + id1}}},
		{[]string{"secret", "store", "global-default", "get"}, []req{{method: "GET", path: "/secret-stores/global-default"}}},
		{[]string{"secret", "store", "preferred", "get"}, []req{{method: "GET", path: "/secret-stores/preferred"}}},
		{[]string{"secret", "store", "preferred", "set", "http://h/v1/secret-stores/" + id1}, []req{{method: "POST", path: "/secret-stores/" + id1 + "/preferred"}}},
		{[]string{"secret", "store", "preferred", "unset", id1}, []req{{method: "DELETE", path: "/secret-stores/" + id1 + "/preferred"}}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			srv, got := fakeBarbican(t)
			if rc := runCLI(t, srv.URL, tc.argv); rc != 0 {
				t.Fatalf("exit code %d", rc)
			}
			reqs := got()
			if len(reqs) < len(tc.want) {
				t.Fatalf("got %d requests, want %d: %+v", len(reqs), len(tc.want), reqs)
			}
			for i, w := range tc.want {
				g := reqs[i]
				w.body = strings.ReplaceAll(w.body, "SRV", srv.URL)
				bodyOK := jsonEq(g.body, w.body) || (w.body != "" && g.body == w.body)
				if g.method != w.method || g.path != w.path || !bodyOK ||
					(w.query != "" && g.query != w.query) || (w.accept != "" && g.accept != w.accept) ||
					(w.ct != "" && g.ct != w.ct) || (w.ce != "" && g.ce != w.ce) || (w.mv != "" && g.mv != w.mv) {
					t.Errorf("request %d:\n got  %+v\n want %+v", i, g, w)
				}
			}
		})
	}
}

func TestPayloadFile(t *testing.T) {
	srv, _ := fakeBarbican(t)
	f := filepath.Join(t.TempDir(), "p")
	if rc := runCLI(t, srv.URL, []string{"secret", "get", id1, "--file", f, "-t", "application/octet-stream"}); rc != 0 {
		t.Fatalf("exit code %d", rc)
	}
	b, err := os.ReadFile(f)
	if err != nil || string(b) != "\x00\x01\x02\xff" {
		t.Fatalf("payload file = %q, %v", b, err)
	}
	if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", st.Mode().Perm())
	}
	if rc := runCLI(t, srv.URL, []string{"secret", "get", id1, "--file", f}); rc == 0 {
		t.Error("an existing file must not be overwritten")
	}
}

func TestIDOf(t *testing.T) {
	for in, want := range map[string]string{
		id1:                                     id1,
		"http://h:9311/v1/secrets/" + id1:       id1,
		"http://h/v1/secrets/" + id1 + "/":      id1,
		"http://h/v1/secrets/" + id1 + "/acl":   id1,
		"https://h/key-manager/v1/secrets/abc/": "abc",
	} {
		if got := idOf(in, "secrets"); got != want {
			t.Errorf("idOf(%q) = %q, want %q", in, got, want)
		}
	}
}
