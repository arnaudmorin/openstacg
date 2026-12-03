package baremetal

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var provisionStates = []string{"enroll", "verifying", "manageable", "inspecting", "inspect wait", "inspect failed",
	"cleaning", "clean wait", "clean failed", "available", "deploying", "wait call-back", "deploy failed", "active",
	"deleting", "error", "adopting", "adopt failed", "rescuing", "rescue wait", "rescue failed", "rescue",
	"unrescuing", "unrescue failed", "servicing", "service wait", "service failed", "deploy hold", "clean hold", "service hold"}

func nodeAttrs() []attr {
	as := []attr{
		{flag: "driver", key: "driver", help: "Driver used to control the node", req: true, noUnset: true},
		{flag: "name", key: "name", help: "Unique name for the node"},
		{flag: "uuid", key: "uuid", help: "Unique UUID for the node", noSet: true},
		{flag: "chassis-uuid", key: "chassis_uuid", help: "UUID of the chassis the node belongs to"},
		{flag: "description", key: "description", help: "Description of the node"},
		{flag: "resource-class", key: "resource_class", help: "Resource class for mapping the node to a flavor"},
		{flag: "conductor-group", key: "conductor_group", help: "Conductor group the node belongs to"},
		{flag: "owner", key: "owner", help: "Owner of the node"},
		{flag: "lessee", key: "lessee", help: "Lessee of the node"},
		{flag: "shard", key: "shard", help: "Shard of the node"},
		{flag: "parent-node", key: "parent_node", help: "Parent node (UUID or name)"},
		{flag: "instance-uuid", key: "instance_uuid", help: "UUID of the instance deployed on the node"},
		{flag: "instance-name", key: "instance_name", help: "Name of the instance deployed on the node"},
		{flag: "network-data", key: "network_data", help: "Network configuration of the node", kind: aJSON},
		{flag: "automated-clean", key: "automated_clean", help: "Enable automated cleaning for the node", kind: aOn},
		{flag: "disable-power-off", key: "disable_power_off", help: "Never power off the node (except for reboots)", kind: aOn, off: "enable-power-off"},
		{flag: "protected", key: "protected", help: "Protect the node from undeploying, rebuilding and deletion", kind: aOn, noCreate: true},
		{flag: "protected-reason", key: "protected_reason", help: "Reason for protecting the node", noCreate: true},
		{flag: "retired", key: "retired", help: "Mark the node as retired", kind: aOn, noCreate: true},
		{flag: "retired-reason", key: "retired_reason", help: "Reason for retiring the node", noCreate: true},
		{flag: "driver-info", key: "driver_info", help: "Driver property", kind: aKV},
		{flag: "property", key: "properties", help: "Node property", kind: aKV},
		{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
		{flag: "instance-info", key: "instance_info", help: "Instance property", kind: aKV},
	}
	for _, i := range interfaceNames {
		as = append(as, attr{flag: i + "-interface", key: i + "_interface", help: strings.ToUpper(i[:1]) + i[1:] + " interface used by the node"})
	}
	return as
}

var nodeShort = cols("uuid", "name", "instance_uuid", "power_state", "provision_state", "maintenance")

var nodeLong = cols("uuid", "name", "instance_uuid", "power_state", "provision_state", "maintenance", "driver",
	"resource_class", "conductor_group", "conductor", "owner", "lessee", "shard", "fault", "maintenance_reason",
	"retired", "protected", "target_power_state", "target_provision_state", "last_error", "created_at", "updated_at")

func nodeArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("node", help)} }

