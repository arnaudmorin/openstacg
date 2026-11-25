package network

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resSegRange = res("/network_segment_ranges", "network_segment_range", "network_segment_ranges", "network segment range")
	resTrunk    = res("/trunks", "trunk", "trunks", "trunk")
)

func init() {
	pfArg := cli.Pos("floating_ip", "Floating IP the port forwarding belongs to (IP address or ID)")
	pfIDArg := cli.Pos("port_forwarding_id", "Port forwarding (ID)")
	pfFlags := []cli.Flag{
		cli.Str("port", "Internal port (name or ID)"),
		cli.Str("internal-ip-address", "Fixed IPv4 address of the internal port"),
		cli.Str("internal-protocol-port", "Internal protocol port number or range (<first>:<last>)"),
		cli.Str("external-protocol-port", "Floating IP protocol port number or range (<first>:<last>)"),
		cli.Str("protocol", "IP protocol, e.g. tcp, udp"),
		cli.Str("description", "Port forwarding description"),
	}
	subportFlag := cli.List("subport", "Subport to add: port=<name or ID>,segmentation-type=<type>,segmentation-id=<ID> (repeatable)").Meta("<spec>")
	poolFlags := []cli.Flag{
		cli.List("pool-prefix", "Subnet pool prefix in CIDR notation (repeatable)").Meta("<cidr>"),
		cli.Int("default-prefix-length", "Default prefix length"),
		cli.Int("min-prefix-length", "Minimum prefix length"),
		cli.Int("max-prefix-length", "Maximum prefix length"),
		cli.Str("address-scope", "Address scope (name or ID)"),
		cli.Bool("default", "Use as the default subnet pool"),
		cli.Bool("no-default", "Do not use as the default subnet pool"),
		cli.Str("description", "Subnet pool description"),
		cli.Int("default-quota", "Default per-project quota, in number of IP addresses"),
	}

	cli.Register("network",
		cli.Cmd{
			Name: "floating ip port forwarding create", Help: "Create a floating IP port forwarding", Out: cli.OutShow,
			Args:  []cli.Arg{pfArg},
			Flags: m3Req(pfFlags, "port", "internal-ip-address", "internal-protocol-port", "external-protocol-port", "protocol"),
			Run: func(c *cli.Ctx) error {
				path, attrs, err := m3PFAttrs(c)
				if err != nil {
					return err
				}
				m, err := c.Post(svc, path, M{"port_forwarding": attrs})
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "port_forwarding"))
			},
		},
		cli.Cmd{
			Name: "floating ip port forwarding delete", Help: "Delete floating IP port forwardings",
			Args: []cli.Arg{pfArg, cli.PosMany("port_forwarding_id", "Port forwarding (ID)")},
			Run: func(c *cli.Ctx) error {
				path, err := m3PFPath(c)
				if err != nil {
					return err
				}
				return c.Each(c.Args("port_forwarding_id"), "port forwarding", func(id string) error {
					return c.Delete(svc, path+"/"+url.PathEscape(id))
				})
			},
		},
		cli.Cmd{
			Name: "floating ip port forwarding list", Help: "List floating IP port forwardings", Out: cli.OutList,
			Args: []cli.Arg{pfArg},
			Flags: []cli.Flag{
				cli.Str("port", "Filter by internal port (name or ID)"),
				cli.Str("external-protocol-port", "Filter by floating IP protocol port number or range"),
				cli.Str("protocol", "Filter by protocol"),
			},
			Run: m3PFList,
		},
		cli.Cmd{
			Name: "floating ip port forwarding set", Help: "Set floating IP port forwarding properties",
			Args: []cli.Arg{pfArg, pfIDArg}, Flags: pfFlags,
			Run: func(c *cli.Ctx) error {
				path, attrs, err := m3PFAttrs(c)
				if err != nil || len(attrs) == 0 {
					return err
				}
				_, err = c.Put(svc, path+"/"+url.PathEscape(c.Arg("port_forwarding_id")), M{"port_forwarding": attrs})
				return err
			},
		},
		cli.Cmd{
			Name: "floating ip port forwarding show", Help: "Show floating IP port forwarding details", Out: cli.OutShow,
			Args: []cli.Arg{pfArg, pfIDArg},
			Run: func(c *cli.Ctx) error {
				path, err := m3PFPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, path+"/"+url.PathEscape(c.Arg("port_forwarding_id")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "port_forwarding"))
			},
		},

		cli.Cmd{
			Name: "network segment create", Help: "Create a network segment", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Segment name")},
			Flags: []cli.Flag{
				cli.Str("description", "Segment description"),
				cli.Str("physical-network", "Physical network name"),
				cli.Int("segment", "Segment identifier (VLAN ID, tunnel ID)"),
				cli.Str("network", "Network the segment belongs to (name or ID)").Req(),
				cli.Str("network-type", "Network type").Req().OneOf("flat", "geneve", "gre", "local", "vlan", "vxlan"),
			},
			Run: func(c *cli.Ctx) error {
				nid, err := c.FindID(resNetwork, c.Str("network"))
				if err != nil {
					return err
				}
				attrs := M{"name": c.Arg("name"), "network_id": nid, "network_type": c.Str("network-type")}
				setStr(c, attrs, "description", "description")
				setStr(c, attrs, "physical-network", "physical_network")
				setInt(c, attrs, "segment", "segmentation_id")
				return qosCreate(c, resSegment, attrs)
			},
		},
		cli.Cmd{Name: "network segment delete", Help: "Delete network segments", Args: []cli.Arg{cli.PosMany("network_segment", "Segment (name or ID)")}, Run: del(resSegment, "network_segment")},
		cli.Cmd{
			Name: "network segment list", Help: "List network segments", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("network", "List segments of this network (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if n := c.Str("network"); n != "" {
					id, err := c.FindID(resNetwork, n)
					if err != nil {
						return err
					}
					q.Set("network_id", id)
				}
				cols := cli.Cols("ID", "id", "Name", "name", "Network", "network_id", "Network Type", "network_type", "Segment", "segmentation_id")
				if c.Bool("long") {
					cols = append(cols, cli.Cols("Physical Network", "physical_network")...)
				}
				return qosList(c, resSegment, q, cols)
			},
		},
		cli.Cmd{
			Name: "network segment set", Help: "Set network segment properties",
			Args:  []cli.Arg{cli.Pos("network_segment", "Segment (name or ID)")},
			Flags: []cli.Flag{cli.Str("name", "New name"), cli.Str("description", "Segment description")},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				return qosSet(c, resSegment, c.Arg("network_segment"), attrs)
			},
		},
		cli.Cmd{Name: "network segment show", Help: "Show network segment details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("network_segment", "Segment (name or ID)")}, Run: show(resSegment, "network_segment")},

		cli.Cmd{
			Name: "network segment range create", Help: "Create a network segment range", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Segment range name")},
			Flags: join([]cli.Flag{
				cli.Bool("private", "Assign the range to a project"),
				cli.Bool("shared", "Share the range with all projects (default)"),
				cli.Str("network-type", "Network type").Req().OneOf("geneve", "gre", "vlan", "vxlan"),
				cli.Str("physical-network", "Physical network name (vlan only)"),
				cli.Int("minimum", "Minimum segment identifier").Req(),
				cli.Int("maximum", "Maximum segment identifier").Req(),
			}, projectFlags),
			Excl: [][]string{{"private", "shared"}},
			Run:  m3RangeCreate,
		},
		cli.Cmd{Name: "network segment range delete", Help: "Delete network segment ranges", Args: []cli.Arg{cli.PosMany("network_segment_range", "Segment range (name or ID)")}, Run: del(resSegRange, "network_segment_range")},
		cli.Cmd{
			Name: "network segment range list", Help: "List network segment ranges", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Bool("used", "List ranges having segments in use"),
				cli.Bool("unused", "List ranges having no segment in use"),
				cli.Bool("available", "List ranges having available segments"),
				cli.Bool("unavailable", "List ranges without available segments"),
			},
			Excl: [][]string{{"used", "unused"}, {"available", "unavailable"}},
			Run:  m3RangeList,
		},
		cli.Cmd{
			Name: "network segment range set", Help: "Set network segment range properties",
			Args: []cli.Arg{cli.Pos("network_segment_range", "Segment range (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Int("minimum", "Minimum segment identifier"),
				cli.Int("maximum", "Maximum segment identifier"),
			},
			Run: func(c *cli.Ctx) error {
				if c.Has("minimum") != c.Has("maximum") {
					return cli.Errorf("--minimum and --maximum must be given together")
				}
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setInt(c, attrs, "minimum", "minimum")
				setInt(c, attrs, "maximum", "maximum")
				return qosSet(c, resSegRange, c.Arg("network_segment_range"), attrs)
			},
		},
		cli.Cmd{
			Name: "network segment range show", Help: "Show network segment range details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("network_segment_range", "Segment range (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Find(resSegRange, c.Arg("network_segment_range"))
				if err != nil {
					return err
				}
				return c.PrintObj(m3RangeFmt(o))
			},
		},

		cli.Cmd{
			Name: "network service provider list", Help: "List service providers", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/service-providers", "service_providers", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Service Type", "service_type", "Name", "name", "Default", "default"))
			},
		},

		cli.Cmd{
			Name: "network trunk create", Help: "Create a network trunk", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Trunk name")},
			Flags: join([]cli.Flag{
				cli.Str("description", "Trunk description"),
				cli.Str("parent-port", "Parent port (name or ID)").Req(),
				subportFlag,
				cli.Bool("enable", "Enable the trunk (default)"),
				cli.Bool("disable", "Disable the trunk"),
			}, projectFlags),
			Excl: [][]string{{"enable", "disable"}},
			Run:  m3TrunkCreate,
		},
		cli.Cmd{Name: "network trunk delete", Help: "Delete network trunks", Args: []cli.Arg{cli.PosMany("trunk", "Trunk (name or ID)")}, Run: del(resTrunk, "trunk")},
		cli.Cmd{
			Name: "network trunk list", Help: "List network trunks", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("long", "List more fields")},
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("ID", "id", "Name", "name", "Parent Port", "port_id", "Description", "description")
				if c.Bool("long") {
					cols = append(cols, cli.Cols("Status", "status", "State", "admin_state_up", "Created At", "created_at", "Updated At", "updated_at")...)
					cols[5].Fmt = adminState
				}
				return qosList(c, resTrunk, url.Values{}, cols)
			},
		},
		cli.Cmd{
			Name: "network trunk set", Help: "Set network trunk properties",
			Args: []cli.Arg{cli.Pos("trunk", "Trunk (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "Trunk description"),
				subportFlag,
				cli.Bool("enable", "Enable the trunk"),
				cli.Bool("disable", "Disable the trunk"),
			},
			Excl: [][]string{{"enable", "disable"}},
			Run:  m3TrunkSet,
		},
		cli.Cmd{Name: "network trunk show", Help: "Show network trunk details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("trunk", "Trunk (name or ID)")}, Run: show(resTrunk, "trunk")},
		cli.Cmd{
			Name: "network trunk unset", Help: "Remove subports from a network trunk",
			Args:  []cli.Arg{cli.Pos("trunk", "Trunk (name or ID)")},
			Flags: []cli.Flag{cli.List("subport", "Subport to remove (port name or ID, repeatable)").Req()},
			Run: func(c *cli.Ctx) error {
				var subs []any
				for _, p := range c.List("subport") {
					id, err := c.FindID(resPort, p)
					if err != nil {
						return err
					}
					subs = append(subs, M{"port_id": id})
				}
				tid, err := c.FindID(resTrunk, c.Arg("trunk"))
				if err != nil {
					return err
				}
				_, err = c.Put(svc, "/trunks/"+tid+"/remove_subports", M{"sub_ports": subs})
				return err
			},
		},
		cli.Cmd{
			Name: "network subport list", Help: "List the subports of a network trunk", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("trunk", "Trunk (name or ID)").Req()},
			Run: func(c *cli.Ctx) error {
				tid, err := c.FindID(resTrunk, c.Str("trunk"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/trunks/"+tid+"/get_subports", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["sub_ports"]), cli.Cols("Port", "port_id", "Segmentation Type", "segmentation_type", "Segmentation ID", "segmentation_id"))
			},
		},

		cli.Cmd{
			Name: "subnet pool create", Help: "Create a subnet pool", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Subnet pool name")},
			Flags: join(m3Req(poolFlags, "pool-prefix"), []cli.Flag{
				cli.Bool("share", "Share the subnet pool between projects"),
				cli.Bool("no-share", "Do not share the subnet pool between projects"),
			}, projectFlags, tagSetFlags("subnet pool")),
			Excl: [][]string{{"default", "no-default"}, {"share", "no-share"}, {"tag", "no-tag"}},
			Run:  m3PoolCreate,
		},
		cli.Cmd{Name: "subnet pool delete", Help: "Delete subnet pools", Args: []cli.Arg{cli.PosMany("subnet_pool", "Subnet pool (name or ID)")}, Run: del(resSubnetPool, "subnet_pool")},
		cli.Cmd{
			Name: "subnet pool list", Help: "List subnet pools", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Bool("share", "List shared subnet pools"),
				cli.Bool("no-share", "List non-shared subnet pools"),
				cli.Bool("default", "List default subnet pools"),
				cli.Bool("no-default", "List non-default subnet pools"),
				cli.Str("name", "Filter by name"),
				cli.Str("address-scope", "Filter by address scope (name or ID)"),
			}, projectFlags, tagFilterFlags("subnet pool")),
			Excl: [][]string{{"share", "no-share"}, {"default", "no-default"}},
			Run:  m3PoolList,
		},
		cli.Cmd{
			Name: "subnet pool set", Help: "Set subnet pool properties",
			Args: []cli.Arg{cli.Pos("subnet_pool", "Subnet pool (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("name", "New name"),
				cli.Bool("no-address-scope", "Remove the address scope"),
			}, poolFlags, tagSetFlags("subnet pool")),
			Excl: [][]string{{"address-scope", "no-address-scope"}, {"default", "no-default"}},
			Run:  m3PoolSet,
		},
		cli.Cmd{Name: "subnet pool show", Help: "Show subnet pool details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("subnet_pool", "Subnet pool (name or ID)")}, Run: show(resSubnetPool, "subnet_pool")},
		cli.Cmd{
			Name: "subnet pool unset", Help: "Unset subnet pool properties",
			Args:  []cli.Arg{cli.Pos("subnet_pool", "Subnet pool (name or ID)")},
			Flags: join([]cli.Flag{cli.List("pool-prefix", "Prefix to remove from the subnet pool (repeatable)").Meta("<cidr>")}, tagUnsetFlags("subnet pool")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run: func(c *cli.Ctx) error {
				var o M
				var err error
				if c.Has("tag") || c.Has("all-tag") {
					o, err = c.Find(resSubnetPool, c.Arg("subnet_pool"))
				} else {
					var id string
					id, err = c.FindID(resSubnetPool, c.Arg("subnet_pool"))
					o = M{"id": id}
				}
				if err != nil {
					return err
				}
				id := cli.S(o["id"])
				if p := c.List("pool-prefix"); p != nil {
					if _, err := c.Put(svc, "/subnetpools/"+id+"/remove_prefixes", M{"prefixes": p}); err != nil {
						return err
					}
				}
				return applyTags(c, "/subnetpools/"+id, o, true)
			},
		},
	)
}

func m3Req(flags []cli.Flag, names ...string) []cli.Flag {
	out := append([]cli.Flag{}, flags...)
	for i, f := range out {
		for _, n := range names {
			if f.Name == n {
				out[i] = f.Req()
			}
		}
	}
	return out
}

func m3PFPath(c *cli.Ctx) (string, error) {
	id, err := c.FindID(resFloatingIP, c.Arg("floating_ip"))
	if err != nil {
		return "", err
	}
	return "/floatingips/" + id + "/port_forwardings", nil
}

func m3PortRange(flag, s string) (first, last int, err error) {
	a, b, isRange := strings.Cut(s, ":")
	if first, err = strconv.Atoi(a); err == nil && isRange {
		last, err = strconv.Atoi(b)
	} else {
		last = first
	}
	switch {
	case err != nil:
		return 0, 0, cli.Errorf("--%s: invalid port or range %q", flag, s)
	case first < 1 || last > 65535:
		return 0, 0, cli.Errorf("--%s: ports must be within 1-65535", flag)
	case last < first:
		return 0, 0, cli.Errorf("--%s: the last port must be greater or equal to the first", flag)
	}
	return first, last, nil
}

func m3PFAttrs(c *cli.Ctx) (string, M, error) {
	attrs := M{}
	sizes := map[string]int{}
	for _, side := range []string{"internal", "external"} {
		flag := side + "-protocol-port"
		if !c.Has(flag) {
			continue
		}
		v := c.Str(flag)
		first, last, err := m3PortRange(flag, v)
		if err != nil {
			return "", nil, err
		}
		sizes[side] = last - first
		if strings.Contains(v, ":") {
			attrs[side+"_port_range"] = v
		} else {
			attrs[side+"_port"] = first
		}
	}
	if n, ok := sizes["internal"]; ok && n != 0 && c.Has("external-protocol-port") && n != sizes["external"] {
		return "", nil, cli.Errorf("internal and external port ranges must be 1:N or N:N")
	}
	if p := c.Str("port"); p != "" {
		id, err := c.FindID(resPort, p)
		if err != nil {
			return "", nil, err
		}
		attrs["internal_port_id"] = id
	}
	setStr(c, attrs, "internal-ip-address", "internal_ip_address")
	setStr(c, attrs, "protocol", "protocol")
	setStr(c, attrs, "description", "description")
	path, err := m3PFPath(c)
	return path, attrs, err
}

func m3PFList(c *cli.Ctx) error {
	q := url.Values{}
	if p := c.Str("port"); p != "" {
		id, err := c.FindID(resPort, p)
		if err != nil {
			return err
		}
		q.Set("internal_port_id", id)
	}
	if v := c.Str("external-protocol-port"); v != "" {
		first, _, err := m3PortRange("external-protocol-port", v)
		if err != nil {
			return err
		}
		if strings.Contains(v, ":") {
			q.Set("external_port_range", v)
		} else {
			q.Set("external_port", strconv.Itoa(first))
		}
	}
	if v := c.Str("protocol"); v != "" {
		q.Set("protocol", v)
	}
	path, err := m3PFPath(c)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Internal Port ID", "internal_port_id", "Internal IP Address", "internal_ip_address",
		"Internal Port", "internal_port", "Internal Port Range", "internal_port_range", "External Port", "external_port",
		"External Port Range", "external_port_range", "Protocol", "protocol", "Description", "description")
	fields(q, cols)
	items, err := c.GetAll(svc, path, "port_forwardings", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func m3RangeCreate(c *cli.Ctx) error {
	if c.Has("project") && !c.Bool("private") {
		return cli.Errorf("--project is only allowed with --private")
	}
	if c.Has("physical-network") && c.Str("network-type") != "vlan" {
		return cli.Errorf("--physical-network is only allowed with --network-type vlan")
	}
	attrs := M{"name": c.Arg("name"), "shared": !c.Bool("private"), "network_type": c.Str("network-type"),
		"minimum": c.Int("minimum"), "maximum": c.Int("maximum")}
	setStr(c, attrs, "physical-network", "physical_network")
	if c.Bool("private") && !c.Has("project") {
		s, err := c.Session()
		if err != nil {
			return err
		}
		attrs["project_id"] = s.ProjectID()
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		attrs["project_id"] = id
	}
	o, err := create(c, resSegRange, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(m3RangeFmt(o))
}

func m3RangeList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Default", "default", "Shared", "shared", "Project ID", "project_id",
		"Network Type", "network_type", "Physical Network", "physical_network", "Minimum ID", "minimum", "Maximum ID", "maximum")
	long := c.Bool("long") || c.Bool("used") || c.Bool("unused") || c.Bool("available") || c.Bool("unavailable")
	q := url.Values{}
	if long {
		cols = append(cols, cli.Cols("Used", "used", "Available", "available")...)
	}
	fields(q, cols)
	items, err := c.GetAll(svc, resSegRange.Path, resSegRange.ListKey, q)
	if err != nil {
		return err
	}
	var out []M
	for _, o := range items {
		avail, used := cli.Truthy(o["available"]), cli.Truthy(o["used"])
		if (c.Bool("available") && !avail) || (c.Bool("unavailable") && avail) || (c.Bool("used") && !used) || (c.Bool("unused") && used) {
			continue
		}
		if long {
			o = m3RangeFmt(o)
		}
		out = append(out, o)
	}
	return c.PrintList(out, cols)
}

// m3RangeFmt condenses "available" (list of IDs) and "used" ({ID: project})
// into ranges like "100-199".
func m3RangeFmt(o M) M {
	if a, ok := o["available"].([]any); ok {
		o["available"] = m3Ranges(a)
	}
	if u, ok := o["used"].(M); ok {
		byProject := map[string][]any{}
		for id, p := range u {
			byProject[cli.S(p)] = append(byProject[cli.S(p)], id)
		}
		used := M{}
		for p, ids := range byProject {
			used[p] = m3Ranges(ids)
		}
		o["used"] = used
	}
	return o
}

func m3Ranges(ids []any) []string {
	ns := make([]int, 0, len(ids))
	for _, x := range ids {
		if n, err := strconv.Atoi(cli.S(x)); err == nil {
			ns = append(ns, n)
		}
	}
	sort.Ints(ns)
	out := []string{}
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		if i == j {
			out = append(out, strconv.Itoa(ns[i]))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		}
		i = j + 1
	}
	return out
}

