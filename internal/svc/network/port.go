package network

import (
	"encoding/json"
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

// findExtension mimics network.find_extension(name) (nil when missing).
func findExtension(c *app.Ctx, name string) (M, error) {
	o, err := c.Find(app.Finder{Svc: svc, Path: "/extensions", Key: "extension", ListKey: "extensions", Resource: "Extension", NoNameFilter: true, NameKey: "alias"}, name)
	if err != nil {
		if _, ok := err.(*app.CommandError); ok {
			return nil, nil
		}
		return nil, err
	}
	return o, nil
}

var portFmt = map[string]func(any) any{"admin_state_up": fmtAdmin, "is_admin_state_up": fmtAdmin, "allowed_address_pairs": app.FListDict, "binding_profile": app.FDict,
	"binding_vif_details": app.FDict, "binding:profile": app.FDict, "binding:vif_details": app.FDict, "dns_assignment": app.FListDict, "extra_dhcp_opts": app.FListDict,
	"fixed_ips": app.FListDict, "security_group_ids": app.FList, "tags": app.FList}

var resPort = Res{SDK: "network.Port", Path: "/ports", Key: "port", ListKey: "ports", Resource: "Port", Fmt: portFmt}
var resSecGroup = Res{SDK: "network.SecurityGroup", Path: "/security-groups", Key: "security_group", ListKey: "security_groups", Resource: "SecurityGroup"}

var portShowCols = [][2]string{{"admin_state_up", "is_admin_state_up"}, {"allowed_address_pairs", "allowed_address_pairs"}, {"binding_host_id", "binding_host_id"},
	{"binding_profile", "binding_profile"}, {"binding_vif_details", "binding_vif_details"}, {"binding_vif_type", "binding_vif_type"}, {"binding_vnic_type", "binding_vnic_type"},
	{"created_at", "created_at"}, {"data_plane_status", "data_plane_status"}, {"description", "description"}, {"device_id", "device_id"}, {"device_owner", "device_owner"},
	{"device_profile", "device_profile"}, {"dns_assignment", "dns_assignment"}, {"dns_domain", "dns_domain"}, {"dns_name", "dns_name"}, {"extra_dhcp_opts", "extra_dhcp_opts"},
	{"fixed_ips", "fixed_ips"}, {"hardware_offload_type", "hardware_offload_type"}, {"hints", "hints"}, {"id", "id"}, {"ip_allocation", "ip_allocation"},
	{"mac_address", "mac_address"}, {"name", "name"}, {"network_id", "network_id"}, {"numa_affinity_policy", "numa_affinity_policy"},
	{"port_security_enabled", "is_port_security_enabled"}, {"project_id", "project_id"}, {"propagate_uplink_status", "propagate_uplink_status"},
	{"resource_request", "resource_request"}, {"revision_number", "revision_number"}, {"qos_network_policy_id", "qos_network_policy_id"}, {"qos_policy_id", "qos_policy_id"},
	{"security_group_ids", "security_group_ids"}, {"status", "status"}, {"tags", "tags"}, {"trunk_details", "trunk_details"}, {"trusted", "trusted"}, {"updated_at", "updated_at"}}

func portShow(raw M) any {
	d := app.SDK("network.Port", raw)
	var kv []any
	for _, p := range portShowCols {
		v, ok := d[p[1]]
		if !ok {
			v = ""
		}
		if f, ok := portFmt[p[1]]; ok {
			v = f(v)
		}
		kv = append(kv, p[0], v)
	}
	return app.ShowPairs(kv...)
}

func init() {
	r := app.Register
	r("port create", portCreate)
	r("port delete", func(c *app.Ctx) (any, error) { return resPort.SimpleDelete(c, "port", "port", "ports") })
	r("port list", portList)
	r("port set", portSet)
	r("port show", func(c *app.Ctx) (any, error) {
		o, err := resPort.Find(c, c.Args.Str("port"))
		if err != nil {
			return nil, err
		}
		return portShow(o), nil
	})
	r("port unset", portUnset)
}

func portAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	setIfTruthy(c, attrs, "device", "device_id")
	setIfNotNone(c, attrs, "device_owner", "device_owner")
	if a.Bool("enable") {
		attrs["admin_state_up"] = true
	}
	if a.Bool("disable") {
		attrs["admin_state_up"] = false
	}
	setIfNotNone(c, attrs, "vnic_type", "binding:vnic_type")
	setIfTruthy(c, attrs, "host", "binding:host_id")
	setIfNotNone(c, attrs, "mac_address", "mac_address")
	setIfNotNone(c, attrs, "dns_domain", "dns_domain")
	setIfNotNone(c, attrs, "dns_name", "dns_name")
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "network", "network_id")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	if a.Bool("disable_port_security") {
		attrs["port_security_enabled"] = false
	}
	if a.Bool("enable_port_security") {
		attrs["port_security_enabled"] = true
	}
	if a.Bool("no_qos_policy") {
		attrs["qos_policy_id"] = nil
	}
	if a.Truthy("qos_policy") {
		id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	boolPair(c, attrs, "enable_uplink_status_propagation", "disable_uplink_status_propagation", "propagate_uplink_status")
	for _, x := range [][2]string{{"numa_policy_required", "required"}, {"numa_policy_preferred", "preferred"}, {"numa_policy_socket", "socket"}, {"numa_policy_legacy", "legacy"}} {
		if a.Bool(x[0]) {
			attrs["numa_affinity_policy"] = x[1]
			break
		}
	}
	setIfTruthy(c, attrs, "device_profile", "device_profile")
	setIfTruthy(c, attrs, "hardware_offload_type", "hardware_offload_type")
	if a.Bool("not_trusted") {
		attrs["trusted"] = false
	}
	if a.Bool("trusted") {
		attrs["trusted"] = true
	}
	return attrs, nil
}

