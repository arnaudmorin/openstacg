package volume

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
	vid  = "11111111-1111-1111-1111-111111111111"
	vid2 = "22222222-2222-2222-2222-222222222222"
	sid  = "33333333-3333-3333-3333-333333333333"
	pid  = "44444444444444444444444444444444"
	gid  = "55555555-5555-5555-5555-555555555555"
)

type req struct{ method, path, query, body, mv string }

func fakeCinder(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, strings.TrimPrefix(r.URL.Path, "/v3/proj"), r.URL.RawQuery, string(b), r.Header.Get("OpenStack-API-Version")})
		mu.Unlock()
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
	cases := []struct {
		argv string
		want []req // body "" means no body; query compared when set
	}{
		{"volume create --size 1 --type ssd v1", []req{{method: "POST", path: "/volumes", body: `{"volume":{"name":"v1","size":1,"volume_type":"ssd"}}`}}},
		{"volume delete --cascade " + vid, []req{{method: "DELETE", path: "/volumes/" + vid, query: "cascade=true"}}},
		{"volume delete --force " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-force_delete":null}`}}},
		{"volume list --status available", []req{{method: "GET", path: "/volumes/detail", query: "status=available"}}},
		{"volume set --size 5 " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-extend":{"new_size":5}}`}}},
		{"volume set --reserve " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-reserve":null}`}}},
		{"volume set --roll-detaching " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-roll_detaching":null}`}}},
		{"volume set --type gold --migration-policy on-demand " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-retype":{"new_type":"gold","migration_policy":"on-demand"}}`}}},
		{"volume set --state error " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-reset_status":{"status":"error"}}`}}},
		{"volume unset --image-property k " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-unset_image_metadata":{"key":"k"}}`}}},
		{"volume migrate --host h@b#p " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-migrate_volume":{"host":"h@b#p","force_host_copy":false,"lock_volume":false}}`}}},
		{"volume summary", []req{{method: "GET", path: "/volumes/summary"}}},
		{"volume attach --server " + sid + " --mountpoint /dev/vdb " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-attach":{"instance_uuid":"` + sid + `","mountpoint":"/dev/vdb"}}`}}},
		{"volume attach --host-name h1 --mountpoint /dev/vdb --mode ro " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-attach":{"host_name":"h1","mountpoint":"/dev/vdb","mode":"ro"}}`}}},
		{"volume detach --attachment " + vid2 + " " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-detach":{"attachment_id":"` + vid2 + `"}}`}}},
		{"volume detach --force --initiator iqn.x " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-force_detach":{"connector":{"initiator":"iqn.x","multipath":false}}}`}}},
		{"volume connection initialize --host n2 --ip 10.0.0.1 " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-initialize_connection":{"connector":{"host":"n2","ip":"10.0.0.1","multipath":false}}}`}}},
		{"volume connection terminate --host n2 " + vid, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-terminate_connection":{"connector":{"host":"n2","multipath":false}}}`}}},
		{"volume migration complete --error " + vid + " " + vid2, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-migrate_volume_completion":{"new_volume":"` + vid2 + `","error":true}}`}}},
		{"volume reimage --reimage-reserved " + vid + " " + vid2, []req{{method: "POST", path: "/volumes/" + vid + "/action", body: `{"os-reimage":{"image_id":"` + vid2 + `","reimage_reserved":true}}`}}},
		{"volume revert " + vid2, []req{{method: "GET", path: "/snapshots/" + vid2}}},
		{"volume snapshot create --volume " + vid + " s1", []req{{method: "POST", path: "/snapshots", body: `{"snapshot":{"volume_id":"` + vid + `","name":"s1"}}`}}},
		{"volume snapshot set --update-status available --progress 100% " + vid, []req{{method: "POST", path: "/snapshots/" + vid + "/action", body: `{"os-update_snapshot_status":{"status":"available","progress":"100%"}}`}}},
		{"volume snapshot delete --remote " + vid, []req{{method: "POST", path: "/snapshots/" + vid + "/action", body: `{"os-unmanage":null}`}}},
		{"volume backup create --incremental " + vid, []req{{method: "POST", path: "/backups", body: `{"backup":{"volume_id":"` + vid + `","incremental":true}}`}}},
		{"volume backup list --project " + pid, []req{{method: "GET", path: "/backups/detail", query: "all_tenants=true&project_id=" + pid}}},
		{"volume backup set --state error " + vid, []req{{method: "POST", path: "/backups/" + vid + "/action", body: `{"os-reset_status":{"status":"error"}}`}}},
		{"volume backup record export " + vid, []req{{method: "GET", path: "/backups/" + vid + "/export_record"}}},
		{"volume backup record import svc url", []req{{method: "POST", path: "/backups/import_record", body: `{"backup-record":{"backup_service":"svc","backup_url":"url"}}`}}},
		{"volume attachment list --long", []req{{method: "GET", path: "/attachments/detail"}}},
		{"volume attachment complete " + vid, []req{{method: "POST", path: "/attachments/" + vid + "/action", body: `{"os-complete":null}`}}},
		{"volume transfer request list --long", []req{{method: "GET", path: "/volume-transfers/detail"}}},
		{"volume transfer request list", []req{{method: "GET", path: "/volume-transfers"}}},
		{"volume transfer request accept --auth-key k " + vid, []req{{method: "POST", path: "/volume-transfers/" + vid + "/accept", body: `{"accept":{"auth_key":"k"}}`}}},
		{"volume host list --zone nova", []req{{method: "GET", path: "/os-hosts", query: "zone=nova"}}},
		{"volume host show h@lvm", []req{{method: "GET", path: "/os-hosts/h@lvm"}}},
		{"volume host failover h@lvm --volume-backend b2", []req{{method: "PUT", path: "/os-services/failover_host", body: `{"host":"h@lvm","backend_id":"b2"}`}}},
		{"volume host set --disable h@lvm", []req{{method: "PUT", path: "/os-services/freeze", body: `{"host":"h@lvm"}`}}},
		{"volume service set --disable --disable-reason r h cinder-volume", []req{{method: "PUT", path: "/os-services/disable-log-reason", body: `{"host":"h","binary":"cinder-volume","disabled_reason":"r"}`}}},
		{"volume type default list", []req{{method: "GET", path: "/v3/default-types"}}},
		{"volume type default set " + pid + " ssd", []req{{method: "PUT", path: "/v3/default-types/" + pid, body: `{"default_type":{"volume_type":"ssd"}}`}}},
		{"volume type default show " + pid, []req{{method: "GET", path: "/v3/default-types/" + pid}}},
		{"volume type default unset " + pid, []req{{method: "DELETE", path: "/v3/default-types/" + pid}}},
		{"volume group set --state available " + gid, []req{{method: "POST", path: "/groups/" + gid + "/action", body: `{"reset_status":{"status":"available"}}`}}},
		{"volume group snapshot set --state error " + gid, []req{{method: "POST", path: "/group_snapshots/" + gid + "/action", body: `{"reset_status":{"status":"error"}}`}}},
		{"volume group delete --force " + gid, []req{{method: "POST", path: "/groups/" + gid + "/action", body: `{"delete":{"delete-volumes":true}}`}}},
		{"volume group add volume " + gid + " " + vid, []req{{method: "PUT", path: "/groups/" + gid, body: `{"group":{"add_volumes":"` + vid + `"}}`}}},
		{"volume group remove volume " + gid + " " + vid, []req{{method: "PUT", path: "/groups/" + gid, body: `{"group":{"remove_volumes":"` + vid + `"}}`}}},
		{"volume group failover --secondary-backend-id b " + gid, []req{{method: "POST", path: "/groups/" + gid + "/action", body: `{"failover_replication":{"allow_attached_volume":false,"secondary_backend_id":"b"}}`}}},
		{"volume type set --property k=v " + vid, []req{{method: "POST", path: "/types/" + vid + "/extra_specs", body: `{"extra_specs":{"k":"v"}}`}}},
		{"volume type unset --encryption-type " + vid, []req{{method: "DELETE", path: "/types/" + vid + "/encryption/provider"}}},
		{"volume qos unset --property a " + vid, []req{{method: "PUT", path: "/qos-specs/" + vid + "/delete_keys", body: `{"keys":["a"]}`}}},
		{"block storage cluster set --disable c1", []req{{method: "PUT", path: "/clusters/disable", body: `{"name":"c1","binary":"cinder-volume"}`}}},
		{"block storage log level set DEBUG --service cinder-api", []req{{method: "PUT", path: "/os-services/set-log", body: `{"binary":"cinder-api","level":"DEBUG"}`}}},
		{"block storage cleanup --host h", []req{{method: "POST", path: "/workers/cleanup", body: `{"host":"h"}`}}},
		{"block storage volume manageable list h@b#p --long", []req{{method: "GET", path: "/manageable_volumes/detail", query: "host=h%40b%23p"}}},
		{"consistency group delete --force " + gid, []req{{method: "POST", path: "/consistencygroups/" + gid + "/delete", body: `{"consistencygroup":{"force":true}}`}}},
	}
	for _, tc := range cases {
		t.Run(tc.argv, func(t *testing.T) {
			srv, got := fakeCinder(t)
			if rc := runCLI(t, srv.URL+"/v3/proj", strings.Fields(tc.argv)); rc != 0 {
				t.Fatalf("exit code %d", rc)
			}
			reqs := got()
			if len(reqs) < len(tc.want) {
				t.Fatalf("got %d requests, want %d: %+v", len(reqs), len(tc.want), reqs)
			}
			for i, w := range tc.want {
				g := reqs[i]
				if g.method != w.method || g.path != w.path || !jsonEq(g.body, w.body) || (w.query != "" && g.query != w.query) {
					t.Errorf("request %d:\n got  %s %s?%s %s\n want %s %s?%s %s", i, g.method, g.path, g.query, g.body, w.method, w.path, w.query, w.body)
				}
				if g.mv != "volume latest" {
					t.Errorf("microversion header %q", g.mv)
				}
			}
		})
	}
}
