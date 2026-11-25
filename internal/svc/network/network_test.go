package network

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
	id1 = "11111111-1111-1111-1111-111111111111"
	id2 = "22222222-2222-2222-2222-222222222222"
	id3 = "33333333-3333-3333-3333-333333333333"
)

type req struct{ method, path, query, body string }

// fakeNeutron records the requests and answers with resp["METHOD path"] or {}.
func fakeNeutron(t *testing.T, resp map[string]string) (*httptest.Server, func() []req) {
	var mu sync.Mutex
	var got []req
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path := strings.TrimPrefix(r.URL.Path, "/v2.0")
		mu.Lock()
		got = append(got, req{r.Method, path, r.URL.RawQuery, string(b)})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if body, ok := resp[r.Method+" "+path]; ok {
			w.Write([]byte(body))
			return
		}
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
	return cli.Main(append([]string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", endpoint}, argv...))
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
		resp map[string]string
		want []req // body "" means no body; query compared when set
	}{
		{"bgp peer create p1 --peer-ip 10.0.0.1 --remote-as 65001 --auth-type md5 --password pw", nil,
			[]req{{method: "POST", path: "/bgp-peers", body: `{"bgp_peer":{"name":"p1","peer_ip":"10.0.0.1","remote_as":65001,"auth_type":"md5","password":"pw"}}`}}},
		{"bgp peer set --name p2 " + id1, nil, []req{{method: "PUT", path: "/bgp-peers/" + id1, body: `{"bgp_peer":{"name":"p2"}}`}}},
		{"bgp speaker create s1 --local-as 65000 --ip-version 6 --no-advertise-tenant-networks", nil,
			[]req{{method: "POST", path: "/bgp-speakers", body: `{"bgp_speaker":{"name":"s1","local_as":65000,"ip_version":6,"advertise_tenant_networks":false}}`}}},
		{"bgp speaker list --agent " + id1, nil, []req{{method: "GET", path: "/agents/" + id1 + "/bgp-drinstances"}}},
		{"bgp speaker add peer " + id1 + " " + id2, nil, []req{{method: "PUT", path: "/bgp-speakers/" + id1 + "/add_bgp_peer", body: `{"bgp_peer_id":"` + id2 + `"}`}}},
		{"bgp speaker remove network " + id1 + " " + id2, nil, []req{{method: "PUT", path: "/bgp-speakers/" + id1 + "/remove_gateway_network", body: `{"network_id":"` + id2 + `"}`}}},
		{"bgp speaker list advertised routes " + id1, nil, []req{{method: "GET", path: "/bgp-speakers/" + id1 + "/get_advertised_routes"}}},
		{"bgp dragent add speaker " + id1 + " " + id2, nil, []req{{method: "POST", path: "/agents/" + id1 + "/bgp-drinstances", body: `{"bgp_speaker_id":"` + id2 + `"}`}}},
		{"bgp dragent remove speaker " + id1 + " " + id2, nil, []req{{method: "DELETE", path: "/agents/" + id1 + "/bgp-drinstances/" + id2}}},
		{"bgp dragent list --bgp-speaker " + id1, nil, []req{{method: "GET", path: "/bgp-speakers/" + id1 + "/bgp-dragents"}}},

		{"bgpvpn create --name v1 --route-target 64512:1 --route-target 64512:2 --type l2 --vni 10 --local-pref 100", nil,
			[]req{{method: "POST", path: "/bgpvpn/bgpvpns", body: `{"bgpvpn":{"name":"v1","route_targets":["64512:1","64512:2"],"type":"l2","vni":10,"local_pref":100}}`}}},
		{"bgpvpn set --import-target 1:2 --no-route-target " + id1, map[string]string{"GET /bgpvpn/bgpvpns/" + id1: `{"bgpvpn":{"id":"` + id1 + `","route_targets":["1:1"],"import_targets":["1:1"]}}`},
			[]req{{method: "GET", path: "/bgpvpn/bgpvpns/" + id1}, {method: "PUT", path: "/bgpvpn/bgpvpns/" + id1, body: `{"bgpvpn":{"route_targets":[],"import_targets":["1:1","1:2"]}}`}}},
		{"bgpvpn unset --route-target 1:1 " + id1, map[string]string{"GET /bgpvpn/bgpvpns/" + id1: `{"bgpvpn":{"id":"` + id1 + `","route_targets":["1:1","1:3"]}}`},
			[]req{{method: "GET", path: "/bgpvpn/bgpvpns/" + id1}, {method: "PUT", path: "/bgpvpn/bgpvpns/" + id1, body: `{"bgpvpn":{"route_targets":["1:3"]}}`}}},
		{"bgpvpn network association create " + id1 + " " + id2, nil,
			[]req{{method: "POST", path: "/bgpvpn/bgpvpns/" + id1 + "/network_associations", body: `{"network_association":{"network_id":"` + id2 + `"}}`}}},
		{"bgpvpn network association delete " + id2 + " " + id3 + " " + id1, nil,
			[]req{{method: "DELETE", path: "/bgpvpn/bgpvpns/" + id1 + "/network_associations/" + id2}, {method: "DELETE", path: "/bgpvpn/bgpvpns/" + id1 + "/network_associations/" + id3}}},
		{"bgpvpn router association create --no-advertise_extra_routes " + id1 + " " + id2, nil,
			[]req{{method: "POST", path: "/bgpvpn/bgpvpns/" + id1 + "/router_associations", body: `{"router_association":{"router_id":"` + id2 + `","advertise_extra_routes":false}}`}}},
		{"bgpvpn router association list " + id1, nil, []req{{method: "GET", path: "/bgpvpn/bgpvpns/" + id1 + "/router_associations"}}},
		{"bgpvpn port association create " + id1 + " " + id2 + " --prefix-route prefix=10.0.0.0/24,local_pref=50 --bgpvpn-route bgpvpn=" + id3, nil,
			[]req{{method: "POST", path: "/bgpvpn/bgpvpns/" + id1 + "/port_associations", body: `{"port_association":{"port_id":"` + id2 + `","routes":[` +
				`{"type":"prefix","prefix":"10.0.0.0/24","local_pref":50},{"type":"bgpvpn","bgpvpn_id":"` + id3 + `"}]}}`}}},
		{"bgpvpn port association unset " + id2 + " " + id1 + " --prefix-route 10.0.0.0/24 --advertise-fixed-ips",
			map[string]string{"GET /bgpvpn/bgpvpns/" + id1 + "/port_associations/" + id2: `{"port_association":{"id":"` + id2 + `","routes":[{"type":"prefix","prefix":"10.0.0.0/24"},{"type":"prefix","prefix":"10.1.0.0/24"}]}}`},
			[]req{{method: "GET", path: "/bgpvpn/bgpvpns/" + id1 + "/port_associations/" + id2},
				{method: "PUT", path: "/bgpvpn/bgpvpns/" + id1 + "/port_associations/" + id2, body: `{"port_association":{"advertise_fixed_ips":false,"routes":[{"type":"prefix","prefix":"10.1.0.0/24"}]}}`}}},

		{"firewall group create --name g1 --ingress-firewall-policy " + id1 + " --port " + id2 + " --disable", nil,
			[]req{{method: "POST", path: "/fwaas/firewall_groups", body: `{"firewall_group":{"name":"g1","ingress_firewall_policy_id":"` + id1 + `","ports":["` + id2 + `"],"admin_state_up":false}}`}}},
		{"firewall group set --port " + id3 + " --no-egress-firewall-policy " + id1, map[string]string{"GET /fwaas/firewall_groups/" + id1: `{"firewall_group":{"id":"` + id1 + `","ports":["` + id2 + `"]}}`},
			[]req{{method: "GET", path: "/fwaas/firewall_groups/" + id1}, {method: "PUT", path: "/fwaas/firewall_groups/" + id1, body: `{"firewall_group":{"egress_firewall_policy_id":null,"ports":["` + id2 + `","` + id3 + `"]}}`}}},
		{"firewall group unset --all-port --enable " + id1, map[string]string{"GET /fwaas/firewall_groups/" + id1: `{"firewall_group":{"id":"` + id1 + `","ports":["` + id2 + `"]}}`},
			[]req{{method: "GET", path: "/fwaas/firewall_groups/" + id1}, {method: "PUT", path: "/fwaas/firewall_groups/" + id1, body: `{"firewall_group":{"ports":[],"admin_state_up":false}}`}}},
		{"firewall group policy create p1 --firewall-rule " + id1 + " --audited", nil,
			[]req{{method: "POST", path: "/fwaas/firewall_policies", body: `{"firewall_policy":{"name":"p1","firewall_rules":["` + id1 + `"],"audited":true}}`}}},
		{"firewall group policy add rule " + id1 + " " + id2 + " --insert-before " + id3, nil,
			[]req{{method: "PUT", path: "/fwaas/firewall_policies/" + id1 + "/insert_rule", body: `{"firewall_rule_id":"` + id2 + `","insert_before":"` + id3 + `"}`}}},
		{"firewall group policy remove rule " + id1 + " " + id2, nil,
			[]req{{method: "PUT", path: "/fwaas/firewall_policies/" + id1 + "/remove_rule", body: `{"firewall_rule_id":"` + id2 + `"}`}}},
		{"firewall group rule create --protocol any --action deny --ip-version 6 --destination-port 80:90 --disable-rule", nil,
			[]req{{method: "POST", path: "/fwaas/firewall_rules", body: `{"firewall_rule":{"protocol":null,"action":"deny","ip_version":6,"destination_port":"80:90","enabled":false}}`}}},
		{"firewall group rule set --no-source-ip-address --share " + id1, nil,
			[]req{{method: "PUT", path: "/fwaas/firewall_rules/" + id1, body: `{"firewall_rule":{"source_ip_address":null,"shared":true}}`}}},

		{"vpn service create vs1 --router " + id1 + " --subnet " + id2, nil,
			[]req{{method: "POST", path: "/vpn/vpnservices", body: `{"vpnservice":{"name":"vs1","router_id":"` + id1 + `","subnet_id":"` + id2 + `"}}`}}},
		{"vpn endpoint group create e1 --type subnet --value " + id1, nil,
			[]req{{method: "POST", path: "/vpn/endpoint-groups", body: `{"endpoint_group":{"name":"e1","type":"subnet","endpoints":["` + id1 + `"]}}`}}},
		{"vpn ike policy create i1 --ike-version v2 --lifetime units=seconds,value=3600", nil,
			[]req{{method: "POST", path: "/vpn/ikepolicies", body: `{"ikepolicy":{"name":"i1","ike_version":"v2","lifetime":{"units":"seconds","value":3600}}}`}}},
		{"vpn ipsec policy set --pfs group14 " + id1, nil, []req{{method: "PUT", path: "/vpn/ipsecpolicies/" + id1, body: `{"ipsecpolicy":{"pfs":"group14"}}`}}},
		{"vpn ipsec site connection create c1 --peer-id 1.2.3.4 --peer-address 1.2.3.4 --psk s --vpnservice " + id1 + " --ikepolicy " + id2 +
			" --ipsecpolicy " + id3 + " --dpd action=hold,interval=30,timeout=120", nil,
			[]req{{method: "POST", path: "/vpn/ipsec-site-connections", body: `{"ipsec_site_connection":{"name":"c1","peer_id":"1.2.3.4","peer_address":"1.2.3.4","psk":"s",` +
				`"vpnservice_id":"` + id1 + `","ikepolicy_id":"` + id2 + `","ipsecpolicy_id":"` + id3 + `","dpd":{"action":"hold","interval":30,"timeout":120}}}`}}},

		{"tap service create --name t1 --port " + id1, nil, []req{{method: "POST", path: "/taas/tap_services", body: `{"tap_service":{"name":"t1","port_id":"` + id1 + `"}}`}}},
		{"tap service update --description d " + id1, nil, []req{{method: "PUT", path: "/taas/tap_services/" + id1, body: `{"tap_service":{"description":"d"}}`}}},
		{"tap flow create --port " + id1 + " --tap-service " + id2 + " --direction BOTH --vlan-filter 1-5", nil,
			[]req{{method: "POST", path: "/taas/tap_flows", body: `{"tap_flow":{"source_port":"` + id1 + `","tap_service_id":"` + id2 + `","direction":"BOTH","vlan_filter":"1-5"}}`}}},
		{"tap mirror create --port " + id1 + " --directions IN=101 --directions OUT=102 --remote-ip 10.0.0.9 --mirror-type gre", nil,
			[]req{{method: "POST", path: "/taas/tap_mirrors", body: `{"tap_mirror":{"port_id":"` + id1 + `","directions":{"IN":101,"OUT":102},"remote_ip":"10.0.0.9","mirror_type":"gre"}}`}}},
		{"tap mirror delete " + id1, nil, []req{{method: "DELETE", path: "/taas/tap_mirrors/" + id1}}},

		{"network log create l1 --resource-type security_group --resource " + id1 + " --target " + id2 + " --event DROP --enable", nil,
			[]req{{method: "POST", path: "/log/logs", body: `{"log":{"name":"l1","resource_type":"security_group","resource_id":"` + id1 + `","target_id":"` + id2 + `","event":"DROP","enabled":true}}`}}},
		{"network log set --disable " + id1, nil, []req{{method: "PUT", path: "/log/logs/" + id1, body: `{"log":{"enabled":false}}`}}},
		{"network loggable resources list", nil, []req{{method: "GET", path: "/log/loggable-resources"}}},

		{"sfc port pair create pp --ingress " + id1 + " --egress " + id2 + " --service-function-parameters correlation=mpls,weight=2", nil,
			[]req{{method: "POST", path: "/sfc/port_pairs", body: `{"port_pair":{"name":"pp","ingress":"` + id1 + `","egress":"` + id2 + `","service_function_parameters":{"correlation":"mpls","weight":2}}}`}}},
		{"sfc port pair group create g --port-pair " + id1 + " --enable-tap --port-pair-group-parameters lb-fields=ip_src&ip_dst", nil,
			[]req{{method: "POST", path: "/sfc/port_pair_groups", body: `{"port_pair_group":{"name":"g","port_pairs":["` + id1 + `"],"tap_enabled":true,"port_pair_group_parameters":{"lb_fields":["ip_src","ip_dst"]}}}`}}},
		{"sfc port pair group unset --port-pair " + id2 + " " + id1, map[string]string{"GET /sfc/port_pair_groups/" + id1: `{"port_pair_group":{"id":"` + id1 + `","port_pairs":["` + id2 + `","` + id3 + `"]}}`},
			[]req{{method: "GET", path: "/sfc/port_pair_groups/" + id1}, {method: "PUT", path: "/sfc/port_pair_groups/" + id1, body: `{"port_pair_group":{"port_pairs":["` + id3 + `"]}}`}}},
		{"sfc flow classifier create fc --protocol tcp --source-port 80:90 --logical-source-port " + id1 + " --l7-parameters url=x", nil,
			[]req{{method: "POST", path: "/sfc/flow_classifiers", body: `{"flow_classifier":{"name":"fc","protocol":"tcp","logical_source_port":"` + id1 + `","l7_parameters":{"url":"x"},` +
				`"source_port_range_min":80,"source_port_range_max":90}}`}}},
		{"sfc port chain create pc --port-pair-group " + id1 + " --flow-classifier " + id2 + " --chain-parameters correlation=nsh,symmetric=true", nil,
			[]req{{method: "POST", path: "/sfc/port_chains", body: `{"port_chain":{"name":"pc","port_pair_groups":["` + id1 + `"],"flow_classifiers":["` + id2 + `"],"chain_parameters":{"correlation":"nsh","symmetric":true}}}`}}},
		{"sfc service graph create sg --branching-point " + id1 + ":" + id2 + "," + id3, nil,
			[]req{{method: "POST", path: "/sfc/service_graphs", body: `{"service_graph":{"name":"sg","port_chains":{"` + id1 + `":["` + id2 + `","` + id3 + `"]}}}`}}},

		{"security group default statefulness create --stateless --project " + strings.ReplaceAll(id1, "-", ""), nil,
			[]req{{method: "POST", path: "/security-groups-default-statefulness", body: `{"security_groups_default_statefulness":{"stateful":false,"project_id":"` + strings.ReplaceAll(id1, "-", "") + `"}}`}}},
		{"security group default statefulness set --stateful " + id1, nil,
			[]req{{method: "PUT", path: "/security-groups-default-statefulness/" + id1, body: `{"security_groups_default_statefulness":{"stateful":true}}`}}},
		{"port binding create " + id1 + " --host h1 --vnic-type direct --profile k=v", nil,
			[]req{{method: "POST", path: "/ports/" + id1 + "/bindings", body: `{"binding":{"host":"h1","vnic_type":"direct","profile":{"k":"v"}}}`}}},
		{"port binding activate " + id1 + " h1", nil, []req{{method: "PUT", path: "/ports/" + id1 + "/bindings/h1/activate"}}},
		{"port binding delete " + id1 + " h1", nil, []req{{method: "DELETE", path: "/ports/" + id1 + "/bindings/h1"}}},
		{"floating ip pool list", nil, []req{{method: "GET", path: "/floatingip_pools"}}},
		{"network agent router set " + id1 + " " + id2 + " --ha-chassis-priority 3", nil,
			[]req{{method: "PUT", path: "/agents/" + id1 + "/l3-routers/" + id2, body: `{"ha_chassis_priority":3}`}}},
		{"network agent add router --l3 --ha-chassis-priority 3 " + id1 + " " + id2, nil,
			[]req{{method: "POST", path: "/agents/" + id1 + "/l3-routers", body: `{"router_id":"` + id2 + `","ha_chassis_priority":3}`}}},
		{"network trunk subport add " + id1 + " " + id2 + " --segmentation-type vlan --segmentation-id 10", nil,
			[]req{{method: "PUT", path: "/trunks/" + id1 + "/add_subports", body: `{"sub_ports":[{"port_id":"` + id2 + `","segmentation_type":"vlan","segmentation_id":10}]}`}}},
		{"network trunk subport remove " + id1 + " " + id2, nil,
			[]req{{method: "PUT", path: "/trunks/" + id1 + "/remove_subports", body: `{"sub_ports":[{"port_id":"` + id2 + `"}]}`}}},
		{"subnet pool add network " + id1 + " " + id2, nil,
			[]req{{method: "PUT", path: "/subnetpools/" + id2 + "/onboard_network_subnets", body: `{"network_id":"` + id1 + `"}`}}},
		{"subnet pool set --pool-prefix 10.0.0.0/8 " + id1, nil,
			[]req{{method: "PUT", path: "/subnetpools/" + id1 + "/add_prefixes", body: `{"prefixes":["10.0.0.0/8"]}`}}},
		{"subnet pool unset --pool-prefix 10.0.0.0/8 " + id1, nil,
			[]req{{method: "PUT", path: "/subnetpools/" + id1 + "/remove_prefixes", body: `{"prefixes":["10.0.0.0/8"]}`}}},
		{"network qos rule create --type packet-rate-limit --max-kpps 10 --max-burst-kpps 2 --ingress " + id1, nil,
			[]req{{method: "POST", path: "/qos/policies/" + id1 + "/packet_rate_limit_rules", body: `{"packet_rate_limit_rule":{"max_kpps":10,"max_burst_kpps":2,"direction":"ingress"}}`}}},
		{"network create n1 --pvlan --auto-evpn-vni --disable-metadata", nil,
			[]req{{method: "POST", path: "/networks", body: `{"network":{"name":"n1","pvlan":true,"evpn_vni":0,"metadata_enabled":false}}`}}},
		{"network set --no-evpn-vni --evpn-rt 64512:1 --inherit-metadata " + id1, nil,
			[]req{{method: "PUT", path: "/networks/" + id1, body: `{"network":{"evpn_vni":null,"evpn_rt":"64512:1","metadata_enabled":null}}`}}},
		{"port set --pvlan-type community --pvlan-community c1 --enable-mac-learning " + id1, nil,
			[]req{{method: "PUT", path: "/ports/" + id1, body: `{"port":{"pvlan_type":"community","pvlan_community":"c1","mac_learning_enabled":true}}`}}},
		{"subnet set --leak-routes " + id1, nil, []req{{method: "PUT", path: "/subnets/" + id1, body: `{"subnet":{"leak_routes":true}}`}}},
		{"router create r1 --evpn-vni 100", nil, []req{{method: "POST", path: "/routers", body: `{"router":{"name":"r1","evpn_vni":100}}`}}},
		{"router add subnet --advertise-host " + id1 + " " + id2, nil,
			[]req{{method: "PUT", path: "/routers/" + id1 + "/add_router_interface", body: `{"subnet_id":"` + id2 + `","advertise_host":true}`}}},
		{"floating ip set --router " + id2 + " " + id1, nil, []req{{method: "PUT", path: "/floatingips/" + id1, body: `{"floatingip":{"router_id":"` + id2 + `"}}`}}},
	}
	for _, tc := range cases {
		t.Run(tc.argv, func(t *testing.T) {
			srv, got := fakeNeutron(t, tc.resp)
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
