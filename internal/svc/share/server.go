package share

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var serverStatus = []string{"active", "error", "deleting", "creating", "managing", "unmanaging", "unmanage_error",
	"manage_error", "inactive", "server_migrating", "server_migrating_to", "network_change"}

var instanceStatus = []string{"available", "error", "creating", "deleting", "error_deleting", "migrating", "migrating_to"}

func serverArg() []cli.Arg { return arg("share_server", "ID of the share server") }

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share server list", Help: "List share servers (admin)", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("host", "Filter by host"), cli.Str("status", "Filter by status").OneOf(serverStatus...),
				cli.Str("share-network", "Filter by share network (name or ID)"),
				cli.Str("share-network-subnet", "Filter by share network subnet ID"),
				cli.Str("project", "Filter by project (name or ID)"),
				cli.Str("source-share-server", "Filter by source share server ID (migrations)"),
				cli.Str("identifier", "Filter by back end identifier"), longFlag,
			},
			Run: func(c *cli.Ctx) error {
				q := query{"host": "host", "status": "status", "share-network-subnet": "share_network_subnet_id",
					"source-share-server": "source_share_server_id", "identifier": "identifier"}.values(c)
				if err := refQuery(c, q, "share-network", "share_network", resNetwork); err != nil {
					return err
				}
				if c.Has("project") {
					id, err := c.ProjectID(c.Str("project"), "")
					if err != nil {
						return err
					}
					q.Set("project_id", id)
				}
				return list(c, "/share-servers", "share_servers", q, cols("id", "project_id", "host", "status", "share_network_name"),
					cols("id", "project_id", "host", "status", "share_network_id", "share_network_name", "share_network_subnet_ids",
						"identifier", "is_auto_deletable", "security_service_update_support", "created_at", "updated_at"))
			}},
		cli.Cmd{Name: "share server show", Help: "Show a share server and its back end details (admin)", Out: cli.OutShow, Args: serverArg(),
			Run: func(c *cli.Ctx) error {
				id := c.Arg("share_server")
				o, err := c.GetRes(resServer, id)
				if err != nil {
					return notFound(err, resServer, id)
				}
				d, err := c.Get(svc, resServer.Path+"/"+esc(id)+"/details", nil)
				if err != nil {
					return err
				}
				if dd := cli.Sub(d, "details"); len(dd) > 0 {
					o["backend_details"] = dd
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share server delete", Help: "Delete share servers (admin)", Args: many("share_server", "IDs of the share servers"),
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resServer, "share_server")},
		cli.Cmd{Name: "share server adopt", Help: "Bring an existing share server under manila management (admin)", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("host", "Host of the share server, as host@backend"),
				cli.Pos("share_network", "Share network of the share server (name or ID)"),
				cli.Pos("identifier", "Back end identifier of the share server")},
			Flags: []cli.Flag{cli.Str("share-network-subnet", "Share network subnet ID"),
				cli.KV("driver-option", "Driver option (repeatable)"), waitFlag},
			Run: func(c *cli.Ctx) error {
				body, err := fields(c, []field{{flag: "share-network-subnet", key: "share_network_subnet_id"},
					{flag: "driver-option", key: "driver_options", kind: kKV}})
				if err != nil {
					return err
				}
				if body["share_network_id"], err = c.FindID(resNetwork, c.Arg("share_network")); err != nil {
					return err
				}
				body["host"], body["identifier"] = c.Arg("host"), c.Arg("identifier")
				m, err := c.Post(svc, "/share-servers/manage", wrap("share_server", body))
				if err != nil {
					return err
				}
				o := cli.Sub(m, "share_server")
				if c.Bool("wait") {
					if o, err = waitStatus(c, resServer, cli.S(o["id"]), "status", "active"); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share server abandon", Help: "Remove share servers from manila management (admin)",
			Args: many("share_server", "IDs of the share servers"), Flags: []cli.Flag{cli.Bool("force", "Abandon even if the driver fails"), waitFlag},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("share_server"), "share server", func(id string) error {
					if _, err := action(c, resServer, id, "unmanage", M{"force": c.Bool("force")}); err != nil || !c.Bool("wait") {
						return err
					}
					return waitGone(c, resServer, id)
				})
			}},
		cli.Cmd{Name: "share server set", Help: "Reset the status of a share server (admin)", Args: serverArg(),
			Flags: []cli.Flag{statusFlag("share server", serverStatus...).Req()},
			Run:   func(c *cli.Ctx) error { return resetStatus(c, resServer, c.Arg("share_server")) }},
		serverMigration("start", "Migrate a share server to another host (admin)"),
		serverMigration("check", "Check that a share server can be migrated (admin)"),
		serverMigration("complete", "Complete the migration of a share server (admin)"),
		serverMigration("cancel", "Cancel the migration of a share server (admin)"),
		serverMigration("show", "Show the migration progress of a share server (admin)"),

		cli.Cmd{Name: "share instance list", Help: "List share instances (admin)", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("share", "Filter by share (name or ID)"), cli.Str("export-location", "Filter by export location (ID or path)"), longFlag},
			Run: func(c *cli.Ctx) error {
				path, q := "/share_instances", url.Values{}
				if c.Has("share") {
					id, err := c.FindID(resShare, c.Str("share"))
					if err != nil {
						return err
					}
					path = "/shares/" + esc(id) + "/instances"
				}
				if v := c.Str("export-location"); v != "" {
					if cli.IsID(v) {
						q.Set("export_location_id", v)
					} else {
						q.Set("export_location_path", v)
					}
				}
				return list(c, path, "share_instances", q, cols("id", "share_id", "host", "status", "availability_zone", "share_network_id", "share_server_id"),
					cols("id", "share_id", "host", "status", "availability_zone", "share_network_id", "share_server_id",
						"replica_state", "cast_rules_to_readonly", "progress", "created_at", "updated_at"))
			}},
		cli.Cmd{Name: "share instance show", Help: "Show a share instance (admin)", Out: cli.OutShow,
			Args: arg("instance", "ID of the share instance"), Run: showCmd(resInstance, "instance")},
		cli.Cmd{Name: "share instance delete", Help: "Force-delete share instances (admin)", Args: many("instance", "IDs of the share instances"),
			Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("instance"), "share instance", func(id string) error {
					if _, err := action(c, resInstance, id, "force_delete", nil); err != nil || !c.Bool("wait") {
						return err
					}
					return waitGone(c, resInstance, id)
				})
			}},
		cli.Cmd{Name: "share instance set", Help: "Reset the status of a share instance (admin)", Args: arg("instance", "ID of the share instance"),
			Flags: []cli.Flag{statusFlag("share instance", instanceStatus...).Req()},
			Run:   func(c *cli.Ctx) error { return resetStatus(c, resInstance, c.Arg("instance")) }},
	)
	cli.Register("share", exportLocationCmds("share instance", "share instance", arg("instance", "ID of the share instance"),
		func(c *cli.Ctx) (string, error) {
			return resInstance.Path + "/" + esc(c.Arg("instance")) + "/export_locations", nil
		})...)
}