func prepareFixedIPs(c *app.Ctx) ([]any, error) {
	var ips []any
	for _, spec := range c.Args.DictList("fixed_ip") {
		m := M{}
		for k, v := range spec {
			m[k] = v
		}
		if s, ok := m["subnet"]; ok {
			if app.Truthy(s) {
				id, err := resSubnet.ID(c, app.Str(s))
				if err != nil {
					return nil, err
				}
				m["subnet_id"] = id
				delete(m, "subnet")
			}
		}
		if v, ok := m["ip-address"]; ok {
			m["ip_address"] = v
			delete(m, "ip-address")
		}
		ips = append(ips, m)
	}
	return ips, nil
}

func addressPairs(c *app.Ctx) []any {
	var out []any
	for _, o := range c.Args.DictList("allowed_address_pairs") {
		m := M{"ip_address": o["ip-address"]}
		if v, ok := o["mac-address"]; ok {
			m["mac_address"] = v
		}
		out = append(out, m)
	}
	return out
}

func dhcpOptions(c *app.Ctx) []any {
	var out []any
	for _, o := range c.Args.DictList("extra_dhcp_options") {
		m := M{"opt_name": o["name"]}
		if v, ok := o["value"]; ok {
			m["opt_value"] = v
		}
		if v, ok := o["ip-version"]; ok {
			m["ip_version"] = v
		}
		out = append(out, m)
	}
	return out
}

