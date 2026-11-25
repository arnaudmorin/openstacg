package network

import (
	"encoding/json"
	"net/url"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

func routerInfoColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		return output.MarshalPyJSON(v, -1)
	}}
}

func routesColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		return output.FormatListOfDicts(toGateway(app.ToMaps(v)))
	}}
}

var routerFmt = map[string]func(any) any{"admin_state_up": fmtAdmin, "is_admin_state_up": fmtAdmin, "external_gateway_info": routerInfoColumn,
	"availability_zones": app.FList, "availability_zone_hints": app.FList, "routes": routesColumn, "tags": app.FList, "interfaces_info": routerInfoColumn}

var resRouter = Res{SDK: "network.Router", Path: "/routers", Key: "router", ListKey: "routers", Resource: "Router", Fmt: routerFmt}
var resNetFlavor = Res{SDK: "network.Flavor", Path: "/flavors", Key: "flavor", ListKey: "flavors", Resource: "Flavor"}

func routerShow(raw M, withInterfaces bool, ifaces any) any {
	d := app.SDK("network.Router", raw)
	cm := map[string]string{"is_ha": "ha", "is_distributed": "distributed", "is_admin_state_up": "admin_state_up"}
	hidden := []string{"location", "tenant_id"}
	if withInterfaces {
		cm["interfaces_info"] = "interfaces_info"
		d["interfaces_info"] = ifaces
	}
	if d["is_ha"] == nil {
		hidden = append(hidden, "is_ha")
		delete(cm, "is_ha")
	}
	if d["is_distributed"] == nil {
		hidden = append(hidden, "is_distributed")
		delete(cm, "is_distributed")
	}
	return app.SDKShow(d, cm, hidden, routerFmt)
}

func init() {
	r := app.Register
	r("router add port", func(c *app.Ctx) (any, error) { return routerInterface(c, "add", "port") })
	r("router add subnet", func(c *app.Ctx) (any, error) { return routerInterface(c, "add", "subnet") })
	r("router remove port", func(c *app.Ctx) (any, error) { return routerInterface(c, "remove", "port") })
	r("router remove subnet", func(c *app.Ctx) (any, error) { return routerInterface(c, "remove", "subnet") })
	r("router add route", func(c *app.Ctx) (any, error) { return routerRoutes(c, "add_extraroutes") })
	r("router remove route", func(c *app.Ctx) (any, error) { return routerRoutes(c, "remove_extraroutes") })
	r("router add gateway", func(c *app.Ctx) (any, error) { return routerGateway(c, "add_external_gateways") })
	r("router remove gateway", func(c *app.Ctx) (any, error) { return routerGateway(c, "remove_external_gateways") })
	r("router create", routerCreate)
	r("router delete", func(c *app.Ctx) (any, error) { return resRouter.SimpleDelete(c, "router", "router", "routers") })
	r("router list", routerList)
	r("router set", routerSet)
	r("router show", routerShowCmd)
	r("router unset", routerUnset)
}

func multiGWSupported(c *app.Ctx) (bool, error) {
	e, err := findExtension(c, "external-gateway-multihoming")
	return e != nil, err
}

func routerInterface(c *app.Ctx, op, kind string) (any, error) {
	var body M
	if kind == "port" {
		id, err := resPort.ID(c, c.Args.Str("port"))
		if err != nil {
			return nil, err
		}
		body = M{"port_id": id}
	} else {
		id, err := resSubnet.ID(c, c.Args.Str("subnet"))
		if err != nil {
			return nil, err
		}
		body = M{"subnet_id": id}
	}
	rid, err := resRouter.ID(c, c.Args.Str("router"))
	if err != nil {
		return nil, err
	}
	_, err = c.Put(svc, "/routers/"+rid+"/"+op+"_router_interface", body)
	return nil, err
}

