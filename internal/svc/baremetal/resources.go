package baremetal

import (
	"net/url"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var portAttrs = []attr{
	{flag: "node", key: "node_uuid", help: "Node the port belongs to (UUID or name)", kind: aNode, req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the port", noSet: true},
	{flag: "address", key: "address", help: "MAC address of the port", noCreate: true, noUnset: true},
	{flag: "name", key: "name", help: "Name of the port"},
	{flag: "description", key: "description", help: "Description of the port"},
	{flag: "port-group", key: "portgroup_uuid", help: "UUID of the port group of the port"},
	{flag: "pxe-enabled", key: "pxe_enabled", help: "Whether PXE is enabled on the port", kind: aBool, noUnset: true},
	{flag: "physical-network", key: "physical_network", help: "Physical network of the port"},
	{flag: "is-smartnic", key: "is_smartnic", help: "The port is a Smart NIC port", kind: aOn},
	{flag: "vendor", key: "vendor", help: "Vendor of the port"},
	{flag: "category", key: "category", help: "Category of the port"},
	{flag: "local-link-connection", key: "local_link_connection", help: "Local link connection: switch_id, port_id, switch_info...", kind: aKV},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var portgroupAttrs = []attr{
	{flag: "node", key: "node_uuid", help: "Node the port group belongs to (UUID or name)", kind: aNode, req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the port group", noSet: true},
	{flag: "address", key: "address", help: "MAC address of the port group"},
	{flag: "name", key: "name", help: "Name of the port group"},
	{flag: "mode", key: "mode", help: "Bonding mode of the port group"},
	{flag: "physical-network", key: "physical_network", help: "Physical network of the port group"},
	{flag: "category", key: "category", help: "Category of the port group"},
	{flag: "support-standalone-ports", key: "standalone_ports_supported", help: "Ports of the port group can be used as standalone ports", kind: aOn, off: "unsupport-standalone-ports", noUnset: true},
	{flag: "property", key: "properties", help: "Port group property", kind: aKV},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var connectorAttrs = []attr{
	{flag: "node", key: "node_uuid", help: "Node the volume connector belongs to (UUID or name)", kind: aNode, req: true, noUnset: true},
	{flag: "type", key: "type", help: "Type of the volume connector (iqn, ip, mac, wwnn, wwpn, port, portgroup)", req: true, noUnset: true},
	{flag: "connector-id", key: "connector_id", help: "ID of the volume connector for its type", req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the volume connector", noSet: true},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var targetAttrs = []attr{
	{flag: "node", key: "node_uuid", help: "Node the volume target belongs to (UUID or name)", kind: aNode, req: true, noUnset: true},
	{flag: "type", key: "volume_type", help: "Type of the volume target, e.g. iscsi, fibre_channel", req: true, noUnset: true},
	{flag: "boot-index", key: "boot_index", help: "Boot index of the volume target", kind: aInt, req: true, noUnset: true},
	{flag: "volume-id", key: "volume_id", help: "ID of the volume", req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the volume target", noSet: true},
	{flag: "property", key: "properties", help: "Volume target property", kind: aKV},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var allocationAttrs = []attr{
	{flag: "resource-class", key: "resource_class", help: "Resource class of the nodes to allocate", noSet: true},
	{flag: "trait", key: "traits", help: "Trait the node must have", kind: aList, noSet: true},
	{flag: "candidate-node", key: "candidate_nodes", help: "Node to pick from (UUID or name)", kind: aList, noSet: true},
	{flag: "node", key: "node", help: "Backfill this already deployed node (UUID or name)", noSet: true},
	{flag: "owner", key: "owner", help: "Owner of the allocation", noSet: true},
	{flag: "uuid", key: "uuid", help: "UUID of the allocation", noSet: true},
	{flag: "name", key: "name", help: "Name of the allocation"},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var templateAttrs = []attr{
	{flag: "name", key: "name", help: "Name of the deploy template (a trait name)", noCreate: true, noUnset: true},
	{flag: "steps", key: "steps", help: "Deploy steps", kind: aJSON, req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the deploy template", noSet: true},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var runbookAttrs = []attr{
	{flag: "name", key: "name", help: "Name of the runbook (starting with CUSTOM_)", req: true, noUnset: true},
	{flag: "steps", key: "steps", help: "Runbook steps", kind: aJSON, req: true, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the runbook", noSet: true},
	{flag: "owner", key: "owner", help: "Owner of the runbook"},
	{flag: "public", key: "public", help: "Make the runbook public", kind: aOn, off: "private", noUnset: true},
	{flag: "disable-ramdisk", key: "disable_ramdisk", help: "Do not boot the ramdisk while running the steps", kind: aOn, off: "enable-ramdisk", noUnset: true},
	{flag: "extra", key: "extra", help: "Extra property", kind: aKV},
}

var ruleAttrs = []attr{
	{flag: "description", key: "description", help: "Description of the rule"},
	{flag: "conditions", key: "conditions", help: "Conditions of the rule", kind: aJSON},
	{flag: "actions", key: "actions", help: "Actions of the rule", kind: aJSON, req: true, noUnset: true},
	{flag: "phase", key: "phase", help: "Phase the rule runs in (default main)"},
	{flag: "priority", key: "priority", help: "Priority of the rule (default 0)", kind: aInt},
	{flag: "sensitive", key: "sensitive", help: "Hide the conditions and actions of the rule", kind: aOn, noUnset: true},
	{flag: "uuid", key: "uuid", help: "UUID of the rule", noSet: true},
}

func setFirstArg(key string) func(c *cli.Ctx, body M) error {
	return func(c *cli.Ctx, body M) error {
		body[key] = c.Arg(key)
		return nil
	}
}

func init() {
	var cmds []cli.Cmd
	for _, x := range []crud{
		{r: resPort, prefix: "baremetal port", arg: "port", attrs: portAttrs,
			cArgs: []cli.Arg{cli.Pos("address", "MAC address of the port")}, create: setFirstArg("address"),
			list: cli.Cmd{Flags: join([]cli.Flag{
				cli.Str("address", "List the port with this MAC address"),
				cli.Str("node", "List the ports of this node (UUID or name)"),
				cli.Str("port-group", "List the ports of this port group (UUID or name)"),
				cli.List("shard", "List the ports of nodes in this shard (repeatable)"),
				cli.List("conductor-group", "List the ports of nodes in this conductor group (repeatable)"),
				longFlag}, pageFlags),
				Excl: [][]string{{"node", "port-group"}},
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					queryStr(c, q, "address", "address")
					queryStr(c, q, "node", "node")
					queryStr(c, q, "port-group", "portgroup")
					queryJoin(c, q, "shard", "shard")
					queryJoin(c, q, "conductor-group", "conductor_group")
					return list(c, resPort.path, resPort.key, q, cols("uuid", "address", "name"),
						cols("uuid", "address", "name", "node_uuid", "portgroup_uuid", "pxe_enabled", "physical_network",
							"local_link_connection", "is_smartnic", "vendor", "category", "description", "extra",
							"internal_info", "created_at", "updated_at"))
				}}},
		{r: resPortgroup, prefix: "baremetal port group", arg: "port_group", attrs: portgroupAttrs,
			list: cli.Cmd{Flags: join([]cli.Flag{
				cli.Str("address", "List the port group with this MAC address"),
				cli.Str("node", "List the port groups of this node (UUID or name)"),
				cli.List("conductor-group", "List the port groups of nodes in this conductor group (repeatable)"),
				longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					queryStr(c, q, "address", "address")
					queryStr(c, q, "node", "node")
					queryJoin(c, q, "conductor-group", "conductor_group")
					return list(c, resPortgroup.path, resPortgroup.key, q, cols("uuid", "address", "name"),
						cols("uuid", "address", "name", "node_uuid", "mode", "standalone_ports_supported", "physical_network",
							"category", "properties", "extra", "internal_info", "created_at", "updated_at"))
				}}},
		{r: resConnector, prefix: "baremetal volume connector", arg: "volume_connector", attrs: connectorAttrs, uuidOnly: true,
			list: cli.Cmd{Flags: join([]cli.Flag{cli.Str("node", "List the volume connectors of this node (UUID or name)"), longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					queryStr(c, q, "node", "node")
					return list(c, resConnector.path, resConnector.key, q, cols("uuid", "node_uuid", "type", "connector_id"),
						cols("uuid", "node_uuid", "type", "connector_id", "extra", "created_at", "updated_at"))
				}}},
		{r: resTarget, prefix: "baremetal volume target", arg: "volume_target", attrs: targetAttrs, uuidOnly: true,
			list: cli.Cmd{Flags: join([]cli.Flag{cli.Str("node", "List the volume targets of this node (UUID or name)"), longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					queryStr(c, q, "node", "node")
					return list(c, resTarget.path, resTarget.key, q, cols("uuid", "node_uuid", "volume_type", "boot_index", "volume_id"),
						cols("uuid", "node_uuid", "volume_type", "boot_index", "volume_id", "properties", "extra", "created_at", "updated_at"))
				}}},
		{r: resAllocation, prefix: "baremetal allocation", arg: "allocation", attrs: allocationAttrs,
			list: cli.Cmd{Flags: join([]cli.Flag{
				cli.Str("node", "List the allocations of this node (UUID or name)"),
				cli.Str("resource-class", "List the allocations with this resource class"),
				cli.Str("state", "List the allocations in this state").OneOf("allocating", "active", "error"),
				cli.Str("owner", "List the allocations with this owner"),
				longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					for _, k := range []string{"node", "resource-class", "state", "owner"} {
						queryStr(c, q, k, strings.ReplaceAll(k, "-", "_"))
					}
					return list(c, resAllocation.path, resAllocation.key, q, cols("uuid", "name", "resource_class", "state", "node_uuid"),
						cols("uuid", "name", "resource_class", "state", "node_uuid", "candidate_nodes", "traits", "owner",
							"last_error", "extra", "created_at", "updated_at"))
				}}},
		{r: resTemplate, prefix: "baremetal deploy template", arg: "template", attrs: templateAttrs,
			cArgs: []cli.Arg{cli.Pos("name", "Name of the deploy template (a trait name)")}, create: setFirstArg("name"),
			list: cli.Cmd{Flags: join([]cli.Flag{longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					return list(c, resTemplate.path, resTemplate.key, nil, cols("uuid", "name"),
						cols("uuid", "name", "steps", "extra", "created_at", "updated_at"))
				}}},
		{r: resRunbook, prefix: "baremetal runbook", arg: "runbook", attrs: runbookAttrs,
			list: cli.Cmd{Flags: join([]cli.Flag{longFlag}, pageFlags),
				Run: func(c *cli.Ctx) error {
					return list(c, resRunbook.path, resRunbook.key, nil, cols("uuid", "name"),
						cols("uuid", "name", "owner", "public", "disable_ramdisk", "steps", "extra", "created_at", "updated_at"))
				}}},
		{r: resRule, prefix: "baremetal inspection rule", arg: "rule", attrs: ruleAttrs,
			list: cli.Cmd{Flags: []cli.Flag{cli.Str("phase", "List the rules of this phase"), longFlag},
				Run: func(c *cli.Ctx) error {
					q := url.Values{}
					queryStr(c, q, "phase", "phase")
					return listing(c, resRule.path, resRule.key, q, cols("uuid", "description", "phase", "priority", "sensitive"),
						cols("uuid", "description", "phase", "priority", "sensitive", "conditions", "actions", "created_at", "updated_at"), false)
				}}},
	} {
		cmds = append(cmds, x.cmds()...)
	}
	for i := range cmds {
		if cmds[i].Name == "baremetal allocation create" {
			cmds[i].Flags = append(cmds[i].Flags, waitFlag)
			cmds[i].Run = allocationCreate
		}
	}

	driver := []cli.Arg{cli.Pos("driver", "Name of the driver")}
	cmds = append(cmds,
		cli.Cmd{Name: "baremetal driver list", Help: "List the enabled drivers", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("type", "Type of driver").OneOf("classic", "dynamic"), longFlag},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "type", "type")
				long := cols("name", "type", "hosts")
				for _, i := range interfaceNames {
					long = append(long, cli.Col{Title: "default_" + i + "_interface", Key: "default_" + i + "_interface"})
				}
				return list(c, resDriver.path, resDriver.key, q, cols("name", "hosts"), long)
			}},
		cli.Cmd{Name: "baremetal driver show", Help: "Show driver details", Out: cli.OutShow, Args: driver,
			Flags: []cli.Flag{fieldsFlag}, Run: showCmd(resDriver, "driver")},
		cli.Cmd{Name: "baremetal driver property list", Help: "List the driver_info properties of a driver", Out: cli.OutList, Args: driver,
			Run: func(c *cli.Ctx) error { return describe(c, "/properties") }},
		cli.Cmd{Name: "baremetal driver raid property list", Help: "List the RAID logical disk properties of a driver", Out: cli.OutList, Args: driver,
			Run: func(c *cli.Ctx) error { return describe(c, "/raid/logical_disk_properties") }},
		cli.Cmd{Name: "baremetal driver passthru list", Help: "List the vendor passthru methods of a driver", Out: cli.OutList, Args: driver,
			Run: func(c *cli.Ctx) error {
				m, err := driverGet(c, "/vendor_passthru/methods")
				if err != nil {
					return err
				}
				return printMethods(c, m)
			}},
		cli.Cmd{Name: "baremetal driver passthru call", Help: "Call a vendor passthru method of a driver",
			Args: append(driver, cli.Pos("method", "Method name")), Flags: passthruFlags,
			Run: func(c *cli.Ctx) error { return passthru(c, resDriver.item(c.Arg("driver"))) }},

		cli.Cmd{Name: "baremetal conductor list", Help: "List the conductors", Out: cli.OutList,
			Flags: join([]cli.Flag{longFlag}, pageFlags),
			Run: func(c *cli.Ctx) error {
				return list(c, resConductor.path, resConductor.key, nil, cols("hostname", "conductor_group", "alive"),
					cols("hostname", "conductor_group", "alive", "drivers", "created_at", "updated_at"))
			}},
		cli.Cmd{Name: "baremetal conductor show", Help: "Show conductor details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("conductor", "Hostname of the conductor")}, Flags: []cli.Flag{fieldsFlag},
			Run: showCmd(resConductor, "conductor")},
		cli.Cmd{Name: "baremetal shard list", Help: "List the shards and their node count", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetPage(svc, "/shards", "shards", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols("name", "count"))
			}},
	)
	cli.Register("baremetal", cmds...)
}

func queryJoin(c *cli.Ctx, q url.Values, flag, key string) {
	if v := c.List(flag); len(v) > 0 {
		q.Set(key, strings.Join(v, ","))
	}
}

func allocationCreate(c *cli.Ctx) error {
	body, err := createBody(c, allocationAttrs)
	if err != nil {
		return err
	}
	if !c.Has("resource-class") && !c.Has("node") {
		return cli.Errorf("--resource-class is required unless --node is given")
	}
	o, err := c.Post(svc, resAllocation.path, body)
	if err != nil {
		return err
	}
	if c.Bool("wait") {
		if o, err = waitAllocation(c, cli.S(o["uuid"])); err != nil {
			return err
		}
	}
	return c.PrintObj(clean(o))
}

// describe prints a driver map of property name to description.
func describe(c *cli.Ctx, sub string) error {
	m, err := driverGet(c, sub)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]M, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, M{"property": k, "description": m[k]})
	}
	return c.PrintList(rows, cols("property", "description"))
}

func driverGet(c *cli.Ctx, sub string) (M, error) {
	ref := c.Arg("driver")
	m, err := c.Get(svc, resDriver.item(ref)+sub, nil)
	return m, notFound(err, resDriver, ref)
}
