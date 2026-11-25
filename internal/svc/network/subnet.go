package network

import (
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	common := []cli.Flag{
		cli.Str("description", "Subnet description"),
		cli.Bool("dhcp", "Enable DHCP"),
		cli.Bool("no-dhcp", "Disable DHCP"),
		cli.Bool("dns-publish-fixed-ip", "Publish fixed IPs in DNS"),
		cli.Bool("no-dns-publish-fixed-ip", "Do not publish fixed IPs in DNS"),
		cli.Str("network-segment", "Network segment to associate with this subnet (name or ID)"),
		cli.List("allocation-pool", "Allocation pool (repeatable)").Meta("start=<ip>,end=<ip>"),
		cli.List("dns-nameserver", "DNS server (repeatable)"),
		cli.List("host-route", "Additional route (repeatable)").Meta("destination=<cidr>,gateway=<ip>"),
		cli.List("service-type", "Service type, a port device owner such as network:floatingip_agent_gateway (repeatable)"),
	}
	excl := [][]string{{"dhcp", "no-dhcp"}, {"dns-publish-fixed-ip", "no-dns-publish-fixed-ip"}}
	subnet := []cli.Arg{cli.Pos("subnet", "Subnet (name or ID)")}

	cli.Register("network",
		cli.Cmd{
			Name: "subnet create", Help: "Create a subnet", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New subnet name")},
			Flags: join([]cli.Flag{
				cli.Str("network", "Network this subnet belongs to (name or ID)").Req(),
				cli.Str("subnet-range", "Subnet range in CIDR notation (required without a subnet pool)"),
				cli.Str("subnet-pool", "Subnet pool to allocate the CIDR from (name or ID)"),
				cli.Bool("use-prefix-delegation", "Use prefix delegation (IPv6)"),
				cli.Bool("use-default-subnet-pool", "Use the default subnet pool for --ip-version"),
				cli.Int("prefix-length", "Prefix length for subnet pool allocation"),
				cli.Str("gateway", "Gateway: <ip-address>, auto or none").Def("auto"),
				cli.Str("ip-version", "IP version (ignored with a subnet pool)").OneOf("4", "6"),
				cli.Str("ipv6-ra-mode", "IPv6 router advertisement mode").OneOf("dhcpv6-stateful", "dhcpv6-stateless", "slaac"),
				cli.Str("ipv6-address-mode", "IPv6 address mode").OneOf("dhcpv6-stateful", "dhcpv6-stateless", "slaac"),
			}, common, projectFlags, tagSetFlags("subnet")),
			Excl: append(excl, []string{"subnet-pool", "use-prefix-delegation", "use-default-subnet-pool"}),
			Run:  subnetCreate,
		},
		cli.Cmd{Name: "subnet delete", Help: "Delete subnets", Args: []cli.Arg{cli.PosMany("subnet", "Subnet (name or ID)")}, Run: del(resSubnet, "subnet")},
		cli.Cmd{
			Name: "subnet list", Help: "List subnets", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Str("ip-version", "Filter by IP version").OneOf("4", "6"),
				cli.Bool("dhcp", "List subnets with DHCP enabled"),
				cli.Bool("no-dhcp", "List subnets with DHCP disabled"),
				cli.List("service-type", "Filter by service type (repeatable)"),
				cli.Str("network", "Filter by network (name or ID)"),
				cli.Str("gateway", "Filter by gateway IP"),
				cli.Str("subnet-range", "Filter by subnet range (CIDR)"),
				cli.Str("subnet-pool", "Filter by subnet pool (name or ID)"),
			}, projectFlags, tagFilterFlags("subnet")),
			Excl: [][]string{{"dhcp", "no-dhcp"}},
			Run:  subnetList,
		},
		cli.Cmd{
			Name: "subnet set", Help: "Set subnet properties", Args: subnet,
			Flags: join([]cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("gateway", "Gateway: <ip-address> or none"),
				cli.Bool("no-allocation-pool", "Remove all allocation pools (with --allocation-pool: replace them)"),
				cli.Bool("no-dns-nameservers", "Remove all DNS servers (with --dns-nameserver: replace them)"),
				cli.Bool("no-host-route", "Remove all host routes (with --host-route: replace them)"),
				cli.Bool("leak-routes", "Leak the subnet routes to the underlay BGP fabric (ovn-bgp extension)"),
				cli.Bool("no-leak-routes", "Do not leak the subnet routes to the underlay BGP fabric"),
			}, common, tagSetFlags("subnet")),
			Excl: append(excl, []string{"leak-routes", "no-leak-routes"}),
			Run:  subnetSet,
		},
		cli.Cmd{Name: "subnet show", Help: "Show subnet details", Out: cli.OutShow, Args: subnet, Run: show(resSubnet, "subnet")},
		cli.Cmd{
			Name: "subnet unset", Help: "Unset subnet properties", Args: subnet,
			Flags: join([]cli.Flag{
				cli.Bool("gateway", "Remove the gateway IP"),
				cli.List("allocation-pool", "Allocation pool to remove (repeatable)").Meta("start=<ip>,end=<ip>"),
				cli.List("dns-nameserver", "DNS server to remove (repeatable)"),
				cli.List("host-route", "Route to remove (repeatable)").Meta("destination=<cidr>,gateway=<ip>"),
				cli.List("service-type", "Service type to remove (repeatable)"),
			}, tagUnsetFlags("subnet")),
			Excl: [][]string{{"tag", "all-tag"}},
			Run:  subnetUnset,
		},
	)
}

