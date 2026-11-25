package network

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var prtServer = cli.Res{Svc: "compute", Path: "/servers", Key: "server", ListKey: "servers", Name: "server"}

func init() {
	common := []cli.Flag{
		cli.Str("description", "Port description"),
		cli.Str("device", "Device ID"),
		cli.Str("device-owner", "Device owner, e.g. network:dhcp"),
		cli.Str("mac-address", "MAC address"),
		cli.Str("vnic-type", "VNIC type").OneOf("direct", "direct-physical", "macvtap", "normal", "baremetal", "virtio-forwarder", "vdpa", "remote-managed"),
		cli.Str("host", "Bind the port to this host ID"),
		cli.Str("dns-domain", "DNS domain (dns-domain-ports extension)"),
		cli.Str("dns-name", "DNS name (dns-integration extension)"),
		cli.Bool("numa-policy-required", "NUMA affinity policy: required"),
		cli.Bool("numa-policy-preferred", "NUMA affinity policy: preferred"),
		cli.Bool("numa-policy-socket", "NUMA affinity policy: socket"),
		cli.Bool("numa-policy-legacy", "NUMA affinity policy: legacy"),
		cli.List("hint", "Port hint: ovs-tx-steering=thread|hash, or a JSON object").Meta("<hint>"),
		cli.Bool("trusted", "Set the port as trusted"),
		cli.Bool("not-trusted", "Set the port as not trusted"),
		cli.List("fixed-ip", "Fixed IP (repeatable)").Meta("subnet=<subnet>,ip-address=<ip>"),
		cli.List("binding-profile", "binding:profile data as key=value or JSON (repeatable)").Meta("<key=value|json>"),
		cli.Bool("enable", "Enable the port"),
		cli.Bool("disable", "Disable the port"),
		cli.Bool("enable-uplink-status-propagation", "Enable uplink status propagation"),
		cli.Bool("disable-uplink-status-propagation", "Disable uplink status propagation"),
		cli.List("extra-dhcp-option", "Extra DHCP option (repeatable)").Meta("name=<name>[,value=<value>,ip-version={4,6}]"),
		cli.List("security-group", "Security group (name or ID, repeatable)"),
		cli.Str("qos-policy", "QoS policy (name or ID)"),
		cli.Bool("enable-port-security", "Enable port security"),
		cli.Bool("disable-port-security", "Disable port security"),
		cli.List("allowed-address", "Allowed address pair (repeatable)").Meta("ip-address=<ip>[,mac-address=<mac>]"),
		cli.Str("pvlan-type", "Private VLAN type of the port (pvlan extension)").OneOf("promiscuous", "isolated", "community"),
		cli.Str("pvlan-community", "Private VLAN community (with --pvlan-type community)"),
		cli.Bool("enable-mac-learning", "Enable MAC learning (mac-learning extension)"),
		cli.Bool("disable-mac-learning", "Disable MAC learning"),
	}
	excl := [][]string{{"enable-mac-learning", "disable-mac-learning"}, {"numa-policy-required", "numa-policy-preferred", "numa-policy-socket", "numa-policy-legacy"},
		{"trusted", "not-trusted"}, {"enable", "disable"}, {"enable-port-security", "disable-port-security"},
		{"enable-uplink-status-propagation", "disable-uplink-status-propagation"}}
	port := []cli.Arg{cli.Pos("port", "Port (name or ID)")}

	cli.Register("network",
		cli.Cmd{
			Name: "port create", Help: "Create a port", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New port name")},
			Flags: join([]cli.Flag{
				cli.Str("network", "Network this port belongs to (name or ID)").Req(),
				cli.Bool("no-fixed-ip", "No IP or subnet for this port"),
				cli.Bool("no-security-group", "Associate no security groups"),
				cli.Str("device-profile", "Port device profile"),
				cli.Str("hardware-offload-type", "Hardware offload type requested by the port"),
			}, common, projectFlags, tagSetFlags("port")),
			Excl: append(excl, []string{"fixed-ip", "no-fixed-ip"}, []string{"security-group", "no-security-group"}),
			Run:  portCreate,
		},
		cli.Cmd{Name: "port delete", Help: "Delete ports", Args: []cli.Arg{cli.PosMany("port", "Port (name or ID)")}, Run: del(resPort, "port")},
		cli.Cmd{
			Name: "port list", Help: "List ports", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Str("device-owner", "Filter by device owner"),
				cli.Str("device-id", "Filter by device ID"),
				cli.Str("router", "List ports attached to this router (name or ID)"),
				cli.Str("server", "List ports attached to this server (name or ID)"),
				cli.Str("host", "Filter by binding host ID"),
				cli.Str("network", "Filter by network (name or ID)"),
				cli.Str("mac-address", "Filter by MAC address"),
				cli.Str("status", "Filter by status").OneOf("ACTIVE", "BUILD", "DOWN", "ERROR"),
				cli.List("security-group", "Filter by security group (name or ID, repeatable)"),
				cli.List("fixed-ip", "Filter by fixed IP (repeatable)").Meta("subnet=<subnet>,ip-address=<ip>,ip-substring=<str>"),
				cli.Str("pvlan-type", "Filter by private VLAN type").OneOf("promiscuous", "isolated", "community"),
				cli.Str("pvlan-community", "Filter by private VLAN community"),
				cli.Bool("pvlan", "List ports having a private VLAN type"),
				cli.Bool("no-pvlan", "List ports without private VLAN type"),
				cli.Bool("mac-learning", "List ports with MAC learning enabled"),
				cli.Bool("no-mac-learning", "List ports with MAC learning disabled"),
			}, projectFlags, tagFilterFlags("port")),
			Excl: [][]string{{"router", "server", "device-id"}, {"mac-learning", "no-mac-learning"}, {"pvlan", "no-pvlan"}},
			Run:  portList,
		},
		cli.Cmd{
			Name: "port set", Help: "Set port properties", Args: port,
			Flags: join([]cli.Flag{
				cli.Str("name", "New name"),
				cli.Bool("no-fixed-ip", "Remove all fixed IPs (with --fixed-ip: replace them)"),
				cli.Bool("no-binding-profile", "Clear binding:profile (with --binding-profile: replace it)"),
				cli.Bool("no-security-group", "Remove all security groups (with --security-group: replace them)"),
				cli.Bool("no-allowed-address", "Remove all allowed address pairs (with --allowed-address: replace them)"),
				cli.Str("data-plane-status", "Data plane status").OneOf("ACTIVE", "DOWN"),
			}, common, tagSetFlags("port")),
			Excl: excl,
			Run:  portSet,
		},
		cli.Cmd{Name: "port show", Help: "Show port details", Out: cli.OutShow, Args: port, Run: show(resPort, "port")},
		cli.Cmd{
			Name: "port unset", Help: "Unset port properties", Args: port,
			Flags: join([]cli.Flag{
				cli.List("fixed-ip", "Fixed IP to remove (repeatable)").Meta("subnet=<subnet>,ip-address=<ip>"),
				cli.List("binding-profile", "binding:profile key to remove (repeatable)").Meta("<key>"),
				cli.List("security-group", "Security group to remove (name or ID, repeatable)"),
				cli.List("allowed-address", "Allowed address pair to remove (repeatable)").Meta("ip-address=<ip>[,mac-address=<mac>]"),
				cli.Bool("qos-policy", "Remove the QoS policy"),
				cli.Bool("data-plane-status", "Clear the data plane status"),
				cli.Bool("numa-policy", "Clear the NUMA affinity policy"),
				cli.Bool("host", "Clear the host binding"),
				cli.Bool("hints", "Clear the hints"),
				cli.Bool("device", "Clear the device ID"),
				cli.Bool("device-owner", "Clear the device owner"),
				cli.Bool("pvlan-community", "Clear the private VLAN community"),
			}, tagUnsetFlags("port")),
			Excl: [][]string{{"tag", "all-tag"}},
			Run:  portUnset,
		},
	)
}

func portAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	for flag, key := range map[string]string{"name": "name", "description": "description", "device": "device_id",
		"device-owner": "device_owner", "mac-address": "mac_address", "vnic-type": "binding:vnic_type",
		"host": "binding:host_id", "dns-domain": "dns_domain", "dns-name": "dns_name", "device-profile": "device_profile",
		"hardware-offload-type": "hardware_offload_type", "data-plane-status": "data_plane_status",
		"pvlan-type": "pvlan_type", "pvlan-community": "pvlan_community"} {
		setStr(c, attrs, flag, key)
	}
	setBool(c, attrs, "enable", "disable", "admin_state_up")
	setBool(c, attrs, "enable-port-security", "disable-port-security", "port_security_enabled")
	setBool(c, attrs, "enable-uplink-status-propagation", "disable-uplink-status-propagation", "propagate_uplink_status")
	setBool(c, attrs, "trusted", "not-trusted", "trusted")
	setBool(c, attrs, "enable-mac-learning", "disable-mac-learning", "mac_learning_enabled")
	for _, p := range []string{"required", "preferred", "socket", "legacy"} {
		if c.Bool("numa-policy-" + p) {
			attrs["numa_affinity_policy"] = p
		}
	}
	if c.Has("qos-policy") {
		id, err := c.FindID(resQoSPolicy, c.Str("qos-policy"))
		if err != nil {
			return nil, err
		}
		attrs["qos_policy_id"] = id
	}
	if c.Has("hint") {
		h, err := prtHints(c)
		if err != nil {
			return nil, err
		}
		attrs["hints"] = h
	}
	if c.Has("extra-dhcp-option") {
		specs, err := snSpecs(c, "extra-dhcp-option", "name", "value", "ip-version")
		if err != nil {
			return nil, err
		}
		opts := []any{}
		for _, s := range specs {
			o := M{"opt_name": s["name"]}
			if v, ok := s["value"]; ok {
				o["opt_value"] = v
			}
			if v, ok := s["ip-version"]; ok {
				o["ip_version"] = v
			}
			opts = append(opts, o)
		}
		attrs["extra_dhcp_opts"] = opts
	}
	return attrs, nil
}

