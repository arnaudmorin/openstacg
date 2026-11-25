package network

import (
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

func sgRulesColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		var rules []any
		for _, r := range app.ToMaps(v) {
			m := M{}
			for k, x := range r {
				if !app.Truthy(x) || k == "security_group_id" || k == "tenant_id" || k == "project_id" {
					continue
				}
				m[k] = x
			}
			rules = append(rules, m)
		}
		return output.FormatListOfDicts(rules)
	}}
}

var resSG = Res{SDK: "network.SecurityGroup", Path: "/security-groups", Key: "security_group", ListKey: "security_groups", Resource: "SecurityGroup",
	ColumnMap: map[string]string{"security_group_rules": "rules"}, Hidden: []string{"location", "tenant_id"},
	Fmt: map[string]func(any) any{"security_group_rules": sgRulesColumn}}

var resSGRule = Res{SDK: "network.SecurityGroupRule", Path: "/security-group-rules", Key: "security_group_rule", ListKey: "security_group_rules", Resource: "SecurityGroupRule",
	Hidden: []string{"location", "name", "tenant_id", "tags"}, NoName: true}

var resDefSGRule = Res{SDK: "network.DefaultSecurityGroupRule", Path: "/default-security-group-rules", Key: "default_security_group_rule", ListKey: "default_security_group_rules",
	Resource: "DefaultSecurityGroupRule", Hidden: []string{"location", "name", "revision_number"}, NoName: true}

var resAddrGroup = Res{SDK: "network.AddressGroup", Path: "/address-groups", Key: "address_group", ListKey: "address_groups", Resource: "AddressGroup"}

var resFIP = Res{SDK: "network.FloatingIP", Path: "/floatingips", Key: "floatingip", ListKey: "floatingips", Resource: "FloatingIP",
	Hidden: []string{"location", "tenant_id"}, Fmt: map[string]func(any) any{"port_details": app.FDict}}

func (r Res) findFIP(c *app.Ctx, name string) (M, error) {
	f := r.finder()
	f.NameKey = "floating_ip_address"
	f.NameFilter = ""
	f.NoNameFilter = true
	return c.Find(f, name)
}

func init() {
	r := app.Register
	r("security group create", sgCreate)
	r("security group delete", func(c *app.Ctx) (any, error) { return resSG.SimpleDelete(c, "group", "group", "groups") })
	r("security group list", sgList)
	r("security group set", sgSet)
	r("security group show", func(c *app.Ctx) (any, error) { return showRes(c, resSG, "group") })
	r("security group unset", func(c *app.Ctx) (any, error) {
		o, err := resSG.Find(c, c.Args.Str("group"))
		if err != nil {
			return nil, err
		}
		return nil, updateTagsForUnset(c, "/security-groups/"+app.Str(o["id"]), o)
	})
	r("security group rule create", func(c *app.Ctx) (any, error) { return ruleCreate(c, false) })
	r("security group rule delete", func(c *app.Ctx) (any, error) { return resSGRule.SimpleDelete(c, "rule", "rule", "rules") })
	r("security group rule list", sgRuleList)
	r("security group rule show", func(c *app.Ctx) (any, error) { return ruleShow(c, resSGRule) })
	r("default security group rule create", func(c *app.Ctx) (any, error) { return ruleCreate(c, true) })
	r("default security group rule delete", func(c *app.Ctx) (any, error) {
		return resDefSGRule.SimpleDelete(c, "rule", "default security group rule", "default rules")
	})
	r("default security group rule list", defRuleList)
	r("default security group rule show", func(c *app.Ctx) (any, error) { return ruleShow(c, resDefSGRule) })
	r("floating ip create", fipCreate)
	r("floating ip delete", func(c *app.Ctx) (any, error) {
		return nil, DeleteLoop(c, c.Args.List("floating_ip"), "floating_ip", "floating_ips", func(n string) error {
			o, err := resFIP.findFIP(c, n)
			if err != nil {
				return err
			}
			return resFIP.Delete(c, app.Str(o["id"]))
		})
	})
	r("floating ip list", fipList)
	r("floating ip set", fipSet)
	r("floating ip show", func(c *app.Ctx) (any, error) {
		o, err := resFIP.findFIP(c, c.Args.Str("floating_ip"))
		if err != nil {
			return nil, err
		}
		return resFIP.Show(o), nil
	})
	r("floating ip unset", fipUnset)
	r("floating ip pool list", func(c *app.Ctx) (any, error) {
		return nil, app.Errorf("Floating ip pool operations are only available for Compute v2 network.")
	})
}