func portHints(c *app.Ctx) (M, error) {
	h := c.Args.Dict("hint")
	b, _ := json.Marshal(h)
	valid := []string{`{}`, `{"ovs-tx-steering":"thread"}`, `{"ovs-tx-steering":"hash"}`, `{"openvswitch":{"other_config":{"tx-steering":"thread"}}}`, `{"openvswitch":{"other_config":{"tx-steering":"hash"}}}`}
	ok := false
	for _, v := range valid {
		if string(b) == v {
			ok = true
		}
	}
	if !ok {
		return nil, app.Errorf("Invalid value to --hints, see --help for valid values.")
	}
	if steer, ok := h["ovs-tx-steering"]; ok {
		h = M{"openvswitch": M{"other_config": M{"tx-steering": steer}}}
	}
	for _, ext := range []string{"port-hints", "port-hint-ovs-tx-steering"} {
		if ext == "port-hint-ovs-tx-steering" && h["openvswitch"] == nil {
			continue
		}
		e, err := c.Find(app.Finder{Svc: svc, Path: "/extensions", Key: "extension", ListKey: "extensions", Resource: "Extension", NoNameFilter: true, NameKey: "alias"}, ext)
		if err != nil || e == nil {
			return nil, app.Errorf("Not supported by Network API: %s", err)
		}
	}
	return h, nil
}

