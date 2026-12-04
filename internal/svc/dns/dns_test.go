package dns

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

const (
	zID  = "11111111-1111-1111-1111-111111111111"
	rsID = "22222222-2222-2222-2222-222222222222"
	prID = "99999999999999999999999999999999"
)

type req struct{ method, path, query, body, ct string }

// fakeDesignate answers every call with the active zone example.org., found by any name filter.
func fakeDesignate(t *testing.T) (*httptest.Server, func() []req, func() http.Header) {
	var mu sync.Mutex
	var got []req
	var last http.Header
	zone := M{"id": zID, "name": "example.org.", "status": "ACTIVE"}
	deleted := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("Content-Type")})
		last = r.Header.Clone()
		gone := deleted[r.URL.Path]
		if r.Method == "DELETE" {
			deleted[r.URL.Path] = true
		}
		mu.Unlock()
		if gone {
			w.WriteHeader(404)
			w.Write([]byte(`{"code":404,"type":"zone_not_found","message":"Could not find Zone"}`))
			return
		}
		if strings.Contains(r.URL.Path, "/tasks/exports/") && strings.HasSuffix(r.URL.Path, "/export") {
			w.Header().Set("Content-Type", "text/dns")
			w.Write([]byte("$ORIGIN example.org.\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		out := M{}
		for k, v := range zone {
			out[k] = v
		}
		rs := M{"id": rsID, "name": "www.example.org.", "status": "ACTIVE"}
		out["zones"] = []M{zone}
		out["recordsets"] = []M{rs}
		out["links"] = M{"self": "x"}
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []req { mu.Lock(); defer mu.Unlock(); return append([]req(nil), got...) },
		func() http.Header { mu.Lock(); defer mu.Unlock(); return last }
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
	devnull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = devnull, devnull
	defer func() { os.Stdout, os.Stderr = stdout, stderr; devnull.Close() }()
	g := []string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", endpoint, "--os-region-name", "R1"}
	return cli.Main(append(g, argv...))
}

func jsonEq(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return a == b
	}
	return reflect.DeepEqual(x, y)
}

func TestRequests(t *testing.T) {
	pollEvery = 0
	const z, rs = "/v2/zones/" + zID, "/v2/zones/" + zID + "/recordsets"
	cases := []struct {
		argv []string
		want []req // body "" means no body; query compared when set
	}{
		{[]string{"zone", "create", "example.org", "--email", "a@example.org", "--ttl", "600", "--attribute", "tier=gold", "--wait"},
			[]req{{method: "POST", path: "/v2/zones", body: `{"name":"example.org.","email":"a@example.org","ttl":600,"attributes":{"tier":"gold"}}`},
				{method: "GET", path: z}}},
		{[]string{"zone", "create", "example.org.", "--type", "secondary", "--masters", "10.0.0.1"},
			[]req{{method: "POST", path: "/v2/zones", body: `{"name":"example.org.","type":"SECONDARY","masters":["10.0.0.1"]}`}}},
		{[]string{"zone", "list", "--name", "example.org", "--status", "active"}, []req{{method: "GET", path: "/v2/zones", query: "name=example.org.&status=ACTIVE"}}},
		{[]string{"zone", "show", "example.org"}, []req{{method: "GET", path: "/v2/zones", query: "name=example.org."}}},
		{[]string{"zone", "set", zID, "--ttl", "300", "--no-description"}, []req{{method: "PATCH", path: z, body: `{"ttl":300,"description":null}`}}},
		{[]string{"zone", "delete", zID, "--wait"}, []req{{method: "DELETE", path: z}, {method: "GET", path: z}}},
		{[]string{"zone", "abandon", zID}, []req{{method: "POST", path: z + "/tasks/abandon"}}},
		{[]string{"zone", "axfr", zID}, []req{{method: "POST", path: z + "/tasks/xfr"}}},
		{[]string{"zone", "pool", "move", zID, "--pool", "p1"}, []req{{method: "POST", path: z + "/tasks/pool_move", body: `{"pool_id":"p1"}`}}},
		{[]string{"zone", "nameserver", "list", zID}, []req{{method: "GET", path: z + "/nameservers"}}},
		{[]string{"zone", "share", "create", zID, prID}, []req{{method: "POST", path: z + "/shares", body: `{"target_project_id":"` + prID + `"}`}}},
		{[]string{"zone", "transfer", "request", "create", zID, "--target-project-id", prID},
			[]req{{method: "POST", path: z + "/tasks/transfer_requests", body: `{"target_project_id":"` + prID + `"}`}}},
		{[]string{"zone", "transfer", "accept", "request", "--transfer-id", rsID, "--key", "K"},
			[]req{{method: "POST", path: "/v2/zones/tasks/transfer_accepts", body: `{"zone_transfer_request_id":"` + rsID + `","key":"K"}`}}},
		{[]string{"zone", "export", "create", zID}, []req{{method: "POST", path: z + "/tasks/export"}}},
		{[]string{"zone", "export", "showfile", rsID}, []req{{method: "GET", path: "/v2/zones/tasks/exports/" + rsID + "/export"}}},
		{[]string{"recordset", "create", "example.org", "www", "--type", "a", "--record", "10.0.0.1", "--record", "10.0.0.2", "--ttl", "60"},
			[]req{{method: "GET", path: "/v2/zones", query: "name=example.org."},
				{method: "POST", path: rs, body: `{"name":"www.example.org.","type":"A","records":["10.0.0.1","10.0.0.2"],"ttl":60}`}}},
		{[]string{"recordset", "create", zID, "@", "--type", "MX", "--record", "10 mail.example.org."},
			[]req{{method: "GET", path: z}, {method: "POST", path: rs, body: `{"name":"example.org.","type":"MX","records":["10 mail.example.org."]}`}}},
		{[]string{"recordset", "list", zID, "--type", "cname"}, []req{{method: "GET", path: rs, query: "type=CNAME"}}},
		{[]string{"recordset", "list", "--all-projects"}, []req{{method: "GET", path: "/v2/recordsets"}}},
		{[]string{"recordset", "show", zID, "www"}, []req{{method: "GET", path: z}, {method: "GET", path: rs, query: "name=www.example.org."}}},
		{[]string{"recordset", "set", zID, rsID, "--record", "10.0.0.3", "--no-ttl", "--wait"},
			[]req{{method: "GET", path: z}, {method: "PUT", path: rs + "/" + rsID, body: `{"records":["10.0.0.3"],"ttl":null}`}, {method: "GET", path: rs + "/" + rsID}}},
		{[]string{"recordset", "delete", zID, rsID}, []req{{method: "GET", path: z}, {method: "DELETE", path: rs + "/" + rsID}}},
		{[]string{"ptr", "record", "set", "fip1", "smtp.example.org", "--ttl", "600"},
			[]req{{method: "PATCH", path: "/v2/reverse/floatingips/R1:fip1", body: `{"ptrdname":"smtp.example.org.","ttl":600}`}}},
		{[]string{"ptr", "record", "unset", "R2:fip1"}, []req{{method: "PATCH", path: "/v2/reverse/floatingips/R2:fip1", body: `{"ptrdname":null}`}}},
		{[]string{"tld", "create", "--name", "org"}, []req{{method: "POST", path: "/v2/tlds", body: `{"name":"org"}`}}},
		{[]string{"tsigkey", "set", rsID, "--scope", "zone"}, []req{{method: "PATCH", path: "/v2/tsigkeys/" + rsID, body: `{"scope":"ZONE"}`}}},
		{[]string{"zone", "blacklist", "create", "--pattern", "^bad\\.org\\.$"}, []req{{method: "POST", path: "/v2/blacklists", body: `{"pattern":"^bad\\.org\\.$"}`}}},
		{[]string{"dns", "quota", "set", "--project", prID, "--zones", "50", "--zone-recordsets", "100"},
			[]req{{method: "PATCH", path: "/v2/quotas/" + prID, body: `{"zones":50,"zone_recordsets":100}`}}},
		{[]string{"dns", "quota", "reset", "--project", prID}, []req{{method: "DELETE", path: "/v2/quotas/" + prID}}},
		{[]string{"dns", "service", "list", "--status", "up"}, []req{{method: "GET", path: "/v2/service_statuses", query: "status=UP"}}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			srv, got, _ := fakeDesignate(t)
			if rc := runCLI(t, srv.URL, tc.argv); rc != 0 {
				t.Fatalf("exit code %d", rc)
			}
			reqs := got()
			if len(reqs) != len(tc.want) {
				t.Fatalf("got %d requests, want %d: %+v", len(reqs), len(tc.want), reqs)
			}
			for i, w := range tc.want {
				g := reqs[i]
				if g.method != w.method || g.path != w.path || !jsonEq(g.body, w.body) || (w.query != "" && g.query != w.query) {
					t.Errorf("request %d:\n got  %s %s?%s %s\n want %s %s?%s %s", i, g.method, g.path, g.query, g.body, w.method, w.path, w.query, w.body)
				}
			}
		})
	}
}