func serverMigration(verb, help string) cli.Cmd {
	cmd := cli.Cmd{Name: "share server migration " + verb, Help: help, Args: serverArg()}
	takesHost := verb == "start" || verb == "check"
	if takesHost {
		cmd.Args = append(serverArg(), cli.Pos("host", "Destination host, as host@backend"))
		cmd.Flags = []cli.Flag{
			boolFlag("writable", "The shares stay writable during the migration").Req(),
			boolFlag("preserve-snapshots", "Migrate the snapshots too").Req(),
			boolFlag("nondisruptive", "The clients keep access during the migration").Req(),
			cli.Str("new-share-network", "Share network of the migrated server (name or ID)"),
		}
	}
	if verb == "check" || verb == "show" {
		cmd.Out = cli.OutShow
	}
	name := map[string]string{"start": "migration_start", "check": "migration_check", "complete": "migration_complete",
		"cancel": "migration_cancel", "show": "migration_get_progress"}[verb]
	cmd.Run = func(c *cli.Ctx) error {
		id := c.Arg("share_server")
		var args any
		if takesHost {
			body, err := fields(c, []field{{flag: "writable", key: "writable", kind: kBool},
				{flag: "preserve-snapshots", key: "preserve_snapshots", kind: kBool},
				{flag: "nondisruptive", key: "nondisruptive", kind: kBool},
				{flag: "new-share-network", key: "new_share_network_id", kind: kRef, r: &resNetwork}})
			if err != nil {
				return err
			}
			body["host"] = c.Arg("host")
			args = body
		}
		m, err := action(c, resServer, id, name, args)
		if err != nil || cmd.Out == cli.OutNone {
			return err
		}
		return c.PrintObj(m)
	}
	return cmd
}
