package placement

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
	rid = "11111111-1111-1111-1111-111111111111"
	cid = "22222222-2222-2222-2222-222222222222"
	agg = "33333333-3333-3333-3333-333333333333"
	pid = "44444444444444444444444444444444"
	uid = "55555555555555555555555555555555"
)

type req struct{ method, path, query, body, mv string }

var canned = map[string]string{
	"/resource_providers/" + rid:                  `{"uuid":"` + rid + `","name":"rp1","generation":3}`,
	"/resource_providers":                         `{"resource_providers":[{"uuid":"` + rid + `","name":"rp1","generation":3}]}`,
	"/resource_providers/" + rid + "/inventories": `{"inventories":{"VCPU":{"total":4}},"resource_provider_generation":5}`,
	"/allocations/" + cid: `{"allocations":{"` + rid + `":{"resources":{"VCPU":1,"DISK_GB":2},"generation":1}},` +
		`"consumer_generation":2,"project_id":"` + pid + `","user_id":"` + uid + `","consumer_type":"INSTANCE"}`,
}

func fakePlacement(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("OpenStack-API-Version")})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body := `{}`
		if c, ok := canned[r.URL.Path]; ok && r.Method == "GET" {
			body = c
		}
		w.Write([]byte(body))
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
	dir := t.TempDir()
	reshape := `{"inventories":{"` + rid + `":{"resource_provider_generation":3,"inventories":{"VCPU":{"total":8}}}},"allocations":{}}`
	manage := `{"` + cid + `":{"allocations":{},"project_id":"` + pid + `","user_id":"` + uid + `","consumer_generation":2,"consumer_type":"INSTANCE"}}`
	os.WriteFile(filepath.Join(dir, "reshape.json"), []byte(reshape), 0o600)
	os.WriteFile(filepath.Join(dir, "manage.json"), []byte(manage), 0o600)
	rpGet := req{method: "GET", path: "/resource_providers/" + rid}
	allocGet := req{method: "GET", path: "/allocations/" + cid}
	cases := []struct {
		argv string
		want []req // exact request list; query compared when set
	}{
		{"placement version show", []req{{method: "GET", path: "/"}}},
		{"resource provider reshape " + dir + "/reshape.json", []req{{method: "POST", path: "/reshaper", body: reshape}}},
		{"allocation manage " + dir + "/manage.json", []req{{method: "POST", path: "/allocations", body: manage}}},
		{"resource provider create --parent-provider " + rid + " rp2", []req{{method: "POST", path: "/resource_providers", body: `{"name":"rp2","parent_provider_uuid":"` + rid + `"}`}}},
		{"resource provider list --resource VCPU=1 --resource DISK_GB=2 --required A,B --required C --forbidden D --member-of " + agg,
			[]req{{method: "GET", path: "/resource_providers", query: "member_of=in%3A" + agg + "&required=in%3AA%2CB&required=C%2C%21D&resources=VCPU%3A1%2CDISK_GB%3A2"}}},
		{"resource provider show rp1", []req{{method: "GET", path: "/resource_providers", query: "name=rp1"}}},
		{"resource provider show --allocations " + rid, []req{rpGet, {method: "GET", path: "/resource_providers/" + rid + "/allocations"}}},
		{"resource provider set --name n " + rid, []req{{method: "PUT", path: "/resource_providers/" + rid, body: `{"name":"n"}`}}},
		{"resource provider delete rp1", []req{{method: "GET", path: "/resource_providers", query: "name=rp1"}, {method: "DELETE", path: "/resource_providers/" + rid}}},
		{"resource provider aggregate set --generation 7 --aggregate " + agg + " " + rid,
			[]req{{method: "PUT", path: "/resource_providers/" + rid + "/aggregates", body: `{"aggregates":["` + agg + `"],"resource_provider_generation":7}`}}},
		{"resource provider aggregate set " + rid,
			[]req{rpGet, {method: "PUT", path: "/resource_providers/" + rid + "/aggregates", body: `{"aggregates":[],"resource_provider_generation":3}`}}},
		{"resource provider trait set --trait CUSTOM_A " + rid,
			[]req{rpGet, {method: "PUT", path: "/resource_providers/" + rid + "/traits", body: `{"traits":["CUSTOM_A"],"resource_provider_generation":3}`}}},
		{"resource provider trait delete " + rid, []req{{method: "DELETE", path: "/resource_providers/" + rid + "/traits"}}},
		{"resource provider inventory set --resource VCPU=8 --resource VCPU:allocation_ratio=2 " + rid,
			[]req{rpGet, {method: "PUT", path: "/resource_providers/" + rid + "/inventories", body: `{"inventories":{"VCPU":{"total":8,"allocation_ratio":2}},"resource_provider_generation":3}`}}},
		{"resource provider inventory set --amend --resource VCPU:step_size=2 " + rid,
			[]req{{method: "GET", path: "/resource_providers/" + rid + "/inventories"}, {method: "PUT", path: "/resource_providers/" + rid + "/inventories", body: `{"inventories":{"VCPU":{"total":4,"step_size":2}},"resource_provider_generation":5}`}}},
		{"resource provider inventory set --dry-run --resource VCPU=8 " + rid, []req{rpGet}},
		{"resource provider inventory set --aggregate --resource VCPU=8 " + agg,
			[]req{{method: "GET", path: "/resource_providers", query: "member_of=" + agg}, {method: "PUT", path: "/resource_providers/" + rid + "/inventories", body: `{"inventories":{"VCPU":{"total":8}},"resource_provider_generation":3}`}}},
		{"resource provider inventory class set --total 16 --max_unit 4 " + rid + " VCPU",
			[]req{rpGet, {method: "PUT", path: "/resource_providers/" + rid + "/inventories/VCPU", body: `{"total":16,"max_unit":4,"resource_provider_generation":3}`}}},
		{"resource provider inventory delete " + rid, []req{{method: "DELETE", path: "/resource_providers/" + rid + "/inventories"}}},
		{"resource provider inventory delete --resource-class VCPU " + rid, []req{{method: "DELETE", path: "/resource_providers/" + rid + "/inventories/VCPU"}}},
		{"resource provider allocation set --allocation rp=" + rid + ",VCPU=2 --project-id " + pid + " --user-id " + uid + " --consumer-type INSTANCE " + cid,
			[]req{allocGet, {method: "PUT", path: "/allocations/" + cid, body: `{"allocations":{"` + rid + `":{"resources":{"VCPU":2}}},"project_id":"` + pid +
				`","user_id":"` + uid + `","consumer_type":"INSTANCE","consumer_generation":2}`}, allocGet}},
		{"resource provider allocation unset --resource-class VCPU " + cid,
			[]req{allocGet, {method: "PUT", path: "/allocations/" + cid, body: `{"allocations":{"` + rid + `":{"resources":{"DISK_GB":2}}},"project_id":"` + pid +
				`","user_id":"` + uid + `","consumer_type":"INSTANCE","consumer_generation":2}`}, allocGet}},
		{"resource provider allocation unset --provider " + rid + " " + cid,
			[]req{allocGet, {method: "PUT", path: "/allocations/" + cid, body: `{"allocations":{},"project_id":"` + pid +
				`","user_id":"` + uid + `","consumer_type":"INSTANCE","consumer_generation":2}`}, allocGet}},
		{"resource provider allocation delete " + cid, []req{{method: "DELETE", path: "/allocations/" + cid}}},
		{"allocation candidate list --resource VCPU=1 --group 1 --resource DISK_GB=5 --forbidden T --group-policy isolate --root-required R --same-subtree 1 --limit 2",
			[]req{{method: "GET", path: "/allocation_candidates", query: "group_policy=isolate&limit=2&required1=%21T&resources=VCPU%3A1&resources1=DISK_GB%3A5&root_required=R&same_subtree=1"}}},
		{"resource usage show --user-id " + uid + " --consumer-type INSTANCE " + pid,
			[]req{{method: "GET", path: "/usages", query: "consumer_type=INSTANCE&project_id=" + pid + "&user_id=" + uid}}},
		{"resource class set CUSTOM_X", []req{{method: "PUT", path: "/resource_classes/CUSTOM_X"}}},
		{"resource class create CUSTOM_X", []req{{method: "POST", path: "/resource_classes", body: `{"name":"CUSTOM_X"}`}}},
		{"trait create CUSTOM_X", []req{{method: "PUT", path: "/traits/CUSTOM_X"}}},
		{"trait list --associated --name startswith:CUSTOM", []req{{method: "GET", path: "/traits", query: "associated=true&name=startswith%3ACUSTOM"}}},
	}
	for _, tc := range cases {
		t.Run(tc.argv, func(t *testing.T) {
			srv, got := fakePlacement(t)
			if rc := runCLI(t, srv.URL, strings.Fields(tc.argv)); rc != 0 {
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
				if g.mv != "placement latest" {
					t.Errorf("microversion header %q", g.mv)
				}
			}
		})
	}
}