func init() {
	as := nodeAttrs()
	n := crud{r: resNode, prefix: "baremetal node", arg: "node", attrs: as,
		list: cli.Cmd{
			Flags: join([]cli.Flag{
				cli.Bool("maintenance", "List nodes in maintenance mode"),
				cli.Bool("no-maintenance", "List nodes not in maintenance mode"),
				cli.Bool("retired", "List retired nodes"),
				cli.Bool("no-retired", "List nodes that are not retired"),
				cli.Bool("associated", "List nodes associated with an instance"),
				cli.Bool("unassociated", "List nodes not associated with an instance"),
				cli.Str("provision-state", "List nodes in this provision state").OneOf(provisionStates...),
				cli.Str("driver", "List nodes using this driver"),
				cli.Str("resource-class", "List nodes using this resource class"),
				cli.Str("conductor-group", "List nodes in this conductor group"),
				cli.Str("conductor", "List nodes managed by this conductor"),
				cli.Str("fault", "List nodes with this fault").OneOf("power failure", "clean failure", "rescue abort failure", "service failure"),
				cli.Str("owner", "List nodes with this owner"),
				cli.Str("lessee", "List nodes with this lessee"),
				cli.List("shard", "List nodes in this shard (repeatable)"),
				cli.Bool("sharded", "List nodes that have a shard"),
				cli.Bool("unsharded", "List nodes that have no shard"),
				cli.Str("description-contains", "List nodes whose description contains this text"),
				cli.Str("instance-name", "List nodes with this instance name"),
				cli.Bool("include-children", "Include child nodes"),
				cli.Str("parent-node", "List the children of this node"),
				longFlag,
			}, pageFlags),
			Excl: [][]string{{"maintenance", "no-maintenance"}, {"retired", "no-retired"}, {"associated", "unassociated"},
				{"shard", "sharded", "unsharded"}},
			Run: nodeList,
		},
	}
	cmds := n.cmds()
	for i := range cmds {
		switch cmds[i].Name {
		case "baremetal node show":
			cmds[i].Args = []cli.Arg{cli.Pos("node", "The node (UUID or name), or the instance UUID with --instance")}
			cmds[i].Flags = append(cmds[i].Flags, cli.Bool("instance", "The argument is an instance UUID"))
			cmds[i].Run = nodeShow
		case "baremetal node set":
			cmds[i].Flags = append(cmds[i].Flags, cli.Str("target-raid-config", "Target RAID configuration (JSON, or a JSON/YAML file)"))
			cmds[i].Run = nodeSet
		case "baremetal node unset":
			cmds[i].Flags = append(cmds[i].Flags, cli.Bool("target-raid-config", "Unset the target RAID configuration"))
			cmds[i].Run = nodeUnset
		}
	}
	cli.Register("baremetal", cmds...)
}

func nodeList(c *cli.Ctx) error {
	q := url.Values{}
	queryOnOff(c, q, "maintenance", "no-maintenance", "maintenance")
	queryOnOff(c, q, "retired", "no-retired", "retired")
	queryOnOff(c, q, "associated", "unassociated", "associated")
	queryOnOff(c, q, "sharded", "unsharded", "sharded")
	queryOnOff(c, q, "include-children", "", "include_children")
	for flag, key := range map[string]string{"provision-state": "provision_state", "driver": "driver",
		"resource-class": "resource_class", "conductor-group": "conductor_group", "conductor": "conductor",
		"fault": "fault", "owner": "owner", "lessee": "lessee", "description-contains": "description_contains",
		"instance-name": "instance_name", "parent-node": "parent_node"} {
		queryStr(c, q, flag, key)
	}
	if s := c.List("shard"); len(s) > 0 {
		q.Set("shard", strings.Join(s, ","))
	}
	return list(c, resNode.path, resNode.key, q, nodeShort, nodeLong)
}

func nodeShow(c *cli.Ctx) error {
	if !c.Bool("instance") {
		return showCmd(resNode, "node")(c)
	}
	m, err := c.Get(svc, "/nodes/detail", url.Values{"instance_uuid": {c.Arg("node")}})
	if err != nil {
		return err
	}
	nodes := cli.Maps(m["nodes"])
	if len(nodes) == 0 {
		return &cli.NotFoundError{What: "node with instance", Ref: c.Arg("node")}
	}
	return c.PrintObj(clean(nodes[0]))
}

func nodeSet(c *cli.Ctx) error {
	ref := c.Arg("node")
	if c.Has("target-raid-config") {
		v, err := jsonArg(c.Str("target-raid-config"))
		if err != nil {
			return err
		}
		if _, err := c.Put(svc, resNode.item(ref)+"/states/raid", v); err != nil {
			return notFound(err, resNode, ref)
		}
	}
	return setCmd(resNode, "node", nodeAttrs())(c)
}

func nodeUnset(c *cli.Ctx) error {
	ref := c.Arg("node")
	if c.Bool("target-raid-config") {
		if _, err := c.Put(svc, resNode.item(ref)+"/states/raid", M{}); err != nil {
			return notFound(err, resNode, ref)
		}
	}
	return unsetCmd(resNode, "node", nodeAttrs())(c)
}