func prtHints(c *cli.Ctx) (M, error) {
	h := M{}
	for _, s := range c.List("hint") {
		if strings.HasPrefix(strings.TrimSpace(s), "{") {
			if err := json.Unmarshal([]byte(s), &h); err != nil {
				return nil, cli.Errorf("--hint: %v", err)
			}
			continue
		}
		k, v, _ := strings.Cut(s, "=")
		if k != "ovs-tx-steering" || (v != "thread" && v != "hash") {
			return nil, cli.Errorf("--hint: expected ovs-tx-steering=thread|hash or JSON, got %q", s)
		}
		h["openvswitch"] = M{"other_config": M{"tx-steering": v}}
	}
	return h, nil
}

func prtProfile(c *cli.Ctx, cur M) (M, error) {
	p := M{}
	for k, v := range cur {
		p[k] = v
	}
	for _, s := range c.List("binding-profile") {
		if strings.HasPrefix(strings.TrimSpace(s), "{") {
			if err := json.Unmarshal([]byte(s), &p); err != nil {
				return nil, cli.Errorf("--binding-profile: %v", err)
			}
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			return nil, cli.Errorf("--binding-profile: expected key=value or JSON, got %q", s)
		}
		p[k] = v
	}
	return p, nil
}

func prtFixedIPs(c *cli.Ctx) ([]any, error) {
	specs, err := snSpecs(c, "fixed-ip", "subnet", "ip-address")
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, s := range specs {
		ip := M{}
		if v := s["subnet"]; v != "" {
			if ip["subnet_id"], err = c.FindID(resSubnet, v); err != nil {
				return nil, err
			}
		}
		if v := s["ip-address"]; v != "" {
			ip["ip_address"] = v
		}
		out = append(out, ip)
	}
	return out, nil
}

func prtPairs(c *cli.Ctx) ([]any, error) {
	specs, err := snSpecs(c, "allowed-address", "ip-address", "mac-address")
	out := []any{}
	for _, s := range specs {
		if s["ip-address"] == "" {
			return nil, cli.Errorf("--allowed-address needs ip-address=<ip>")
		}
		p := M{"ip_address": s["ip-address"]}
		if v := s["mac-address"]; v != "" {
			p["mac_address"] = v
		}
		out = append(out, p)
	}
	return out, err
}

