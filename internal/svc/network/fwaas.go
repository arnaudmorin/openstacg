package network

import (
	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resFWGroup  = res("/fwaas/firewall_groups", "firewall_group", "firewall_groups", "firewall group")
	resFWPolicy = res("/fwaas/firewall_policies", "firewall_policy", "firewall_policies", "firewall policy")
	resFWRule   = res("/fwaas/firewall_rules", "firewall_rule", "firewall_rules", "firewall rule")
)

func init() {
	group := gspec{
		cmd: "firewall group", what: "firewall group", arg: "firewall_group", r: resFWGroup, project: true,
		fields: []gf{
			{flag: "name", key: "name", help: "Firewall group name", mode: gCU},
			{flag: "description", key: "description", help: "Firewall group description", mode: gCU},
			{flag: "ingress-firewall-policy", key: "ingress_firewall_policy_id", help: "Ingress firewall policy (name or ID)", kind: gRef, res: &resFWPolicy, mode: gCU},
			{flag: "egress-firewall-policy", key: "egress_firewall_policy_id", help: "Egress firewall policy (name or ID)", kind: gRef, res: &resFWPolicy, mode: gCU},
			{flag: "share", off: "no-share", key: "shared", help: "Share the firewall group with all projects", kind: gBool, mode: gCU},
			{flag: "enable", off: "disable", key: "admin_state_up", help: "Enable the firewall group", kind: gBool, mode: gCU},
			{flag: "port", key: "ports", help: "Port to apply the firewall group to (name or ID, repeatable)", kind: gRefs, res: &resPort, mode: gC},
		},
		setFlags: []cli.Flag{
			cli.Bool("no-ingress-firewall-policy", "Detach the ingress firewall policy"),
			cli.Bool("no-egress-firewall-policy", "Detach the egress firewall policy"),
			cli.List("port", "Port to add (name or ID, repeatable)"),
			cli.Bool("no-port", "Remove all ports (with --port: replace them)"),
		},
		setExcl: [][]string{{"ingress-firewall-policy", "no-ingress-firewall-policy"}, {"egress-firewall-policy", "no-egress-firewall-policy"}},
		preSet: func(c *cli.Ctx, o, attrs M) (err error) {
			for _, d := range []string{"ingress", "egress"} {
				if c.Bool("no-" + d + "-firewall-policy") {
					attrs[d+"_firewall_policy_id"] = nil
				}
			}
			if c.Has("port") || c.Bool("no-port") {
				attrs["ports"], err = gMerge(c, resPort, o, "ports", c.List("port"), true, c.Bool("no-port"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Ingress Policy ID", "ingress_firewall_policy_id", "Egress Policy ID", "egress_firewall_policy_id"},
		long: []string{"Description", "description", "Status", "status", "Ports", "ports", "State", "admin_state_up", "Shared", "shared", "Project", "project_id"},
	}
	policy := gspec{
		cmd: "firewall group policy", what: "firewall policy", arg: "firewall_policy", r: resFWPolicy, named: true, project: true,
		fields: []gf{
			{flag: "name", key: "name", help: "New name", mode: gU},
			{flag: "description", key: "description", help: "Firewall policy description", mode: gCU},
			{flag: "audited", off: "no-audited", key: "audited", help: "Mark the firewall policy as audited", kind: gBool, mode: gCU},
			{flag: "share", off: "no-share", key: "shared", help: "Share the firewall policy with all projects", kind: gBool, mode: gCU},
			{flag: "firewall-rule", key: "firewall_rules", help: "Firewall rule, in order (name or ID, repeatable)", kind: gRefs, res: &resFWRule, mode: gC},
		},
		setFlags: []cli.Flag{
			cli.List("firewall-rule", "Firewall rule to append (name or ID, repeatable)"),
			cli.Bool("no-firewall-rule", "Remove all firewall rules (with --firewall-rule: replace them)"),
		},
		preSet: func(c *cli.Ctx, o, attrs M) (err error) {
			if c.Has("firewall-rule") || c.Bool("no-firewall-rule") {
				attrs["firewall_rules"], err = gMerge(c, resFWRule, o, "firewall_rules", c.List("firewall-rule"), true, c.Bool("no-firewall-rule"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Firewall Rules", "firewall_rules"},
		long: []string{"Description", "description", "Audited", "audited", "Shared", "shared", "Project", "project_id"},
	}
	ip := func(dir string) []gf {
		return []gf{
			{flag: dir + "-ip-address", key: dir + "_ip_address", help: fwDir[dir] + " IP address or subnet", mode: gCU},
			{flag: dir + "-port", key: dir + "_port", help: fwDir[dir] + " port number or range (first:last)", mode: gCU},
			{flag: dir + "-firewall-group", key: dir + "_firewall_group_id", help: fwDir[dir] + " firewall group (name or ID)", kind: gRef, res: &resFWGroup, mode: gCU},
		}
	}
	rule := gspec{
		cmd: "firewall group rule", what: "firewall rule", arg: "firewall_rule", r: resFWRule, project: true,
		fields: append(append([]gf{
			{flag: "name", key: "name", help: "Firewall rule name", mode: gCU},
			{flag: "description", key: "description", help: "Firewall rule description", mode: gCU},
			{flag: "protocol", key: "protocol", help: "Protocol: tcp, udp, icmp, any or an IP protocol number", mode: gCU},
			{flag: "action", key: "action", help: "Action on matching traffic", oneOf: []string{"allow", "deny", "reject"}, mode: gCU},
			{flag: "ip-version", key: "ip_version", help: "IP version", kind: gInt, oneOf: []string{"4", "6"}, mode: gCU},
			{flag: "share", off: "no-share", key: "shared", help: "Share the firewall rule with all projects", kind: gBool, mode: gCU},
			{flag: "enable-rule", off: "disable-rule", key: "enabled", help: "Enable the firewall rule", kind: gBool, mode: gCU},
		}, ip("source")...), ip("destination")...),
		cols: []string{"ID", "id", "Name", "name", "Enabled", "enabled", "Protocol", "protocol", "Action", "action",
			"Source", "source_ip_address", "Destination", "destination_ip_address"},
		long: []string{"Source Port", "source_port", "Destination Port", "destination_port", "IP Version", "ip_version",
			"Description", "description", "Shared", "shared", "Project", "project_id"},
	}
	var ruleNo []cli.Flag
	for _, d := range []string{"source", "destination"} {
		for _, k := range []string{"ip-address", "port", "firewall-group"} {
			ruleNo = append(ruleNo, cli.Bool("no-"+d+"-"+k, "Clear the "+d+" "+k))
			rule.setExcl = append(rule.setExcl, []string{d + "-" + k, "no-" + d + "-" + k})
		}
	}
	rule.setFlags = ruleNo
	ruleNull := func(c *cli.Ctx, attrs M) {
		for _, d := range []string{"source", "destination"} {
			for k, key := range map[string]string{"ip-address": "_ip_address", "port": "_port", "firewall-group": "_firewall_group_id"} {
				if c.Bool("no-" + d + "-" + k) {
					attrs[d+key] = nil
				}
			}
		}
		if attrs["protocol"] == "any" {
			attrs["protocol"] = nil
		}
	}
	rule.fixAttrs = func(c *cli.Ctx, attrs M) error { ruleNull(c, attrs); return nil }

	cmds := append(group.cmds(), group.unset(
		gu{flag: "port", key: "ports", help: "Port to remove (name or ID, repeatable)", list: true, res: &resPort, all: "all-port"},
		gu{flag: "ingress-firewall-policy", key: "ingress_firewall_policy_id", help: "Detach the ingress firewall policy"},
		gu{flag: "egress-firewall-policy", key: "egress_firewall_policy_id", help: "Detach the egress firewall policy"},
		gu{flag: "share", key: "shared", val: false, help: "Stop sharing the firewall group"},
		gu{flag: "enable", key: "admin_state_up", val: false, help: "Disable the firewall group"},
	))
	cmds = append(cmds, policy.cmds()...)
	cmds = append(cmds, policy.unset(
		gu{flag: "firewall-rule", key: "firewall_rules", help: "Firewall rule to remove (name or ID, repeatable)", list: true, res: &resFWRule, all: "all-firewall-rule"},
		gu{flag: "audited", key: "audited", val: false, help: "Mark the policy as not audited"},
		gu{flag: "share", key: "shared", val: false, help: "Stop sharing the policy"},
	))
	cmds = append(cmds, rule.cmds()...)
	cmds = append(cmds, rule.unset(
		gu{flag: "source-ip-address", key: "source_ip_address", help: "Clear the source IP address"},
		gu{flag: "destination-ip-address", key: "destination_ip_address", help: "Clear the destination IP address"},
		gu{flag: "source-port", key: "source_port", help: "Clear the source port"},
		gu{flag: "destination-port", key: "destination_port", help: "Clear the destination port"},
		gu{flag: "source-firewall-group", key: "source_firewall_group_id", help: "Clear the source firewall group"},
		gu{flag: "destination-firewall-group", key: "destination_firewall_group_id", help: "Clear the destination firewall group"},
		gu{flag: "share", key: "shared", val: false, help: "Stop sharing the rule"},
		gu{flag: "enable-rule", key: "enabled", val: false, help: "Disable the rule"},
	))
	policyRule := []cli.Arg{cli.Pos("firewall_policy", "Firewall policy (name or ID)"), cli.Pos("firewall_rule", "Firewall rule (name or ID)")}
	cmds = append(cmds,
		cli.Cmd{
			Name: "firewall group policy add rule", Help: "Insert a rule into a firewall policy", Out: cli.OutShow, Args: policyRule,
			Flags: []cli.Flag{
				cli.Str("insert-before", "Insert before this rule (name or ID)"),
				cli.Str("insert-after", "Insert after this rule (name or ID)"),
			},
			Excl: [][]string{{"insert-before", "insert-after"}},
			Run:  func(c *cli.Ctx) error { return fwPolicyRule(c, "insert_rule") },
		},
		cli.Cmd{
			Name: "firewall group policy remove rule", Help: "Remove a rule from a firewall policy", Out: cli.OutShow, Args: policyRule,
			Run: func(c *cli.Ctx) error { return fwPolicyRule(c, "remove_rule") },
		},
	)
	cli.Register("network", cmds...)
}

var fwDir = map[string]string{"source": "Source", "destination": "Destination"}

func fwPolicyRule(c *cli.Ctx, action string) error {
	pid, err := c.FindID(resFWPolicy, c.Arg("firewall_policy"))
	if err != nil {
		return err
	}
	body := M{}
	if body["firewall_rule_id"], err = c.FindID(resFWRule, c.Arg("firewall_rule")); err != nil {
		return err
	}
	for _, f := range []string{"insert-before", "insert-after"} {
		if c.Has(f) {
			if body[map[string]string{"insert-before": "insert_before", "insert-after": "insert_after"}[f]], err = c.FindID(resFWRule, c.Str(f)); err != nil {
				return err
			}
		}
	}
	m, err := c.Put(svc, resFWPolicy.Path+"/"+pid+"/"+action, body)
	if err != nil {
		return err
	}
	return c.PrintObj(m)
}