func routesWithNexthop(c *app.Ctx) []any {
	out := []any{}
	for _, r := range c.Args.DictList("routes") {
		m := M{}
		for k, v := range r {
			m[k] = v
		}
		m["nexthop"] = m["gateway"]
		delete(m, "gateway")
		out = append(out, m)
	}
	return out
}

func routerRoutes(c *app.Ctx, action string) (any, error) {
	routes := routesWithNexthop(c)
	rid, err := resRouter.ID(c, c.Args.Str("router"))
	if err != nil {
		return nil, err
	}
	o, err := c.PutKey(svc, "/routers/"+rid+"/"+action, "router", M{"router": M{"routes": routes}})
	if err != nil {
		return nil, err
	}
	return routerShow(o, false, nil), nil
}

// externalGatewayAttrs mimics _get_external_gateway_attrs.
func externalGatewayAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	gws := a.List("external_gateways")
	if len(gws) == 0 {
		return attrs, nil
	}
	byNet := map[string][]M{}
	var order []string
	first := ""
	for _, g := range gws {
		nid, err := resNetwork.ID(c, g)
		if err != nil {
			return nil, err
		}
		if first == "" {
			first = nid
		}
		info := M{"network_id": nid}
		if a.Bool("disable_snat") {
			info["enable_snat"] = false
		}
		if a.Bool("enable_snat") {
			info["enable_snat"] = true
		}
		if a.Truthy("qos_policy") {
			id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
			if err != nil {
				return nil, err
			}
			info["qos_policy_id"] = id
		}
		if a.Bool("no_qos_policy") {
			info["qos_policy_id"] = nil
		}
		if _, ok := byNet[nid]; !ok {
			order = append(order, nid)
		}
		byNet[nid] = append(byNet[nid], info)
	}
	multi, err := multiGWSupported(c)
	if err != nil {
		return nil, err
	}
	for _, spec := range a.DictList("fixed_ips") {
		ip := M{}
		for k, v := range spec {
			ip[k] = v
		}
		netID := first
		if s, ok := ip["subnet"]; ok && app.Truthy(s) {
			delete(ip, "subnet")
			sub, err := resSubnet.Find(c, app.Str(s))
			if err != nil {
				return nil, err
			}
			ip["subnet_id"] = sub["id"]
			netID = app.Str(sub["network_id"])
		}
		if v, ok := ip["ip-address"]; ok && app.Truthy(v) {
			ip["ip_address"] = v
			delete(ip, "ip-address")
		}
		if _, ok := ip["subnet_id"]; ok {
			if _, ok := byNet[netID]; !ok {
				return nil, app.Errorf("Subnet %s does not belong to any of the networks provided for --external-gateway.", app.Str(ip["subnet_id"]))
			}
		}
		placed := false
		for _, gw := range byNet[netID] {
			if _, ok := gw["external_fixed_ips"]; !ok {
				gw["external_fixed_ips"] = []any{ip}
				placed = true
				break
			}
		}
		if !placed && len(byNet[netID]) > 0 {
			gw := byNet[netID][0]
			gw["external_fixed_ips"] = append(app.Slice(gw["external_fixed_ips"]), ip)
		}
	}
	if multi {
		var l []any
		for _, n := range order {
			for _, gw := range byNet[n] {
				l = append(l, gw)
			}
		}
		attrs["external_gateways"] = l
	} else {
		attrs["external_gateway_info"] = byNet[first][0]
	}
	return attrs, nil
}

func routerAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	if a.Bool("enable") {
		attrs["admin_state_up"] = true
	}
	if a.Bool("disable") {
		attrs["admin_state_up"] = false
	}
	if a.Bool("centralized") {
		attrs["distributed"] = false
	}
	if a.Bool("distributed") {
		attrs["distributed"] = true
	}
	if a.IsSet("availability_zone_hints") {
		attrs["availability_zone_hints"] = a.Raw("availability_zone_hints")
	}
	setIfNotNone(c, attrs, "description", "description")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	gw, err := externalGatewayAttrs(c)
	if err != nil {
		return nil, err
	}
	merge(attrs, gw)
	if a.IsSet("flavor_id") {
		f, err := resNetFlavor.Find(c, a.Str("flavor_id"))
		if err != nil {
			return nil, err
		}
		attrs["flavor_id"] = f["id"]
	} else if a.IsSet("flavor") {
		f, err := resNetFlavor.Find(c, a.Str("flavor"))
		if err != nil {
			return nil, err
		}
		attrs["flavor_id"] = f["id"]
	}
	for _, k := range []string{"enable_default_route_bfd", "enable_default_route_ecmp"} {
		if a.IsSet(k) {
			attrs[k] = a.Bool(k)
		}
	}
	return attrs, nil
}

func checkBfdEcmp(c *app.Ctx, attrs M) error {
	_, b := attrs["enable_default_route_bfd"]
	_, e := attrs["enable_default_route_ecmp"]
	if b || e {
		ok, err := multiGWSupported(c)
		if err != nil {
			return err
		}
		if !ok {
			return app.Errorf("The external-gateway-multihoming extension is not enabled at the Neutron side, cannot use --enable-default-route-bfd or --enable-default-route-ecmp arguments.")
		}
	}
	return nil
}

func routerCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs, err := routerAttrs(c)
	if err != nil {
		return nil, err
	}
	boolPair(c, attrs, "ha", "no_ha", "ha")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	hasGW := len(a.List("external_gateways")) > 0
	if a.IsSet("enable_ndp_proxy") && a.Bool("enable_ndp_proxy") && !hasGW {
		return nil, app.Errorf("You must specify '--external-gateway' in order to enable router's NDP proxy")
	}
	if a.Truthy("qos_policy") && !hasGW {
		return nil, app.Errorf("You must specify '--external-gateway' in order to define a QoS policy")
	}
	if a.IsSet("enable_ndp_proxy") {
		attrs["enable_ndp_proxy"] = a.Bool("enable_ndp_proxy")
	}
	if err := checkBfdEcmp(c, attrs); err != nil {
		return nil, err
	}
	gws, hasGWs := attrs["external_gateways"]
	delete(attrs, "external_gateways")
	o, err := resRouter.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	if err := updateTagsForSet(c, "/routers/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	if hasGWs && app.Truthy(gws) {
		if _, err := c.Put(svc, "/routers/"+app.Str(o["id"])+"/update_external_gateways", M{"router": M{"external_gateways": gws}}); err != nil {
			return nil, err
		}
	}
	if (a.Bool("disable_snat") || a.Bool("enable_snat") || a.Truthy("fixed_ips")) && !hasGW {
		return nil, app.Errorf("You must specify '--external-gateway' in order to specify SNAT or fixed-ip values")
	}
	return routerShow(o, false, nil), nil
}

