package network

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

var (
	resMeter = Res{SDK: "network.MeteringLabel", Path: "/metering/metering-labels", Key: "metering_label", ListKey: "metering_labels", Resource: "MeteringLabel",
		ColumnMap: map[string]string{"is_shared": "shared"}, Hidden: []string{"location", "tenant_id"}}
	resMeterRule = Res{SDK: "network.MeteringLabelRule", Path: "/metering/metering-label-rules", Key: "metering_label_rule", ListKey: "metering_label_rules",
		Resource: "MeteringLabelRule", Hidden: []string{"location", "tenant_id"}, NoName: true}
	resRBAC = Res{SDK: "network.RBACPolicy", Path: "/rbac-policies", Key: "rbac_policy", ListKey: "rbac_policies", Resource: "RBACPolicy",
		ColumnMap: map[string]string{"target_tenant": "target_project_id"}, Hidden: []string{"location", "name", "tenant_id"}, NoName: true}
)

func init() {
	resQoSPolicy.ColumnMap = map[string]string{"is_shared": "shared"}
	resQoSPolicy.Hidden = []string{"location", "tenant_id"}
	resQoSPolicy.Fmt = map[string]func(any) any{"rules": func(v any) any {
		return output.FuncColumn{V: v, H: func(v any) string {
			var s []string
			for _, x := range app.Slice(v) {
				s = append(s, output.PyStr(x))
			}
			return strings.Join(s, "\n")
		}}
	}}
	r := app.Register
	r("network meter create", meterCreate)
	r("network meter delete", func(c *app.Ctx) (any, error) { return resMeter.SimpleDelete(c, "meter", "meter", "meters") })
	r("network meter list", func(c *app.Ctx) (any, error) {
		data, err := resMeter.ListObjs(c, nil)
		if err != nil {
			return nil, err
		}
		return List(data, resMeter.Cols("ID", "id", "Name", "name", "Description", "description", "Shared", "shared")), nil
	})
	r("network meter show", func(c *app.Ctx) (any, error) { return showRes(c, resMeter, "meter") })
	r("network meter rule create", meterRuleCreate)
	r("network meter rule delete", func(c *app.Ctx) (any, error) {
		return resMeterRule.SimpleDelete(c, "meter_rule_id", "meter rule", "meter rules")
	})
	r("network meter rule list", func(c *app.Ctx) (any, error) {
		data, err := resMeterRule.ListObjs(c, nil)
		if err != nil {
			return nil, err
		}
		return List(data, resMeterRule.Cols("ID", "id", "Excluded", "excluded", "Direction", "direction", "Remote IP Prefix", "remote_ip_prefix",
			"Source IP Prefix", "source_ip_prefix", "Destination IP Prefix", "destination_ip_prefix")), nil
	})
	r("network meter rule show", func(c *app.Ctx) (any, error) { return showRes(c, resMeterRule, "meter_rule_id") })
	r("network qos policy create", func(c *app.Ctx) (any, error) { return qosPolicyWrite(c, "create") })
	r("network qos policy set", func(c *app.Ctx) (any, error) { return qosPolicyWrite(c, "set") })
	r("network qos policy delete", func(c *app.Ctx) (any, error) {
		return resQoSPolicy.SimpleDelete(c, "policy", "QoS policy", "QoS policies")
	})
	r("network qos policy list", qosPolicyList)
	r("network qos policy show", func(c *app.Ctx) (any, error) { return showRes(c, resQoSPolicy, "policy") })
	r("network qos rule create", qosRuleCreate)
	r("network qos rule delete", qosRuleDelete)
	r("network qos rule list", qosRuleList)
	r("network qos rule set", qosRuleSet)
	r("network qos rule show", qosRuleShow)
	r("network qos rule type list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		if c.Args.Bool("all_supported") {
			q.Set("all_supported", "True")
		} else if c.Args.Bool("all_rules") {
			q.Set("all_rules", "True")
		}
		data, err := c.List(svc, "/qos/rule-types", "rule_types", q)
		if err != nil {
			return nil, err
		}
		return List(app.SDKList("network.QoSRuleType", data), []app.Col{{Header: "Type", Key: "type"}}), nil
	})
	r("network qos rule type show", func(c *app.Ctx) (any, error) {
		o, err := c.GetKey(svc, "/qos/rule-types/"+c.Args.Str("rule_type"), "rule_type", nil)
		if err != nil {
			return nil, err
		}
		return app.SDKShow(app.SDK("network.QoSRuleType", o), map[string]string{"type": "rule_type_name", "drivers": "drivers"}, []string{"id", "location", "name", "tenant_id"}, nil), nil
	})
	r("network rbac create", rbacCreate)
	r("network rbac delete", func(c *app.Ctx) (any, error) {
		return resRBAC.SimpleDelete(c, "rbac_policy", "RBAC policy", "RBAC policies")
	})
	r("network rbac list", rbacList)
	r("network rbac set", rbacSet)
	r("network rbac show", func(c *app.Ctx) (any, error) { return showRes(c, resRBAC, "rbac_policy") })
}

func meterCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	boolPair(c, attrs, "share", "no_share", "shared")
	setIfNotNone(c, attrs, "name", "name")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resMeter.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resMeter.Show(o), nil
}

func meterRuleCreate(c *app.Ctx) (any, error) {
	a := c.Args
	m, err := resMeter.Find(c, a.Str("meter"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Bool("exclude") {
		attrs["excluded"] = true
	}
	if a.Bool("include") {
		attrs["excluded"] = false
	}
	if a.Bool("ingress") || !a.Bool("egress") {
		attrs["direction"] = "ingress"
	}
	if a.Bool("egress") {
		attrs["direction"] = "egress"
	}
	for _, k := range []string{"remote_ip_prefix", "source_ip_prefix", "destination_ip_prefix"} {
		setIfNotNone(c, attrs, k, k)
	}
	attrs["metering_label_id"] = m["id"]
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
	o, err := resMeterRule.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resMeterRule.Show(o), nil
}

func qosPolicyAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	boolPair(c, attrs, "share", "no_share", "shared")
	if a.Bool("default") {
		attrs["is_default"] = true
	}
	if a.Bool("no_default") {
		attrs["is_default"] = false
	}
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	return attrs, nil
}

func qosPolicyWrite(c *app.Ctx, op string) (any, error) {
	attrs, err := qosPolicyAttrs(c)
	if err != nil {
		return nil, err
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if op == "create" {
		o, err := resQoSPolicy.Create(c, attrs)
		if err != nil {
			return nil, err
		}
		return resQoSPolicy.Show(o), nil
	}
	o, err := resQoSPolicy.Find(c, c.Args.Str("policy"))
	if err != nil {
		return nil, err
	}
	_, err = resQoSPolicy.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func qosPolicyList(c *app.Ctx) (any, error) {
	attrs, err := qosPolicyAttrs(c)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for k, v := range attrs {
		q.Set(k, output.PyStr(v))
	}
	data, err := resQoSPolicy.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resQoSPolicy.Cols("ID", "id", "Name", "name", "Shared", "is_shared", "Default", "is_default", "Project", "project_id")), nil
}

// ---------------- qos rules ----------------

var qosMandatory = map[string][]string{"minimum-bandwidth": {"min_kbps", "direction"}, "minimum-packet-rate": {"min_kpps", "direction"}, "dscp-marking": {"dscp_mark"}, "bandwidth-limit": {"max_kbps"}}
var qosOptional = map[string][]string{"minimum-bandwidth": {}, "minimum-packet-rate": {}, "dscp-marking": {}, "bandwidth-limit": {"direction", "max_burst_kbps"}}
var qosSDK = map[string]string{"bandwidth-limit": "network.QoSBandwidthLimitRule", "dscp-marking": "network.QoSDSCPMarkingRule", "minimum-bandwidth": "network.QoSMinimumBandwidthRule", "minimum-packet-rate": "network.QoSMinimumPacketRateRule"}

func qosRulePath(policy, t string) (string, string) {
	k := strings.ReplaceAll(t, "-", "_") + "_rule"
	return "/qos/policies/" + policy + "/" + k + "s", k
}

func ruleTypeOf(qos M, id string) string {
	for _, r := range app.ToMaps(qos["rules"]) {
		if app.Str(r["id"]) == id {
			return strings.ReplaceAll(app.Str(r["type"]), "_", "-")
		}
	}
	return ""
}

func checkTypeParams(attrs M, t string, create bool) error {
	req := qosMandatory[t]
	typeParams := append(append([]string{}, req...), qosOptional[t]...)
	if req == nil {
		return app.Errorf("%s", output.PyRepr(t))
	}
	if create {
		for _, k := range req {
			if attrs[k] == nil {
				s := append([]string{}, req...)
				sort.Strings(s)
				return app.Errorf("\"Create\" rule command for type \"%s\" requires arguments: %s", t, strings.Join(s, ", "))
			}
		}
	}
	notReq := map[string]bool{}
	for k, v := range qosMandatory {
		if k != t {
			for _, x := range v {
				notReq[x] = true
			}
		}
	}
	for _, x := range typeParams {
		delete(notReq, x)
	}
	for k := range attrs {
		if notReq[k] {
			s := append([]string{}, typeParams...)
			sort.Strings(s)
			return app.Errorf("Rule type \"%s\" only requires arguments: %s", t, strings.Join(s, ", "))
		}
	}
	return nil
}

func qosRuleAttrs(c *app.Ctx, create bool) (M, M, string, error) {
	a := c.Args
	qos, err := resQoSPolicy.Find(c, a.Str("qos_policy"))
	if err != nil {
		return nil, nil, "", err
	}
	attrs := M{"qos_policy_id": qos["id"]}
	var t string
	if !create {
		attrs["id"] = a.Str("id")
		t = ruleTypeOf(qos, a.Str("id"))
		if t == "" {
			return nil, nil, "", app.Errorf("Rule ID %s not found", a.Str("id"))
		}
	} else {
		t = a.Str("type")
	}
	for _, x := range [][2]string{{"max_kbps", "max_kbps"}, {"max_burst_kbits", "max_burst_kbps"}, {"dscp_mark", "dscp_mark"}, {"min_kbps", "min_kbps"}, {"min_kpps", "min_kpps"}} {
		if a.IsSet(x[0]) {
			attrs[x[1]] = a.Raw(x[0])
		}
	}
	if a.Bool("ingress") {
		attrs["direction"] = "ingress"
	}
	if a.Bool("egress") {
		attrs["direction"] = "egress"
	}
	if a.Bool("any") {
		if t == "minimum-packet-rate" {
			attrs["direction"] = "any"
		} else {
			return nil, nil, "", app.Errorf("Direction \"any\" can only be used with minimum-packet-rate rule type")
		}
	}
	if err := checkTypeParams(attrs, t, create); err != nil {
		return nil, nil, "", err
	}
	return attrs, qos, t, nil
}

func qosRuleShowObj(t string, o M) any {
	return app.SDKShow(app.SDK(qosSDK[t], o), nil, []string{"location", "name", "tenant_id"}, nil)
}

func qosRuleCreate(c *app.Ctx) (any, error) {
	attrs, qos, t, err := qosRuleAttrs(c, true)
	if err == nil {
		var ep M
		if ep, err = extraProps(c, false); err == nil {
			merge(attrs, ep)
			delete(attrs, "qos_policy_id")
			path, key := qosRulePath(app.Str(qos["id"]), t)
			var o M
			if o, err = c.PostKey(svc, path, key, M{key: attrs}); err == nil {
				return qosRuleShowObj(t, o), nil
			}
		}
	}
	return nil, app.Errorf("Failed to create Network QoS rule: %s", err)
}

func qosRuleDelete(c *app.Ctx) (any, error) {
	id := c.Args.Str("id")
	err := func() error {
		qos, err := resQoSPolicy.Find(c, c.Args.Str("qos_policy"))
		if err != nil {
			return err
		}
		t := ruleTypeOf(qos, id)
		if t == "" {
			return fmt.Errorf("Rule %s not found", id)
		}
		path, _ := qosRulePath(app.Str(qos["id"]), t)
		return c.Delete(svc, path+"/"+id)
	}()
	if err != nil {
		return nil, app.Errorf("Failed to delete Network QoS rule ID \"%s\": %s", id, err)
	}
	return nil, nil
}

func qosRuleList(c *app.Ctx) (any, error) {
	qos, err := resQoSPolicy.Find(c, c.Args.Str("qos_policy"))
	if err != nil {
		return nil, err
	}
	hdrs := []string{"ID", "QoS Policy ID", "Type", "Max Kbps", "Max Burst Kbits", "Min Kbps", "Min Kpps", "DSCP mark", "Direction"}
	keys := []string{"id", "qos_policy_id", "type", "max_kbps", "max_burst_kbps", "min_kbps", "min_kpps", "dscp_mark", "direction"}
	var cols []app.Col
	for i := range hdrs {
		cols = append(cols, app.Col{Header: hdrs[i], Key: keys[i]})
	}
	return app.MakeList(app.ToMaps(qos["rules"]), cols), nil
}

func qosRuleSet(c *app.Ctx) (any, error) {
	id := c.Args.Str("id")
	err := func() error {
		qos, err := resQoSPolicy.Find(c, c.Args.Str("qos_policy"))
		if err != nil {
			return err
		}
		if ruleTypeOf(qos, id) == "" {
			return fmt.Errorf("Rule not found")
		}
		attrs, _, t, err := qosRuleAttrs(c, false)
		if err != nil {
			return err
		}
		ep, err := extraProps(c, false)
		if err != nil {
			return err
		}
		merge(attrs, ep)
		delete(attrs, "qos_policy_id")
		delete(attrs, "id")
		path, key := qosRulePath(app.Str(qos["id"]), t)
		if _, err := c.GetKey(svc, path+"/"+id, key, nil); err != nil {
			return err
		}
		_, err = c.Put(svc, path+"/"+id, M{key: attrs})
		return err
	}()
	if err != nil {
		return nil, app.Errorf("Failed to set Network QoS rule ID \"%s\": %s", id, err)
	}
	return nil, nil
}

func qosRuleShow(c *app.Ctx) (any, error) {
	id := c.Args.Str("id")
	var res any
	err := func() error {
		qos, err := resQoSPolicy.Find(c, c.Args.Str("qos_policy"))
		if err != nil {
			return err
		}
		t := ruleTypeOf(qos, id)
		if t == "" {
			return fmt.Errorf("Rule not found")
		}
		path, key := qosRulePath(app.Str(qos["id"]), t)
		o, err := c.GetKey(svc, path+"/"+id, key, nil)
		if err != nil {
			return err
		}
		res = qosRuleShowObj(t, o)
		return nil
	}()
	if err != nil {
		return nil, app.Errorf("Failed to show Network QoS rule ID \"%s\": %s", id, err)
	}
	return res, nil
}

// ---------------- rbac ----------------

func rbacCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{"object_type": a.Raw("type"), "action": a.Raw("action")}
	finders := map[string]Res{"network": resNetwork, "qos_policy": resQoSPolicy, "security_group": resSG, "address_scope": resAddrScope, "subnetpool": resSubnetPool, "address_group": resAddrGroup}
	r, ok := finders[a.Str("type")]
	if !ok {
		return nil, app.Errorf("local variable 'object_id' referenced before assignment")
	}
	oid, err := r.ID(c, a.Str("rbac_object"))
	if err != nil {
		return nil, err
	}
	attrs["object_id"] = oid
	if a.IsSet("target_project") {
		id, err := findProjectID(c, a.Str("target_project"), a.Str("target_project_domain"))
		if err != nil {
			return nil, err
		}
		attrs["target_tenant"] = id
	} else if a.Bool("target_all_projects") {
		attrs["target_tenant"] = "*"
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
	o, err := resRBAC.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resRBAC.Show(o), nil
}

func rbacList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	cols := resRBAC.Cols("ID", "id", "Object Type", "object_type", "Object ID", "object_id")
	if a.Bool("long") {
		cols = append(cols, resRBAC.Cols("Action", "action")...)
	}
	if a.IsSet("type") {
		q.Set("object_type", a.Str("type"))
	}
	if a.IsSet("action") {
		q.Set("action", a.Str("action"))
	}
	if a.IsSet("target_project") {
		id := "*"
		if a.Str("target_project") != "*" {
			var err error
			if id, err = findProjectID(c, a.Str("target_project"), ""); err != nil {
				return nil, err
			}
		}
		q.Set("target_tenant", id)
	}
	data, err := resRBAC.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, cols), nil
}

func rbacSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resRBAC.Find(c, a.Str("rbac_policy"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Truthy("target_project") {
		id, err := findProjectID(c, a.Str("target_project"), a.Str("target_project_domain"))
		if err != nil {
			return nil, err
		}
		attrs["target_tenant"] = id
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = resRBAC.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}
