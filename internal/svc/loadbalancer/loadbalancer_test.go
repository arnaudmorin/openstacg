package loadbalancer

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
	lbID  = "11111111-1111-1111-1111-111111111111"
	lisID = "22222222-2222-2222-2222-222222222222"
	poID  = "33333333-3333-3333-3333-333333333333"
	mID   = "44444444-4444-4444-4444-444444444444"
	polID = "55555555-5555-5555-5555-555555555555"
	ruID  = "66666666-6666-6666-6666-666666666666"
	amID  = "77777777-7777-7777-7777-777777777777"
	snID  = "88888888-8888-8888-8888-888888888888"
	prID  = "99999999999999999999999999999999"
)

type req struct{ method, path, query, body string }

// fakeOctavia answers every call with an object that is ACTIVE (DELETED for
// amphorae) and belongs to lbID, under every resource key.
func fakeOctavia(t *testing.T) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	obj := M{"id": lbID, "provisioning_status": "ACTIVE", "loadbalancers": []M{{"id": lbID}}, "listener_id": lisID,
		"tags": []string{"a", "b"}}
	amp := M{"id": amID, "status": "DELETED", "loadbalancer_id": lbID}
	body := M{"stats": M{"bytes_in": 1}, "amphora_stats": []M{
		{"listener_id": lisID, "bytes_in": 1, "total_connections": 2}, {"listener_id": "other", "bytes_in": 10}}}
	for _, k := range []string{"loadbalancer", "listener", "pool", "member", "healthmonitor", "l7policy", "rule", "quota"} {
		body[k] = obj
	}
	ampBody := M{"amphora": amp, "amphora_stats": body["amphora_stats"]}
	deleted := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, req{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		gone := deleted[r.URL.Path]
		if r.Method == "DELETE" {
			deleted[r.URL.Path] = true
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if gone {
			w.WriteHeader(404)
			w.Write([]byte(`{"faultstring":"not found"}`))
			return
		}
		out := body
		if strings.HasPrefix(r.URL.Path, "/v2/octavia/") {
			out = ampBody
		}
		json.NewEncoder(w).Encode(out)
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
	pollEvery = 0
	const lb, pools, amp = "/v2/lbaas/loadbalancers/", "/v2/lbaas/pools/", "/v2/octavia/amphorae/"
	cases := []struct {
		argv string
		want []req // body "" means no body; query compared when set
	}{
		{"loadbalancer create --vip-subnet-id " + snID + " --name n --vip-address 10.0.0.5 --disable --tag x --additional-vip subnet-id=" + snID + ",ip-address=10.0.1.5",
			[]req{{method: "POST", path: "/v2/lbaas/loadbalancers", body: `{"loadbalancer":{"name":"n","vip_subnet_id":"` + snID + `","vip_address":"10.0.0.5","admin_state_up":false,"tags":["x"],"additional_vips":[{"subnet_id":"` + snID + `","ip_address":"10.0.1.5"}]}}`}}},
		{"loadbalancer create --vip-port-id " + snID + " --wait", []req{
			{method: "POST", path: "/v2/lbaas/loadbalancers", body: `{"loadbalancer":{"vip_port_id":"` + snID + `"}}`},
			{method: "GET", path: lb + lbID}}},
		{"loadbalancer list --provisioning-status active --enable --tags a,b --project " + prID, []req{{method: "GET", path: "/v2/lbaas/loadbalancers",
			query: "admin_state_up=true&fields=id&fields=name&fields=project_id&fields=vip_address&fields=provisioning_status&fields=operating_status&fields=provider&project_id=" + prID + "&provisioning_status=ACTIVE&tags=a%2Cb"}}},
		{"loadbalancer delete --cascade --wait " + lbID, []req{{method: "DELETE", path: lb + lbID, query: "cascade=true"}, {method: "GET", path: lb + lbID}}},
		{"loadbalancer set --tag c --vip-qos-policy-id none " + lbID, []req{{method: "GET", path: lb + lbID},
			{method: "PUT", path: lb + lbID, body: `{"loadbalancer":{"vip_qos_policy_id":null,"tags":["a","b","c"]}}`}}},
		{"loadbalancer unset --tag a --name " + lbID, []req{{method: "GET", path: lb + lbID},
			{method: "PUT", path: lb + lbID, body: `{"loadbalancer":{"name":null,"tags":["b"]}}`}}},
		{"loadbalancer set --no-tag --tag z " + lbID, []req{{method: "PUT", path: lb + lbID, body: `{"loadbalancer":{"tags":["z"]}}`}}},
		{"loadbalancer failover --wait " + lbID, []req{{method: "PUT", path: lb + lbID + "/failover"}, {method: "GET", path: lb + lbID}}},
		{"loadbalancer stats show " + lbID, []req{{method: "GET", path: lb + lbID + "/stats"}}},
		{"loadbalancer status show " + lbID, []req{{method: "GET", path: lb + lbID + "/status"}}},
		{"loadbalancer listener create " + lbID + " --protocol terminated_https --protocol-port 443 --default-tls-container-ref ref1 --sni-container-refs s1 --sni-container-refs s2 --insert-headers X-A=1,X-B=2 --client-authentication optional --client-ca-tls-container-ref none --hsts-max-age 5 --hsts-preload --tls-version TLSv1.2 --wait",
			[]req{{method: "POST", path: "/v2/lbaas/listeners", body: `{"listener":{"loadbalancer_id":"` + lbID + `","protocol":"TERMINATED_HTTPS","protocol_port":443,"default_tls_container_ref":"ref1","sni_container_refs":["s1","s2"],"insert_headers":{"X-A":"1","X-B":"2"},"client_authentication":"OPTIONAL","client_ca_tls_container_ref":null,"hsts_max_age":5,"hsts_preload":true,"tls_versions":["TLSv1.2"]}}`},
				{method: "GET", path: lb + lbID}, {method: "GET", path: "/v2/lbaas/listeners/" + lbID}}},
		{"loadbalancer listener unset --default-pool --allowed-cidrs --hsts-max-age " + lisID, []req{{method: "PUT", path: "/v2/lbaas/listeners/" + lisID, body: `{"listener":{"default_pool_id":null,"allowed_cidrs":null,"hsts_max_age":null}}`}}},
		{"loadbalancer listener list --loadbalancer " + lbID, []req{{method: "GET", path: "/v2/lbaas/listeners", query: "fields=id&fields=default_pool_id&fields=name&fields=project_id&fields=protocol&fields=protocol_port&fields=admin_state_up&loadbalancer_id=" + lbID}}},
		{"loadbalancer listener stats show " + lisID, []req{{method: "GET", path: "/v2/lbaas/listeners/" + lisID + "/stats"}}},
		{"loadbalancer pool create --loadbalancer " + lbID + " --protocol proxyv2 --lb-algorithm source_ip_port --session-persistence type=SOURCE_IP,persistence_timeout=60 --enable-tls --tls-container-ref t",
			[]req{{method: "POST", path: "/v2/lbaas/pools", body: `{"pool":{"loadbalancer_id":"` + lbID + `","protocol":"PROXYV2","lb_algorithm":"SOURCE_IP_PORT","session_persistence":{"type":"SOURCE_IP","persistence_timeout":60},"tls_enabled":true,"tls_container_ref":"t"}}`}}},
		{"loadbalancer pool set --disable-tls --crl-container-ref null --wait " + poID, []req{{method: "PUT", path: pools + poID, body: `{"pool":{"tls_enabled":false,"crl_container_ref":null}}`}, {method: "GET", path: pools + poID}}},
		{"loadbalancer pool delete --wait " + poID, []req{{method: "DELETE", path: pools + poID}, {method: "GET", path: pools + poID}}},
		{"loadbalancer member create " + poID + " --address 10.0.0.9 --protocol-port 80 --subnet-id " + snID + " --enable-backup --request-sriov --wait",
			[]req{{method: "POST", path: pools + poID + "/members", body: `{"member":{"address":"10.0.0.9","protocol_port":80,"subnet_id":"` + snID + `","backup":true,"request_sriov":true}}`},
				{method: "GET", path: pools + poID}, {method: "GET", path: lb + lbID}, {method: "GET", path: pools + poID + "/members/" + lbID}}},
		{"loadbalancer member set " + poID + " " + mID + " --weight 0 --disable", []req{{method: "PUT", path: pools + poID + "/members/" + mID, body: `{"member":{"weight":0,"admin_state_up":false}}`}}},
		{"loadbalancer member unset " + poID + " " + mID + " --monitor-address --backup", []req{{method: "PUT", path: pools + poID + "/members/" + mID, body: `{"member":{"monitor_address":null,"backup":null}}`}}},
		{"loadbalancer member delete " + poID + " " + mID, []req{{method: "DELETE", path: pools + poID + "/members/" + mID}}},
		{"loadbalancer member list " + poID, []req{{method: "GET", path: pools + poID + "/members"}}},
		{"loadbalancer member batch update " + poID + " --additive-only --member address=10.0.0.1,protocol-port=80,weight=2,backup=yes,name=m",
			[]req{{method: "PUT", path: pools + poID + "/members", query: "additive_only=true", body: `{"members":[{"address":"10.0.0.1","protocol_port":80,"weight":2,"backup":true,"name":"m"}]}`}}},
		{"loadbalancer healthmonitor create " + poID + " --delay 5 --timeout 3 --max-retries 2 --type tls-hello --http-version 1.0 --http-method head",
			[]req{{method: "POST", path: "/v2/lbaas/healthmonitors", body: `{"healthmonitor":{"pool_id":"` + poID + `","delay":5,"timeout":3,"max_retries":2,"type":"TLS-HELLO","http_version":1.0,"http_method":"HEAD"}}`}}},
		{"loadbalancer healthmonitor unset --http-version --domain-name " + mID, []req{{method: "PUT", path: "/v2/lbaas/healthmonitors/" + mID, body: `{"healthmonitor":{"http_version":null,"domain_name":null}}`}}},
		{"loadbalancer healthmonitor list", []req{{method: "GET", path: "/v2/lbaas/healthmonitors", query: "fields=id&fields=name&fields=project_id&fields=type&fields=admin_state_up"}}},
		{"loadbalancer l7policy create " + lisID + " --action redirect_to_pool --redirect-pool " + poID + " --position 2 --wait",
			[]req{{method: "POST", path: "/v2/lbaas/l7policies", body: `{"l7policy":{"listener_id":"` + lisID + `","action":"REDIRECT_TO_POOL","redirect_pool_id":"` + poID + `","position":2}}`},
				{method: "GET", path: "/v2/lbaas/listeners/" + lisID}, {method: "GET", path: lb + lbID}, {method: "GET", path: "/v2/lbaas/l7policies/" + lbID}}},
		{"loadbalancer l7policy set --action reject --redirect-http-code 308 " + polID, []req{{method: "PUT", path: "/v2/lbaas/l7policies/" + polID, body: `{"l7policy":{"action":"REJECT","redirect_http_code":308}}`}}},
		{"loadbalancer l7policy list --listener " + lisID, []req{{method: "GET", path: "/v2/lbaas/l7policies", query: "fields=id&fields=name&fields=project_id&fields=provisioning_status&fields=action&fields=position&fields=admin_state_up&listener_id=" + lisID}}},
		{"loadbalancer l7rule create " + polID + " --compare-type regex --type cookie --key k --value v --invert --wait",
			[]req{{method: "POST", path: "/v2/lbaas/l7policies/" + polID + "/rules", body: `{"rule":{"compare_type":"REGEX","type":"COOKIE","key":"k","value":"v","invert":true}}`},
				{method: "GET", path: "/v2/lbaas/l7policies/" + polID}, {method: "GET", path: "/v2/lbaas/listeners/" + lisID}, {method: "GET", path: lb + lbID}, {method: "GET", path: "/v2/lbaas/l7policies/" + polID + "/rules/" + lbID}}},
		{"loadbalancer l7rule unset " + polID + " " + ruID + " --key --all-tag", []req{{method: "PUT", path: "/v2/lbaas/l7policies/" + polID + "/rules/" + ruID, body: `{"rule":{"key":null,"tags":[]}}`}}},
		{"loadbalancer l7rule delete " + polID + " " + ruID, []req{{method: "DELETE", path: "/v2/lbaas/l7policies/" + polID + "/rules/" + ruID}}},
		{"loadbalancer l7rule show " + polID + " " + ruID, []req{{method: "GET", path: "/v2/lbaas/l7policies/" + polID + "/rules/" + ruID}}},
		{"loadbalancer quota set " + prID + " --loadbalancer 5 --healthmonitor -1", []req{{method: "PUT", path: "/v2/lbaas/quotas/" + prID, body: `{"quota":{"loadbalancer":5,"healthmonitor":-1}}`}, {method: "GET", path: "/v2/lbaas/quotas/" + prID}}},
		{"loadbalancer quota unset " + prID + " --member --l7rule", []req{{method: "PUT", path: "/v2/lbaas/quotas/" + prID, body: `{"quota":{"member":null,"l7rule":null}}`}}},
		{"loadbalancer quota reset " + prID, []req{{method: "DELETE", path: "/v2/lbaas/quotas/" + prID}}},
		{"loadbalancer quota list --project " + prID, []req{{method: "GET", path: "/v2/lbaas/quotas", query: "project_id=" + prID}}},
		{"loadbalancer quota defaults show", []req{{method: "GET", path: "/v2/lbaas/quotas/defaults"}}},
		{"loadbalancer amphora list --provisioning-status ready --role master --long", []req{{method: "GET", path: "/v2/octavia/amphorae",
			query: "fields=id&fields=loadbalancer_id&fields=status&fields=role&fields=lb_network_ip&fields=ha_ip&fields=compute_id&fields=cached_zone&fields=image_id&role=MASTER&status=READY"}}},
		{"loadbalancer amphora configure --wait " + amID, []req{{method: "GET", path: amp + amID}, {method: "PUT", path: amp + amID + "/config"}, {method: "GET", path: lb + lbID}}},
		{"loadbalancer amphora failover " + amID, []req{{method: "PUT", path: amp + amID + "/failover"}}},
		{"loadbalancer amphora delete --wait " + amID, []req{{method: "DELETE", path: amp + amID}, {method: "GET", path: amp + amID}}},
		{"loadbalancer amphora stats show --listener " + lisID + " " + amID, []req{{method: "GET", path: amp + amID + "/stats"}}},
		{"loadbalancer provider capability list amphora --flavor", []req{{method: "GET", path: "/v2/lbaas/providers/amphora/flavor_capabilities"}}},
		{"loadbalancer flavor create --name f --flavorprofile " + mID + " --disable", []req{{method: "POST", path: "/v2/lbaas/flavors", body: `{"flavor":{"name":"f","flavor_profile_id":"` + mID + `","enabled":false}}`}}},
		{"loadbalancer flavorprofile set " + mID + " --flavor-data {}", []req{{method: "PUT", path: "/v2/lbaas/flavorprofiles/" + mID, body: `{"flavorprofile":{"flavor_data":"{}"}}`}}},
		{"loadbalancer availabilityzone create --name az --availabilityzoneprofile " + mID, []req{{method: "POST", path: "/v2/lbaas/availabilityzones", body: `{"availability_zone":{"name":"az","availability_zone_profile_id":"` + mID + `"}}`}}},
		{"loadbalancer availabilityzone set az --enable", []req{{method: "PUT", path: "/v2/lbaas/availabilityzones/az", body: `{"availability_zone":{"enabled":true}}`}}},
		{"loadbalancer availabilityzone delete az", []req{{method: "DELETE", path: "/v2/lbaas/availabilityzones/az"}}},
		{"loadbalancer availabilityzoneprofile create --name p --provider amphora --availability-zone-data {}", []req{{method: "POST", path: "/v2/lbaas/availabilityzoneprofiles", body: `{"availability_zone_profile":{"name":"p","provider_name":"amphora","availability_zone_data":"{}"}}`}}},
	}
	for _, tc := range cases {
		t.Run(tc.argv, func(t *testing.T) {
			srv, got := fakeOctavia(t)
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
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for _, argv := range []string{
		"loadbalancer create --name n",
		"loadbalancer create --vip-port-id p --vip-network-id n",
		"loadbalancer member batch update " + poID,
		"loadbalancer pool create --protocol TCP --lb-algorithm ROUND_ROBIN",
		"loadbalancer listener create " + lbID + " --protocol FOO --protocol-port 80",
		"loadbalancer healthmonitor create " + poID + " --type HTTP --delay 5 --timeout 3",
	} {
		t.Run(argv, func(t *testing.T) {
			srv, got := fakeOctavia(t)
			if rc := runCLI(t, srv.URL, strings.Fields(argv)); rc == 0 {
				t.Fatal("expected a failure")
			}
			if n := len(got()); n != 0 {
				t.Fatalf("%d requests sent", n)
			}
		})
	}
}
