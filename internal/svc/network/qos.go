package network

import (
	"net/url"
	"slices"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resMeter     = res("/metering/metering-labels", "metering_label", "metering_labels", "meter")
	resMeterRule = res("/metering/metering-label-rules", "metering_label_rule", "metering_label_rules", "meter rule")
	resRBAC      = res("/rbac-policies", "rbac_policy", "rbac_policies", "RBAC policy")
)

var qosRuleParams = map[string][]string{
	"bandwidth-limit":     {"max_kbps", "max_burst_kbps", "direction"},
	"dscp-marking":        {"dscp_mark"},
	"minimum-bandwidth":   {"min_kbps", "direction"},
	"minimum-packet-rate": {"min_kpps", "direction"},
	"packet-rate-limit":   {"max_kpps", "max_burst_kpps", "direction"},
}

var qosRBACTypes = map[string]cli.Res{
	"address_group": resAddrGroup, "address_scope": resAddrScope, "security_group": resSecGroup,
	"subnetpool": resSubnetPool, "qos_policy": resQoSPolicy, "network": resNetwork,
}

func init() {
	ruleFlags := []cli.Flag{
		cli.Int("max-kbps", "Maximum bandwidth in kbps"),
		cli.Int("max-burst-kbits", "Maximum burst in kilobits (0: automatic, 80% of the bandwidth limit)"),
		cli.Int("dscp-mark", "DSCP mark: 0 or an even number from 8 to 56, except 42, 44, 50, 52 and 54"),
		cli.Int("min-kbps", "Minimum guaranteed bandwidth in kbps"),
		cli.Int("min-kpps", "Minimum guaranteed packet rate in kpps"),
		cli.Int("max-kpps", "Maximum packet rate in kpps"),
		cli.Int("max-burst-kpps", "Maximum packet burst in kpps"),
		cli.Bool("ingress", "Ingress traffic direction from the project point of view"),
		cli.Bool("egress", "Egress traffic direction from the project point of view"),
		cli.Bool("any", "Any traffic direction (minimum-packet-rate rules only)"),
	}
	ruleExcl := [][]string{{"ingress", "egress", "any"}}
	policyArgs := []cli.Arg{cli.Pos("qos_policy", "QoS policy that contains the rule (name or ID)")}
	ruleArgs := append(policyArgs, cli.Pos("id", "Network QoS rule (ID)"))
	policyFlags := []cli.Flag{
		cli.Str("description", "QoS policy description"),
		cli.Bool("share", "Make the QoS policy accessible by other projects"),
		cli.Bool("no-share", "Make the QoS policy not accessible by other projects"),
		cli.Bool("default", "Set this as a default network QoS policy"),
		cli.Bool("no-default", "Set this as a non-default network QoS policy"),
	}
	policyExcl := [][]string{{"share", "no-share"}, {"default", "no-default"}}
	rbacTypes := []string{"address_group", "address_scope", "security_group", "subnetpool", "qos_policy", "network"}
	rbacActions := []string{"access_as_external", "access_as_shared"}

	cli.Register("network",
		cli.Cmd{
			Name: "network meter create", Help: "Create network meter", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Name of meter")},
			Flags: join([]cli.Flag{
				cli.Str("description", "Description for meter"),
				cli.Bool("share", "Share meter between projects"),
				cli.Bool("no-share", "Do not share meter between projects"),
			}, projectFlags),
			Excl: [][]string{{"share", "no-share"}},
			Run: func(c *cli.Ctx) error {
				attrs := M{"name": c.Arg("name")}
				setStr(c, attrs, "description", "description")
				setBool(c, attrs, "share", "no-share", "shared")
				return qosCreate(c, resMeter, attrs)
			},
		},
		cli.Cmd{Name: "network meter delete", Help: "Delete network meters", Args: []cli.Arg{cli.PosMany("meter", "Meter (name or ID)")}, Run: del(resMeter, "meter")},
		cli.Cmd{
			Name: "network meter list", Help: "List network meters", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return qosList(c, resMeter, url.Values{}, cli.Cols("ID", "id", "Name", "name", "Description", "description", "Shared", "shared"))
			},
		},
		cli.Cmd{Name: "network meter show", Help: "Show network meter", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("meter", "Meter (name or ID)")}, Run: show(resMeter, "meter")},
		cli.Cmd{
			Name: "network meter rule create", Help: "Create a meter rule", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("meter", "Meter to associate with this rule (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Bool("exclude", "Exclude remote IP prefix from traffic count"),
				cli.Bool("include", "Include remote IP prefix in traffic count (default)"),
				cli.Bool("ingress", "Apply rule to incoming network traffic (default)"),
				cli.Bool("egress", "Apply rule to outgoing network traffic"),
				cli.Str("remote-ip-prefix", "Remote IP prefix to associate with this rule"),
				cli.Str("source-ip-prefix", "Source IP prefix to associate with this rule"),
				cli.Str("destination-ip-prefix", "Destination IP prefix to associate with this rule"),
			}, projectFlags),
			Excl: [][]string{{"exclude", "include"}, {"ingress", "egress"}},
			Run:  qosMeterRuleCreate,
		},
		cli.Cmd{Name: "network meter rule delete", Help: "Delete meter rules", Args: []cli.Arg{cli.PosMany("meter_rule_id", "Meter rule (ID)")}, Run: del(resMeterRule, "meter_rule_id")},
		cli.Cmd{
			Name: "network meter rule list", Help: "List meter rules", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return qosList(c, resMeterRule, url.Values{}, cli.Cols("ID", "id", "Excluded", "excluded", "Direction", "direction",
					"Remote IP Prefix", "remote_ip_prefix", "Source IP Prefix", "source_ip_prefix", "Destination IP Prefix", "destination_ip_prefix"))
			},
		},
		cli.Cmd{Name: "network meter rule show", Help: "Show meter rule details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("meter_rule_id", "Meter rule (ID)")}, Run: show(resMeterRule, "meter_rule_id")},

		cli.Cmd{
			Name: "network qos policy create", Help: "Create a QoS policy", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Name of the QoS policy")},
			Flags: join(policyFlags, projectFlags),
			Excl:  policyExcl,
			Run: func(c *cli.Ctx) error {
				attrs := qosPolicyAttrs(c)
				attrs["name"] = c.Arg("name")
				return qosCreate(c, resQoSPolicy, attrs)
			},
		},
		cli.Cmd{Name: "network qos policy delete", Help: "Delete QoS policies", Args: []cli.Arg{cli.PosMany("policy", "QoS policy (name or ID)")}, Run: del(resQoSPolicy, "policy")},
		cli.Cmd{
			Name: "network qos policy list", Help: "List QoS policies", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("share", "List QoS policies shared between projects"),
				cli.Bool("no-share", "List QoS policies not shared between projects"),
			}, projectFlags),
			Excl: [][]string{{"share", "no-share"}},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				boolQuery(c, q, "share", "no-share", "shared")
				return qosList(c, resQoSPolicy, q, cli.Cols("ID", "id", "Name", "name", "Shared", "shared", "Default", "is_default", "Project", "project_id"))
			},
		},
		cli.Cmd{
			Name: "network qos policy set", Help: "Set QoS policy properties",
			Args:  []cli.Arg{cli.Pos("policy", "QoS policy (name or ID)")},
			Flags: append([]cli.Flag{cli.Str("name", "New name")}, policyFlags...),
			Excl:  policyExcl,
			Run:   func(c *cli.Ctx) error { return qosSet(c, resQoSPolicy, c.Arg("policy"), qosPolicyAttrs(c)) },
		},
		cli.Cmd{Name: "network qos policy show", Help: "Show QoS policy details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("policy", "QoS policy (name or ID)")}, Run: show(resQoSPolicy, "policy")},

		cli.Cmd{
			Name: "network qos rule create", Help: "Create a network QoS rule", Out: cli.OutShow,
			Args:  policyArgs,
			Flags: append([]cli.Flag{cli.Str("type", "QoS rule type").Req().OneOf("minimum-bandwidth", "minimum-packet-rate", "dscp-marking", "bandwidth-limit", "packet-rate-limit")}, ruleFlags...),
			Excl:  ruleExcl,
			Run:   qosRuleCreate,
		},
		cli.Cmd{
			Name: "network qos rule delete", Help: "Delete a network QoS rule", Args: ruleArgs,
			Run: func(c *cli.Ctx) error {
				path, _, _, err := qosRuleFind(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, path)
			},
		},
		cli.Cmd{
			Name: "network qos rule list", Help: "List network QoS rules", Out: cli.OutList, Args: policyArgs,
			Run: func(c *cli.Ctx) error {
				p, err := c.Find(resQoSPolicy, c.Arg("qos_policy"))
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(p["rules"]), cli.Cols("ID", "id", "QoS Policy ID", "qos_policy_id", "Type", "type",
					"Max Kbps", "max_kbps", "Max Burst Kbits", "max_burst_kbps", "Min Kbps", "min_kbps", "Min Kpps", "min_kpps", "Max Kpps", "max_kpps", "Max Burst Kpps", "max_burst_kpps",
					"DSCP mark", "dscp_mark", "Direction", "direction"))
			},
		},
		cli.Cmd{
			Name: "network qos rule set", Help: "Set network QoS rule properties", Args: ruleArgs,
			Flags: ruleFlags, Excl: ruleExcl,
			Run: func(c *cli.Ctx) error {
				path, key, typ, err := qosRuleFind(c)
				if err != nil {
					return err
				}
				attrs, err := qosRuleAttrs(c, typ, false)
				if err != nil || len(attrs) == 0 {
					return err
				}
				_, err = c.Put(svc, path, M{key: attrs})
				return err
			},
		},
		cli.Cmd{
			Name: "network qos rule show", Help: "Show network QoS rule details", Out: cli.OutShow, Args: ruleArgs,
			Run: func(c *cli.Ctx) error {
				p, err := c.Find(resQoSPolicy, c.Arg("qos_policy"))
				if err != nil {
					return err
				}
				r := qosRuleOf(p, c.Arg("id"))
				if r == nil {
					return &cli.NotFoundError{What: "QoS rule", Ref: c.Arg("id")}
				}
				return c.PrintObj(r)
			},
		},
		cli.Cmd{
			Name: "network qos rule type list", Help: "List QoS rule types", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("all-supported", "List the rule types supported by any loaded mechanism driver"),
				cli.Bool("all-rules", "List all the rule types implemented in the Neutron QoS driver"),
			},
			Excl: [][]string{{"all-supported", "all-rules"}},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				boolQuery(c, q, "all-supported", "", "all_supported")
				boolQuery(c, q, "all-rules", "", "all_rules")
				items, err := c.GetAll(svc, "/qos/rule-types", "rule_types", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Type", "type"))
			},
		},
		cli.Cmd{
			Name: "network qos rule type show", Help: "Show details about a QoS rule type", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("rule_type", "QoS rule type name")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/qos/rule-types/"+url.PathEscape(c.Arg("rule_type")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "rule_type"))
			},
		},

		cli.Cmd{
			Name: "network rbac create", Help: "Create a network RBAC policy", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("rbac_object", "Object the RBAC policy applies to (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("type", "Type of the object").Req().OneOf(rbacTypes...),
				cli.Str("action", "Action of the RBAC policy").Req().OneOf(rbacActions...),
				cli.Str("target-project", "Project the RBAC policy applies to (name or ID)"),
				cli.Bool("target-all-projects", "Apply the RBAC policy to all projects"),
				cli.Str("target-project-domain", "Domain the target project belongs to (name or ID)"),
			}, projectFlags),
			Excl: [][]string{{"target-project", "target-all-projects"}},
			Run:  qosRBACCreate,
		},
		cli.Cmd{Name: "network rbac delete", Help: "Delete network RBAC policies", Args: []cli.Arg{cli.PosMany("rbac_policy", "RBAC policy (ID)")}, Run: del(resRBAC, "rbac_policy")},
		cli.Cmd{
			Name: "network rbac list", Help: "List network RBAC policies", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("type", "Filter by object type").OneOf(rbacTypes...),
				cli.Str("action", "Filter by action").OneOf(rbacActions...),
				cli.Str("target-project", "Filter by target project (name, ID or '*')"),
				cli.Bool("long", "List more fields"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				for flag, key := range map[string]string{"type": "object_type", "action": "action"} {
					if v := c.Str(flag); v != "" {
						q.Set(key, v)
					}
				}
				if t := c.Str("target-project"); t != "" {
					if t != "*" {
						var err error
						if t, err = c.ProjectID(t, ""); err != nil {
							return err
						}
					}
					q.Set("target_tenant", t)
				}
				cols := cli.Cols("ID", "id", "Object Type", "object_type", "Object ID", "object_id")
				if c.Bool("long") {
					cols = append(cols, cli.Cols("Action", "action", "Target Project", "target_tenant")...)
				}
				return qosList(c, resRBAC, q, cols)
			},
		},
		cli.Cmd{
			Name: "network rbac set", Help: "Set network RBAC policy properties",
			Args: []cli.Arg{cli.Pos("rbac_policy", "RBAC policy (ID)")},
			Flags: []cli.Flag{
				cli.Str("target-project", "Project the RBAC policy applies to (name or ID)"),
				cli.Str("target-project-domain", "Domain the target project belongs to (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				if c.Has("target-project") {
					id, err := c.ProjectFlag("target-project")
					if err != nil {
						return err
					}
					attrs["target_tenant"] = id
				}
				return qosSet(c, resRBAC, c.Arg("rbac_policy"), attrs)
			},
		},
		cli.Cmd{Name: "network rbac show", Help: "Show network RBAC policy details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("rbac_policy", "RBAC policy (ID)")}, Run: show(resRBAC, "rbac_policy")},
	)
}