func m3Subports(c *cli.Ctx) ([]any, error) {
	var out []any
	for _, spec := range c.List("subport") {
		sp := M{}
		for _, kv := range strings.Split(spec, ",") {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "port":
				id, err := c.FindID(resPort, v)
				if err != nil {
					return nil, err
				}
				sp["port_id"] = id
			case "segmentation-type":
				sp["segmentation_type"] = v
			case "segmentation-id":
				n, err := strconv.Atoi(v)
				if err != nil {
					return nil, cli.Errorf("segmentation-id %q is not an integer", v)
				}
				sp["segmentation_id"] = n
			default:
				return nil, cli.Errorf("--subport: unknown key %q (expected port, segmentation-type, segmentation-id)", k)
			}
		}
		if sp["port_id"] == nil {
			return nil, cli.Errorf("--subport: port is required")
		}
		out = append(out, sp)
	}
	return out, nil
}

func m3TrunkAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "enable", "disable", "admin_state_up")
	return attrs
}

func m3TrunkCreate(c *cli.Ctx) error {
	pid, err := c.FindID(resPort, c.Str("parent-port"))
	if err != nil {
		return err
	}
	subs, err := m3Subports(c)
	if err != nil {
		return err
	}
	attrs := m3TrunkAttrs(c)
	attrs["name"], attrs["port_id"] = c.Arg("name"), pid
	if subs != nil {
		attrs["sub_ports"] = subs
	}
	return qosCreate(c, resTrunk, attrs)
}