func TestHeaders(t *testing.T) {
	srv, got, last := fakeDesignate(t)
	if rc := runCLI(t, srv.URL, []string{"zone", "delete", zID, "--hard-delete", "--all-projects", "--sudo-project-id", prID}); rc != 0 {
		t.Fatalf("exit code %d", rc)
	}
	h := last()
	if h.Get("X-Designate-Hard-Delete") != "true" || h.Get("X-Auth-All-Projects") != "true" || h.Get("X-Auth-Sudo-Project-ID") != prID {
		t.Fatalf("headers %v", h)
	}
	dir := t.TempDir()
	f := dir + "/zone.txt"
	os.WriteFile(f, []byte("$ORIGIN example.org.\n"), 0o600)
	srv2, got2, _ := fakeDesignate(t)
	if rc := runCLI(t, srv2.URL, []string{"zone", "import", "create", f}); rc != 0 {
		t.Fatalf("exit code %d", rc)
	}
	if r := got2(); len(r) != 1 || r[0].ct != "text/dns" || r[0].body != "$ORIGIN example.org.\n" {
		t.Fatalf("import request %+v", r)
	}
	_ = got
}

func TestErrors(t *testing.T) {
	for _, argv := range []string{
		"zone create example.org",
		"zone set " + zID + " --ttl 5 --no-ttl",
		"recordset create example.org www --type A",
		"dns quota set",
	} {
		t.Run(argv, func(t *testing.T) {
			srv, got, _ := fakeDesignate(t)
			if rc := runCLI(t, srv.URL, strings.Fields(argv)); rc == 0 {
				t.Fatal("expected a failure")
			}
			if n := len(got()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
		})
	}
}
