package network

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var sgDefRule = res("/default-security-group-rules", "default_security_group_rule", "default_security_group_rules", "default security group rule")

func init() {
	group := cli.Pos("group", "Security group (name or ID)")
	stateful := []cli.Flag{
		cli.Bool("stateful", "Stateful security group"),
		cli.Bool("stateless", "Stateless security group"),
	}
	ruleFlags := []cli.Flag{
		cli.Str("protocol", "IP protocol: name (tcp, udp, icmp, ipv6-icmp...), number (0-255) or any"),
		cli.Str("dst-port", "Destination port or range, e.g. 22 or 137:139 (TCP/UDP)"),
		cli.Int("icmp-type", "ICMP type"),
		cli.Int("icmp-code", "ICMP code"),
		cli.Bool("ingress", "Rule applies to incoming traffic (default)"),
		cli.Bool("egress", "Rule applies to outgoing traffic"),
		cli.Str("ethertype", "Ethertype (default: based on the protocol)").OneOf("IPv4", "IPv6"),
		cli.Str("remote-ip", "Remote IP prefix (default 0.0.0.0/0 or ::/0)"),
		cli.Str("description", "Rule description"),
	}
	ruleExcl := [][]string{{"ingress", "egress"}, {"remote-ip", "remote-group", "remote-address-group"}}
	ruleFilters := []cli.Flag{
		cli.Str("protocol", "Filter by IP protocol"),
		cli.Str("ethertype", "Filter by ethertype").OneOf("IPv4", "IPv6"),
		cli.Bool("ingress", "List ingress rules"),
		cli.Bool("egress", "List egress rules"),
	}
	rule := []cli.Arg{cli.Pos("rule", "Rule (ID)")}
	rules := []cli.Arg{cli.PosMany("rule", "Rule (ID)")}

	cli.Register("network",
		cli.Cmd{
			Name: "security group create", Help: "Create a security group", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "New security group name")},
			Flags: join([]cli.Flag{cli.Str("description", "Security group description")}, stateful, projectFlags, tagSetFlags("security group")),
			Excl:  [][]string{{"stateful", "stateless"}},
			Run:   sgCreate,
		},
		cli.Cmd{Name: "security group delete", Help: "Delete security groups", Args: []cli.Arg{cli.PosMany("group", "Security group (name or ID)")}, Run: del(resSecGroup, "group")},
		cli.Cmd{
			Name: "security group list", Help: "List security groups", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("share", "List shared security groups"),
				cli.Bool("no-share", "List non-shared security groups"),
			}, projectFlags, tagFilterFlags("security group")),
			Excl: [][]string{{"share", "no-share"}},
			Run:  sgList,
		},
		cli.Cmd{
			Name: "security group set", Help: "Set security group properties", Args: []cli.Arg{group},
			Flags: join([]cli.Flag{cli.Str("name", "New name"), cli.Str("description", "New description")}, stateful, tagSetFlags("security group")),
			Excl:  [][]string{{"stateful", "stateless"}},
			Run:   sgSet,
		},
		cli.Cmd{Name: "security group show", Help: "Show security group details", Out: cli.OutShow, Args: []cli.Arg{group}, Run: show(resSecGroup, "group")},
		cli.Cmd{
			Name: "security group unset", Help: "Unset security group properties", Args: []cli.Arg{group},
			Flags: tagUnsetFlags("security group"),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run: func(c *cli.Ctx) error {
				o, err := c.Find(resSecGroup, c.Arg("group"))
				if err != nil {
					return err
				}
				return applyTags(c, resSecGroup.Path+"/"+cli.S(o["id"]), o, true)
			},
		},
		cli.Cmd{
			Name: "security group rule create", Help: "Create a security group rule", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("group", "Security group to add the rule to (name or ID)")},
			Flags: join(ruleFlags, []cli.Flag{
				cli.Str("remote-group", "Remote security group (name or ID)"),
				cli.Str("remote-address-group", "Remote address group (name or ID)"),
			}, projectFlags),
			Excl: ruleExcl,
			Run:  sgRuleCreate,
		},
		cli.Cmd{Name: "security group rule delete", Help: "Delete security group rules", Args: rules, Run: del(resSGRule, "rule")},
		cli.Cmd{
			Name: "security group rule list", Help: "List security group rules", Out: cli.OutList,
			Args:  []cli.Arg{cli.PosOpt("group", "List the rules of this security group (name or ID)")},
			Flags: join(ruleFilters, projectFlags, []cli.Flag{cli.Bool("long", "Accepted for compatibility, no effect")}),
			Excl:  [][]string{{"ingress", "egress"}},
			Run:   sgRuleList,
		},
		cli.Cmd{Name: "security group rule show", Help: "Show security group rule details", Out: cli.OutShow, Args: rule, Run: show(resSGRule, "rule")},
		cli.Cmd{
			Name: "default security group rule create", Help: "Add a rule to the default security group template", Out: cli.OutShow,
			Flags: join(ruleFlags, []cli.Flag{
				cli.Str("remote-group", "Remote security group (ID)"),
				cli.Str("remote-address-group", "Remote address group (ID)"),
				cli.Bool("for-default-sg", "Use the rule in the default security groups created for each project"),
				cli.Bool("for-custom-sg", "Use the rule in the security groups created by users"),
			}),
			Excl: ruleExcl,
			Run:  sgDefRuleCreate,
		},
		cli.Cmd{Name: "default security group rule delete", Help: "Remove rules from the default security group template", Args: rules, Run: del(sgDefRule, "rule")},
		cli.Cmd{
			Name: "default security group rule list", Help: "List the rules of the default security group template", Out: cli.OutList,
			Flags: ruleFilters,
			Excl:  [][]string{{"ingress", "egress"}},
			Run:   sgDefRuleList,
		},
		cli.Cmd{Name: "default security group rule show", Help: "Show a default security group rule", Out: cli.OutShow, Args: rule, Run: show(sgDefRule, "rule")},
	)
}

func sgAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "stateful", "stateless", "stateful")
	return attrs
}

func sgCreate(c *cli.Ctx) error {
	attrs := sgAttrs(c)
	attrs["name"] = c.Arg("name")
	if c.Has("project") {
		var err error
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resSecGroup, attrs)
	if err != nil {
		return err
	}
	if o, err = snTagged(c, resSecGroup, o); err != nil {
		return err
	}
	return c.PrintObj(o)
}

func sgList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "project_id", "Tags", "tags", "Shared", "shared")
	q := url.Values{}
	boolQuery(c, q, "share", "no-share", "shared")
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	tagFilters(c, q)
	fields(q, cols)
	items, err := c.GetAll(svc, resSecGroup.Path, resSecGroup.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func sgSet(c *cli.Ctx) error {
	attrs := sgAttrs(c)
	if !c.Has("tag") && !c.Has("no-tag") {
		id, err := c.FindID(resSecGroup, c.Arg("group"))
		if err != nil || len(attrs) == 0 {
			return err
		}
		_, err = update(c, resSecGroup, id, attrs)
		return err
	}
	o, err := c.Find(resSecGroup, c.Arg("group"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	if len(attrs) > 0 {
		if _, err := update(c, resSecGroup, id, attrs); err != nil {
			return err
		}
	}
	return applyTags(c, resSecGroup.Path+"/"+id, o, false)
}

func sgICMP(p string) bool {
	switch strings.ToLower(p) {
	case "icmp", "icmpv6", "ipv6-icmp", "1", "58":
		return true
	}
	return false
}

func sgIPv6Proto(p string) bool {
	switch p = strings.ToLower(p); p {
	case "icmpv6", "41", "43", "44", "58", "59", "60":
		return true
	}
	return strings.HasPrefix(p, "ipv6-")
}

func sgRuleBody(c *cli.Ctx) (M, error) {
	attrs := M{"direction": "ingress"}
	if c.Bool("egress") {
		attrs["direction"] = "egress"
	}
	setStr(c, attrs, "description", "description")
	proto := c.Str("protocol")
	if proto != "" && !strings.EqualFold(proto, "any") {
		attrs["protocol"] = proto
	}
	eth := c.Str("ethertype")
	if eth == "" {
		eth = "IPv4"
		if sgIPv6Proto(proto) {
			eth = "IPv6"
		}
	}
	attrs["ethertype"] = eth
	icmp := sgICMP(proto)
	if c.Has("icmp-code") && !c.Has("icmp-type") {
		return nil, cli.Errorf("--icmp-code requires --icmp-type")
	}
	if c.Has("icmp-type") {
		if !icmp {
			return nil, cli.Errorf("--icmp-type and --icmp-code require an ICMP protocol")
		}
		if c.Has("dst-port") {
			return nil, cli.Errorf("--dst-port is not allowed with --icmp-type and --icmp-code")
		}
		attrs["port_range_min"] = c.Int("icmp-type")
		setInt(c, attrs, "icmp-code", "port_range_max")
	}
	if p := c.Str("dst-port"); p != "" && !icmp {
		lo, hi, ok := strings.Cut(p, ":")
		if !ok {
			hi = lo
		}
		attrs["port_range_min"], attrs["port_range_max"] = sgPort(lo), sgPort(hi)
	}
	switch {
	case c.Has("remote-ip"):
		attrs["remote_ip_prefix"] = c.Str("remote-ip")
	case c.Has("remote-group"), c.Has("remote-address-group"):
	case eth == "IPv6":
		attrs["remote_ip_prefix"] = "::/0"
	default:
		attrs["remote_ip_prefix"] = "0.0.0.0/0"
	}
	return attrs, nil
}

func sgPort(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

func sgRuleCreate(c *cli.Ctx) error {
	attrs, err := sgRuleBody(c)
	if err != nil {
		return err
	}
	if attrs["security_group_id"], err = c.FindID(resSecGroup, c.Arg("group")); err != nil {
		return err
	}
	if c.Has("remote-group") {
		if attrs["remote_group_id"], err = c.FindID(resSecGroup, c.Str("remote-group")); err != nil {
			return err
		}
	}
	if c.Has("remote-address-group") {
		if attrs["remote_address_group_id"], err = c.FindID(resAddrGroup, c.Str("remote-address-group")); err != nil {
			return err
		}
	}
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resSGRule, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func sgDefRuleCreate(c *cli.Ctx) error {
	attrs, err := sgRuleBody(c)
	if err != nil {
		return err
	}
	setStr(c, attrs, "remote-group", "remote_group_id")
	setStr(c, attrs, "remote-address-group", "remote_address_group_id")
	attrs["used_in_default_sg"] = c.Bool("for-default-sg")
	attrs["used_in_non_default_sg"] = c.Bool("for-custom-sg")
	o, err := create(c, sgDefRule, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func sgRuleCols(extra ...string) []cli.Col {
	cols := cli.Cols(append([]string{"ID", "id", "IP Protocol", "protocol", "Ethertype", "ethertype", "IP Range", "remote_ip_prefix",
		"Port Range", "port_range_min", "Direction", "direction", "Remote Security Group", "remote_group_id",
		"Remote Address Group", "remote_address_group_id"}, extra...)...)
	cols[3].Fmt = func(v any, o M) any {
		if v != nil || o["remote_group_id"] != nil || o["remote_address_group_id"] != nil {
			return v
		}
		if o["ethertype"] == "IPv6" {
			return "::/0"
		}
		return "0.0.0.0/0"
	}
	cols[4].Fmt = func(v any, o M) any {
		lo, hi := cli.S(v), cli.S(o["port_range_max"])
		if sgICMP(cli.S(o["protocol"])) {
			s := ""
			if lo != "" {
				s = "type=" + lo
			}
			if hi != "" {
				s += ":code=" + hi
			}
			return s
		}
		if lo == "" && hi == "" {
			return ""
		}
		if lo == "" {
			lo = hi
		}
		if hi == "" {
			hi = lo
		}
		return lo + ":" + hi
	}
	return cols
}

func sgRuleQuery(c *cli.Ctx, cols []cli.Col) url.Values {
	q := url.Values{}
	if v := c.Str("protocol"); v != "" {
		q.Set("protocol", v)
	}
	if v := c.Str("ethertype"); v != "" {
		q.Set("ethertype", v)
	}
	if c.Bool("ingress") {
		q.Set("direction", "ingress")
	} else if c.Bool("egress") {
		q.Set("direction", "egress")
	}
	fields(q, cols)
	q.Add("fields", "port_range_max")
	return q
}

func sgRuleList(c *cli.Ctx) error {
	var cols []cli.Col
	if c.Arg("group") == "" {
		cols = sgRuleCols("Security Group", "security_group_id")
	} else {
		cols = sgRuleCols()
	}
	q := sgRuleQuery(c, cols)
	if g := c.Arg("group"); g != "" {
		id, err := c.FindID(resSecGroup, g)
		if err != nil {
			return err
		}
		q.Set("security_group_id", id)
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	items, err := c.GetAll(svc, resSGRule.Path, resSGRule.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func sgDefRuleList(c *cli.Ctx) error {
	cols := sgRuleCols("Used in default Security Group", "used_in_default_sg", "Used in custom Security Group", "used_in_non_default_sg")
	items, err := c.GetAll(svc, sgDefRule.Path, sgDefRule.ListKey, sgRuleQuery(c, cols))
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}
