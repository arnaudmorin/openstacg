package network

import (
	"fmt"
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

var resNetwork = Res{SDK: "network.Network", Path: "/networks", Key: "network", ListKey: "networks", Resource: "Network",
	ColumnMap: map[string]string{"subnet_ids": "subnets", "is_admin_state_up": "admin_state_up", "is_router_external": "router:external", "is_port_security_enabled": "port_security_enabled",
		"provider_network_type": "provider:network_type", "provider_physical_network": "provider:physical_network", "provider_segmentation_id": "provider:segmentation_id",
		"is_shared": "shared", "ipv4_address_scope_id": "ipv4_address_scope", "ipv6_address_scope_id": "ipv6_address_scope", "tags": "tags"},
	Hidden: []string{"location", "tenant_id"},
	Fmt: map[string]func(any) any{"subnets": app.FList, "subnet_ids": app.FList, "admin_state_up": fmtAdmin, "is_admin_state_up": fmtAdmin,
		"router:external": fmtRouterExternal, "is_router_external": fmtRouterExternal, "availability_zones": app.FList, "availability_zone_hints": app.FList, "tags": app.FList},
}

func fmtRouterExternal(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if app.Truthy(v) {
			return "External"
		}
		return "Internal"
	}}
}

var resQoSPolicy = Res{SDK: "network.QoSPolicy", Path: "/qos/policies", Key: "policy", ListKey: "policies", Resource: "QoSPolicy"}
var resSegment = Res{SDK: "network.Segment", Path: "/segments", Key: "segment", ListKey: "segments", Resource: "Segment"}
var resSubnetPool = Res{SDK: "network.SubnetPool", Path: "/subnetpools", Key: "subnetpool", ListKey: "subnetpools", Resource: "SubnetPool"}

func init() {
	r := app.Register
	r("network create", networkCreate)
	r("network delete", func(c *app.Ctx) (any, error) { return resNetwork.SimpleDelete(c, "network", "network", "networks") })
	r("network list", networkList)
	r("network set", networkSet)
	r("network show", func(c *app.Ctx) (any, error) { return showRes(c, resNetwork, "network") })
	r("network unset", func(c *app.Ctx) (any, error) { return unsetRes(c, resNetwork, "network") })
	r("subnet create", subnetCreate)
	r("subnet delete", func(c *app.Ctx) (any, error) { return resSubnet.SimpleDelete(c, "subnet", "subnet", "subnets") })
	r("subnet list", subnetList)
	r("subnet set", subnetSet)
	r("subnet show", func(c *app.Ctx) (any, error) { return showRes(c, resSubnet, "subnet") })
	r("subnet unset", subnetUnset)
}

func showRes(c *app.Ctx, r Res, dest string) (any, error) {
	o, err := r.Find(c, c.Args.Str(dest))
	if err != nil {
		return nil, err
	}
	return r.Show(o), nil
}