func m3TrunkSet(c *cli.Ctx) error {
	subs, err := m3Subports(c)
	if err != nil {
		return err
	}
	id, err := c.FindID(resTrunk, c.Arg("trunk"))
	if err != nil {
		return err
	}
	if attrs := m3TrunkAttrs(c); len(attrs) > 0 {
		if _, err := update(c, resTrunk, id, attrs); err != nil {
			return err
		}
	}
	if subs != nil {
		_, err = c.Put(svc, "/trunks/"+id+"/add_subports", M{"sub_ports": subs})
	}
	return err
}

func m3PoolAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setInt(c, attrs, "default-prefix-length", "default_prefixlen")
	setInt(c, attrs, "min-prefix-length", "min_prefixlen")
	setInt(c, attrs, "max-prefix-length", "max_prefixlen")
	setInt(c, attrs, "default-quota", "default_quota")
	setBool(c, attrs, "default", "no-default", "is_default")
	setBool(c, attrs, "share", "no-share", "shared")
	if v := c.Str("address-scope"); v != "" {
		id, err := c.FindID(resAddrScope, v)
		if err != nil {
			return nil, err
		}
		attrs["address_scope_id"] = id
	}
	if c.Bool("no-address-scope") {
		attrs["address_scope_id"] = nil
	}
	return attrs, nil
}