func qosCreate(c *cli.Ctx, r cli.Res, attrs M) error {
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		attrs["project_id"] = id
	}
	o, err := create(c, r, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func qosSet(c *cli.Ctx, r cli.Res, ref string, attrs M) error {
	if len(attrs) == 0 {
		return nil
	}
	id, err := c.FindID(r, ref)
	if err != nil {
		return err
	}
	_, err = update(c, r, id, attrs)
	return err
}

func qosList(c *cli.Ctx, r cli.Res, q url.Values, cols []cli.Col) error {
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	fields(q, cols)
	items, err := c.GetAll(svc, r.Path, r.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func qosMeterRuleCreate(c *cli.Ctx) error {
	mid, err := c.FindID(resMeter, c.Arg("meter"))
	if err != nil {
		return err
	}
	attrs := M{"metering_label_id": mid, "direction": "ingress"}
	if c.Bool("egress") {
		attrs["direction"] = "egress"
	}
	setBool(c, attrs, "exclude", "include", "excluded")
	for _, k := range []string{"remote-ip-prefix", "source-ip-prefix", "destination-ip-prefix"} {
		setStr(c, attrs, k, strings.ReplaceAll(k, "-", "_"))
	}
	return qosCreate(c, resMeterRule, attrs)
}

func qosPolicyAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "share", "no-share", "shared")
	setBool(c, attrs, "default", "no-default", "is_default")
	return attrs
}

func qosRuleAttrs(c *cli.Ctx, typ string, create bool) (M, error) {
	attrs := M{}
	for _, f := range [][2]string{{"max-kbps", "max_kbps"}, {"max-burst-kbits", "max_burst_kbps"}, {"dscp-mark", "dscp_mark"}, {"min-kbps", "min_kbps"}, {"min-kpps", "min_kpps"}, {"max-kpps", "max_kpps"}, {"max-burst-kpps", "max_burst_kpps"}} {
		setInt(c, attrs, f[0], f[1])
	}
	for _, d := range []string{"ingress", "egress", "any"} {
		if c.Bool(d) {
			attrs["direction"] = d
		}
	}
	if attrs["direction"] == "any" && typ != "minimum-packet-rate" {
		return nil, cli.Errorf("--any can only be used with minimum-packet-rate rules")
	}
	allowed := qosRuleParams[typ]
	for k := range attrs {
		if !slices.Contains(allowed, k) {
			flags := strings.NewReplacer("max_burst_kbps", "max-burst-kbits", "direction", "ingress/--egress", "_", "-").Replace(strings.Join(allowed, " --"))
			return nil, cli.Errorf("%s rules only accept --%s", typ, flags)
		}
	}
	if _, ok := attrs[allowed[0]]; create && !ok {
		return nil, cli.Errorf("%s rules require --%s", typ, strings.ReplaceAll(allowed[0], "_", "-"))
	}
	return attrs, nil
}

func qosRuleCreate(c *cli.Ctx) error {
	typ := c.Str("type")
	attrs, err := qosRuleAttrs(c, typ, true)
	if err != nil {
		return err
	}
	pid, err := c.FindID(resQoSPolicy, c.Arg("qos_policy"))
	if err != nil {
		return err
	}
	key := strings.ReplaceAll(typ, "-", "_") + "_rule"
	m, err := c.Post(svc, "/qos/policies/"+pid+"/"+key+"s", M{key: attrs})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, key))
}