// unsetRes handles the common extra-property + tag unset.
func unsetRes(c *app.Ctx, r Res, dest string) (any, error) {
	o, err := r.Find(c, c.Args.Str(dest))
	if err != nil {
		return nil, err
	}
	attrs, err := extraProps(c, true)
	if err != nil {
		return nil, err
	}
	if len(attrs) > 0 {
		if _, err := r.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForUnset(c, r.Path+"/"+app.Str(o["id"]), o)
}

func networkAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	if a.Bool("enable") {
		attrs["admin_state_up"] = true
	}
	if a.Bool("disable") {
		attrs["admin_state_up"] = false
	}
	boolPair(c, attrs, "share", "no_share", "shared")
	boolPair(c, attrs, "enable_port_security", "disable_port_security", "port_security_enabled")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	if a.IsSet("availability_zone_hints") {
		attrs["availability_zone_hints"] = a.Raw("availability_zone_hints")
	}
	setIfNotNone(c, attrs, "description", "description")
	setIfTruthy(c, attrs, "mtu", "mtu")
	if a.Bool("internal") {
		attrs["router:external"] = false
	}
	if a.Bool("external") {
		attrs["router:external"] = true
	}
	if a.Bool("no_default") {
		attrs["is_default"] = false
	}
	if a.Bool("default") {
		attrs["is_default"] = true
	}
	setIfTruthy(c, attrs, "provider_network_type", "provider:network_type")
	setIfTruthy(c, attrs, "physical_network", "provider:physical_network")
	setIfTruthy(c, attrs, "segmentation_id", "provider:segmentation_id")
	if a.IsSet("qos_policy") {
		id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	if a.Bool("no_qos_policy") {
		attrs["qos_policy_id"] = nil
	}
	setIfNotNone(c, attrs, "dns_domain", "dns_domain")
	return attrs, nil
}

func networkCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs, err := networkAttrs(c)
	if err != nil {
		return nil, err
	}
	boolPair(c, attrs, "transparent_vlan", "no_transparent_vlan", "vlan_transparent")
	boolPair(c, attrs, "qinq_vlan", "no_qinq_vlan", "vlan_qinq")
	if app.Truthy(attrs["vlan_transparent"]) && app.Truthy(attrs["vlan_qinq"]) {
		return nil, app.Errorf("--transparent-vlan and --qinq-vlan can not be both enabled for the network.")
	}
	if a.Truthy("segmentation_id") && !a.Truthy("provider_network_type") {
		return nil, app.Errorf("--provider-segment requires --provider-network-type to be specified.")
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resNetwork.Create(c, attrs)
	if err != nil {
		return nil, wrapShowErr(err)
	}
	if err := updateTagsForSet(c, "/networks/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	return resNetwork.Show(o), nil
}

// wrapShowErr mimics NetworkAndComputeShowOne's error wrapping.
func wrapShowErr(err error) error {
	if he, ok := err.(interface{ Error() string }); ok {
		if s := he.Error(); strings.Contains(s, "Error for url") {
			return app.Errorf("Error while executing command: %s", s)
		}
	}
	return err
}

func networkList(c *app.Ctx) (any, error) {
	a := c.Args
	r := resNetwork
	var cols []app.Col
	switch {
	case a.Bool("long"):
		cols = r.Cols("ID", "id", "Name", "name", "Status", "status", "Project", "project_id", "State", "is_admin_state_up", "Shared", "is_shared", "Subnets", "subnet_ids",
			"Network Type", "provider_network_type", "Router Type", "is_router_external", "Availability Zones", "availability_zones", "Tags", "tags")
	case a.Truthy("agent_id"):
		cols = r.Cols("ID", "id", "Name", "name", "Subnets", "subnet_ids")
		if _, err := c.GetKey(svc, "/agents/"+a.Str("agent_id"), "agent", nil); err != nil {
			return nil, err
		}
		data, err := c.List(svc, "/agents/"+a.Str("agent_id")+"/dhcp-networks", "networks", nil)
		if err != nil {
			return nil, err
		}
		return List(app.SDKList("network.DHCPAgentHostingNetwork", data), cols), nil
	default:
		cols = r.Cols("ID", "id", "Name", "name", "Subnets", "subnet_ids")
	}
	q := url.Values{}
	if a.Bool("external") {
		q.Set("router:external", "True")
	} else if a.Bool("internal") {
		q.Set("router:external", "False")
	}
	if a.IsSet("name") {
		q.Set("name", a.Str("name"))
	}
	if a.Bool("enable") {
		q.Set("admin_state_up", "True")
	} else if a.Bool("disable") {
		q.Set("admin_state_up", "False")
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.Bool("share") {
		q.Set("shared", "True")
	} else if a.Bool("no_share") {
		q.Set("shared", "False")
	}
	if a.Truthy("status") {
		q.Set("status", a.Str("status"))
	}
	for _, x := range [][2]string{{"provider_network_type", "provider:network_type"}, {"physical_network", "provider:physical_network"}, {"segmentation_id", "provider:segmentation_id"}} {
		if a.Truthy(x[0]) {
			q.Set(x[1], a.Str(x[0]))
		}
	}
	tagFilters(c, q)
	data, err := r.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, cols), nil
}

func networkSet(c *app.Ctx) (any, error) {
	o, err := resNetwork.Find(c, c.Args.Str("network"))
	if err != nil {
		return nil, err
	}
	attrs, err := networkAttrs(c)
	if err != nil {
		return nil, err
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resNetwork.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForSet(c, "/networks/"+app.Str(o["id"]), o)
}

// ---------------- subnets ----------------

func allocationPoolsColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		var parts []string
		for _, p := range app.ToMaps(v) {
			parts = append(parts, fmt.Sprintf("%s-%s", app.Str(p["start"]), app.Str(p["end"])))
		}
		return strings.Join(parts, ",")
	}}
}

