package share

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
	shID = "11111111-1111-1111-1111-111111111111"
	snID = "22222222-2222-2222-2222-222222222222"
	nwID = "33333333-3333-3333-3333-333333333333"
	tyID = "44444444-4444-4444-4444-444444444444"
	prID = "99999999999999999999999999999999"
)

type req struct{ method, path, query, body, mv string }

// fakeManila answers every call with an available object of 5 GiB under every key.
func fakeManila(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	obj := M{"id": shID, "status": "available", "state": "active", "replica_state": "active", "size": 5, "share_id": shID}
	body := M{"share_types": []M{{"id": tyID, "name": "gold"}}}
	for _, k := range []string{"share", "snapshot", "share_network", "access", "share_replica", "share_backup", "share_type", "transfer"} {
		body[k] = obj
	}
	deleted := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v2/" {
			w.Write([]byte(`{"versions":[{"id":"v2.0","status":"CURRENT","version":"2.99","min_version":"2.0"}]}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("X-OpenStack-Manila-API-Version")})
		gone := deleted[r.URL.Path]
		if r.Method == "DELETE" {
			deleted[r.URL.Path] = true
		}
		mu.Unlock()
		if gone {
			w.WriteHeader(404)
			w.Write([]byte(`{"itemNotFound":{"code":404,"message":"not found"}}`))
			return
		}
		json.NewEncoder(w).Encode(body)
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
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = devnull, devnull
	defer func() { os.Stdout, os.Stderr = stdout, stderr; devnull.Close() }()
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
	pollEvery = 0
	const s = "/v2/shares/"
	cases := []struct {
		argv []string
		want []req // body "" means no body; query compared when set
	}{
		{[]string{"share", "create", "NFS", "10", "--name", "s1", "--share-network", nwID, "--property", "a=b", "--public", "true", "--wait"},
			[]req{{method: "POST", path: "/v2/shares", body: `{"share":{"share_proto":"NFS","size":10,"name":"s1","share_network_id":"` + nwID + `","metadata":{"a":"b"},"is_public":true}}`},
				{method: "GET", path: s + shID}}},
		{[]string{"share", "list", "--status", "error", "--name-contains", "x", "--property", "k=v", "--export-location", "10.0.0.1:/x", "--limit", "2"},
			[]req{{method: "GET", path: "/v2/shares/detail", query: "export_location_path=10.0.0.1%3A%2Fx&limit=2&metadata=%7B%22k%22%3A%22v%22%7D&name~=x&status=error"}}},
		{[]string{"share", "list", "--share-type", "gold", "--all-projects"},
			[]req{{method: "GET", path: "/v2/types", query: "is_public=all"}, {method: "GET", path: "/v2/shares/detail", query: "all_tenants=1&share_type_id=" + tyID}}},
		{[]string{"share", "set", shID, "--name", "n", "--property", "k=v", "--status", "error", "--task-state", "None"},
			[]req{{method: "PUT", path: s + shID, body: `{"share":{"display_name":"n"}}`},
				{method: "POST", path: s + shID + "/action", body: `{"reset_status":{"status":"error"}}`},
				{method: "POST", path: s + shID + "/metadata", body: `{"metadata":{"k":"v"}}`},
				{method: "POST", path: s + shID + "/action", body: `{"reset_task_state":{"task_state":null}}`}}},
		{[]string{"share", "unset", shID, "--description", "--property", "k"},
			[]req{{method: "PUT", path: s + shID, body: `{"share":{"display_description":""}}`}, {method: "DELETE", path: s + shID + "/metadata/k"}}},
		{[]string{"share", "delete", shID, "--soft"}, []req{{method: "POST", path: s + shID + "/action", body: `{"soft_delete":null}`}}},
		{[]string{"share", "delete", shID, "--wait"}, []req{{method: "DELETE", path: s + shID}, {method: "GET", path: s + shID}}},
		{[]string{"share", "resize", shID, "8", "--wait"}, []req{{method: "GET", path: s + shID},
			{method: "POST", path: s + shID + "/action", body: `{"extend":{"new_size":8}}`}, {method: "GET", path: s + shID}}},
		{[]string{"share", "resize", shID, "3"}, []req{{method: "GET", path: s + shID}, {method: "POST", path: s + shID + "/action", body: `{"shrink":{"new_size":3}}`}}},
		{[]string{"share", "revert", snID}, []req{{method: "GET", path: "/v2/snapshots/" + snID},
			{method: "POST", path: s + shID + "/action", body: `{"revert":{"snapshot_id":"` + shID + `"}}`}}},
		{[]string{"share", "adopt", "h@b#p", "NFS", "10.0.0.1:/x", "--driver-option", "o=1"},
			[]req{{method: "POST", path: "/v2/shares/manage", body: `{"share":{"service_host":"h@b#p","protocol":"NFS","export_path":"10.0.0.1:/x","driver_options":{"o":"1"}}}`}}},
		{[]string{"share", "migration", "start", shID, "h@b#p", "--writable", "true", "--preserve-metadata", "true", "--preserve-snapshots", "false", "--nondisruptive", "false"},
			[]req{{method: "POST", path: s + shID + "/action", body: `{"migration_start":{"host":"h@b#p","writable":true,"preserve_metadata":true,"preserve_snapshots":false,"nondisruptive":false,"force_host_assisted_migration":false}}`}}},
		{[]string{"share", "migration", "show", shID}, []req{{method: "GET", path: s + shID + "/migration-progress"}}},
		{[]string{"share", "export", "location", "list", shID}, []req{{method: "GET", path: s + shID + "/export_locations"}}},
		{[]string{"share", "access", "create", shID, "ip", "10.0.0.0/24", "--access-level", "ro", "--lock-deletion", "--wait"},
			[]req{{method: "POST", path: s + shID + "/action", body: `{"allow_access":{"access_type":"ip","access_to":"10.0.0.0/24","access_level":"ro","lock_deletion":true}}`},
				{method: "GET", path: "/v2/share-access-rules/" + shID}}},
		{[]string{"share", "access", "list", shID}, []req{{method: "GET", path: "/v2/share-access-rules", query: "share_id=" + shID}}},
		{[]string{"share", "access", "delete", shID, snID}, []req{{method: "POST", path: s + shID + "/action", body: `{"deny_access":{"access_id":"` + snID + `"}}`}}},
		{[]string{"share", "access", "set", snID, "--access-level", "rw"}, []req{{method: "PUT", path: "/v2/share-access-rules/" + snID, body: `{"update_access":{"access_level":"rw"}}`}}},
		{[]string{"share", "snapshot", "create", shID, "--name", "sn", "--force"},
			[]req{{method: "POST", path: "/v2/snapshots", body: `{"snapshot":{"name":"sn","share_id":"` + shID + `","force":true}}`}}},
		{[]string{"share", "snapshot", "delete", snID, "--force"}, []req{{method: "POST", path: "/v2/snapshots/" + snID + "/action", body: `{"force_delete":null}`}}},
		{[]string{"share", "snapshot", "abandon", snID}, []req{{method: "POST", path: "/v2/snapshots/" + snID + "/action", body: `{"unmanage":null}`}}},
		{[]string{"share", "network", "create", "--name", "n", "--neutron-net-id", nwID, "--neutron-subnet-id", snID},
			[]req{{method: "POST", path: "/v2/share-networks", body: `{"share_network":{"name":"n","neutron_net_id":"` + nwID + `","neutron_subnet_id":"` + snID + `"}}`}}},
		{[]string{"share", "network", "set", nwID, "--new-security-service", snID, "--current-security-service", shID, "--check-only"},
			[]req{{method: "POST", path: "/v2/share-networks/" + nwID + "/action", body: `{"update_security_service_check":{"current_service_id":"` + shID + `","new_service_id":"` + snID + `","reset_operation":false}}`}}},
		{[]string{"share", "network", "unset", nwID, "--security-service", snID},
			[]req{{method: "POST", path: "/v2/share-networks/" + nwID + "/action", body: `{"remove_security_service":{"security_service_id":"` + snID + `"}}`}}},
		{[]string{"share", "network", "subnet", "create", nwID, "--availability-zone", "az1"},
			[]req{{method: "POST", path: "/v2/share-networks/" + nwID + "/subnets", body: `{"share-network-subnet":{"availability_zone":"az1"}}`}}},
		{[]string{"security", "service", "create", "ldap", "--name", "s", "--server", "10.0.0.2"},
			[]req{{method: "POST", path: "/v2/security-services", body: `{"security_service":{"type":"ldap","name":"s","server":"10.0.0.2"}}`}}},
		{[]string{"share", "server", "set", snID, "--status", "active"}, []req{{method: "POST", path: "/v2/share-servers/" + snID + "/action", body: `{"reset_status":{"status":"active"}}`}}},
		{[]string{"share", "server", "migration", "check", snID, "h@b", "--writable", "true", "--preserve-snapshots", "true", "--nondisruptive", "false"},
			[]req{{method: "POST", path: "/v2/share-servers/" + snID + "/action", body: `{"migration_check":{"host":"h@b","writable":true,"preserve_snapshots":true,"nondisruptive":false}}`}}},
		{[]string{"share", "instance", "list", "--share", shID}, []req{{method: "GET", path: s + shID + "/instances"}}},
		{[]string{"share", "type", "create", "gold", "false", "--snapshot-support", "true", "--extra-specs", "k=v", "--public", "false"},
			[]req{{method: "POST", path: "/v2/types", body: `{"share_type":{"name":"gold","extra_specs":{"driver_handles_share_servers":false,"snapshot_support":true,"k":"v"},"share_type_access:is_public":false}}`}}},
		{[]string{"share", "type", "set", "gold", "--extra-specs", "replication_type=dr"},
			[]req{{method: "GET", path: "/v2/types", query: "is_public=all"}, {method: "POST", path: "/v2/types/" + tyID + "/extra_specs", body: `{"extra_specs":{"replication_type":"dr"}}`}}},
		{[]string{"share", "type", "access", "create", tyID, prID},
			[]req{{method: "GET", path: "/v2/types/" + tyID}, {method: "POST", path: "/v2/types/" + shID + "/action", body: `{"addProjectAccess":{"project":"` + prID + `"}}`}}},
		{[]string{"share", "group", "create", "--name", "g", "--share-type", tyID},
			[]req{{method: "GET", path: "/v2/types/" + tyID}, {method: "POST", path: "/v2/share-groups", body: `{"share_group":{"name":"g","share_types":["` + shID + `"]}}`}}},
		{[]string{"share", "replica", "promote", snID, "--quiesce-wait-time", "30", "--wait"},
			[]req{{method: "POST", path: "/v2/share-replicas/" + snID + "/action", body: `{"promote":{"quiesce_wait_time":30}}`}, {method: "GET", path: "/v2/share-replicas/" + snID}}},
		{[]string{"share", "replica", "set", snID, "--replica-state", "out_of_sync"},
			[]req{{method: "POST", path: "/v2/share-replicas/" + snID + "/action", body: `{"reset_replica_state":{"replica_state":"out_of_sync"}}`}}},
		{[]string{"share", "quota", "set", prID, "--shares", "10", "--per-share-gigabytes", "5"},
			[]req{{method: "PUT", path: "/v2/quota-sets/" + prID, body: `{"quota_set":{"shares":10,"per_share_gigabytes":5}}`}}},
		{[]string{"share", "quota", "show", "--project", prID, "--defaults"}, []req{{method: "GET", path: "/v2/quota-sets/" + prID + "/defaults"}}},
		{[]string{"share", "quota", "set", "default", "--class", "--gigabytes", "100"},
			[]req{{method: "PUT", path: "/v2/quota-class-sets/default", body: `{"quota_class_set":{"gigabytes":100}}`}}},
		{[]string{"share", "service", "set", "h1", "manila-share", "--disable", "--disable-reason", "maint"},
			[]req{{method: "PUT", path: "/v2/services/disable", body: `{"host":"h1","binary":"manila-share","disabled_reason":"maint"}`}}},
		{[]string{"share", "pool", "list", "--detail", "--host", "h1"}, []req{{method: "GET", path: "/v2/scheduler-stats/pools/detail", query: "host=h1"}}},
		{[]string{"share", "transfer", "accept", snID, "key", "--clear-rules"},
			[]req{{method: "POST", path: "/v2/share-transfers/" + snID + "/accept", body: `{"accept":{"auth_key":"key","clear_access_rules":true}}`}}},
		{[]string{"share", "backup", "restore", snID}, []req{{method: "GET", path: "/v2/share-backups/" + snID},
			{method: "POST", path: "/v2/share-backups/" + shID + "/action", body: `{"restore":null}`}}},
		{[]string{"share", "lock", "create", shID, "share", "--reason", "audit"},
			[]req{{method: "POST", path: "/v2/resource-locks", body: `{"resource_lock":{"resource_id":"` + shID + `","resource_type":"share","lock_reason":"audit"}}`}}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			srv, got := fakeManila(t)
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
				if g.mv != "2.99" {
					t.Errorf("request %d: microversion %q", i, g.mv)
				}
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for _, argv := range []string{
		"share create NFS ten",
		"share delete " + shID + " --force --soft",
		"share migration start " + shID + " h --writable true",
		"share network set " + nwID + " --check-only",
		"share service set h manila-share",
		"share quota set " + prID,
	} {
		t.Run(argv, func(t *testing.T) {
			srv, got := fakeManila(t)
			if rc := runCLI(t, srv.URL, strings.Fields(argv)); rc == 0 {
				t.Fatal("expected a failure")
			}
			if n := len(got()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
		})
	}
}
