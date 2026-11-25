package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resNDPProxy   = res("/ndp_proxies", "ndp_proxy", "ndp_proxies", "NDP proxy")
	resAgent      = res("/agents", "agent", "agents", "network agent")
	resNetFlavor  = res("/flavors", "flavor", "flavors", "network flavor")
	resNetProfile = res("/service_profiles", "service_profile", "service_profiles", "flavor profile")
)

var m2AgentTypes = map[string]string{"bgp": "BGP dynamic routing agent", "dhcp": "DHCP agent", "open-vswitch": "Open vSwitch agent",
	"linux-bridge": "Linux bridge agent", "ofa": "OFA driver agent", "l3": "L3 agent", "loadbalancer": "Loadbalancer agent",
	"metering": "Metering agent", "metadata": "Metadata agent", "macvtap": "Macvtap agent", "nic": "NIC Switch agent",
	"baremetal": "Baremetal Node", "ovn-controller": "OVN Controller agent", "ovn-controller-gateway": "OVN Controller Gateway agent",
	"ovn-metadata": "OVN Metadata agent", "ovn-agent": "OVN Neutron agent"}

func init() {
	agentTypes := []string{"bgp", "dhcp", "open-vswitch", "linux-bridge", "ofa", "l3", "loadbalancer", "metering", "metadata",
		"macvtap", "nic", "baremetal", "ovn-controller", "ovn-controller-gateway", "ovn-metadata", "ovn-agent"}
	agentArg := []cli.Arg{cli.Pos("network_agent", "Network agent (ID)")}
	profileFlags := []cli.Flag{
		cli.Str("description", "Flavor profile description"),
		cli.Bool("enable", "Enable the flavor profile"),
		cli.Bool("disable", "Disable the flavor profile"),
		cli.Str("driver", "Python module path to driver (required if --metainfo is missing)"),
		cli.Str("metainfo", "Metainfo for the flavor profile (required if --driver is missing)"),
	}
	enableExcl := [][]string{{"enable", "disable"}}
	flavorProfileArgs := []cli.Arg{cli.Pos("flavor", "Network flavor (name or ID)"), cli.Pos("service_profile", "Service profile (ID)")}

	cli.Register("network",
		cli.Cmd{
			Name: "router ndp proxy create", Help: "Create an NDP proxy", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("router", "Router (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "NDP proxy name"),
				cli.Str("port", "Port associated to the NDP proxy (name or ID)").Req(),
				cli.Str("ip-address", "IPv6 address to proxy (default: the port's only IPv6 address)"),
				cli.Str("description", "NDP proxy description"),
			},
			Run: m2NDPCreate,
		},
		cli.Cmd{Name: "router ndp proxy delete", Help: "Delete NDP proxies", Args: []cli.Arg{cli.PosMany("ndp_proxy", "NDP proxy (name or ID)")}, Run: del(resNDPProxy, "ndp_proxy")},
		cli.Cmd{
			Name: "router ndp proxy list", Help: "List NDP proxies", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("router", "List NDP proxies of this router (name or ID)"),
				cli.Str("port", "List NDP proxies of this port (name or ID)"),
				cli.Str("ip-address", "List NDP proxies of this IPv6 address"),
				cli.Str("name", "List NDP proxies with this name"),
			}, projectFlags),
			Run: m2NDPList,
		},
		cli.Cmd{
			Name: "router ndp proxy set", Help: "Set NDP proxy properties",
			Args:  []cli.Arg{cli.Pos("ndp_proxy", "NDP proxy (name or ID)")},
			Flags: []cli.Flag{cli.Str("name", "New name"), cli.Str("description", "NDP proxy description")},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				return qosSet(c, resNDPProxy, c.Arg("ndp_proxy"), attrs)
			},
		},
		cli.Cmd{Name: "router ndp proxy show", Help: "Show NDP proxy details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("ndp_proxy", "NDP proxy (name or ID)")}, Run: show(resNDPProxy, "ndp_proxy")},

		cli.Cmd{
			Name: "network agent add network", Help: "Add a network to a DHCP agent",
			Args:  []cli.Arg{cli.Pos("agent_id", "Agent (ID)"), cli.Pos("network", "Network (name or ID)")},
			Flags: []cli.Flag{cli.Bool("dhcp", "DHCP agent (default, the only supported type)")},
			Run:   func(c *cli.Ctx) error { return m2AgentHost(c, resNetwork, "network", "dhcp-networks", true) },
		},
		cli.Cmd{
			Name: "network agent remove network", Help: "Remove a network from a DHCP agent",
			Args:  []cli.Arg{cli.Pos("agent_id", "Agent (ID)"), cli.Pos("network", "Network (name or ID)")},
			Flags: []cli.Flag{cli.Bool("dhcp", "DHCP agent (default, the only supported type)")},
			Run:   func(c *cli.Ctx) error { return m2AgentHost(c, resNetwork, "network", "dhcp-networks", false) },
		},
		cli.Cmd{
			Name: "network agent add router", Help: "Add a router to an L3 agent",
			Args: []cli.Arg{cli.Pos("agent_id", "Agent (ID)"), cli.Pos("router", "Router (name or ID)")},
			Flags: []cli.Flag{
				cli.Bool("l3", "L3 agent (default, the only supported type)"),
				cli.Int("ha-chassis-priority", "HA chassis priority, 0-32767 (ML2/OVN L3 agents only)"),
			},
			Run: func(c *cli.Ctx) error { return m2AgentHost(c, resRouter, "router", "l3-routers", true) },
		},
		cli.Cmd{
			Name: "network agent remove router", Help: "Remove a router from an L3 agent",
			Args:  []cli.Arg{cli.Pos("agent_id", "Agent (ID)"), cli.Pos("router", "Router (name or ID)")},
			Flags: []cli.Flag{cli.Bool("l3", "L3 agent (default, the only supported type)")},
			Run:   func(c *cli.Ctx) error { return m2AgentHost(c, resRouter, "router", "l3-routers", false) },
		},
		cli.Cmd{Name: "network agent delete", Help: "Delete network agents", Args: []cli.Arg{cli.PosMany("network_agent", "Network agent (ID)")}, Run: del(resAgent, "network_agent")},
		cli.Cmd{
			Name: "network agent list", Help: "List network agents", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("agent-type", "List only agents of this type").OneOf(agentTypes...),
				cli.Str("host", "List only agents running on this host"),
				cli.Str("network", "List agents hosting this network (name or ID)"),
				cli.Str("router", "List agents hosting this router (name or ID)"),
				cli.Bool("long", "List more fields (HA state with --router)"),
			},
			Excl: [][]string{{"network", "router"}},
			Run:  m2AgentList,
		},
		cli.Cmd{
			Name: "network agent set", Help: "Set network agent properties", Args: agentArg,
			Flags: []cli.Flag{
				cli.Str("description", "Network agent description"),
				cli.Bool("enable", "Enable the network agent"),
				cli.Bool("disable", "Disable the network agent"),
			},
			Excl: enableExcl,
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "description", "description")
				setBool(c, attrs, "enable", "disable", "admin_state_up")
				return qosSet(c, resAgent, c.Arg("network_agent"), attrs)
			},
		},
		cli.Cmd{
			Name: "network agent show", Help: "Show network agent details", Out: cli.OutShow, Args: agentArg,
			Run: func(c *cli.Ctx) error {
				o, err := c.GetRes(resAgent, c.Arg("network_agent"))
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},

		cli.Cmd{
			Name: "network auto allocated topology create", Help: "Create (or show) the auto allocated topology of a project", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("project", "Project (name or ID, default: current project)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Bool("check-resources", "Only validate the requirements, do not create the topology"),
				cli.Bool("or-show", "Accepted for compatibility, the topology is always shown"),
			},
			Run: func(c *cli.Ctx) error {
				path, err := m2TopologyPath(c)
				if err != nil {
					return err
				}
				q := url.Values{}
				if c.Bool("check-resources") {
					q.Set("fields", "dry-run")
				}
				m, err := c.Get(svc, path, q)
				if err != nil {
					return err
				}
				o := cli.Sub(m, "auto_allocated_topology")
				if c.Bool("check-resources") && cli.S(o["id"]) == "dry-run=pass" {
					return c.PrintPairs("dry_run", "pass")
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "network auto allocated topology delete", Help: "Delete the auto allocated topology of a project",
			Flags: []cli.Flag{
				cli.Str("project", "Project (name or ID, default: current project)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				path, err := m2TopologyPath(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, path)
			},
		},

		cli.Cmd{
			Name: "network flavor add profile", Help: "Add a service profile to a network flavor", Args: flavorProfileArgs,
			Run: func(c *cli.Ctx) error {
				fid, err := c.FindID(resNetFlavor, c.Arg("flavor"))
				if err != nil {
					return err
				}
				_, err = c.Post(svc, "/flavors/"+fid+"/service_profiles", M{"service_profile": M{"id": c.Arg("service_profile")}})
				return err
			},
		},
		cli.Cmd{
			Name: "network flavor remove profile", Help: "Remove a service profile from a network flavor", Args: flavorProfileArgs,
			Run: func(c *cli.Ctx) error {
				fid, err := c.FindID(resNetFlavor, c.Arg("flavor"))
				if err != nil {
					return err
				}
				return c.Delete(svc, "/flavors/"+fid+"/service_profiles/"+url.PathEscape(c.Arg("service_profile")))
			},
		},
		cli.Cmd{
			Name: "network flavor create", Help: "Create a network flavor", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Flavor name")},
			Flags: join([]cli.Flag{
				cli.Str("service-type", "Service type the flavor applies to, e.g. VPN (see 'network service provider list')").Req(),
				cli.Str("description", "Flavor description"),
				cli.Bool("enable", "Enable the flavor (default)"),
				cli.Bool("disable", "Disable the flavor"),
			}, projectFlags),
			Excl: enableExcl,
			Run: func(c *cli.Ctx) error {
				attrs := M{"name": c.Arg("name"), "service_type": c.Str("service-type")}
				setStr(c, attrs, "description", "description")
				setBool(c, attrs, "enable", "disable", "enabled")
				return qosCreate(c, resNetFlavor, attrs)
			},
		},
		cli.Cmd{Name: "network flavor delete", Help: "Delete network flavors", Args: []cli.Arg{cli.PosMany("flavor", "Flavor (name or ID)")}, Run: del(resNetFlavor, "flavor")},
		cli.Cmd{
			Name: "network flavor list", Help: "List network flavors", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return qosList(c, resNetFlavor, url.Values{}, cli.Cols("ID", "id", "Name", "name", "Enabled", "enabled",
					"Service Type", "service_type", "Description", "description"))
			},
		},
		cli.Cmd{
			Name: "network flavor set", Help: "Set network flavor properties",
			Args: []cli.Arg{cli.Pos("flavor", "Flavor (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "Flavor description"),
				cli.Bool("enable", "Enable the flavor"),
				cli.Bool("disable", "Disable the flavor"),
			},
			Excl: enableExcl,
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				setBool(c, attrs, "enable", "disable", "enabled")
				return qosSet(c, resNetFlavor, c.Arg("flavor"), attrs)
			},
		},
		cli.Cmd{Name: "network flavor show", Help: "Show network flavor details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("flavor", "Flavor (name or ID)")}, Run: show(resNetFlavor, "flavor")},

		cli.Cmd{
			Name: "network flavor profile create", Help: "Create a network flavor profile", Out: cli.OutShow,
			Flags: profileFlags, Excl: enableExcl,
			Run: func(c *cli.Ctx) error {
				if !c.Has("driver") && !c.Has("metainfo") {
					return cli.Errorf("--driver or --metainfo (or both) is required")
				}
				return qosCreate(c, resNetProfile, m2ProfileAttrs(c))
			},
		},
		cli.Cmd{Name: "network flavor profile delete", Help: "Delete network flavor profiles", Args: []cli.Arg{cli.PosMany("flavor_profile", "Flavor profile (ID)")}, Run: del(resNetProfile, "flavor_profile")},
		cli.Cmd{
			Name: "network flavor profile list", Help: "List network flavor profiles", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return qosList(c, resNetProfile, url.Values{}, cli.Cols("ID", "id", "Driver", "driver", "Enabled", "enabled",
					"Metainfo", "metainfo", "Description", "description"))
			},
		},
		cli.Cmd{
			Name: "network flavor profile set", Help: "Set network flavor profile properties",
			Args:  []cli.Arg{cli.Pos("flavor_profile", "Flavor profile (ID)")},
			Flags: profileFlags, Excl: enableExcl,
			Run: func(c *cli.Ctx) error { return qosSet(c, resNetProfile, c.Arg("flavor_profile"), m2ProfileAttrs(c)) },
		},
		cli.Cmd{Name: "network flavor profile show", Help: "Show network flavor profile details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("flavor_profile", "Flavor profile (ID)")}, Run: show(resNetProfile, "flavor_profile")},
	)
}

func m2NDPCreate(c *cli.Ctx) error {
	rid, err := c.FindID(resRouter, c.Arg("router"))
	if err != nil {
		return err
	}
	pid, err := c.FindID(resPort, c.Str("port"))
	if err != nil {
		return err
	}
	attrs := M{"router_id": rid, "port_id": pid}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "ip-address", "ip_address")
	setStr(c, attrs, "description", "description")
	o, err := create(c, resNDPProxy, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func m2NDPList(c *cli.Ctx) error {
	q := url.Values{}
	for flag, r := range map[string]cli.Res{"router": resRouter, "port": resPort} {
		if v := c.Str(flag); v != "" {
			id, err := c.FindID(r, v)
			if err != nil {
				return err
			}
			q.Set(flag+"_id", id)
		}
	}
	for _, f := range []string{"ip-address", "name"} {
		if v := c.Str(f); v != "" {
			q.Set(map[string]string{"ip-address": "ip_address", "name": "name"}[f], v)
		}
	}
	return qosList(c, resNDPProxy, q, cli.Cols("ID", "id", "Name", "name", "Router ID", "router_id", "IP Address", "ip_address", "Project", "project_id"))
}

func m2AgentHost(c *cli.Ctx, r cli.Res, arg, sub string, add bool) error {
	id, err := c.FindID(r, c.Arg(arg))
	if err != nil {
		return err
	}
	path := "/agents/" + url.PathEscape(c.Arg("agent_id")) + "/" + sub
	if add {
		body := M{arg + "_id": id}
		setInt(c, body, "ha-chassis-priority", "ha_chassis_priority")
		_, err = c.Post(svc, path, body)
		return err
	}
	return c.Delete(svc, path+"/"+id)
}

func m2AgentList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Agent Type", "agent_type", "Host", "host", "Availability Zone", "availability_zone",
		"Alive", "alive", "State", "admin_state_up", "Binary", "binary")
	cols[4].Fmt = func(v any, _ M) any {
		if cli.Truthy(v) {
			return ":-)"
		}
		return "XXX"
	}
	cols[5].Fmt = adminState
	var path string
	switch {
	case c.Has("network"):
		id, err := c.FindID(resNetwork, c.Str("network"))
		if err != nil {
			return err
		}
		path = "/networks/" + id + "/dhcp-agents"
	case c.Has("router"):
		id, err := c.FindID(resRouter, c.Str("router"))
		if err != nil {
			return err
		}
		path = "/routers/" + id + "/l3-agents"
		if c.Bool("long") {
			cols = append(cols, cli.Cols("HA State", "ha_state")...)
		}
	}
	q := url.Values{}
	if t := c.Str("agent-type"); t != "" {
		q.Set("agent_type", m2AgentTypes[t])
	}
	if h := c.Str("host"); h != "" {
		q.Set("host", h)
	}
	if path == "" {
		path = "/agents"
		fields(q, cols)
	}
	items, err := c.GetAll(svc, path, "agents", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func m2TopologyPath(c *cli.Ctx) (string, error) {
	id, err := c.ProjectFlag("project")
	if err != nil {
		return "", err
	}
	if id == "" {
		s, err := c.Session()
		if err != nil {
			return "", err
		}
		id = s.ProjectID()
	}
	return "/auto-allocated-topology/" + url.PathEscape(id), nil
}

func m2ProfileAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "description", "description")
	setStr(c, attrs, "driver", "driver")
	setStr(c, attrs, "metainfo", "metainfo")
	setBool(c, attrs, "enable", "disable", "enabled")
	return attrs
}