func qosRuleOf(policy M, id string) M {
	for _, r := range cli.Maps(policy["rules"]) {
		if cli.S(r["id"]) == id {
			return r
		}
	}
	return nil
}

func qosRuleFind(c *cli.Ctx) (string, string, string, error) {
	p, err := c.Find(resQoSPolicy, c.Arg("qos_policy"))
	if err != nil {
		return "", "", "", err
	}
	id := c.Arg("id")
	r := qosRuleOf(p, id)
	if r == nil {
		return "", "", "", &cli.NotFoundError{What: "QoS rule", Ref: id}
	}
	key := cli.S(r["type"]) + "_rule"
	return "/qos/policies/" + cli.S(p["id"]) + "/" + key + "s/" + url.PathEscape(id), key, strings.ReplaceAll(cli.S(r["type"]), "_", "-"), nil
}

func qosRBACCreate(c *cli.Ctx) error {
	if !c.Has("target-project") && !c.Bool("target-all-projects") {
		return cli.Errorf("one of --target-project or --target-all-projects is required")
	}
	oid, err := c.FindID(qosRBACTypes[c.Str("type")], c.Arg("rbac_object"))
	if err != nil {
		return err
	}
	attrs := M{"object_type": c.Str("type"), "object_id": oid, "action": c.Str("action"), "target_tenant": "*"}
	if c.Has("target-project") {
		if attrs["target_tenant"], err = c.ProjectFlag("target-project"); err != nil {
			return err
		}
	}
	return qosCreate(c, resRBAC, attrs)
}