func routerList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	filter := M{}
	if a.IsSet("name") {
		q.Set("name", a.Str("name"))
		filter["name"] = a.Str("name")
	}
	if a.Bool("enable") {
		q.Set("admin_state_up", "True")
		filter["admin_state_up"] = true
	} else if a.Bool("disable") {
		q.Set("admin_state_up", "False")
		filter["admin_state_up"] = false
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
		filter["project_id"] = id
	}
	tagFilters(c, q)
	var data []M
	var err error
	if a.IsSet("agent") {
		if _, err := c.GetKey(svc, "/agents/"+a.Str("agent"), "agent", nil); err != nil {
			return nil, err
		}
		all, err := c.List(svc, "/agents/"+a.Str("agent")+"/l3-routers", "routers", nil)
		if err != nil {
			return nil, err
		}
		for _, r := range app.SDKList("network.Router", all) {
			ok := true
			for k, v := range filter {
				if rv, has := r[k]; has && output.PyStr(rv) != output.PyStr(v) {
					ok = false
				}
			}
			if ok {
				data = append(data, r)
			}
		}
	} else if data, err = resRouter.ListObjs(c, q); err != nil {
		return nil, err
	}
	cols := resRouter.Cols("ID", "id", "Name", "name", "Status", "status", "State", "is_admin_state_up", "Project", "project_id")
	hasDist, hasHA := false, false
	for _, d := range data {
		if d["is_distributed"] != nil && !hasDist {
			hasDist = true
			cols = append(cols, resRouter.Cols("Distributed", "is_distributed")...)
		}
		if d["is_ha"] != nil && !hasHA {
			hasHA = true
			cols = append(cols, resRouter.Cols("HA", "is_ha")...)
		}
	}
	if a.Bool("long") {
		cols = append(cols, resRouter.Cols("Routes", "routes", "External gateway info", "external_gateway_info")...)
		e, err := findExtension(c, "router_availability_zone")
		if err != nil {
			return nil, err
		}
		if e != nil {
			cols = append(cols, resRouter.Cols("Availability zones", "availability_zones")...)
		}
		cols = append(cols, resRouter.Cols("Tags", "tags")...)
	}
	return List(data, cols), nil
}

func routerSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resRouter.Find(c, a.Str("router"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.Router", o)
	attrs, err := routerAttrs(c)
	if err != nil {
		return nil, err
	}
	if a.Bool("ha") {
		attrs["ha"] = true
	} else if a.Bool("no_ha") {
		attrs["ha"] = false
	}
	if a.IsSet("routes") {
		routes := routesWithNexthop(c)
		if !a.Bool("no_route") {
			routes = append(routes, app.Slice(d["routes"])...)
		}
		attrs["routes"] = routes
	} else if a.Bool("no_route") {
		attrs["routes"] = []any{}
	}
	hasGW := len(a.List("external_gateways")) > 0
	if (a.Bool("disable_snat") || a.Bool("enable_snat") || a.Truthy("fixed_ips")) && !hasGW {
		return nil, app.Errorf("You must specify '--external-gateway' in order to update the SNAT or fixed-ip values")
	}
	if (a.Truthy("qos_policy") || a.Bool("no_qos_policy")) && !hasGW {
		gi := app.ToMapAny(d["external_gateway_info"])
		nid, ok := gi["network_id"]
		if !ok {
			return nil, app.Errorf("You must specify '--external-gateway' or the router must already have an external network in order to set router gateway IP QoS")
		}
		if !app.Truthy(attrs["external_gateway_info"]) && !app.Truthy(attrs["external_gateways"]) {
			attrs["external_gateway_info"] = M{}
		}
		app.ToMapAny(attrs["external_gateway_info"])["network_id"] = nid
	}
	if a.Truthy("qos_policy") {
		id, err := resQoSPolicy.ID(c, a.Str("qos_policy"))
		if err != nil {
			return nil, err
		}
		if !app.Truthy(attrs["external_gateways"]) {
			app.ToMapAny(attrs["external_gateway_info"])["qos_policy_id"] = id
		}
	}
	if a.Bool("no_qos_policy") && !app.Truthy(attrs["external_gateways"]) {
		app.ToMapAny(attrs["external_gateway_info"])["qos_policy_id"] = nil
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if a.IsSet("enable_ndp_proxy") {
		attrs["enable_ndp_proxy"] = a.Bool("enable_ndp_proxy")
	}
	if err := checkBfdEcmp(c, attrs); err != nil {
		return nil, err
	}
	id := app.Str(o["id"])
	if len(attrs) > 0 {
		gws, has := attrs["external_gateways"]
		delete(attrs, "external_gateways")
		if _, err := resRouter.Update(c, id, attrs); err != nil {
			return nil, err
		}
		if has && app.Truthy(gws) {
			if _, err := c.Put(svc, "/routers/"+id+"/update_external_gateways", M{"router": M{"external_gateways": gws}}); err != nil {
				return nil, err
			}
		}
	}
	return nil, updateTagsForSet(c, "/routers/"+id, o)
}

func routerShowCmd(c *app.Ctx) (any, error) {
	o, err := resRouter.Find(c, c.Args.Str("router"))
	if err != nil {
		return nil, err
	}
	ports, err := c.List(svc, "/ports", "ports", url.Values{"device_id": {app.Str(o["id"])}})
	if err != nil {
		return nil, err
	}
	ifaces := []any{}
	for _, p := range ports {
		if app.Str(p["device_owner"]) == "network:router_gateway" {
			continue
		}
		for _, ip := range app.ToMaps(p["fixed_ips"]) {
			info := M{"port_id": p["id"], "ip_address": ip["ip_address"], "subnet_id": ip["subnet_id"]}
			ifaces = append(ifaces, orderedInfo(info))
		}
	}
	return routerShow(o, true, ifaces), nil
}

// orderedInfo keeps the python dict order for json.dumps of interfaces_info.
func orderedInfo(m M) any {
	om := output.NewOrderedMap()
	for _, k := range []string{"port_id", "ip_address", "subnet_id"} {
		om.Set(k, m[k])
	}
	return om
}

func routerUnset(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resRouter.Find(c, a.Str("router"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.Router", o)
	attrs := M{}
	if a.Truthy("routes") {
		cur := append([]any{}, app.Slice(d["routes"])...)
		for _, r := range routesWithNexthop(c) {
			idx := -1
			for i, x := range cur {
				if reprEq(normRoute(x), normRoute(r)) {
					idx = i
					break
				}
			}
			if idx < 0 {
				return nil, app.Errorf("Router does not contain route %s", output.PyRepr(r))
			}
			cur = append(cur[:idx], cur[idx+1:]...)
		}
		attrs["routes"] = cur
	}
	if a.Bool("qos_policy") {
		gi := app.ToMapAny(d["external_gateway_info"])
		if gi == nil || !app.Truthy(gi["network_id"]) || !app.Truthy(gi["qos_policy_id"]) {
			if _, ok := gi["qos_policy_id"]; !ok || gi == nil {
				return nil, app.Errorf("Router does not have external network or QoS policy")
			}
		}
		attrs["external_gateway_info"] = M{"network_id": gi["network_id"], "qos_policy_id": nil}
	}
	if a.Bool("external_gateways") {
		attrs["external_gateway_info"] = M{}
	}
	ep, err := extraProps(c, true)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	id := app.Str(o["id"])
	if len(attrs) > 0 {
		multi, err := multiGWSupported(c)
		if err != nil {
			return nil, err
		}
		if multi {
			if _, err := c.Put(svc, "/routers/"+id+"/remove_external_gateways", M{"router": M{"external_gateways": M{}}}); err != nil {
				return nil, err
			}
		}
		if _, err := resRouter.Update(c, id, attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForUnset(c, "/routers/"+id, o)
}

func normRoute(v any) any {
	b, _ := json.Marshal(v)
	var m any
	json.Unmarshal(b, &m)
	return m
}

func routerGateway(c *app.Ctx, action string) (any, error) {
	multi, err := multiGWSupported(c)
	if err != nil {
		return nil, err
	}
	if !multi {
		return nil, app.Errorf("The external-gateway-multihoming extension is not enabled at the Neutron side.")
	}
	o, err := resRouter.Find(c, c.Args.Str("router"))
	if err != nil {
		return nil, err
	}
	attrs, err := externalGatewayAttrs(c)
	if err != nil {
		return nil, err
	}
	if len(attrs) > 0 {
		r, err := c.PutKey(svc, "/routers/"+app.Str(o["id"])+"/"+action, "router", M{"router": M{"external_gateways": attrs["external_gateways"]}})
		if err != nil {
			return nil, err
		}
		o = r
	}
	return routerShow(o, false, nil), nil
}