func m3PoolCreate(c *cli.Ctx) error {
	attrs, err := m3PoolAttrs(c)
	if err != nil {
		return err
	}
	attrs["name"], attrs["prefixes"] = c.Arg("name"), c.List("pool-prefix")
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resSubnetPool, attrs)
	if err != nil {
		return err
	}
	if tags := c.List("tag"); len(tags) > 0 {
		if err := applyTags(c, "/subnetpools/"+cli.S(o["id"]), o, false); err != nil {
			return err
		}
		tags = slices.Clone(tags)
		slices.Sort(tags)
		o["tags"] = slices.Compact(tags)
	}
	return c.PrintObj(o)
}

func m3PoolList(c *cli.Ctx) error {
	q := url.Values{}
	boolQuery(c, q, "share", "no-share", "shared")
	boolQuery(c, q, "default", "no-default", "is_default")
	if v := c.Str("name"); v != "" {
		q.Set("name", v)
	}
	if v := c.Str("address-scope"); v != "" {
		id, err := c.FindID(resAddrScope, v)
		if err != nil {
			return err
		}
		q.Set("address_scope_id", id)
	}
	tagFilters(c, q)
	cols := cli.Cols("ID", "id", "Name", "name", "Prefixes", "prefixes")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Default Prefix Length", "default_prefixlen", "Address Scope", "address_scope_id",
			"Default Subnet Pool", "is_default", "Shared", "shared", "Tags", "tags")...)
	}
	return qosList(c, resSubnetPool, q, cols)
}

func m3PoolSet(c *cli.Ctx) error {
	attrs, err := m3PoolAttrs(c)
	if err != nil {
		return err
	}
	tags := c.Has("tag") || c.Has("no-tag")
	var o M
	if tags {
		o, err = c.Find(resSubnetPool, c.Arg("subnet_pool"))
	} else if len(attrs) > 0 || c.Has("pool-prefix") {
		var id string
		id, err = c.FindID(resSubnetPool, c.Arg("subnet_pool"))
		o = M{"id": id}
	}
	if err != nil || o == nil {
		return err
	}
	id := cli.S(o["id"])
	if len(attrs) > 0 {
		if _, err := update(c, resSubnetPool, id, attrs); err != nil {
			return err
		}
	}
	if p := c.List("pool-prefix"); p != nil {
		if _, err := c.Put(svc, "/subnetpools/"+id+"/add_prefixes", M{"prefixes": p}); err != nil {
			return err
		}
	}
	if tags {
		return applyTags(c, "/subnetpools/"+id, o, false)
	}
	return nil
}