func toGateway(entries []M) []any {
	var out []any
	for _, e := range entries {
		m := M{}
		for k, v := range e {
			m[k] = v
		}
		if v, ok := m["nexthop"]; ok {
			m["gateway"] = v
			delete(m, "nexthop")
		}
		out = append(out, m)
	}
	return out
}

func toNexthop(entries []M) []any {
	out := []any{}
	for _, e := range entries {
		m := M{}
		for k, v := range e {
			m[k] = v
		}
		if v, ok := m["gateway"]; ok {
			m["nexthop"] = v
			delete(m, "gateway")
		}
		out = append(out, m)
	}
	return out
}

func hostRoutesColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string { return output.FormatListOfDicts(toGateway(app.ToMaps(v))) }}
}

func unsortedListColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		var s []string
		for _, x := range app.Slice(v) {
			s = append(s, app.Str(x))
		}
		return strings.Join(s, ", ")
	}}
}

var resSubnet = Res{SDK: "network.Subnet", Path: "/subnets", Key: "subnet", ListKey: "subnets", Resource: "Subnet",
	ColumnMap: map[string]string{"is_dhcp_enabled": "enable_dhcp", "subnet_pool_id": "subnetpool_id"},
	Hidden:    []string{"location", "use_default_subnet_pool", "prefix_length", "tenant_id"},
	Fmt:       map[string]func(any) any{"allocation_pools": allocationPoolsColumn, "dns_nameservers": unsortedListColumn, "host_routes": hostRoutesColumn, "service_types": app.FList, "tags": app.FList},
}

func subnetAttrs(c *app.Ctx, create bool) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	if create {
		if a.IsSet("project") {
			id, err := projectID(c)
			if err != nil {
				return nil, err
			}
			attrs["project_id"] = id
		}
		nid, err := resNetwork.ID(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		attrs["network_id"] = nid
		if a.IsSet("subnet_pool") {
			id, err := resSubnetPool.ID(c, a.Str("subnet_pool"))
			if err != nil {
				return nil, err
			}
			attrs["subnetpool_id"] = id
		}
		if a.Bool("use_prefix_delegation") {
			attrs["subnetpool_id"] = "prefix_delegation"
		}
		if a.Bool("use_default_subnet_pool") {
			attrs["use_default_subnet_pool"] = true
		}
		setIfNotNone(c, attrs, "prefix_length", "prefixlen")
		setIfNotNone(c, attrs, "subnet_range", "cidr")
		if a.IsSet("ip_version") {
			attrs["ip_version"] = a.Int("ip_version")
		}
		setIfNotNone(c, attrs, "ipv6_ra_mode", "ipv6_ra_mode")
		setIfNotNone(c, attrs, "ipv6_address_mode", "ipv6_address_mode")
	}
	if a.IsSet("network_segment") {
		id, err := resSegment.ID(c, a.Str("network_segment"))
		if err != nil {
			return nil, err
		}
		attrs["segment_id"] = id
	}
	if a.IsSet("gateway") {
		if g, isStr := a.Raw("gateway").(string); isStr {
			g = strings.ToLower(g)
			if !create && g == "auto" {
				return nil, app.Errorf("Auto option is not available for Subnet Set. Valid options are <ip-address> or none")
			} else if g != "auto" {
				if g == "none" {
					attrs["gateway_ip"] = nil
				} else {
					attrs["gateway_ip"] = g
				}
			}
		}
	}
	if a.IsSet("allocation_pools") {
		attrs["allocation_pools"] = app.Slice(a.Raw("allocation_pools"))
	}
	boolPair(c, attrs, "dhcp", "no_dhcp", "enable_dhcp")
	boolPair(c, attrs, "dns_publish_fixed_ip", "no_dns_publish_fixed_ip", "dns_publish_fixed_ip")
	if a.IsSet("dns_nameservers") {
		attrs["dns_nameservers"] = app.Slice(a.Raw("dns_nameservers"))
	}
	if a.IsSet("host_routes") {
		attrs["host_routes"] = toNexthop(a.DictList("host_routes"))
	}
	if a.IsSet("service_types") {
		attrs["service_types"] = app.Slice(a.Raw("service_types"))
	}
	setIfNotNone(c, attrs, "description", "description")
	return attrs, nil
}