func sgCreate(c *app.Ctx) (any, error) {
	a := c.Args
	desc := a.Raw("description")
	if !a.IsSet("description") {
		desc = a.Str("name")
	}
	attrs := M{"name": a.Str("name"), "description": desc}
	if a.Bool("stateful") {
		attrs["stateful"] = true
	}
	if a.Bool("stateless") {
		attrs["stateful"] = false
	}
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resSG.Create(c, attrs)
	if err != nil {
		return nil, wrapShowErr(err)
	}
	if err := updateTagsForSet(c, "/security-groups/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	return resSG.Show(o), nil
}

func sgList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.IsSet("shared") {
		q.Set("shared", app.PyBool(a.Bool("shared")))
	}
	tagFilters(c, q)
	for _, f := range []string{"id", "name", "description", "project_id", "tags", "shared"} {
		q.Add("fields", f)
	}
	data, err := resSG.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Description", Key: "description"},
		{Header: "Project", Key: "project_id"}, {Header: "Tags", Key: "tags"}, {Header: "Shared", Key: "is_shared"}}), nil
}

func sgSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resSG.Find(c, a.Str("group"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	if a.Bool("stateful") {
		attrs["stateful"] = true
	}
	if a.Bool("stateless") {
		attrs["stateful"] = false
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if _, err := resSG.Update(c, app.Str(o["id"]), attrs); err != nil {
		return nil, err
	}
	return nil, updateTagsForSet(c, "/security-groups/"+app.Str(o["id"]), o)
}

func getProtocol(c *app.Ctx) any {
	var p any = "any"
	if c.Args.IsSet("protocol") {
		p = c.Args.Str("protocol")
	}
	if c.Args.IsSet("proto") {
		p = c.Args.Str("proto")
	}
	if p == "any" {
		return nil
	}
	return p
}

func isICMP(p any) bool {
	switch app.Str(p) {
	case "icmp", "icmpv6", "ipv6-icmp", "1", "58":
		return p != nil
	}
	return false
}

func isIPv6Proto(p any) bool {
	if p == nil {
		return false
	}
	s := app.Str(p)
	if strings.HasPrefix(s, "ipv6-") {
		return true
	}
	switch s {
	case "icmpv6", "41", "43", "44", "58", "59", "60":
		return true
	}
	return false
}

func ruleCreate(c *app.Ctx, def bool) (any, error) {
	a := c.Args
	var sgID string
	if !def {
		id, err := resSG.ID(c, a.Str("group"))
		if err != nil {
			return nil, err
		}
		sgID = id
	}
	attrs := M{}
	proto := getProtocol(c)
	attrs["protocol"] = proto
	setIfNotNone(c, attrs, "description", "description")
	if a.Bool("ingress") || !a.Bool("egress") {
		attrs["direction"] = "ingress"
	}
	if a.Bool("egress") {
		attrs["direction"] = "egress"
	}
	eth := "IPv4"
	if a.IsSet("ethertype") {
		eth = a.Str("ethertype")
	} else if isIPv6Proto(proto) {
		eth = "IPv6"
	}
	attrs["ethertype"] = eth
	dst := app.Slice(a.Raw("dst_port"))
	if len(dst) > 0 && (a.Truthy("icmp_type") || a.Truthy("icmp_code")) {
		return nil, app.Errorf("Argument --dst-port not allowed with arguments --icmp-type and --icmp-code")
	}
	if !a.IsSet("icmp_type") && a.IsSet("icmp_code") {
		return nil, app.Errorf("Argument --icmp-type required with argument --icmp-code")
	}
	icmp := isICMP(proto)
	if !icmp && (a.Truthy("icmp_type") || a.Truthy("icmp_code")) {
		return nil, app.Errorf("ICMP IP protocol required with arguments --icmp-type and --icmp-code")
	}
	if len(dst) > 0 && !icmp {
		attrs["port_range_min"] = dst[0]
		attrs["port_range_max"] = dst[1]
	}
	if a.IsSet("icmp_type") && a.Int("icmp_type") >= 0 {
		attrs["port_range_min"] = a.Int("icmp_type")
	}
	if a.IsSet("icmp_code") && a.Int("icmp_code") >= 0 {
		attrs["port_range_max"] = a.Int("icmp_code")
	}
	switch {
	case a.IsSet("remote_group"):
		if def {
			attrs["remote_group_id"] = a.Str("remote_group")
		} else {
			id, err := resSG.ID(c, a.Str("remote_group"))
			if err != nil {
				return nil, err
			}
			attrs["remote_group_id"] = id
		}
	case a.IsSet("remote_address_group"):
		if def {
			attrs["remote_address_group_id"] = a.Str("remote_address_group")
		} else {
			id, err := resAddrGroup.ID(c, a.Str("remote_address_group"))
			if err != nil {
				return nil, err
			}
			attrs["remote_address_group_id"] = id
		}
	case a.IsSet("remote_ip"):
		attrs["remote_ip_prefix"] = a.Str("remote_ip")
	case eth == "IPv4":
		attrs["remote_ip_prefix"] = "0.0.0.0/0"
	case eth == "IPv6":
		attrs["remote_ip_prefix"] = "::/0"
	}
	res := resSGRule
	if def {
		res = resDefSGRule
		attrs["used_in_default_sg"] = a.Bool("for_default_sg")
		attrs["used_in_non_default_sg"] = a.Bool("for_custom_sg")
	} else {
		attrs["security_group_id"] = sgID
		if a.IsSet("project") {
			id, err := projectID(c)
			if err != nil {
				return nil, err
			}
			attrs["project_id"] = id
		}
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := res.Create(c, attrs)
	if err != nil {
		if def {
			return nil, err
		}
		return nil, wrapShowErr(err)
	}
	return res.Show(o), nil
}

func formatPortRange(r M) string {
	min, max := r["port_range_min"], r["port_range_max"]
	if isICMP(r["protocol"]) {
		s := ""
		if app.Truthy(min) {
			s += "type=" + output.PyStr(min)
		}
		if app.Truthy(max) {
			s += ":code=" + output.PyStr(max)
		}
		return s
	}
	if app.Truthy(min) || app.Truthy(max) {
		mn, mx := output.PyStr(min), output.PyStr(max)
		if min == nil {
			mn = mx
		}
		if max == nil {
			mx = mn
		}
		return mn + ":" + mx
	}
	return ""
}

func formatRemoteIP(r M) any {
	p := r["remote_ip_prefix"]
	if p == nil {
		switch app.Str(r["ether_type"]) {
		case "IPv4":
			return "0.0.0.0/0"
		case "IPv6":
			return "::/0"
		}
	}
	return p
}

func ruleShow(c *app.Ctx, res Res) (any, error) {
	o, err := res.Find(c, c.Args.Str("rule"))
	if err != nil {
		return nil, wrapShowErr(err)
	}
	d := app.SDK(res.SDK, o)
	if !app.Truthy(d["remote_ip_prefix"]) {
		d["remote_ip_prefix"] = formatRemoteIP(d)
	}
	return app.SDKShow(d, res.ColumnMap, res.Hidden, res.Fmt), nil
}

func sgRuleList(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("long") {
		c.Warn("The --long option has been deprecated and is no longer needed")
	}
	hdrs := []string{"ID", "IP Protocol", "Ethertype", "IP Range", "Port Range", "Direction", "Remote Security Group", "Remote Address Group"}
	keys := []string{"id", "protocol", "ether_type", "remote_ip_prefix", "port_range", "direction", "remote_group_id", "remote_address_group_id"}
	q := url.Values{}
	if a.IsSet("group") {
		id, err := resSG.ID(c, a.Str("group"))
		if err != nil {
			return nil, err
		}
		q.Set("security_group_id", id)
	} else {
		hdrs = append(hdrs, "Security Group")
		keys = append(keys, "security_group_id")
	}
	if a.Bool("ingress") {
		q.Set("direction", "ingress")
	}
	if a.Bool("egress") {
		q.Set("direction", "egress")
	}
	if a.IsSet("protocol") {
		q.Set("protocol", a.Str("protocol"))
	}
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("tenant_id", id)
		q.Set("project_id", id)
	}
	data, err := resSGRule.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	for _, r := range data {
		r["port_range"] = formatPortRange(r)
		r["remote_ip_prefix"] = formatRemoteIP(r)
	}
	var cols []app.Col
	for i := range hdrs {
		cols = append(cols, app.Col{Header: hdrs[i], Key: keys[i]})
	}
	return app.MakeList(data, cols), nil
}

func defRuleList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Bool("ingress") {
		q.Set("direction", "ingress")
	}
	if a.Bool("egress") {
		q.Set("direction", "egress")
	}
	if a.IsSet("protocol") {
		q.Set("protocol", a.Str("protocol"))
	}
	data, err := resDefSGRule.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	for _, r := range data {
		r["port_range"] = formatPortRange(r)
		r["remote_ip_prefix"] = formatRemoteIP(r)
	}
	hdrs := []string{"ID", "IP Protocol", "Ethertype", "IP Range", "Port Range", "Direction", "Remote Security Group", "Remote Address Group", "Used in default Security Group", "Used in custom Security Group"}
	keys := []string{"id", "protocol", "ether_type", "remote_ip_prefix", "port_range", "direction", "remote_group_id", "remote_address_group_id", "used_in_default_sg", "used_in_non_default_sg"}
	var cols []app.Col
	for i := range hdrs {
		cols = append(cols, app.Col{Header: hdrs[i], Key: keys[i]})
	}
	return app.MakeList(data, cols), nil
}

// ---------------- floating ips ----------------

func fipCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{}
	if a.IsSet("network") {
		id, err := resNetwork.ID(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		attrs["floating_network_id"] = id
	}
	if a.Truthy("subnet") {
		id, err := resSubnet.ID(c, a.Str("subnet"))
		if err != nil {
			return nil, err
		}
		attrs["subnet_id"] = id
	}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		attrs["port_id"] = id
	}
	setIfTruthy(c, attrs, "floating_ip_address", "floating_ip_address")
	setIfTruthy(c, attrs, "fixed_ip_address", "fixed_ip_address")
	if a.Truthy("qos_policy") {
		id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	setIfNotNone(c, attrs, "description", "description")
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	setIfTruthy(c, attrs, "dns_domain", "dns_domain")
	setIfTruthy(c, attrs, "dns_name", "dns_name")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resFIP.Create(c, attrs)
	if err != nil {
		return nil, wrapShowErr(err)
	}
	if err := updateTagsForSet(c, "/floatingips/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	return app.SDKShow(app.SDK(resFIP.SDK, o), nil, resFIP.Hidden, nil), nil
}

func fipList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	for _, x := range []struct {
		dest, key string
		r         Res
	}{{"networks", "floating_network_id", resNetwork}, {"ports", "port_id", resPort}, {"routers", "router_id", resRouter}} {
		if a.IsSet(x.dest) {
			for _, n := range a.List(x.dest) {
				id, err := x.r.ID(c, n)
				if err != nil {
					return nil, err
				}
				q.Add(x.key, id)
			}
		}
	}
	if a.IsSet("fixed_ip_address") {
		q.Set("fixed_ip_address", a.Str("fixed_ip_address"))
	}
	if a.IsSet("floating_ip_address") {
		q.Set("floating_ip_address", a.Str("floating_ip_address"))
	}
	if a.Truthy("status") {
		q.Set("status", a.Str("status"))
	}
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	tagFilters(c, q)
	data, err := resFIP.ListObjs(c, q)
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			data = nil
		} else {
			return nil, err
		}
	}
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Floating IP Address", Key: "floating_ip_address"}, {Header: "Fixed IP Address", Key: "fixed_ip_address"},
		{Header: "Port", Key: "port_id"}, {Header: "Floating Network", Key: "floating_network_id"}, {Header: "Project", Key: "project_id"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Router", Key: "router_id"}, app.Col{Header: "Status", Key: "status"}, app.Col{Header: "Description", Key: "description"},
			app.Col{Header: "Tags", Key: "tags"}, app.Col{Header: "DNS Name", Key: "dns_name"}, app.Col{Header: "DNS Domain", Key: "dns_domain"})
	}
	return List(data, cols), nil
}

func fipSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resFIP.findFIP(c, a.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		attrs["port_id"] = id
	}
	setIfTruthy(c, attrs, "fixed_ip_address", "fixed_ip_address")
	setIfTruthy(c, attrs, "description", "description")
	if a.Truthy("qos_policy") {
		id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	if a.Bool("no_qos_policy") {
		attrs["qos_policy_id"] = nil
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resFIP.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForSet(c, "/floatingips/"+app.Str(o["id"]), o)
}

func fipUnset(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resFIP.findFIP(c, a.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Bool("port") {
		attrs["port_id"] = nil
	}
	if a.Bool("qos_policy") {
		attrs["qos_policy_id"] = nil
	}
	ep, err := extraProps(c, true)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resFIP.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForUnset(c, "/floatingips/"+app.Str(o["id"]), o)
}
