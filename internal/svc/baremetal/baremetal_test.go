package baremetal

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
	nodeID  = "11111111-1111-1111-1111-111111111111"
	portID  = "22222222-2222-2222-2222-222222222222"
	allocID = "33333333-3333-3333-3333-333333333333"
)

type req struct{ method, path, query, body, mv string }

// fakeIronic answers every call with a node that is done with its transitions.
func fakeIronic(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	body := M{"uuid": nodeID, "provision_state": "active", "target_provision_state": nil, "target_power_state": nil,
		"power_state": "power on", "state": "active", "links": []M{{"rel": "self"}},
		"nodes": []M{{"uuid": nodeID}}, "traits": []string{"a"}, "deploy": M{"result": true}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("OpenStack-API-Version")})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "missing") {
			w.WriteHeader(404)
			w.Write([]byte(`{"error_message": "{\"faultstring\": \"Node missing could not be found.\", \"debuginfo\": null}"}`))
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
	const n = "/v1/nodes/"
	cases := []struct {
		argv []string
		want []req // body "" means no body; query compared when set
	}{
		{[]string{"baremetal", "node", "create", "--driver", "ipmi", "--name", "n1", "--driver-info", "ipmi_address=10.0.0.1",
			"--driver-info", "ipmi_port=623", "--property", "capabilities=boot_mode:uefi", "--boot-interface", "pxe", "--no-automated-clean"},
			[]req{{method: "POST", path: "/v1/nodes", body: `{"driver":"ipmi","name":"n1","driver_info":{"ipmi_address":"10.0.0.1","ipmi_port":623},"properties":{"capabilities":"boot_mode:uefi"},"boot_interface":"pxe","automated_clean":false}`}}},
		{[]string{"baremetal", "node", "list", "--maintenance", "--provision-state", "clean failed", "--shard", "s1", "--shard", "s2"},
			[]req{{method: "GET", path: "/v1/nodes", query: "fields=uuid%2Cname%2Cinstance_uuid%2Cpower_state%2Cprovision_state%2Cmaintenance&maintenance=True&provision_state=clean+failed&shard=s1%2Cs2"}}},
		{[]string{"baremetal", "node", "list", "--long", "--limit", "5"}, []req{{method: "GET", path: "/v1/nodes", query: "detail=True&limit=5"}}},
		{[]string{"baremetal", "node", "show", "n1", "--fields", "uuid", "--fields", "name"}, []req{{method: "GET", path: n + "n1", query: "fields=uuid%2Cname"}}},
		{[]string{"baremetal", "node", "show", "--instance", allocID}, []req{{method: "GET", path: "/v1/nodes/detail", query: "instance_uuid=" + allocID}}},
		{[]string{"baremetal", "node", "set", "n1", "--name", "n2", "--extra", "a/b=1", "--protected", "--target-raid-config", `{"logical_disks":[]}`},
			[]req{{method: "PUT", path: n + "n1/states/raid", body: `{"logical_disks":[]}`},
				{method: "PATCH", path: n + "n1", body: `[{"op":"add","path":"/name","value":"n2"},{"op":"add","path":"/protected","value":true},{"op":"add","path":"/extra/a~1b","value":1}]`}}},
		{[]string{"baremetal", "node", "unset", "n1", "--property", "cpus", "--deploy-interface", "--retired"},
			[]req{{method: "PATCH", path: n + "n1", body: `[{"op":"remove","path":"/retired"},{"op":"remove","path":"/properties/cpus"},{"op":"remove","path":"/deploy_interface"}]`}}},
		{[]string{"baremetal", "node", "delete", "n1", "n2"}, []req{{method: "DELETE", path: n + "n1"}, {method: "DELETE", path: n + "n2"}}},
		{[]string{"baremetal", "node", "deploy", "n1", "--config-drive", `{"user_data":"x"}`, "--deploy-steps", `[{"interface":"deploy","step":"s","priority":1}]`, "--wait"},
			[]req{{method: "PUT", path: n + "n1/states/provision", body: `{"target":"active","configdrive":{"user_data":"x"},"deploy_steps":[{"interface":"deploy","step":"s","priority":1}]}`},
				{method: "GET", path: n + "n1", query: "fields=provision_state%2Ctarget_provision_state%2Clast_error"}}},
		{[]string{"baremetal", "node", "clean", "n1", "--runbook", "CUSTOM_X", "--disable-ramdisk"},
			[]req{{method: "PUT", path: n + "n1/states/provision", body: `{"target":"clean","runbook":"CUSTOM_X","disable_ramdisk":true}`}}},
		{[]string{"baremetal", "node", "rescue", "n1", "--rescue-password", "pw"},
			[]req{{method: "PUT", path: n + "n1/states/provision", body: `{"target":"rescue","rescue_password":"pw"}`}}},
		{[]string{"baremetal", "node", "undeploy", "n1"}, []req{{method: "PUT", path: n + "n1/states/provision", body: `{"target":"deleted"}`}}},
		{[]string{"baremetal", "node", "power", "off", "n1", "--soft", "--power-timeout", "30", "--wait"},
			[]req{{method: "PUT", path: n + "n1/states/power", body: `{"target":"soft power off","timeout":30}`},
				{method: "GET", path: n + "n1"}}},
		{[]string{"baremetal", "node", "reboot", "n1"}, []req{{method: "PUT", path: n + "n1/states/power", body: `{"target":"rebooting"}`}}},
		{[]string{"baremetal", "node", "maintenance", "set", "n1", "--reason", "broken"}, []req{{method: "PUT", path: n + "n1/maintenance", body: `{"reason":"broken"}`}}},
		{[]string{"baremetal", "node", "maintenance", "unset", "n1"}, []req{{method: "DELETE", path: n + "n1/maintenance"}}},
		{[]string{"baremetal", "node", "boot", "device", "set", "n1", "pxe", "--persistent"}, []req{{method: "PUT", path: n + "n1/management/boot_device", body: `{"boot_device":"pxe","persistent":true}`}}},
		{[]string{"baremetal", "node", "boot", "device", "show", "n1", "--supported"}, []req{{method: "GET", path: n + "n1/management/boot_device/supported"}}},
		{[]string{"baremetal", "node", "boot", "mode", "set", "n1", "uefi"}, []req{{method: "PUT", path: n + "n1/states/boot_mode", body: `{"target":"uefi"}`}}},
		{[]string{"baremetal", "node", "secure", "boot", "on", "n1"}, []req{{method: "PUT", path: n + "n1/states/secure_boot", body: `{"target":true}`}}},
		{[]string{"baremetal", "node", "console", "enable", "n1"}, []req{{method: "PUT", path: n + "n1/states/console", body: `{"enabled":true}`}}},
		{[]string{"baremetal", "node", "inject", "nmi", "n1"}, []req{{method: "PUT", path: n + "n1/management/inject_nmi", body: `{}`}}},
		{[]string{"baremetal", "node", "validate", "n1"}, []req{{method: "GET", path: n + "n1/validate"}}},
		{[]string{"baremetal", "node", "add", "trait", "n1", "CUSTOM_A", "CUSTOM_B"}, []req{{method: "PUT", path: n + "n1/traits/CUSTOM_A"}, {method: "PUT", path: n + "n1/traits/CUSTOM_B"}}},
		{[]string{"baremetal", "node", "remove", "trait", "n1", "--all"}, []req{{method: "DELETE", path: n + "n1/traits"}}},
		{[]string{"baremetal", "node", "vif", "attach", "n1", "vif1", "--port-uuid", portID}, []req{{method: "POST", path: n + "n1/vifs", body: `{"id":"vif1","port_uuid":"` + portID + `"}`}}},
		{[]string{"baremetal", "node", "vif", "detach", "n1", "vif1"}, []req{{method: "DELETE", path: n + "n1/vifs/vif1"}}},
		{[]string{"baremetal", "node", "bios", "setting", "list", "n1", "--long"}, []req{{method: "GET", path: n + "n1/bios", query: "detail=True"}}},
		{[]string{"baremetal", "node", "history", "list", "n1"}, []req{{method: "GET", path: n + "n1/history"}}},
		{[]string{"baremetal", "node", "passthru", "call", "n1", "m", "--arg", "x=1", "--http-method", "put"},
			[]req{{method: "PUT", path: n + "n1/vendor_passthru", query: "method=m", body: `{"x":1}`}}},
		{[]string{"baremetal", "node", "vmedia", "attach", "n1", "CDROM", "http://x/i.iso"}, []req{{method: "POST", path: n + "n1/vmedia", body: `{"device_type":"CDROM","image_url":"http://x/i.iso"}`}}},
		{[]string{"baremetal", "node", "indicator", "set", "n1", "led@system", "--state", "on"},
			[]req{{method: "PUT", path: n + "n1/management/indicators/led@system", body: `{"state":"ON"}`}}},
		{[]string{"baremetal", "port", "create", "52:54:00:00:00:01", "--node", "n1", "--pxe-enabled", "false", "--local-link-connection", "switch_id=aa:bb:cc:dd:ee:ff"},
			[]req{{method: "GET", path: n + "n1", query: "fields=uuid"},
				{method: "POST", path: "/v1/ports", body: `{"address":"52:54:00:00:00:01","node_uuid":"` + nodeID + `","pxe_enabled":false,"local_link_connection":{"switch_id":"aa:bb:cc:dd:ee:ff"}}`}}},
		{[]string{"baremetal", "port", "list", "--node", "n1", "--long"}, []req{{method: "GET", path: "/v1/ports", query: "detail=True&node=n1"}}},
		{[]string{"baremetal", "port", "set", portID, "--node", nodeID, "--address", "aa"},
			[]req{{method: "PATCH", path: "/v1/ports/" + portID, body: `[{"op":"add","path":"/node_uuid","value":"` + nodeID + `"},{"op":"add","path":"/address","value":"aa"}]`}}},
		{[]string{"baremetal", "port", "group", "create", "--node", nodeID, "--unsupport-standalone-ports", "--mode", "802.3ad"},
			[]req{{method: "POST", path: "/v1/portgroups", body: `{"node_uuid":"` + nodeID + `","mode":"802.3ad","standalone_ports_supported":false}`}}},
		{[]string{"baremetal", "volume", "target", "create", "--node", nodeID, "--type", "iscsi", "--boot-index", "0", "--volume-id", "v"},
			[]req{{method: "POST", path: "/v1/volume/targets", body: `{"node_uuid":"` + nodeID + `","volume_type":"iscsi","boot_index":0,"volume_id":"v"}`}}},
		{[]string{"baremetal", "volume", "connector", "delete", portID}, []req{{method: "DELETE", path: "/v1/volume/connectors/" + portID}}},
		{[]string{"baremetal", "allocation", "create", "--resource-class", "gold", "--trait", "CUSTOM_A", "--wait"},
			[]req{{method: "POST", path: "/v1/allocations", body: `{"resource_class":"gold","traits":["CUSTOM_A"]}`}, {method: "GET", path: "/v1/allocations/" + nodeID}}},
		{[]string{"baremetal", "allocation", "list", "--state", "error"}, []req{{method: "GET", path: "/v1/allocations", query: "fields=uuid%2Cname%2Cresource_class%2Cstate%2Cnode_uuid&state=error"}}},
		{[]string{"baremetal", "allocation", "unset", "a1", "--name", "--extra", "k"},
			[]req{{method: "PATCH", path: "/v1/allocations/a1", body: `[{"op":"remove","path":"/name"},{"op":"remove","path":"/extra/k"}]`}}},
		{[]string{"baremetal", "deploy", "template", "create", "CUSTOM_T", "--steps", `[{"interface":"bios","step":"apply","args":{},"priority":10}]`},
			[]req{{method: "POST", path: "/v1/deploy_templates", body: `{"name":"CUSTOM_T","steps":[{"interface":"bios","step":"apply","args":{},"priority":10}]}`}}},
		{[]string{"baremetal", "runbook", "create", "--name", "CUSTOM_R", "--steps", `[]`, "--public"},
			[]req{{method: "POST", path: "/v1/runbooks", body: `{"name":"CUSTOM_R","steps":[],"public":true}`}}},
		{[]string{"baremetal", "inspection", "rule", "list", "--phase", "main"}, []req{{method: "GET", path: "/v1/inspection_rules", query: "phase=main"}}},
		{[]string{"baremetal", "inspection", "rule", "create", "--actions", `[{"op":"fail","args":["x"]}]`, "--priority", "5"},
			[]req{{method: "POST", path: "/v1/inspection_rules", body: `{"actions":[{"op":"fail","args":["x"]}],"priority":5}`}}},
		{[]string{"baremetal", "driver", "list", "--type", "dynamic"}, []req{{method: "GET", path: "/v1/drivers", query: "fields=name%2Chosts&type=dynamic"}}},
		{[]string{"baremetal", "driver", "property", "list", "ipmi"}, []req{{method: "GET", path: "/v1/drivers/ipmi/properties"}}},
		{[]string{"baremetal", "driver", "raid", "property", "list", "ipmi"}, []req{{method: "GET", path: "/v1/drivers/ipmi/raid/logical_disk_properties"}}},
		{[]string{"baremetal", "conductor", "show", "c1"}, []req{{method: "GET", path: "/v1/conductors/c1"}}},
		{[]string{"baremetal", "shard", "list"}, []req{{method: "GET", path: "/v1/shards"}}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			srv, got := fakeIronic(t)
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
				if g.mv != "baremetal latest" {
					t.Errorf("request %d: microversion header %q", i, g.mv)
				}
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for _, argv := range []string{
		"baremetal node create --name n",
		"baremetal node clean n1",
		"baremetal node rescue n1",
		"baremetal node boot mode set n1 legacy",
		"baremetal node remove trait n1",
		"baremetal node list --sharded --shard s",
		"baremetal allocation create --name a",
		"baremetal node deploy n1 --deploy-steps notjson-nor-file",
	} {
		t.Run(argv, func(t *testing.T) {
			srv, got := fakeIronic(t)
			if rc := runCLI(t, srv.URL, strings.Fields(argv)); rc == 0 {
				t.Fatal("expected a failure")
			}
			if n := len(got()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
		})
	}
	srv, _ := fakeIronic(t)
	if rc := runCLI(t, srv.URL, strings.Fields("baremetal node show missing")); rc == 0 {
		t.Fatal("expected a failure")
	}
}
