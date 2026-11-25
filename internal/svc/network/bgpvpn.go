package network

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var resBGPVPN = res("/bgpvpn/bgpvpns", "bgpvpn", "bgpvpns", "BGP VPN")

var bgpvpnLists = [][2]string{{"route-target", "route_targets"}, {"import-target", "import_targets"}, {"export-target", "export_targets"},
	{"route-distinguisher", "route_distinguishers"}}

func init() {
	common := []gf{
		{flag: "name", key: "name", help: "BGP VPN name", mode: gCU},
		{flag: "vni", key: "vni", help: "VXLAN network identifier used when a VXLAN encapsulation is used", kind: gInt, mode: gCU},
		{flag: "local-pref", key: "local_pref", help: "Default BGP LOCAL_PREF of the route advertisements to this BGP VPN", kind: gInt, mode: gCU},
	}
	for _, l := range bgpvpnLists {
		common = append(common, gf{flag: l[0], key: l[1], help: strCap(strings.ReplaceAll(l[0], "-", " ")) + " (repeatable)", kind: gList, mode: gC})
	}
	var setFlags []cli.Flag
	for _, l := range bgpvpnLists {
		setFlags = append(setFlags, cli.List(l[0], "Add to the "+strings.ReplaceAll(l[0], "-", " ")+"s (repeatable)"), cli.Bool("no-"+l[0], "Empty the "+strings.ReplaceAll(l[0], "-", " ")+"s"))
	}
	vpn := gspec{
		cmd: "bgpvpn", what: "BGP VPN", arg: "bgpvpn", r: resBGPVPN, project: true,
		fields:   append(common, gf{flag: "type", key: "type", help: "BGP VPN type (default: l3)", oneOf: []string{"l2", "l3"}, mode: gC}),
		setFlags: setFlags,
		preSet: func(c *cli.Ctx, o, attrs M) error {
			for _, l := range bgpvpnLists {
				if c.Has(l[0]) || c.Bool("no-"+l[0]) {
					attrs[l[1]] = bgpvpnMerge(o, l[1], c.List(l[0]), true, c.Bool("no-"+l[0]))
				}
			}
			return nil
		},
		extraList: []cli.Flag{cli.KV("property", "Filter on this attribute (repeatable)")},
		listQuery: bgpvpnProps,
		cols:      []string{"ID", "id", "Name", "name", "Type", "type", "Associated Networks", "networks", "Associated Routers", "routers", "Associated Ports", "ports"},
		long: []string{"Route Targets", "route_targets", "Import Targets", "import_targets", "Export Targets", "export_targets",
			"Route Distinguishers", "route_distinguishers", "VNI", "vni", "Local Pref", "local_pref", "Project", "project_id"},
	}
	var unsetFlags []cli.Flag
	for _, l := range bgpvpnLists {
		unsetFlags = append(unsetFlags, cli.List(l[0], "Remove from the "+strings.ReplaceAll(l[0], "-", " ")+"s (repeatable)"), cli.Bool("all-"+l[0], "Empty the "+strings.ReplaceAll(l[0], "-", " ")+"s"))
	}
	cmds := append(vpn.cmds(), cli.Cmd{
		Name: "bgpvpn unset", Help: "Unset BGP VPN properties", Args: []cli.Arg{cli.Pos("bgpvpn", "BGP VPN (name or ID)")}, Flags: unsetFlags,
		Run: func(c *cli.Ctx) error {
			o, err := c.Find(resBGPVPN, c.Arg("bgpvpn"))
			if err != nil {
				return err
			}
			attrs := M{}
			for _, l := range bgpvpnLists {
				if c.Has(l[0]) || c.Bool("all-"+l[0]) {
					attrs[l[1]] = bgpvpnMerge(o, l[1], c.List(l[0]), false, c.Bool("all-"+l[0]))
				}
			}
			if len(attrs) == 0 {
				return nil
			}
			_, err = update(c, resBGPVPN, cli.S(o["id"]), attrs)
			return err
		},
	})

	assoc := func(kind string, r cli.Res) gspec {
		return gspec{
			cmd: "bgpvpn " + kind + " association", what: kind + " association", arg: kind + "_association_id",
			r:      res("/"+kind+"_associations", kind+"_association", kind+"_associations", "BGP VPN "+kind+" association"),
			parent: &resBGPVPN, parentArg: "bgpvpn", parentLast: true, project: true,
			preCreate: func(c *cli.Ctx, attrs M) (err error) {
				attrs[kind+"_id"], err = c.FindID(r, c.Arg(kind))
				return err
			},
			extraList: []cli.Flag{cli.KV("property", "Filter on this attribute (repeatable)")},
			listQuery: bgpvpnProps,
			cols:      []string{"ID", "id", "Name", "name", strCap(kind) + " ID", kind + "_id"},
			long:      []string{"Project", "project_id"},
		}
	}
	net := assoc("network", resNetwork)
	rtr := assoc("router", resRouter)
	rtr.fields = append(rtr.fields, gf{flag: "advertise_extra_routes", off: "no-advertise_extra_routes", key: "advertise_extra_routes",
		help: "Advertise the router extra routes to the BGP VPN", kind: gBool, mode: gCU})
	rtr.long = append(rtr.long, "Advertise extra routes", "advertise_extra_routes")
	port := assoc("port", resPort)
	port.fields = append(port.fields, gf{flag: "advertise-fixed-ips", off: "no-advertise-fixed-ips", key: "advertise_fixed_ips",
		help: "Advertise the port fixed IPs to the BGP VPN", kind: gBool, mode: gCU})
	routeFlags := []cli.Flag{
		cli.List("prefix-route", "Prefix route to add (repeatable)").Meta("prefix=<cidr>[,local_pref=<int>]"),
		cli.List("bgpvpn-route", "BGP VPN route to add (repeatable)").Meta("bgpvpn=<bgpvpn>[,local_pref=<int>]"),
	}
	port.preCreate = func(c *cli.Ctx, attrs M) (err error) {
		if attrs["port_id"], err = c.FindID(resPort, c.Arg("port")); err != nil {
			return err
		}
		if c.Has("prefix-route") || c.Has("bgpvpn-route") {
			attrs["routes"], err = bgpvpnRoutes(c, nil, true, false, false)
		}
		return err
	}
	port.setFlags = append(routeFlags, cli.Bool("no-prefix-route", "Remove all prefix routes"), cli.Bool("no-bgpvpn-route", "Remove all BGP VPN routes"))
	port.preSet = func(c *cli.Ctx, o, attrs M) (err error) {
		if c.Has("prefix-route") || c.Has("bgpvpn-route") || c.Bool("no-prefix-route") || c.Bool("no-bgpvpn-route") {
			attrs["routes"], err = bgpvpnRoutes(c, o, true, c.Bool("no-prefix-route"), c.Bool("no-bgpvpn-route"))
		}
		return err
	}
	port.long = append(port.long, "Advertise fixed IPs", "advertise_fixed_ips", "Routes", "routes")

	for _, s := range []gspec{net, rtr, port} {
		kind := s.r.Key[:len(s.r.Key)-len("_association")]
		for _, cmd := range s.cmds() {
			switch cmd.Name {
			case s.cmd + " create":
				cmd.Args = []cli.Arg{cli.Pos("bgpvpn", "BGP VPN (name or ID)"), cli.Pos(kind, strCap(kind)+" (name or ID)")}
				if kind == "port" {
					cmd.Flags = append(cmd.Flags, routeFlags...)
				}
			case s.cmd + " set":
				if kind == "network" {
					continue
				}
			}
			cmds = append(cmds, cmd)
		}
	}
	cmds = append(cmds, rtr.unset(gu{flag: "advertise_extra_routes", key: "advertise_extra_routes", val: false, help: "Stop advertising the router extra routes"}))
	cmds = append(cmds, cli.Cmd{
		Name: "bgpvpn port association unset", Help: "Unset BGP VPN port association properties",
		Args: []cli.Arg{cli.Pos("port_association_id", "Port association (ID)"), cli.Pos("bgpvpn", "BGP VPN (name or ID)")},
		Flags: []cli.Flag{
			cli.List("prefix-route", "Prefix route to remove (repeatable)").Meta("<cidr>"),
			cli.List("bgpvpn-route", "BGP VPN route to remove (repeatable)").Meta("<bgpvpn>"),
			cli.Bool("all-prefix-routes", "Remove all prefix routes"),
			cli.Bool("all-bgpvpn-routes", "Remove all BGP VPN routes"),
			cli.Bool("advertise-fixed-ips", "Stop advertising the port fixed IPs"),
		},
		Run: func(c *cli.Ctx) error {
			r, err := port.res(c)
			if err != nil {
				return err
			}
			o, err := c.Find(r, c.Arg("port_association_id"))
			if err != nil {
				return err
			}
			attrs := M{}
			if c.Bool("advertise-fixed-ips") {
				attrs["advertise_fixed_ips"] = false
			}
			if c.Has("prefix-route") || c.Has("bgpvpn-route") || c.Bool("all-prefix-routes") || c.Bool("all-bgpvpn-routes") {
				if attrs["routes"], err = bgpvpnRoutes(c, o, false, c.Bool("all-prefix-routes"), c.Bool("all-bgpvpn-routes")); err != nil {
					return err
				}
			}
			if len(attrs) == 0 {
				return nil
			}
			_, err = update(c, r, cli.S(o["id"]), attrs)
			return err
		},
	})
	cli.Register("network", cmds...)
}

