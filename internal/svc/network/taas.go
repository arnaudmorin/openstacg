package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resTapService = res("/taas/tap_services", "tap_service", "tap_services", "tap service")
	resTapFlow    = res("/taas/tap_flows", "tap_flow", "tap_flows", "tap flow")
	resTapMirror  = res("/taas/tap_mirrors", "tap_mirror", "tap_mirrors", "tap mirror")
	resLog        = res("/log/logs", "log", "logs", "network log")
)

func init() {
	nameDesc := func(what string) []gf {
		return []gf{
			{flag: "name", key: "name", help: what + " name", mode: gCU},
			{flag: "description", key: "description", help: what + " description", mode: gCU},
		}
	}
	service := gspec{
		cmd: "tap service", what: "tap service", arg: "tap_service", r: resTapService, project: true, update: "update",
		fields: append(nameDesc("Tap service"),
			gf{flag: "port", key: "port_id", help: "Port the mirrored traffic is sent to (name or ID)", kind: gRef, res: &resPort, req: true, mode: gC}),
		cols: []string{"ID", "id", "Name", "name", "Port", "port_id", "Status", "status", "Project", "project_id"},
	}
	flow := gspec{
		cmd: "tap flow", what: "tap flow", arg: "tap_flow", r: resTapFlow, project: true, update: "update",
		fields: append(nameDesc("Tap flow"),
			gf{flag: "port", key: "source_port", help: "Port to mirror (name or ID)", kind: gRef, res: &resPort, req: true, mode: gC},
			gf{flag: "tap-service", key: "tap_service_id", help: "Tap service (name or ID)", kind: gRef, res: &resTapService, req: true, mode: gC},
			gf{flag: "direction", key: "direction", help: "Direction of the mirrored traffic", oneOf: []string{"IN", "OUT", "BOTH"}, req: true, mode: gC},
			gf{flag: "vlan-filter", key: "vlan_filter", help: "VLAN IDs to mirror, e.g. 1-5,9,18,27-30", mode: gC},
		),
		cols: []string{"ID", "id", "Name", "name", "Status", "status", "Direction", "direction", "Source Port", "source_port",
			"Tap Service", "tap_service_id", "VLAN Filter", "vlan_filter", "Project", "project_id"},
	}
	mirror := gspec{
		cmd: "tap mirror", what: "tap mirror", arg: "tap_mirror", r: resTapMirror, project: true, update: "update",
		fields: append(nameDesc("Tap mirror"),
			gf{flag: "port", key: "port_id", help: "Port to mirror (name or ID)", kind: gRef, res: &resPort, req: true, mode: gC},
			gf{flag: "directions", key: "directions", help: "Direction and tunnel ID, e.g. IN=101 (repeatable)", kind: gKVInt, meta: "<IN|OUT>=<tunnel-id>", req: true, mode: gC},
			gf{flag: "remote-ip", key: "remote_ip", help: "Remote IP where the mirrored traffic is sent", req: true, mode: gC},
			gf{flag: "mirror-type", key: "mirror_type", help: "Mirroring tunnel type", oneOf: []string{"erspanv1", "gre"}, req: true, mode: gC},
		),
		cols: []string{"ID", "id", "Name", "name", "Port", "port_id", "Directions", "directions", "Remote IP", "remote_ip", "Mirror Type", "mirror_type", "Project", "project_id"},
	}
	log := gspec{
		cmd: "network log", what: "network log", arg: "network_log", r: resLog, named: true, project: true,
		fields: []gf{
			{flag: "name", key: "name", help: "New name", mode: gU},
			{flag: "description", key: "description", help: "Network log description", mode: gCU},
			{flag: "enable", off: "disable", key: "enabled", help: "Enable the log", kind: gBool, mode: gCU},
			{flag: "event", key: "event", help: "Event to log", oneOf: []string{"ALL", "ACCEPT", "DROP"}, mode: gC},
			{flag: "resource-type", key: "resource_type", help: "Logged resource type (see 'network loggable resources list'), e.g. security_group", req: true, mode: gC},
			{flag: "resource", key: "resource_id", help: "Logged resource, of --resource-type (name or ID)", mode: gC},
			{flag: "target", key: "target_id", help: "Port to log (name or ID)", kind: gRef, res: &resPort, mode: gC},
		},
		preCreate: func(c *cli.Ctx, attrs M) (err error) {
			if r, ok := map[string]cli.Res{"security_group": resSecGroup, "firewall_group": resFWGroup}[c.Str("resource-type")]; ok && c.Has("resource") {
				attrs["resource_id"], err = c.FindID(r, c.Str("resource"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Enabled", "enabled", "Type", "resource_type", "Event", "event", "Resource", "resource_id", "Target", "target_id"},
		long: []string{"Description", "description", "Project", "project_id"},
	}
	var cmds []cli.Cmd
	for _, s := range []gspec{service, flow, mirror, log} {
		cmds = append(cmds, s.cmds()...)
	}
	cmds = append(cmds, cli.Cmd{
		Name: "network loggable resources list", Help: "List the resource types supported by network logging", Out: cli.OutList,
		Flags: []cli.Flag{cli.Bool("long", "Accepted for compatibility, no effect")},
		Run: func(c *cli.Ctx) error {
			items, err := c.GetAll(svc, "/log/loggable-resources", "loggable_resources", url.Values{})
			if err != nil {
				return err
			}
			return c.PrintList(items, cli.Cols("Supported types", "type"))
		},
	})
	cli.Register("network", cmds...)
}