// snSpecs parses repeated "k=v,k2=v2" flag values; a part without "=" is
// appended to the previous value.
func snSpecs(c *cli.Ctx, flag string, keys ...string) ([]map[string]string, error) {
	var out []map[string]string
	for _, s := range c.List(flag) {
		m := map[string]string{}
		last := ""
		for _, part := range strings.Split(s, ",") {
			k, v, ok := strings.Cut(part, "=")
			switch {
			case ok && slices.Contains(keys, k):
				m[k], last = v, k
			case !ok && last != "":
				m[last] += "," + part
			default:
				return nil, cli.Errorf("--%s: invalid %q (keys: %s)", flag, s, strings.Join(keys, ", "))
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func snTagged(c *cli.Ctx, r cli.Res, o M) (M, error) {
	if len(c.List("tag")) == 0 {
		return o, nil
	}
	id := cli.S(o["id"])
	if err := applyTags(c, r.Path+"/"+id, o, false); err != nil {
		return nil, err
	}
	return c.GetRes(r, id)
}

func snPools(c *cli.Ctx) ([]any, error) {
	specs, err := snSpecs(c, "allocation-pool", "start", "end")
	out := []any{}
	for _, s := range specs {
		if s["start"] == "" || s["end"] == "" {
			return nil, cli.Errorf("--allocation-pool needs start=<ip>,end=<ip>")
		}
		out = append(out, M{"start": s["start"], "end": s["end"]})
	}
	return out, err
}

func snRoutes(c *cli.Ctx, flag string) ([]any, error) {
	specs, err := snSpecs(c, flag, "destination", "gateway")
	out := []any{}
	for _, s := range specs {
		if s["destination"] == "" || s["gateway"] == "" {
			return nil, cli.Errorf("--%s needs destination=<cidr>,gateway=<ip>", flag)
		}
		out = append(out, M{"destination": s["destination"], "nexthop": s["gateway"]})
	}
	return out, err
}

func snStrings(l []string) []any {
	out := make([]any, len(l))
	for i, s := range l {
		out[i] = s
	}
	return out
}

func subnetAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "dhcp", "no-dhcp", "enable_dhcp")
	setBool(c, attrs, "dns-publish-fixed-ip", "no-dns-publish-fixed-ip", "dns_publish_fixed_ip")
	if c.Has("network-segment") {
		id, err := c.FindID(resSegment, c.Str("network-segment"))
		if err != nil {
			return nil, err
		}
		attrs["segment_id"] = id
	}
	switch g := c.Str("gateway"); strings.ToLower(g) {
	case "auto", "":
	case "none":
		attrs["gateway_ip"] = nil
	default:
		attrs["gateway_ip"] = g
	}
	if c.Has("allocation-pool") {
		p, err := snPools(c)
		if err != nil {
			return nil, err
		}
		attrs["allocation_pools"] = p
	}
	if c.Has("host-route") {
		r, err := snRoutes(c, "host-route")
		if err != nil {
			return nil, err
		}
		attrs["host_routes"] = r
	}
	if c.Has("dns-nameserver") {
		attrs["dns_nameservers"] = snStrings(c.List("dns-nameserver"))
	}
	if c.Has("service-type") {
		attrs["service_types"] = snStrings(c.List("service-type"))
	}
	return attrs, nil
}

func subnetCreate(c *cli.Ctx) error {
	attrs, err := subnetAttrs(c)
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
	switch {
	case c.Has("subnet-pool"):
		if attrs["subnetpool_id"], err = c.FindID(resSubnetPool, c.Str("subnet-pool")); err != nil {
			return err
		}
	case c.Bool("use-prefix-delegation"):
		attrs["subnetpool_id"] = "prefix_delegation"
	case c.Bool("use-default-subnet-pool"):
		attrs["use_default_subnet_pool"] = true
	}
	if c.Has("ip-version") || attrs["subnetpool_id"] == nil {
		attrs["ip_version"] = 4
		if c.Str("ip-version") == "6" {
			attrs["ip_version"] = 6
		}
	}
	setStr(c, attrs, "subnet-range", "cidr")
	setInt(c, attrs, "prefix-length", "prefixlen")
	setStr(c, attrs, "ipv6-ra-mode", "ipv6_ra_mode")
	setStr(c, attrs, "ipv6-address-mode", "ipv6_address_mode")
	o, err := create(c, resSubnet, attrs)
	if err != nil {
		return err
	}
	if o, err = snTagged(c, resSubnet, o); err != nil {
		return err
	}
	return c.PrintObj(o)
}

func subnetList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Network", "network_id", "Subnet", "cidr")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Project", "project_id", "DHCP", "enable_dhcp", "Name Servers", "dns_nameservers",
			"Allocation Pools", "allocation_pools", "Host Routes", "host_routes", "IP Version", "ip_version",
			"Gateway", "gateway_ip", "Service Types", "service_types", "Tags", "tags")...)
	}
	q := url.Values{}
	for flag, key := range map[string]string{"name": "name", "ip-version": "ip_version", "gateway": "gateway_ip", "subnet-range": "cidr"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	boolQuery(c, q, "dhcp", "no-dhcp", "enable_dhcp")
	for _, s := range c.List("service-type") {
		q.Add("service_types", s)
	}
	for flag, r := range map[string]cli.Res{"network": resNetwork, "subnet-pool": resSubnetPool} {
		if v := c.Str(flag); v != "" {
			id, err := c.FindID(r, v)
			if err != nil {
				return err
			}
			q.Set(r.Key+"_id", id)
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
	items, err := c.GetAll(svc, "/subnets", "subnets", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func subnetSet(c *cli.Ctx) error {
	if strings.EqualFold(c.Str("gateway"), "auto") {
		return cli.Errorf("--gateway auto is only valid for subnet create")
	}
	attrs, err := subnetAttrs(c)
	if err != nil {
		return err
	}
	setBool(c, attrs, "leak-routes", "no-leak-routes", "leak_routes")
	appendTo := map[string]string{"dns_nameservers": "no-dns-nameservers", "host_routes": "no-host-route",
		"allocation_pools": "no-allocation-pool", "service_types": ""}
	var o M
	need := c.Has("tag") || c.Has("no-tag")
	for key, no := range appendTo {
		_, set := attrs[key]
		need = need || (set && (no == "" || !c.Bool(no)))
	}
	var id string
	if need {
		if o, err = c.Find(resSubnet, c.Arg("subnet")); err != nil {
			return err
		}
		id = cli.S(o["id"])
	} else if id, err = c.FindID(resSubnet, c.Arg("subnet")); err != nil {
		return err
	}
	for key, no := range appendTo {
		v, set := attrs[key]
		switch {
		case set && (no == "" || !c.Bool(no)):
			cur, _ := o[key].([]any)
			attrs[key] = append(cur, v.([]any)...)
		case !set && no != "" && c.Bool(no):
			attrs[key] = []any{}
		}
	}
	if len(attrs) > 0 {
		if _, err := update(c, resSubnet, id, attrs); err != nil {
			return err
		}
	}
	if o == nil {
		return nil
	}
	return applyTags(c, resSubnet.Path+"/"+id, o, false)
}

func subnetUnset(c *cli.Ctx) error {
	o, err := c.Find(resSubnet, c.Arg("subnet"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	attrs := M{}
	if c.Bool("gateway") {
		attrs["gateway_ip"] = nil
	}
	pools, err := snPools(c)
	if err != nil {
		return err
	}
	routes, err := snRoutes(c, "host-route")
	if err != nil {
		return err
	}
	for _, x := range []struct {
		key, what string
		items     []any
	}{
		{"allocation_pools", "allocation pool", pools},
		{"host_routes", "host route", routes},
		{"dns_nameservers", "DNS server", snStrings(c.List("dns-nameserver"))},
		{"service_types", "service type", snStrings(c.List("service-type"))},
	} {
		if len(x.items) == 0 {
			continue
		}
		l, err := snRemove(o[x.key], x.items)
		if err != nil {
			return cli.Errorf("subnet has no %s %s", x.what, err)
		}
		attrs[x.key] = l
	}
	if len(attrs) > 0 {
		if _, err := update(c, resSubnet, id, attrs); err != nil {
			return err
		}
	}
	return applyTags(c, resSubnet.Path+"/"+id, o, true)
}

// snRemove removes items from the cur list; a map item matches an entry
// having the same values for all its keys.
func snRemove(cur any, items []any) ([]any, error) {
	out, _ := cur.([]any)
	out = append([]any{}, out...)
	for _, it := range items {
		idx := -1
		for i, x := range out {
			if snMatch(x, it) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, cli.Errorf("%s", snHuman(it))
		}
		out = append(out[:idx], out[idx+1:]...)
	}
	return out, nil
}

func snMatch(x, it any) bool {
	m, ok := it.(M)
	if !ok {
		return cli.S(x) == cli.S(it)
	}
	xm, ok := x.(M)
	if !ok {
		return false
	}
	for k, v := range m {
		if cli.S(xm[k]) != cli.S(v) {
			return false
		}
	}
	return true
}

func snHuman(v any) string {
	m, ok := v.(M)
	if !ok {
		return cli.S(v)
	}
	parts := make([]string, 0, len(m))
	for k, x := range m {
		parts = append(parts, k+"="+cli.S(x))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}