func strCap(s string) string { return string(s[0]-32) + s[1:] }

func bgpvpnProps(c *cli.Ctx, q url.Values) error {
	for k, v := range c.KV("property") {
		q.Set(k, v)
	}
	return nil
}

func bgpvpnMerge(o M, key string, vals []string, add, clear bool) []any {
	var cur []any
	if !clear {
		cur, _ = o[key].([]any)
	}
	out := []any{}
	for _, x := range cur {
		if add || !gHas(gAny(vals), x) {
			out = append(out, x)
		}
	}
	if add {
		for _, v := range vals {
			if !gHas(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// bgpvpnRoutes builds the routes of a port association: add or remove the
// --prefix-route/--bgpvpn-route ones from o's routes (nil o: none).
func bgpvpnRoutes(c *cli.Ctx, o M, add, clearPrefix, clearVPN bool) ([]any, error) {
	type route struct{ typ, key, val string }
	var given []route
	var routes []any
	for _, x := range [][3]string{{"prefix-route", "prefix", "prefix"}, {"bgpvpn-route", "bgpvpn", "bgpvpn_id"}} {
		if !add {
			for _, v := range c.List(x[0]) {
				if x[1] == "bgpvpn" {
					id, err := c.FindID(resBGPVPN, v)
					if err != nil {
						return nil, err
					}
					v = id
				}
				given = append(given, route{x[1], x[2], v})
			}
			continue
		}
		specs, err := snSpecs(c, x[0], x[1], "local_pref")
		if err != nil {
			return nil, err
		}
		for _, s := range specs {
			if s[x[1]] == "" {
				return nil, cli.Errorf("--%s needs %s=", x[0], x[1])
			}
			r := M{"type": x[1], x[2]: s[x[1]]}
			if x[1] == "bgpvpn" {
				if r["bgpvpn_id"], err = c.FindID(resBGPVPN, s["bgpvpn"]); err != nil {
					return nil, err
				}
			}
			if lp := s["local_pref"]; lp != "" {
				n, err := strconv.Atoi(lp)
				if err != nil {
					return nil, cli.Errorf("--%s: local_pref must be an integer", x[0])
				}
				r["local_pref"] = n
			}
			given = append(given, route{x[1], x[2], cli.S(r[x[2]])})
			routes = append(routes, r)
		}
	}
	out := []any{}
	for _, r := range cli.Maps(o["routes"]) {
		typ := cli.S(r["type"])
		if (typ == "prefix" && clearPrefix) || (typ == "bgpvpn" && clearVPN) {
			continue
		}
		drop := false
		for _, g := range given {
			drop = drop || (g.typ == typ && cli.S(r[g.key]) == g.val)
		}
		if !drop {
			out = append(out, r)
		}
	}
	return append(out, routes...), nil
}
