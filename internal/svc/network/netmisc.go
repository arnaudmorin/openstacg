package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var resSGStatefulness = cli.Res{Svc: svc, Path: "/security-groups-default-statefulness", Key: "security_groups_default_statefulness",
	ListKey: "security_groups_default_statefulness", Name: "security group default statefulness setting", NoFilter: true}

func init() {
	state := gspec{
		cmd: "security group default statefulness", what: "security group default statefulness setting", arg: "setting",
		r: resSGStatefulness, project: true,
		fields: []gf{{flag: "stateful", off: "stateless", key: "stateful", help: "New security groups are stateful", kind: gBool, mode: gCU}},
		cols:   []string{"ID", "id", "Project", "project_id", "Stateful", "stateful"},
	}
	portArg := cli.Pos("port", "Port (name or ID)")
	hostArgs := []cli.Arg{portArg, cli.Pos("host", "Host of the binding")}
	subport := []cli.Arg{cli.Pos("trunk", "Trunk (name or ID)"), cli.Pos("port", "Subport (name or ID)")}
	onboard := []cli.Arg{cli.Pos("network", "Network whose subnets are onboarded (name or ID)"), cli.Pos("subnet_pool", "Target subnet pool (name or ID)")}
	cmds := append(state.cmds(),
		cli.Cmd{
			Name: "port binding list", Help: "List the bindings of a port", Out: cli.OutList, Args: []cli.Arg{portArg},
			Flags: []cli.Flag{
				cli.Str("host", "Filter by host"),
				cli.Str("status", "Filter by status").OneOf("ACTIVE", "INACTIVE"),
				cli.Str("vif-type", "Filter by VIF type"),
				cli.Str("vnic-type", "Filter by VNIC type"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				q := url.Values{}
				for _, f := range []string{"host", "status", "vif-type", "vnic-type"} {
					if v := c.Str(f); v != "" {
						q.Set(map[string]string{"host": "host", "status": "status", "vif-type": "vif_type", "vnic-type": "vnic_type"}[f], v)
					}
				}
				items, err := c.GetAll(svc, "/ports/"+id+"/bindings", "bindings", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Host", "host", "Status", "status", "VIF Type", "vif_type", "VNIC Type", "vnic_type", "Profile", "profile"))
			},
		},
		cli.Cmd{
			Name: "port binding create", Help: "Create an inactive binding of a port on a host", Out: cli.OutShow, Args: []cli.Arg{portArg},
			Flags: []cli.Flag{
				cli.Str("host", "Host to bind the port to").Req(),
				cli.Str("vnic-type", "VNIC type").OneOf("direct", "direct-physical", "macvtap", "normal", "baremetal", "virtio-forwarder", "vdpa", "remote-managed"),
				cli.KV("profile", "Binding profile entry (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				b := M{"host": c.Str("host")}
				setStr(c, b, "vnic-type", "vnic_type")
				if c.Has("profile") {
					b["profile"] = c.KVAny("profile")
				}
				m, err := c.Post(svc, "/ports/"+id+"/bindings", M{"binding": b})
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "binding"))
			},
		},
		cli.Cmd{
			Name: "port binding activate", Help: "Activate the binding of a port on a host", Out: cli.OutShow, Args: hostArgs,
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				m, err := c.Put(svc, "/ports/"+id+"/bindings/"+url.PathEscape(c.Arg("host"))+"/activate", nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "binding"))
			},
		},
		cli.Cmd{
			Name: "port binding delete", Help: "Delete the inactive binding of a port on a host", Args: hostArgs,
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				return c.Delete(svc, "/ports/"+id+"/bindings/"+url.PathEscape(c.Arg("host")))
			},
		},
		cli.Cmd{
			Name: "floating ip pool list", Help: "List the subnets floating IPs can be allocated from", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/floatingip_pools", "floatingip_pools", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Network ID", "network_id", "Subnet ID", "subnet_id", "Subnet Name", "subnet_name", "CIDR", "cidr", "Project", "project_id"))
			},
		},
		cli.Cmd{
			Name: "network agent router set", Help: "Set properties of a router hosted by an L3 agent",
			Args:  []cli.Arg{cli.Pos("agent_id", "L3 agent (ID)"), cli.Pos("router", "Router (name or ID)")},
			Flags: []cli.Flag{cli.Int("ha-chassis-priority", "HA chassis priority, 0-32767 (ML2/OVN L3 agents only)").Req()},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resRouter, c.Arg("router"))
				if err != nil {
					return err
				}
				_, err = c.Put(svc, "/agents/"+url.PathEscape(c.Arg("agent_id"))+"/l3-routers/"+id, M{"ha_chassis_priority": c.Int("ha-chassis-priority")})
				return err
			},
		},
		cli.Cmd{
			Name: "network trunk subport add", Help: "Add a subport to a network trunk", Args: subport,
			Flags: []cli.Flag{
				cli.Str("segmentation-type", "Segmentation type, e.g. vlan or inherit"),
				cli.Int("segmentation-id", "Segmentation ID"),
			},
			Run: func(c *cli.Ctx) error { return trunkSubport(c, "add_subports") },
		},
		cli.Cmd{
			Name: "network trunk subport remove", Help: "Remove a subport from a network trunk", Args: subport,
			Run: func(c *cli.Ctx) error { return trunkSubport(c, "remove_subports") },
		},
		cli.Cmd{
			Name: "network trunk subport list", Help: "List the subports of a network trunk", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("trunk", "Trunk (name or ID)")},
			Run: func(c *cli.Ctx) error {
				tid, err := c.FindID(resTrunk, c.Arg("trunk"))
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
		cli.Cmd{Name: "subnet pool add network", Help: "Onboard the subnets of a network into a subnet pool", Args: onboard, Run: poolOnboard},
		cli.Cmd{Name: "network onboard subnet", Help: "Onboard the subnets of a network into a subnet pool (deprecated: use 'subnet pool add network')", Args: onboard, Run: poolOnboard},
	)
	cli.Register("network", cmds...)
}

func trunkSubport(c *cli.Ctx, action string) error {
	tid, err := c.FindID(resTrunk, c.Arg("trunk"))
	if err != nil {
		return err
	}
	pid, err := c.FindID(resPort, c.Arg("port"))
	if err != nil {
		return err
	}
	sp := M{"port_id": pid}
	setStr(c, sp, "segmentation-type", "segmentation_type")
	setInt(c, sp, "segmentation-id", "segmentation_id")
	_, err = c.Put(svc, "/trunks/"+tid+"/"+action, M{"sub_ports": []any{sp}})
	return err
}

func poolOnboard(c *cli.Ctx) error {
	pid, err := c.FindID(resSubnetPool, c.Arg("subnet_pool"))
	if err != nil {
		return err
	}
	nid, err := c.FindID(resNetwork, c.Arg("network"))
	if err != nil {
		return err
	}
	_, err = c.Put(svc, "/subnetpools/"+pid+"/onboard_network_subnets", M{"network_id": nid})
	return err
}
