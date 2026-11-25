package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var rtrFlavor = res("/flavors", "flavor", "flavors", "network flavor")

func init() {
	router := cli.Pos("router", "Router (name or ID)")
	gwFlags := []cli.Flag{
		cli.List("external-gateway", "External network used as gateway (name or ID, repeatable for multiple gateways)"),
		cli.List("fixed-ip", "Fixed IP on the external gateway (repeatable)").Meta("subnet=<subnet>,ip-address=<ip>"),
		cli.Bool("enable-snat", "Enable source NAT on the external gateway"),
		cli.Bool("disable-snat", "Disable source NAT on the external gateway"),
		cli.Bool("enable-ndp-proxy", "Enable IPv6 NDP proxy on the external gateway"),
		cli.Bool("disable-ndp-proxy", "Disable IPv6 NDP proxy on the external gateway"),
		cli.Str("qos-policy", "QoS policy for the gateway IPs (name or ID)"),
		cli.Bool("enable-default-route-bfd", "Enable BFD sessions for the default routes of the gateway ports"),
		cli.Bool("disable-default-route-bfd", "Disable BFD sessions for the default routes"),
		cli.Bool("enable-default-route-ecmp", "Add ECMP default routes when there are several gateway ports"),
		cli.Bool("disable-default-route-ecmp", "Add a default route for the first gateway port only"),
	}
	common := []cli.Flag{
		cli.Str("description", "Router description"),
		cli.Bool("enable", "Enable the router"),
		cli.Bool("disable", "Disable the router"),
		cli.Bool("distributed", "Distributed router"),
		cli.Bool("centralized", "Centralized router"),
		cli.Bool("ha", "Highly available router"),
		cli.Bool("no-ha", "Legacy (non HA) router"),
	}
	excl := [][]string{{"enable", "disable"}, {"distributed", "centralized"}, {"ha", "no-ha"}, {"enable-snat", "disable-snat"},
		{"enable-ndp-proxy", "disable-ndp-proxy"}, {"enable-default-route-bfd", "disable-default-route-bfd"},
		{"enable-default-route-ecmp", "disable-default-route-ecmp"}}
	iface := func(op, kind string) cli.Cmd {
		r, help := resPort, map[string]string{"add": "Add a port to a router", "remove": "Remove a port from a router"}[op]
		if kind == "subnet" {
			r, help = resSubnet, map[string]string{"add": "Add a subnet to a router", "remove": "Remove a subnet from a router"}[op]
		}
		var flags []cli.Flag
		if op == "add" {
			flags = []cli.Flag{cli.Bool("advertise-host", "Advertise the "+kind+" prefixes as host routes in the router EVPN VNI (EVPN routers only)")}
		}
		return cli.Cmd{
			Name: "router " + op + " " + kind, Help: help,
			Args:  []cli.Arg{router, cli.Pos(kind, kind+" (name or ID)")},
			Flags: flags,
			Run: func(c *cli.Ctx) error {
				rid, err := c.FindID(resRouter, c.Arg("router"))
				if err != nil {
					return err
				}
				id, err := c.FindID(r, c.Arg(kind))
				if err != nil {
					return err
				}
				body := M{kind + "_id": id}
				if c.Bool("advertise-host") {
					body["advertise_host"] = true
				}
				_, err = c.Put(svc, "/routers/"+rid+"/"+op+"_router_interface", body)
				return err
			},
		}
	}
	routes := func(op string) cli.Cmd {
		return cli.Cmd{
			Name: "router " + op + " route", Help: map[string]string{"add": "Add extra static routes to a router", "remove": "Remove extra static routes from a router"}[op], Out: cli.OutShow,
			Args:  []cli.Arg{router},
			Flags: []cli.Flag{cli.List("route", "Static route (repeatable)").Meta("destination=<cidr>,gateway=<ip>").Req()},
			Run: func(c *cli.Ctx) error {
				l, err := snRoutes(c, "route")
				if err != nil {
					return err
				}
				return rtrAction(c, op+"_extraroutes", M{"routes": l})
			},
		}
	}
	gateway := func(op string) cli.Cmd {
		return cli.Cmd{
			Name: "router " + op + " gateway", Help: map[string]string{"add": "Add a router gateway", "remove": "Remove a router gateway"}[op], Out: cli.OutShow,
			Args:  []cli.Arg{router, cli.Pos("network", "External network (name or ID)")},
			Flags: []cli.Flag{cli.List("fixed-ip", "Fixed IP on the external gateway (repeatable)").Meta("subnet=<subnet>,ip-address=<ip>")},
			Run: func(c *cli.Ctx) error {
				gws, err := rtrGateways(c, []string{c.Arg("network")})
				if err != nil {
					return err
				}
				return rtrAction(c, op+"_external_gateways", M{"external_gateways": gws})
			},
		}
	}

	cli.Register("network",
		iface("add", "port"), iface("add", "subnet"), iface("remove", "port"), iface("remove", "subnet"),
		routes("add"), routes("remove"), gateway("add"), gateway("remove"),
		cli.Cmd{
			Name: "router create", Help: "Create a router", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New router name")},
			Flags: join(common, gwFlags, []cli.Flag{
				cli.List("availability-zone-hint", "Availability zone hint (repeatable)"),
				cli.Str("flavor", "Router flavor (name or ID)"),
				cli.Str("flavor-id", "Deprecated alias of --flavor"),
				cli.Int("evpn-vni", "Associate the router with the EVPN of this VNI"),
				cli.Bool("auto-evpn-vni", "Associate the router with an EVPN using an automatically allocated VNI"),
			}, projectFlags, tagSetFlags("router")),
			Excl: append(excl, []string{"evpn-vni", "auto-evpn-vni"}, []string{"flavor", "flavor-id"}),
			Run:  routerCreate,
		},
		cli.Cmd{Name: "router delete", Help: "Delete routers", Args: []cli.Arg{cli.PosMany("router", "Router (name or ID)")}, Run: del(resRouter, "router")},
		cli.Cmd{
			Name: "router list", Help: "List routers", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Bool("enable", "List enabled routers"),
				cli.Bool("disable", "List disabled routers"),
				cli.Str("agent", "List routers hosted by this L3 agent (ID)"),
			}, projectFlags, tagFilterFlags("router")),
			Excl: [][]string{{"enable", "disable"}},
			Run:  routerList,
		},
		cli.Cmd{
			Name: "router set", Help: "Set router properties", Args: []cli.Arg{router},
			Flags: join([]cli.Flag{
				cli.Str("name", "New name"),
				cli.List("route", "Static route to add (repeatable)").Meta("destination=<cidr>,gateway=<ip>"),
				cli.Bool("no-route", "Remove all routes (with --route: replace them)"),
				cli.Bool("no-qos-policy", "Remove the QoS policy of the gateway IPs"),
			}, common, gwFlags, tagSetFlags("router")),
			Excl: append(excl, []string{"qos-policy", "no-qos-policy"}),
			Run:  routerSet,
		},
		cli.Cmd{Name: "router show", Help: "Show router details", Out: cli.OutShow, Args: []cli.Arg{router}, Run: routerShow},
		cli.Cmd{
			Name: "router unset", Help: "Unset router properties", Args: []cli.Arg{router},
			Flags: join([]cli.Flag{
				cli.List("route", "Route to remove (repeatable)").Meta("destination=<cidr>,gateway=<ip>"),
				cli.Bool("external-gateway", "Remove the external gateway"),
				cli.Bool("qos-policy", "Remove the QoS policy of the gateway IPs"),
			}, tagUnsetFlags("router")),
			Excl: [][]string{{"tag", "all-tag"}},
			Run:  routerUnset,
		},
	)
}

