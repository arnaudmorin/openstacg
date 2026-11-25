package network

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	common := []cli.Flag{
		cli.Str("description", "Network description"),
		cli.Int("mtu", "Network MTU"),
		cli.Bool("enable", "Enable network"),
		cli.Bool("disable", "Disable network"),
		cli.Bool("share", "Share the network between projects"),
		cli.Bool("no-share", "Do not share the network between projects"),
		cli.Bool("enable-port-security", "Enable port security by default on new ports"),
		cli.Bool("disable-port-security", "Disable port security by default on new ports"),
		cli.Bool("external", "Network has an external routing facility (router gateway)"),
		cli.Bool("internal", "Opposite of --external"),
		cli.Bool("default", "Use as the default external network"),
		cli.Bool("no-default", "Do not use as the default external network"),
		cli.Str("qos-policy", "QoS policy (name or ID)"),
		cli.Str("provider-network-type", "Provider network type: flat, geneve, gre, local, vlan, vxlan"),
		cli.Str("provider-physical-network", "Provider physical network"),
		cli.Int("provider-segment", "VLAN ID or tunnel ID"),
		cli.Str("dns-domain", "DNS domain (dns-integration extension)"),
		cli.Bool("pvlan", "Enable private VLAN on the network (pvlan extension)"),
		cli.Bool("no-pvlan", "Disable private VLAN on the network"),
		cli.Int("evpn-vni", "EVPN VXLAN network identifier (evpn-l2 extension)"),
		cli.Bool("auto-evpn-vni", "Use an automatically allocated EVPN VNI"),
		cli.Bool("enable-metadata", "Enable the metadata service on the network (network-metadata extension)"),
		cli.Bool("disable-metadata", "Disable the metadata service on the network"),
	}
	excl := [][]string{{"enable", "disable"}, {"share", "no-share"}, {"enable-port-security", "disable-port-security"},
		{"external", "internal"}, {"default", "no-default"}, {"pvlan", "no-pvlan"}, {"evpn-vni", "auto-evpn-vni"},
		{"enable-metadata", "disable-metadata"}}

	cli.Register("network",
		cli.Cmd{
			Name: "network create", Help: "Create a network", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New network name")},
			Flags: join(common, projectFlags, tagSetFlags("network"), []cli.Flag{
				cli.List("availability-zone-hint", "Availability zone hint"),
				cli.Bool("transparent-vlan", "Make the network VLAN transparent"),
				cli.Bool("no-transparent-vlan", "Do not make the network VLAN transparent"),
				cli.Bool("qinq-vlan", "Enable VLAN QinQ (S-Tag ethertype 0x8a88)"),
				cli.Bool("no-qinq-vlan", "Disable VLAN QinQ"),
			}),
			Excl: append(excl, []string{"transparent-vlan", "no-transparent-vlan"}, []string{"qinq-vlan", "no-qinq-vlan"},
				[]string{"transparent-vlan", "qinq-vlan"}),
			Run: networkCreate,
		},
		cli.Cmd{Name: "network delete", Help: "Delete networks", Args: []cli.Arg{cli.PosMany("network", "Network (name or ID)")}, Run: del(resNetwork, "network")},
		cli.Cmd{
			Name: "network list", Help: "List networks", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Bool("external", "List external networks"),
				cli.Bool("internal", "List internal networks"),
				cli.Bool("enable", "List enabled networks"),
				cli.Bool("disable", "List disabled networks"),
				cli.Bool("share", "List shared networks"),
				cli.Bool("no-share", "List non-shared networks"),
				cli.Str("status", "Filter by status").OneOf("ACTIVE", "BUILD", "DOWN", "ERROR"),
				cli.Str("provider-network-type", "Filter by provider network type"),
				cli.Str("provider-physical-network", "Filter by provider physical network"),
				cli.Str("provider-segment", "Filter by VLAN ID or tunnel ID"),
				cli.Str("agent", "List networks hosted by this DHCP agent (ID)"),
				cli.Bool("pvlan", "List private VLAN networks"),
				cli.Bool("no-pvlan", "List non private VLAN networks"),
			}, projectFlags, tagFilterFlags("network")),
			Excl: [][]string{{"external", "internal"}, {"enable", "disable"}, {"share", "no-share"}, {"pvlan", "no-pvlan"}},
			Run:  networkList,
		},
		cli.Cmd{
			Name: "network set", Help: "Set network properties",
			Args: []cli.Arg{cli.Pos("network", "Network (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("name", "New name"),
				cli.Bool("no-qos-policy", "Remove the QoS policy"),
				cli.Bool("no-evpn-vni", "Remove the EVPN VNI"),
				cli.Str("evpn-rt", "EVPN BGP route target, e.g. 64512:100 (admin only)"),
				cli.Bool("no-evpn-rt", "Remove the EVPN route target"),
				cli.Bool("inherit-metadata", "Use the deployment default for the metadata service"),
			}, common, tagSetFlags("network")),
			Excl: append(excl, []string{"qos-policy", "no-qos-policy"}, []string{"evpn-vni", "auto-evpn-vni", "no-evpn-vni"},
				[]string{"evpn-rt", "no-evpn-rt"}, []string{"enable-metadata", "disable-metadata", "inherit-metadata"}),
			Run: networkSet,
		},
		cli.Cmd{Name: "network show", Help: "Show network details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("network", "Network (name or ID)")}, Run: show(resNetwork, "network")},
		cli.Cmd{
			Name: "network unset", Help: "Unset network properties",
			Args:  []cli.Arg{cli.Pos("network", "Network (name or ID)")},
			Flags: tagUnsetFlags("network"),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run: func(c *cli.Ctx) error {
				o, err := c.Find(resNetwork, c.Arg("network"))
				if err != nil {
					return err
				}
				return applyTags(c, "/networks/"+cli.S(o["id"]), o, true)
			},
		},
	)
}

func networkAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setInt(c, attrs, "mtu", "mtu")
	setBool(c, attrs, "enable", "disable", "admin_state_up")
	setBool(c, attrs, "share", "no-share", "shared")
	setBool(c, attrs, "enable-port-security", "disable-port-security", "port_security_enabled")
	setBool(c, attrs, "external", "internal", "router:external")
	setBool(c, attrs, "default", "no-default", "is_default")
	setStr(c, attrs, "provider-network-type", "provider:network_type")
	setStr(c, attrs, "provider-physical-network", "provider:physical_network")
	setInt(c, attrs, "provider-segment", "provider:segmentation_id")
	setStr(c, attrs, "dns-domain", "dns_domain")
	setBool(c, attrs, "pvlan", "no-pvlan", "pvlan")
	setInt(c, attrs, "evpn-vni", "evpn_vni")
	setStr(c, attrs, "evpn-rt", "evpn_rt")
	setBool(c, attrs, "enable-metadata", "disable-metadata", "metadata_enabled")
	for _, x := range []struct {
		flag, key string
		v         any
	}{{"auto-evpn-vni", "evpn_vni", 0}, {"no-evpn-vni", "evpn_vni", nil}, {"no-evpn-rt", "evpn_rt", nil}, {"inherit-metadata", "metadata_enabled", nil}} {
		if c.Bool(x.flag) {
			attrs[x.key] = x.v
		}
	}
	if c.Has("qos-policy") {
		id, err := c.FindID(resQoSPolicy, c.Str("qos-policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	if c.Bool("no-qos-policy") {
		attrs["qos_policy_id"] = nil
	}
	return attrs, nil
}

func networkCreate(c *cli.Ctx) error {
	attrs, err := networkAttrs(c)
	if err != nil {
		return err
	}
	attrs["name"] = c.Arg("name")
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	if az := c.List("availability-zone-hint"); az != nil {
		attrs["availability_zone_hints"] = az
	}
	setBool(c, attrs, "transparent-vlan", "no-transparent-vlan", "vlan_transparent")
	setBool(c, attrs, "qinq-vlan", "no-qinq-vlan", "vlan_qinq")
	if c.Has("provider-segment") && !c.Has("provider-network-type") {
		return cli.Errorf("--provider-segment requires --provider-network-type")
	}
	o, err := create(c, resNetwork, attrs)
	if err != nil {
		return err
	}
	if len(c.List("tag")) > 0 {
		if err := applyTags(c, "/networks/"+cli.S(o["id"]), o, false); err != nil {
			return err
		}
		if o, err = c.GetRes(resNetwork, cli.S(o["id"])); err != nil {
			return err
		}
	}
	return c.PrintObj(o)
}

func networkSet(c *cli.Ctx) error {
	attrs, err := networkAttrs(c)
	if err != nil {
		return err
	}
	tags := c.Has("tag") || c.Has("no-tag")
	if len(attrs) == 0 && !tags {
		return nil
	}
	var o M
	if tags {
		o, err = c.Find(resNetwork, c.Arg("network"))
	} else {
		var id string
		id, err = c.FindID(resNetwork, c.Arg("network"))
		o = M{"id": id}
	}
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	if len(attrs) > 0 {
		if _, err := update(c, resNetwork, id, attrs); err != nil {
			return err
		}
	}
	if !tags {
		return nil
	}
	return applyTags(c, "/networks/"+id, o, false)
}

func networkList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Subnets", "subnets")
	if c.Bool("long") {
		cols = cli.Cols("ID", "id", "Name", "name", "Status", "status", "Project", "project_id", "State", "admin_state_up",
			"Shared", "shared", "Subnets", "subnets", "Network Type", "provider:network_type", "Router Type", "router:external",
			"Availability Zones", "availability_zones", "Tags", "tags")
		cols[4].Fmt = adminState
		cols[8].Fmt = func(v any, _ M) any {
			if cli.Truthy(v) {
				return "External"
			}
			return "Internal"
		}
	}
	if a := c.Str("agent"); a != "" {
		items, err := c.GetAll(svc, "/agents/"+url.PathEscape(a)+"/dhcp-networks", "networks", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cols)
	}
	q := url.Values{}
	if v := c.Str("name"); v != "" {
		q.Set("name", v)
	}
	boolQuery(c, q, "external", "internal", "router:external")
	boolQuery(c, q, "enable", "disable", "admin_state_up")
	boolQuery(c, q, "share", "no-share", "shared")
	boolQuery(c, q, "pvlan", "no-pvlan", "pvlan")
	for flag, key := range map[string]string{"status": "status", "provider-network-type": "provider:network_type",
		"provider-physical-network": "provider:physical_network", "provider-segment": "provider:segmentation_id"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	tagFilters(c, q)
	fields(q, cols)
	items, err := c.GetAll(svc, "/networks", "networks", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func fields(q url.Values, cols []cli.Col) {
	for _, col := range cols {
		q.Add("fields", strings.SplitN(col.Key, ".", 2)[0])
	}
}

func adminState(v any, _ M) any {
	if cli.Truthy(v) {
		return "UP"
	}
	return "DOWN"
}