func subnetCreate(c *app.Ctx) (any, error) {
	attrs, err := subnetAttrs(c, true)
	if err != nil {
		return nil, err
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resSubnet.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	if err := updateTagsForSet(c, "/subnets/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	return resSubnet.Show(o), nil
}

func subnetList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("ip_version") {
		q.Set("ip_version", a.Str("ip_version"))
	}
	if a.Bool("dhcp") {
		q.Set("enable_dhcp", "True")
	} else if a.Bool("no_dhcp") {
		q.Set("enable_dhcp", "False")
	}
	for _, s := range a.List("service_types") {
		q.Add("service_types", s)
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.Truthy("network") {
		id, err := resNetwork.ID(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		q.Set("network_id", id)
	}
	if a.Truthy("gateway") {
		q.Set("gateway_ip", a.Str("gateway"))
	}
	if a.Truthy("name") {
		q.Set("name", a.Str("name"))
	}
	if a.Truthy("subnet_range") {
		q.Set("cidr", a.Str("subnet_range"))
	}
	if a.Truthy("subnet_pool") {
		id, err := resSubnetPool.ID(c, a.Str("subnet_pool"))
		if err != nil {
			return nil, err
		}
		q.Set("subnetpool_id", id)
	}
	tagFilters(c, q)
	data, err := resSubnet.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	cols := resSubnet.Cols("ID", "id", "Name", "name", "Network", "network_id", "Subnet", "cidr")
	if a.Bool("long") {
		cols = append(cols, resSubnet.Cols("Project", "project_id", "DHCP", "is_dhcp_enabled", "Name Servers", "dns_nameservers", "Allocation Pools", "allocation_pools",
			"Host Routes", "host_routes", "IP Version", "ip_version", "Gateway", "gateway_ip", "Service Types", "service_types", "Tags", "tags")...)
	}
	return List(data, cols), nil
}

func subnetSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resSubnet.Find(c, a.Str("subnet"))
	if err != nil {
		return nil, err
	}
	attrs, err := subnetAttrs(c, false)
	if err != nil {
		return nil, err
	}
	extend := func(key, noDest string) {
		if v, ok := attrs[key]; ok {
			if noDest == "" || !a.Bool(noDest) {
				attrs[key] = append(app.Slice(v), app.Slice(o[key])...)
			}
		} else if noDest != "" && a.Bool(noDest) {
			attrs[key] = []any{}
		}
	}
	extend("dns_nameservers", "no_dns_nameservers")
	extend("host_routes", "no_host_route")
	extend("allocation_pools", "no_allocation_pool")
	extend("service_types", "")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resSubnet.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForSet(c, "/subnets/"+app.Str(o["id"]), o)
}

func removeItems(cur []any, items []any, option string) ([]any, error) {
	out := append([]any{}, cur...)
	for _, it := range items {
		found := -1
		for i, x := range out {
			if output.PyRepr(x) == output.PyRepr(it) {
				found = i
				break
			}
		}
		if found < 0 {
			return nil, app.Errorf("Subnet does not contain %s %s", option, output.PyStr(it))
		}
		out = append(out[:found], out[found+1:]...)
	}
	return out, nil
}

func subnetUnset(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resSubnet.Find(c, a.Str("subnet"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Bool("gateway") {
		attrs["gateway_ip"] = nil
	}
	for _, x := range []struct {
		dest, key, opt string
		items          []any
	}{
		{"dns_nameservers", "dns_nameservers", "dns-nameserver", app.Slice(a.Raw("dns_nameservers"))},
		{"host_routes", "host_routes", "host-route", toNexthop(a.DictList("host_routes"))},
		{"allocation_pools", "allocation_pools", "allocation-pool", app.Slice(a.Raw("allocation_pools"))},
		{"service_types", "service_types", "service-type", app.Slice(a.Raw("service_types"))},
	} {
		if a.Truthy(x.dest) {
			l, err := removeItems(app.Slice(o[x.key]), x.items, x.opt)
			if err != nil {
				return nil, err
			}
			if l == nil {
				l = []any{}
			}
			attrs[x.key] = l
		}
	}
	ep, err := extraProps(c, true)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resSubnet.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForUnset(c, "/subnets/"+app.Str(o["id"]), o)
}