func rtrAction(c *cli.Ctx, action string, body M) error {
	id, err := c.FindID(resRouter, c.Arg("router"))
	if err != nil {
		return err
	}
	m, err := c.Put(svc, "/routers/"+id+"/"+action, M{"router": body})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, "router"))
}

// rtrGateways builds external gateway infos; fixed IPs go to the gateway on
// their subnet's network (looked up only when there are several gateways).
func rtrGateways(c *cli.Ctx, nets []string) ([]any, error) {
	var gws []M
	for _, n := range nets {
		id, err := c.FindID(resNetwork, n)
		if err != nil {
			return nil, err
		}
		gw := M{"network_id": id}
		setBool(c, gw, "enable-snat", "disable-snat", "enable_snat")
		if c.Has("qos-policy") {
			if gw["qos_policy_id"], err = c.FindID(resQoSPolicy, c.Str("qos-policy")); err != nil {
				return nil, err
			}
		}
		if c.Bool("no-qos-policy") {
			gw["qos_policy_id"] = nil
		}
		gws = append(gws, gw)
	}
	specs, err := snSpecs(c, "fixed-ip", "subnet", "ip-address")
	if err != nil {
		return nil, err
	}
	for _, s := range specs {
		ip, target := M{}, gws[0]
		if v := s["ip-address"]; v != "" {
			ip["ip_address"] = v
		}
		if v := s["subnet"]; v != "" {
			sn := M{}
			if len(gws) > 1 {
				if sn, err = c.Find(resSubnet, v); err != nil {
					return nil, err
				}
			} else if sn["id"], err = c.FindID(resSubnet, v); err != nil {
				return nil, err
			}
			ip["subnet_id"] = sn["id"]
			if net, ok := sn["network_id"]; ok {
				target = nil
				for _, gw := range gws {
					if gw["network_id"] == net {
						target = gw
						break
					}
				}
				if target == nil {
					return nil, cli.Errorf("subnet %s is not on any --external-gateway network", v)
				}
			}
		}
		l, _ := target["external_fixed_ips"].([]any)
		target["external_fixed_ips"] = append(l, ip)
	}
	out := make([]any, len(gws))
	for i, gw := range gws {
		out[i] = gw
	}
	return out, nil
}