func prtSecGroups(c *cli.Ctx) ([]any, error) {
	out := []any{}
	for _, sg := range c.List("security-group") {
		id, err := c.FindID(resSecGroup, sg)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func portCreate(c *cli.Ctx) error {
	attrs, err := portAttrs(c)
	if err != nil {
		return err
	}
	attrs["name"] = c.Arg("name")
	if attrs["network_id"], err = c.FindID(resNetwork, c.Str("network")); err != nil {
		return err
	}
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	if c.Has("binding-profile") {
		if attrs["binding:profile"], err = prtProfile(c, nil); err != nil {
			return err
		}
	}
	if c.Has("fixed-ip") {
		if attrs["fixed_ips"], err = prtFixedIPs(c); err != nil {
			return err
		}
	} else if c.Bool("no-fixed-ip") {
		attrs["fixed_ips"] = []any{}
	}
	if c.Has("security-group") {
		if attrs["security_groups"], err = prtSecGroups(c); err != nil {
			return err
		}
	} else if c.Bool("no-security-group") {
		attrs["security_groups"] = []any{}
	}
	if c.Has("allowed-address") {
		if attrs["allowed_address_pairs"], err = prtPairs(c); err != nil {
			return err
		}
	}
	o, err := create(c, resPort, attrs)
	if err != nil {
		return err
	}
	if o, err = snTagged(c, resPort, o); err != nil {
		return err
	}
	return c.PrintObj(o)
}

func portList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "MAC Address", "mac_address", "Fixed IP Addresses", "fixed_ips", "Status", "status")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Security Groups", "security_groups", "Device Owner", "device_owner", "Tags", "tags",
			"Trunk subports", "trunk_details.sub_ports")...)
	}
	q := url.Values{}
	for flag, key := range map[string]string{"name": "name", "device-owner": "device_owner", "device-id": "device_id",
		"host": "binding:host_id", "mac-address": "mac_address", "status": "status", "pvlan-type": "pvlan_type",
		"pvlan-community": "pvlan_community"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	boolQuery(c, q, "mac-learning", "no-mac-learning", "mac_learning_enabled")
	for flag, r := range map[string]cli.Res{"router": resRouter, "server": prtServer, "network": resNetwork} {
		if v := c.Str(flag); v != "" {
			id, err := c.FindID(r, v)
			if err != nil {
				return err
			}
			key := "device_id"
			if flag == "network" {
				key = "network_id"
			}
			q.Set(key, id)
		}
	}
	for _, sg := range c.List("security-group") {
		id, err := c.FindID(resSecGroup, sg)
		if err != nil {
			return err
		}
		q.Add("security_groups", id)
	}
	specs, err := snSpecs(c, "fixed-ip", "subnet", "ip-address", "ip-substring")
	if err != nil {
		return err
	}
	for _, s := range specs {
		if v := s["subnet"]; v != "" {
			id, err := c.FindID(resSubnet, v)
			if err != nil {
				return err
			}
			q.Add("fixed_ips", "subnet_id="+id)
		}
		if v := s["ip-address"]; v != "" {
			q.Add("fixed_ips", "ip_address="+v)
		}
		if v := s["ip-substring"]; v != "" {
			q.Add("fixed_ips", "ip_address_substr="+v)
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
	pvlan := c.Bool("pvlan") || c.Bool("no-pvlan") || c.Has("pvlan-type") || c.Has("pvlan-community")
	if pvlan {
		cols = append(cols, cli.Cols("PVLAN Type", "pvlan_type", "PVLAN Community", "pvlan_community")...)
	}
	fields(q, cols)
	items, err := c.GetAll(svc, "/ports", "ports", q)
	if err != nil {
		return err
	}
	if c.Bool("pvlan") || c.Bool("no-pvlan") {
		var out []M
		for _, p := range items {
			if (p["pvlan_type"] != nil) == c.Bool("pvlan") {
				out = append(out, p)
			}
		}
		items = out
	}
	return c.PrintList(items, cols)
}

func portSet(c *cli.Ctx) error {
	attrs, err := portAttrs(c)
	if err != nil {
		return err
	}
	appends := func(flag, no string) bool { return c.Has(flag) && !c.Bool(no) }
	need := c.Has("tag") || c.Has("no-tag") || appends("fixed-ip", "no-fixed-ip") || appends("binding-profile", "no-binding-profile") ||
		appends("security-group", "no-security-group") || appends("allowed-address", "no-allowed-address")
	var o M
	var id string
	if need {
		if o, err = c.Find(resPort, c.Arg("port")); err != nil {
			return err
		}
		id = cli.S(o["id"])
	} else if id, err = c.FindID(resPort, c.Arg("port")); err != nil {
		return err
	}
	cur := func(key, no string) []any {
		if c.Bool(no) {
			return []any{}
		}
		l, _ := o[key].([]any)
		return l
	}
	if c.Has("fixed-ip") || c.Bool("no-fixed-ip") {
		ips, err := prtFixedIPs(c)
		if err != nil {
			return err
		}
		attrs["fixed_ips"] = append(cur("fixed_ips", "no-fixed-ip"), ips...)
	}
	if c.Has("security-group") || c.Bool("no-security-group") {
		sgs, err := prtSecGroups(c)
		if err != nil {
			return err
		}
		attrs["security_groups"] = append(cur("security_groups", "no-security-group"), sgs...)
	}
	if c.Has("allowed-address") || c.Bool("no-allowed-address") {
		pairs, err := prtPairs(c)
		if err != nil {
			return err
		}
		attrs["allowed_address_pairs"] = append(cur("allowed_address_pairs", "no-allowed-address"), pairs...)
	}
	if c.Has("binding-profile") || c.Bool("no-binding-profile") {
		base := cli.Sub(o, "binding:profile")
		if c.Bool("no-binding-profile") {
			base = nil
		}
		if attrs["binding:profile"], err = prtProfile(c, base); err != nil {
			return err
		}
	}
	if len(attrs) > 0 {
		if _, err := update(c, resPort, id, attrs); err != nil {
			return err
		}
	}
	if o == nil {
		return nil
	}
	return applyTags(c, resPort.Path+"/"+id, o, false)
}

func portUnset(c *cli.Ctx) error {
	o, err := c.Find(resPort, c.Arg("port"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	attrs := M{}
	ips, err := prtFixedIPs(c)
	if err != nil {
		return err
	}
	pairs, err := prtPairs(c)
	if err != nil {
		return err
	}
	sgs, err := prtSecGroups(c)
	if err != nil {
		return err
	}
	for _, x := range []struct {
		key, what string
		items     []any
	}{
		{"fixed_ips", "fixed IP", ips},
		{"allowed_address_pairs", "allowed address pair", pairs},
		{"security_groups", "security group", sgs},
	} {
		if len(x.items) == 0 {
			continue
		}
		l, err := snRemove(o[x.key], x.items)
		if err != nil {
			return cli.Errorf("port has no %s %s", x.what, err)
		}
		attrs[x.key] = l
	}
	if keys := c.List("binding-profile"); len(keys) > 0 {
		p := M{}
		for k, v := range cli.Sub(o, "binding:profile") {
			p[k] = v
		}
		for _, k := range keys {
			if _, ok := p[k]; !ok {
				return cli.Errorf("port has no binding:profile key %s", k)
			}
			delete(p, k)
		}
		attrs["binding:profile"] = p
	}
	for flag, key := range map[string]string{"qos-policy": "qos_policy_id", "data-plane-status": "data_plane_status",
		"numa-policy": "numa_affinity_policy", "host": "binding:host_id", "hints": "hints", "pvlan-community": "pvlan_community"} {
		if c.Bool(flag) {
			attrs[key] = nil
		}
	}
	if c.Bool("device") {
		attrs["device_id"] = ""
	}
	if c.Bool("device-owner") {
		attrs["device_owner"] = ""
	}
	if len(attrs) > 0 {
		if _, err := update(c, resPort, id, attrs); err != nil {
			return err
		}
	}
	return applyTags(c, resPort.Path+"/"+id, o, true)
}