func portCreate(c *app.Ctx) (any, error) {
	a := c.Args
	nid, err := resNetwork.ID(c, a.Str("network"))
	if err != nil {
		return nil, err
	}
	a.Set("network", nid)
	ips, err := prepareFixedIPs(c)
	if err != nil {
		return nil, err
	}
	attrs, err := portAttrs(c)
	if err != nil {
		return nil, err
	}
	if a.IsSet("binding_profile") {
		attrs["binding:profile"] = a.Dict("binding_profile")
	}
	if len(ips) > 0 {
		attrs["fixed_ips"] = ips
	} else if a.Bool("no_fixed_ip") {
		attrs["fixed_ips"] = []any{}
	}
	if a.IsSet("security_groups") {
		sgs := []any{}
		for _, sg := range a.List("security_groups") {
			id, err := resSecGroup.ID(c, sg)
			if err != nil {
				return nil, err
			}
			sgs = append(sgs, id)
		}
		attrs["security_groups"] = sgs
	}
	if ap := addressPairs(c); len(ap) > 0 {
		attrs["allowed_address_pairs"] = ap
	}
	if do := dhcpOptions(c); len(do) > 0 {
		attrs["extra_dhcp_opts"] = do
	}
	if len(a.Dict("hint")) > 0 {
		h, err := portHints(c)
		if err != nil {
			return nil, err
		}
		attrs["hints"] = h
	}
	ext, err := findExtension(c, "tag-ports-during-bulk-creation")
	if err != nil {
		return nil, err
	}
	inPost := ext != nil
	if inPost {
		if a.Bool("no_tag") {
			attrs["tags"] = []any{}
		}
		if tags := a.List("tags"); len(tags) > 0 {
			attrs["tags"] = uniqAny(tags)
		}
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resPort.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	if !inPost {
		if err := updateTagsForSet(c, "/ports/"+app.Str(o["id"]), o); err != nil {
			return nil, err
		}
	}
	return portShow(o), nil
}

func uniqAny(l []string) []any {
	seen := map[string]bool{}
	var out []any
	for _, x := range l {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func trunkSubports(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if m, ok := v.(M); ok {
			v = m["sub_ports"]
		}
		return output.FormatListOfDicts(app.Slice(v))
	}, M: func(v any) any {
		if m, ok := v.(M); ok {
			v = m["sub_ports"]
		}
		if v == nil {
			return []any{}
		}
		return v
	}}
}

func portList(c *app.Ctx) (any, error) {
	a := c.Args
	fields := []string{"id", "name", "mac_address", "fixed_ips", "status"}
	hdrs := []string{"ID", "Name", "MAC Address", "Fixed IP Addresses", "Status"}
	if a.Bool("long") {
		fields = append(fields, "security_groups", "device_owner", "tags", "trunk_details")
		hdrs = append(hdrs, "Security Groups", "Device Owner", "Tags", "Trunk subports")
	}
	q := url.Values{}
	if a.IsSet("device_owner") {
		q.Set("device_owner", a.Str("device_owner"))
	}
	if a.IsSet("device_id") {
		q.Set("device_id", a.Str("device_id"))
	}
	if a.Truthy("router") {
		id, err := resRouter.ID(c, a.Str("router"))
		if err != nil {
			return nil, err
		}
		q.Set("device_id", id)
	}
	if a.Truthy("server") {
		s, err := c.Find(app.Finder{Svc: "compute", Path: "/servers", ListPath: "/servers/detail", Key: "server", ListKey: "servers", Resource: "Server", NameFilter: "name"}, a.Str("server"))
		if err != nil {
			return nil, err
		}
		q.Set("device_id", app.Str(s["id"]))
	}
	if a.Truthy("host") {
		q.Set("binding:host_id", a.Str("host"))
	}
	if a.Truthy("network") {
		id, err := resNetwork.ID(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		q.Set("network_id", id)
	}
	for _, k := range []string{"mac_address", "status", "name"} {
		if a.Truthy(k) {
			q.Set(k, a.Str(k))
		}
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.Truthy("fixed_ip") {
		for _, spec := range a.DictList("fixed_ip") {
			if s, ok := spec["subnet"]; ok && app.Truthy(s) {
				id, err := resSubnet.ID(c, app.Str(s))
				if err != nil {
					return nil, err
				}
				q.Add("fixed_ips", "subnet_id="+id)
			}
			if v, ok := spec["ip-address"]; ok {
				q.Add("fixed_ips", "ip_address="+app.Str(v))
			}
			if v, ok := spec["ip-substring"]; ok {
				q.Add("fixed_ips", "ip_address_substr="+app.Str(v))
			}
		}
	}
	for _, sg := range a.List("security_groups") {
		q.Add("security_groups", sg)
	}
	tagFilters(c, q)
	for _, f := range fields {
		q.Add("fields", f)
	}
	data, err := resPort.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	var cols []app.Col
	for i, f := range fields {
		if f == "security_groups" {
			f = "security_group_ids"
		}
		fm := portFmt[f]
		if f == "trunk_details" {
			fm = trunkSubports
		}
		cols = append(cols, app.Col{Header: hdrs[i], Key: f, Fmt: fm})
	}
	return List(data, cols), nil
}

func portSet(c *app.Ctx) (any, error) {
	a := c.Args
	ips, err := prepareFixedIPs(c)
	if err != nil {
		return nil, err
	}
	o, err := resPort.Find(c, a.Str("port"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.Port", o)
	attrs, err := portAttrs(c)
	if err != nil {
		return nil, err
	}
	if a.Bool("no_binding_profile") {
		attrs["binding:profile"] = M{}
	}
	if bp := a.Dict("binding_profile"); len(bp) > 0 {
		cur, ok := attrs["binding:profile"].(M)
		if !ok {
			cur = M{}
			for k, v := range app.ToMapAny(d["binding_profile"]) {
				cur[k] = v
			}
		}
		for k, v := range bp {
			cur[k] = v
		}
		attrs["binding:profile"] = cur
	}
	if a.Bool("no_fixed_ip") {
		attrs["fixed_ips"] = []any{}
	}
	if len(ips) > 0 {
		cur, ok := attrs["fixed_ips"].([]any)
		if !ok {
			cur = []any{}
			for _, ip := range app.Slice(d["fixed_ips"]) {
				if app.Truthy(ip) {
					cur = append(cur, ip)
				}
			}
		}
		attrs["fixed_ips"] = append(cur, ips...)
	}
	if a.Bool("no_security_group") {
		attrs["security_groups"] = []any{}
	}
	if sgs := a.List("security_groups"); len(sgs) > 0 {
		cur, ok := attrs["security_groups"].([]any)
		if !ok {
			cur = append([]any{}, app.Slice(d["security_group_ids"])...)
		}
		for _, sg := range sgs {
			id, err := resSecGroup.ID(c, sg)
			if err != nil {
				return nil, err
			}
			cur = append(cur, id)
		}
		attrs["security_groups"] = cur
	}
	if a.Bool("no_allowed_address_pair") {
		attrs["allowed_address_pairs"] = []any{}
	}
	if ap := addressPairs(c); len(ap) > 0 {
		cur, ok := attrs["allowed_address_pairs"].([]any)
		if !ok {
			cur = []any{}
			for _, x := range app.Slice(d["allowed_address_pairs"]) {
				if app.Truthy(x) {
					cur = append(cur, x)
				}
			}
		}
		attrs["allowed_address_pairs"] = append(cur, ap...)
	}
	if do := dhcpOptions(c); len(do) > 0 {
		attrs["extra_dhcp_opts"] = do
	}
	setIfTruthy(c, attrs, "data_plane_status", "data_plane_status")
	if len(a.Dict("hint")) > 0 {
		h, err := portHints(c)
		if err != nil {
			return nil, err
		}
		attrs["hints"] = h
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resPort.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForSet(c, "/ports/"+app.Str(o["id"]), o)
}

func reprEq(a, b any) bool { return output.PyRepr(a) == output.PyRepr(b) }

func portUnset(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resPort.Find(c, a.Str("port"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.Port", o)
	ips, err := prepareFixedIPs(c)
	if err != nil {
		return nil, err
	}
	attrs := M{}
	remove := func(cur []any, items []any, msg string) ([]any, error) {
		out := append([]any{}, cur...)
		for _, it := range items {
			idx := -1
			for i, x := range out {
				if reprEq(x, it) {
					idx = i
					break
				}
			}
			if idx < 0 {
				return nil, app.Errorf(msg, output.PyStr(it))
			}
			out = append(out[:idx], out[idx+1:]...)
		}
		return out, nil
	}
	if len(ips) > 0 {
		l, err := remove(app.Slice(d["fixed_ips"]), ips, "Port does not contain fixed-ip %s")
		if err != nil {
			return nil, err
		}
		attrs["fixed_ips"] = l
	}
	if keys := a.List("binding_profile"); len(keys) > 0 {
		bp := M{}
		for k, v := range app.ToMapAny(d["binding_profile"]) {
			bp[k] = v
		}
		for _, k := range keys {
			if _, ok := bp[k]; !ok {
				return nil, app.Errorf("Port does not contain binding-profile %s", k)
			}
			delete(bp, k)
		}
		attrs["binding:profile"] = bp
	}
	if sgs := a.List("security_groups"); len(sgs) > 0 {
		var ids []any
		for _, sg := range sgs {
			id, err := resSecGroup.ID(c, sg)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		cur := app.Slice(d["security_group_ids"])
		out := append([]any{}, cur...)
		for i, id := range ids {
			idx := -1
			for j, x := range out {
				if app.Str(x) == app.Str(id) {
					idx = j
					break
				}
			}
			if idx < 0 {
				return nil, app.Errorf("Port does not contain security group %s", sgs[i])
			}
			out = append(out[:idx], out[idx+1:]...)
		}
		attrs["security_groups"] = out
	}
	if ap := addressPairs(c); len(ap) > 0 {
		l, err := remove(app.Slice(d["allowed_address_pairs"]), ap, "Port does not contain allowed-address-pair %s")
		if err != nil {
			return nil, err
		}
		attrs["allowed_address_pairs"] = l
	}
	for _, x := range [][2]string{{"qos_policy", "qos_policy_id"}, {"data_plane_status", "data_plane_status"}, {"numa_policy", "numa_affinity_policy"}, {"host", "binding:host_id"}, {"hints", "hints"}} {
		if a.Bool(x[0]) {
			attrs[x[1]] = nil
		}
	}
	if a.Bool("device") {
		attrs["device_id"] = ""
	}
	if a.Bool("device_owner") {
		attrs["device_owner"] = ""
	}
	ep, err := extraProps(c, true)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resPort.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForUnset(c, "/ports/"+app.Str(o["id"]), o)
}

var _ = strings.TrimSpace