func routerAttrs(c *cli.Ctx) (M, []any, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "enable", "disable", "admin_state_up")
	setBool(c, attrs, "distributed", "centralized", "distributed")
	setBool(c, attrs, "ha", "no-ha", "ha")
	setBool(c, attrs, "enable-ndp-proxy", "disable-ndp-proxy", "enable_ndp_proxy")
	setBool(c, attrs, "enable-default-route-bfd", "disable-default-route-bfd", "enable_default_route_bfd")
	setBool(c, attrs, "enable-default-route-ecmp", "disable-default-route-ecmp", "enable_default_route_ecmp")
	nets := c.List("external-gateway")
	if len(nets) == 0 {
		return attrs, nil, nil
	}
	gws, err := rtrGateways(c, nets)
	if err != nil {
		return nil, nil, err
	}
	if len(gws) == 1 {
		attrs["external_gateway_info"] = gws[0]
		return attrs, nil, nil
	}
	return attrs, gws, nil
}

func rtrNeedGateway(c *cli.Ctx, flags ...string) error {
	if c.Has("external-gateway") {
		return nil
	}
	for _, f := range flags {
		if c.Has(f) {
			return cli.Errorf("--%s requires --external-gateway", f)
		}
	}
	return nil
}

func routerCreate(c *cli.Ctx) error {
	if err := rtrNeedGateway(c, "enable-snat", "disable-snat", "fixed-ip", "qos-policy", "enable-ndp-proxy"); err != nil {
		return err
	}
	attrs, gws, err := routerAttrs(c)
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
	setInt(c, attrs, "evpn-vni", "evpn_vni")
	if c.Bool("auto-evpn-vni") {
		attrs["evpn_vni"] = 0
	}
	if f := c.Str("flavor") + c.Str("flavor-id"); f != "" {
		if attrs["flavor_id"], err = c.FindID(rtrFlavor, f); err != nil {
			return err
		}
	}
	o, err := create(c, resRouter, attrs)
	if err != nil {
		return err
	}
	if gws != nil {
		m, err := c.Put(svc, "/routers/"+cli.S(o["id"])+"/update_external_gateways", M{"router": M{"external_gateways": gws}})
		if err != nil {
			return err
		}
		o = cli.Sub(m, "router")
	}
	if o, err = snTagged(c, resRouter, o); err != nil {
		return err
	}
	return c.PrintObj(o)
}

func routerList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Status", "status", "State", "admin_state_up", "Project", "project_id",
		"Distributed", "distributed", "HA", "ha")
	cols[3].Fmt = adminState
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Routes", "routes", "External gateway info", "external_gateway_info",
			"Availability zones", "availability_zones", "Tags", "tags")...)
	}
	var items []M
	var err error
	if a := c.Str("agent"); a != "" {
		if items, err = c.GetAll(svc, "/agents/"+url.PathEscape(a)+"/l3-routers", "routers", nil); err != nil {
			return err
		}
		items, err = rtrFilter(c, items)
	} else {
		q := url.Values{}
		if v := c.Str("name"); v != "" {
			q.Set("name", v)
		}
		boolQuery(c, q, "enable", "disable", "admin_state_up")
		if c.Has("project") {
			id, err := c.ProjectFlag("project")
			if err != nil {
				return err
			}
			q.Set("project_id", id)
		}
		tagFilters(c, q)
		fields(q, cols)
		items, err = c.GetAll(svc, "/routers", "routers", q)
	}
	if err != nil {
		return err
	}
	for _, key := range []string{"ha", "distributed"} {
		if !rtrHas(items, key) {
			for i := range cols {
				if cols[i].Key == key {
					cols = append(cols[:i], cols[i+1:]...)
					break
				}
			}
		}
	}
	return c.PrintList(items, cols)
}

