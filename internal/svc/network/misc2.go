package network

import (
	"net/url"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

var (
	resNDP   = Res{SDK: "network.NDPProxy", Path: "/ndp_proxies", Key: "ndp_proxy", ListKey: "ndp_proxies", Resource: "NDPProxy", Hidden: []string{"location"}}
	resAgent = Res{SDK: "network.Agent", Path: "/agents", Key: "agent", ListKey: "agents", Resource: "Agent",
		ColumnMap: map[string]string{"is_admin_state_up": "admin_state_up", "is_alive": "alive"}, Hidden: []string{"location", "name", "tenant_id"},
		Fmt: map[string]func(any) any{"is_alive": fmtAlive, "alive": fmtAlive, "admin_state_up": fmtAdmin, "is_admin_state_up": fmtAdmin, "configurations": app.FDict}}
	resServiceProfile = Res{SDK: "network.ServiceProfile", Path: "/service_profiles", Key: "service_profile", ListKey: "service_profiles", Resource: "ServiceProfile",
		ColumnMap: map[string]string{"is_enabled": "enabled"}, Hidden: []string{"location", "name", "tenant_id", "project_id"}, NoName: true}
)

func fmtAlive(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if app.Truthy(v) {
			return ":-)"
		}
		return "XXX"
	}}
}

var supportedAgents = map[string]string{"bgp": "BGP dynamic routing agent", "dhcp": "DHCP agent", "open-vswitch": "Open vSwitch agent", "linux-bridge": "Linux bridge agent",
	"ofa": "OFA driver agent", "l3": "L3 agent", "loadbalancer": "Loadbalancer agent", "metering": "Metering agent", "metadata": "Metadata agent", "macvtap": "Macvtap agent",
	"nic": "NIC Switch agent", "baremetal": "Baremetal Node", "ovn-controller": "OVN Controller agent", "ovn-controller-gateway": "OVN Controller Gateway agent",
	"ovn-metadata": "OVN Metadata agent", "ovn-agent": "OVN Neutron agent"}

func init() {
	resNetFlavor.ColumnMap = map[string]string{"is_enabled": "enabled"}
	resNetFlavor.Hidden = []string{"location", "tenant_id"}
	r := app.Register
	r("router ndp proxy create", ndpCreate)
	r("router ndp proxy delete", func(c *app.Ctx) (any, error) { return resNDP.SimpleDelete(c, "ndp_proxy", "NDP proxy", "NDP proxies") })
	r("router ndp proxy list", ndpList)
	r("router ndp proxy set", ndpSet)
	r("router ndp proxy show", func(c *app.Ctx) (any, error) { return showRes(c, resNDP, "ndp_proxy") })
	r("network agent add network", func(c *app.Ctx) (any, error) { return agentNetwork(c, true) })
	r("network agent remove network", func(c *app.Ctx) (any, error) { return agentNetwork(c, false) })
	r("network agent add router", func(c *app.Ctx) (any, error) { return agentRouter(c, true) })
	r("network agent remove router", func(c *app.Ctx) (any, error) { return agentRouter(c, false) })
	r("network agent delete", func(c *app.Ctx) (any, error) {
		return nil, DeleteLoop(c, c.Args.List("network_agent"), "network agent", "network agents", func(id string) error { return resAgent.Delete(c, id) })
	})
	r("network agent list", agentList)
	r("network agent set", agentSet)
	r("network agent show", func(c *app.Ctx) (any, error) {
		o, err := c.GetKey(svc, "/agents/"+c.Args.Str("network_agent"), "agent", nil)
		if err != nil {
			return nil, err
		}
		return resAgent.Show(o), nil
	})
	r("network auto allocated topology create", autoTopoCreate)
	r("network auto allocated topology delete", func(c *app.Ctx) (any, error) {
		return nil, c.Delete(svc, "/auto-allocated-topology/"+autoTopoProject(c))
	})
	r("network flavor add profile", func(c *app.Ctx) (any, error) { return flavorProfile(c, true) })
	r("network flavor remove profile", func(c *app.Ctx) (any, error) { return flavorProfile(c, false) })
	r("network flavor create", netFlavorCreate)
	r("network flavor delete", func(c *app.Ctx) (any, error) { return resNetFlavor.SimpleDelete(c, "flavor", "flavor", "flavors") })
	r("network flavor list", func(c *app.Ctx) (any, error) {
		data, err := resNetFlavor.ListObjs(c, nil)
		if err != nil {
			return nil, err
		}
		return List(data, resNetFlavor.Cols("ID", "id", "Name", "name", "Enabled", "is_enabled", "Service Type", "service_type", "Description", "description")), nil
	})
	r("network flavor set", netFlavorSet)
	r("network flavor show", func(c *app.Ctx) (any, error) { return showRes(c, resNetFlavor, "flavor") })
	r("network flavor profile create", func(c *app.Ctx) (any, error) { return flavorProfileCreateSet(c, true) })
	r("network flavor profile set", func(c *app.Ctx) (any, error) { return flavorProfileCreateSet(c, false) })
	r("network flavor profile delete", func(c *app.Ctx) (any, error) {
		return resServiceProfile.SimpleDelete(c, "flavor_profile", "flavor profile", "flavor_profiles")
	})
	r("network flavor profile list", func(c *app.Ctx) (any, error) {
		data, err := resServiceProfile.ListObjs(c, nil)
		if err != nil {
			return nil, err
		}
		return List(data, resServiceProfile.Cols("ID", "id", "Driver", "driver", "Enabled", "is_enabled", "Metainfo", "meta_info", "Description", "description")), nil
	})
	r("network flavor profile show", func(c *app.Ctx) (any, error) { return showRes(c, resServiceProfile, "flavor_profile") })
}

func ndpCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{"name": a.Raw("name")}
	rid, err := resRouter.ID(c, a.Str("router"))
	if err != nil {
		return nil, err
	}
	attrs["router_id"] = rid
	setIfTruthy(c, attrs, "ip_address", "ip_address")
	pid, err := resPort.ID(c, a.Str("port"))
	if err != nil {
		return nil, err
	}
	attrs["port_id"] = pid
	setIfNotNone(c, attrs, "description", "description")
	o, err := resNDP.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resNDP.Show(o), nil
}

func ndpList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("router") {
		id, err := resRouter.ID(c, a.Str("router"))
		if err != nil {
			return nil, err
		}
		q.Set("router_id", id)
	}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		q.Set("port_id", id)
	}
	if a.IsSet("ip_address") {
		q.Set("ip_address", a.Str("ip_address"))
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.Truthy("name") {
		q.Set("name", a.Str("name"))
	}
	data, err := resNDP.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resNDP.Cols("ID", "id", "Name", "name", "Router ID", "router_id", "IP Address", "ip_address", "Project", "project_id")), nil
}

func ndpSet(c *app.Ctx) (any, error) {
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	setIfNotNone(c, attrs, "name", "name")
	o, err := resNDP.Find(c, c.Args.Str("ndp_proxy"))
	if err != nil {
		return nil, err
	}
	_, err = resNDP.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func agentNetwork(c *app.Ctx, add bool) (any, error) {
	a := c.Args
	ag, err := c.GetKey(svc, "/agents/"+a.Str("agent_id"), "agent", nil)
	if err != nil {
		return nil, err
	}
	n, err := resNetwork.Find(c, a.Str("network"))
	if err != nil {
		return nil, err
	}
	if a.Bool("dhcp") {
		path := "/agents/" + app.Str(ag["id"]) + "/dhcp-networks"
		if add {
			_, err = c.Post(svc, path, M{"network_id": n["id"]})
		} else {
			err = c.Delete(svc, path+"/"+app.Str(n["id"]))
		}
		_ = err // OSC builds a CommandError but never raises it
	}
	return nil, nil
}

func agentRouter(c *app.Ctx, add bool) (any, error) {
	a := c.Args
	ag, err := c.GetKey(svc, "/agents/"+a.Str("agent_id"), "agent", nil)
	if err != nil {
		return nil, err
	}
	rt, err := resRouter.Find(c, a.Str("router"))
	if err != nil {
		return nil, err
	}
	if a.Bool("l3") {
		path := "/agents/" + app.Str(ag["id"]) + "/l3-routers"
		if add {
			_, err = c.Post(svc, path, M{"router_id": rt["id"]})
		} else {
			err = c.Delete(svc, path+"/"+app.Str(rt["id"]))
		}
		return nil, err
	}
	return nil, nil
}

func agentList(c *app.Ctx) (any, error) {
	a := c.Args
	cols := resAgent.Cols("ID", "id", "Agent Type", "agent_type", "Host", "host", "Availability Zone", "availability_zone", "Alive", "is_alive", "State", "is_admin_state_up", "Binary", "binary")
	var data []M
	var err error
	switch {
	case a.IsSet("network"):
		n, err := resNetwork.Find(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		data, err = c.List(svc, "/networks/"+app.Str(n["id"])+"/dhcp-agents", "agents", nil)
		if err != nil {
			return nil, err
		}
		data = app.SDKList("network.NetworkHostingDHCPAgent", data)
	case a.IsSet("router"):
		if a.Bool("long") {
			cols = append(cols, resAgent.Cols("HA State", "ha_state")...)
		}
		rt, err := resRouter.Find(c, a.Str("router"))
		if err != nil {
			return nil, err
		}
		data, err = c.List(svc, "/routers/"+app.Str(rt["id"])+"/l3-agents", "agents", nil)
		if err != nil {
			return nil, err
		}
		data = app.SDKList("network.RouterL3Agent", data)
	default:
		q := url.Values{}
		if a.IsSet("agent_type") {
			q.Set("agent_type", supportedAgents[a.Str("agent_type")])
		}
		if a.IsSet("host") {
			q.Set("host", a.Str("host"))
		}
		if data, err = resAgent.ListObjs(c, q); err != nil {
			return nil, err
		}
	}
	return List(data, cols), nil
}

func agentSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.GetKey(svc, "/agents/"+a.Str("network_agent"), "agent", nil)
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	if a.Bool("enable") {
		attrs["admin_state_up"] = true
	}
	if a.Bool("disable") {
		attrs["admin_state_up"] = false
	}
	_, err = resAgent.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func autoTopoProject(c *app.Ctx) string {
	if c.Args.Truthy("project") {
		return c.Args.Str("project")
	}
	return c.S().ProjectID()
}

func autoTopoCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("project") {
		if _, err := projectID(c); err != nil {
			return nil, err
		}
	}
	if a.Bool("check_resources") {
		o, err := c.GetKey(svc, "/auto-allocated-topology/"+autoTopoProject(c)+"?fields=dry-run", "auto_allocated_topology", nil)
		if err != nil {
			return nil, err
		}
		d := app.SDK("network.ValidateTopology", o)
		v := any("")
		if app.Str(d["id"]) == "dry-run=pass" {
			v = "pass"
		}
		_ = v
		return app.ShowPairs("dry_run", d["dry_run"]), nil
	}
	o, err := c.GetKey(svc, "/auto-allocated-topology/"+autoTopoProject(c), "auto_allocated_topology", nil)
	if err != nil {
		return nil, err
	}
	return app.SDKShow(app.SDK("network.AutoAllocatedTopology", o), nil, []string{"name", "location", "tenant_id"}, nil), nil
}

func flavorProfile(c *app.Ctx, add bool) (any, error) {
	f, err := resNetFlavor.Find(c, c.Args.Str("flavor"))
	if err != nil {
		return nil, err
	}
	sp, err := resServiceProfile.Find(c, c.Args.Str("service_profile"))
	if err != nil {
		return nil, err
	}
	path := "/flavors/" + app.Str(f["id"]) + "/service_profiles"
	if add {
		_, err = c.Post(svc, path, M{"service_profile": M{"id": sp["id"]}})
	} else {
		err = c.Delete(svc, path+"/"+app.Str(sp["id"]))
	}
	return nil, err
}

func netFlavorCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{"name": a.Str("name"), "service_type": a.Raw("service_type")}
	setIfNotNone(c, attrs, "description", "description")
	boolPair(c, attrs, "enable", "disable", "enabled")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resNetFlavor.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resNetFlavor.Show(o), nil
}

func netFlavorSet(c *app.Ctx) (any, error) {
	o, err := resNetFlavor.Find(c, c.Args.Str("flavor"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	boolPair(c, attrs, "enable", "disable", "enabled")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = resNetFlavor.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func flavorProfileCreateSet(c *app.Ctx, create bool) (any, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	setIfNotNone(c, attrs, "driver", "driver")
	setIfNotNone(c, attrs, "metainfo", "metainfo")
	boolPair(c, attrs, "enable", "disable", "enabled")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if create {
		if !a.IsSet("driver") && !a.IsSet("metainfo") {
			return nil, app.Errorf("Either --driver or --metainfo or both are required")
		}
		o, err := resServiceProfile.Create(c, attrs)
		if err != nil {
			return nil, err
		}
		return resServiceProfile.Show(o), nil
	}
	o, err := resServiceProfile.Find(c, a.Str("flavor_profile"))
	if err != nil {
		return nil, err
	}
	_, err = resServiceProfile.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}