func rtrHas(items []M, key string) bool {
	for _, it := range items {
		if it[key] != nil {
			return true
		}
	}
	return false
}

func rtrFilter(c *cli.Ctx, items []M) ([]M, error) {
	project := ""
	if c.Has("project") {
		var err error
		if project, err = c.ProjectFlag("project"); err != nil {
			return nil, err
		}
	}
	var out []M
	for _, r := range items {
		if (c.Has("name") && cli.S(r["name"]) != c.Str("name")) || (project != "" && cli.S(r["project_id"]) != project) ||
			(c.Bool("enable") && !cli.Truthy(r["admin_state_up"])) || (c.Bool("disable") && cli.Truthy(r["admin_state_up"])) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func routerSet(c *cli.Ctx) error {
	if err := rtrNeedGateway(c, "enable-snat", "disable-snat", "fixed-ip"); err != nil {
		return err
	}
	attrs, gws, err := routerAttrs(c)
	if err != nil {
		return err
	}
	qosOnly := !c.Has("external-gateway") && (c.Has("qos-policy") || c.Bool("no-qos-policy"))
	var o M
	var id string
	if c.Has("tag") || c.Has("no-tag") || (c.Has("route") && !c.Bool("no-route")) || qosOnly {
		if o, err = c.Find(resRouter, c.Arg("router")); err != nil {
			return err
		}
		id = cli.S(o["id"])
	} else if id, err = c.FindID(resRouter, c.Arg("router")); err != nil {
		return err
	}
	if c.Has("route") || c.Bool("no-route") {
		l, err := snRoutes(c, "route")
		if err != nil {
			return err
		}
		if !c.Bool("no-route") {
			cur, _ := o["routes"].([]any)
			l = append(cur, l...)
		}
		attrs["routes"] = l
	}
	if qosOnly {
		net := cli.Dig(o, "external_gateway_info", "network_id")
		if net == nil {
			return cli.Errorf("the router has no external gateway: use --external-gateway to set its QoS policy")
		}
		gw := M{"network_id": net, "qos_policy_id": nil}
		if c.Has("qos-policy") {
			if gw["qos_policy_id"], err = c.FindID(resQoSPolicy, c.Str("qos-policy")); err != nil {
				return err
			}
		}
		attrs["external_gateway_info"] = gw
	}
	if len(attrs) > 0 {
		if _, err := update(c, resRouter, id, attrs); err != nil {
			return err
		}
	}
	if gws != nil {
		if _, err := c.Put(svc, "/routers/"+id+"/update_external_gateways", M{"router": M{"external_gateways": gws}}); err != nil {
			return err
		}
	}
	if o == nil {
		return nil
	}
	return applyTags(c, resRouter.Path+"/"+id, o, false)
}

func routerShow(c *cli.Ctx) error {
	o, err := c.Find(resRouter, c.Arg("router"))
	if err != nil {
		return err
	}
	q := url.Values{"device_id": {cli.S(o["id"])}, "fields": {"id", "device_owner", "fixed_ips"}}
	ports, err := c.GetAll(svc, "/ports", "ports", q)
	if err != nil {
		return err
	}
	ifaces := []any{}
	for _, p := range ports {
		if p["device_owner"] == "network:router_gateway" {
			continue
		}
		for _, ip := range cli.Maps(p["fixed_ips"]) {
			ifaces = append(ifaces, M{"port_id": p["id"], "ip_address": ip["ip_address"], "subnet_id": ip["subnet_id"]})
		}
	}
	o["interfaces_info"] = ifaces
	return c.PrintObj(o)
}

func routerUnset(c *cli.Ctx) error {
	o, err := c.Find(resRouter, c.Arg("router"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	attrs := M{}
	if c.Has("route") {
		routes, err := snRoutes(c, "route")
		if err != nil {
			return err
		}
		if attrs["routes"], err = snRemove(o["routes"], routes); err != nil {
			return cli.Errorf("router has no route %s", err)
		}
	}
	if c.Bool("qos-policy") {
		net := cli.Dig(o, "external_gateway_info", "network_id")
		if net == nil {
			return cli.Errorf("the router has no external gateway")
		}
		attrs["external_gateway_info"] = M{"network_id": net, "qos_policy_id": nil}
	}
	if c.Bool("external-gateway") {
		attrs["external_gateway_info"] = M{}
	}
	if len(attrs) > 0 {
		if _, err := update(c, resRouter, id, attrs); err != nil {
			return err
		}
	}
	return applyTags(c, resRouter.Path+"/"+id, o, true)
}
