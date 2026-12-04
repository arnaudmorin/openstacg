package share

import (
	"net/url"
	"strconv"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var shareStatus = []string{"available", "error", "creating", "deleting", "error_deleting", "manage_starting",
	"manage_error", "unmanage_starting", "unmanage_error", "extending", "extending_error", "shrinking",
	"shrinking_error", "shrinking_possible_data_loss_error", "migrating", "migrating_to", "reverting",
	"reverting_error", "awaiting_transfer", "backup_creating", "backup_restoring", "backup_restoring_error",
	"soft_deleting", "restoring", "inactive"}

var shareCreate = []field{
	{flag: "name", key: "name"},
	{flag: "description", key: "description"},
	{flag: "share-type", key: "share_type"},
	{flag: "share-network", key: "share_network_id", kind: kRef, r: &resNetwork},
	{flag: "snapshot-id", key: "snapshot_id", kind: kRef, r: &resSnapshot},
	{flag: "share-group", key: "share_group_id", kind: kRef, r: &resGroup},
	{flag: "availability-zone", key: "availability_zone"},
	{flag: "property", key: "metadata", kind: kKV},
	{flag: "public", key: "is_public", kind: kBool},
	{flag: "scheduler-hint", key: "scheduler_hints", kind: kKV},
	{flag: "mount-point-name", key: "mount_point_name"},
	{flag: "encryption-key-ref", key: "encryption_key_ref"},
}

var shareSet = []field{
	{flag: "name", key: "display_name"},
	{flag: "description", key: "display_description"},
	{flag: "public", key: "is_public", kind: kBool},
}

var shareShort = cols("id", "name", "size", "share_proto", "status", "is_public", "share_type_name", "host", "availability_zone")

var shareLong = cols("id", "name", "size", "share_proto", "status", "is_public", "share_type_name", "host",
	"availability_zone", "project_id", "share_network_id", "share_server_id", "share_group_id", "snapshot_id",
	"metadata", "created_at")

func shareArg(help string) []cli.Arg { return arg("share", help+" (name or ID)") }

func shareID(c *cli.Ctx) (string, error) { return c.FindID(resShare, c.Arg("share")) }

func sharePath(c *cli.Ctx) (string, error) {
	id, err := shareID(c)
	return resShare.Path + "/" + esc(id), err
}

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share create", Help: "Create a new share", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("share_proto", "Share protocol (NFS, CIFS, CephFS, GlusterFS, HDFS, MAPRFS)"), cli.Pos("size", "Size in GiB")},
			Flags: []cli.Flag{
				cli.Str("name", "Name of the share"),
				cli.Str("description", "Description of the share"),
				cli.Str("share-type", "Share type (name or ID)"),
				cli.Str("share-network", "Share network (name or ID)"),
				cli.Str("snapshot-id", "Create the share from this snapshot (name or ID)"),
				cli.Str("share-group", "Share group to create the share in (name or ID)"),
				cli.Str("availability-zone", "Availability zone of the share"),
				propSetFlag,
				boolFlag("public", "Make the share visible to all projects"),
				cli.KV("scheduler-hint", "Scheduler hint, e.g. same_host=<share>, different_host=<share>, only_host=<host> (repeatable)"),
				cli.Str("mount-point-name", "Custom export location mount point name"),
				cli.Str("encryption-key-ref", "Barbican reference of the encryption key"),
				waitFlag,
			},
			Run: createCmd(resShare, shareCreate, func(c *cli.Ctx, body M) error {
				body["share_proto"] = c.Arg("share_proto")
				n, err := atoi("size", c.Arg("size"))
				body["size"] = n
				return err
			}),
		},
		cli.Cmd{Name: "share list", Help: "List shares", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"),
				cli.Str("name-contains", "Filter by a part of the name"),
				cli.Str("description-contains", "Filter by a part of the description"),
				cli.Str("status", "Filter by status").OneOf(shareStatus...),
				cli.Str("snapshot", "Filter by source snapshot (name or ID)"),
				cli.Str("export-location", "Filter by export location (ID or path)"),
				cli.Str("share-server", "Filter by share server ID (admin)"),
				cli.Str("share-type", "Filter by share type (name or ID)"),
				cli.Str("share-network", "Filter by share network (name or ID)"),
				cli.Str("share-group", "Filter by share group (name or ID)"),
				cli.Str("host", "Filter by host (admin)"),
				cli.Str("availability-zone", "Filter by availability zone"),
				cli.Str("project", "Filter by project (name or ID, admin)"),
				boolFlag("public", "Include public shares"),
				cli.KV("property", "Filter by metadata (repeatable)"),
				cli.KV("extra-spec", "Filter by share type extra spec (repeatable)"),
				cli.Bool("soft-deleted", "List the shares in the recycle bin"),
				allFlag, longFlag,
			}, pageFlags),
			Run: shareList,
		},
		cli.Cmd{Name: "share show", Help: "Show share details", Out: cli.OutShow, Args: shareArg("The share"), Run: showCmd(resShare, "share")},
		cli.Cmd{Name: "share set", Help: "Set share properties", Args: shareArg("The share"),
			Flags: []cli.Flag{
				cli.Str("name", "New name of the share"), cli.Str("description", "New description of the share"),
				boolFlag("public", "Make the share visible to all projects"), propSetFlag,
				statusFlag("share", shareStatus...),
				cli.Str("task-state", "Reset the task state of the share (admin, 'None' to clear)"),
			},
			Run: func(c *cli.Ctx) error {
				if err := setCmd(resShare, "share", shareSet, true)(c); err != nil {
					return err
				}
				if !c.Has("task-state") {
					return nil
				}
				id, err := shareID(c)
				if err != nil {
					return err
				}
				var st any = c.Str("task-state")
				if st == "None" {
					st = nil
				}
				_, err = action(c, resShare, id, "reset_task_state", M{"task_state": st})
				return err
			}},
		cli.Cmd{Name: "share unset", Help: "Unset share properties", Args: shareArg("The share"),
			Flags: append(unsetFlags(nameDesc), propUnsetFlag), Run: unsetCmd(resShare, "share", nameDesc, true)},
		cli.Cmd{Name: "share delete", Help: "Delete shares", Args: many("share", "Shares to delete (name or ID)"),
			Flags: []cli.Flag{forceFlag, cli.Bool("soft", "Move the shares to the recycle bin"),
				cli.Str("share-group", "Share group of the shares (name or ID)"), waitFlag},
			Excl: [][]string{{"force", "soft"}},
			Run:  shareDelete},
		cli.Cmd{Name: "share restore", Help: "Restore shares from the recycle bin", Args: many("share", "Shares to restore (name or ID)"),
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("share"), "share", func(ref string) error {
					id, err := c.FindID(resShare, ref)
					if err != nil {
						return err
					}
					_, err = action(c, resShare, id, "restore", nil)
					return err
				})
			}},
		cli.Cmd{Name: "share resize", Help: "Extend or shrink a share", Args: append(shareArg("The share"), cli.Pos("new_size", "New size in GiB")),
			Flags: []cli.Flag{cli.Bool("force", "Extend without going through the scheduler (admin)"), waitFlag},
			Run:   shareResize},
		cli.Cmd{Name: "share revert", Help: "Revert a share to its latest snapshot", Args: arg("snapshot", "Snapshot to revert to (name or ID)"),
			Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				snap, err := c.Find(resSnapshot, c.Arg("snapshot"))
				if err != nil {
					return err
				}
				id := cli.S(snap["share_id"])
				if _, err := action(c, resShare, id, "revert", M{"snapshot_id": snap["id"]}); err != nil {
					return err
				}
				if c.Bool("wait") {
					_, err = waitStatus(c, resShare, id, "status", "available")
				}
				return err
			}},
		cli.Cmd{Name: "share adopt", Help: "Bring an existing share under manila management (admin)", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("service_host", "Host of the share service, as host@backend#pool"),
				cli.Pos("protocol", "Share protocol"), cli.Pos("export_path", "Export path of the share")},
			Flags: []cli.Flag{
				cli.Str("name", "Name of the share"), cli.Str("description", "Description of the share"),
				cli.Str("share-type", "Share type (name or ID)"), cli.KV("driver-option", "Driver option (repeatable)"),
				boolFlag("public", "Make the share visible to all projects"),
				cli.Str("share-server-id", "Share server of the share (for driver_handles_share_servers=true)"),
				cli.Str("mount-point-name", "Custom export location mount point name"), waitFlag,
			},
			Run: func(c *cli.Ctx) error {
				body, err := fields(c, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"},
					{flag: "share-type", key: "share_type"}, {flag: "driver-option", key: "driver_options", kind: kKV},
					{flag: "public", key: "is_public", kind: kBool}, {flag: "share-server-id", key: "share_server_id"},
					{flag: "mount-point-name", key: "mount_point_name"}})
				if err != nil {
					return err
				}
				body["service_host"], body["protocol"], body["export_path"] = c.Arg("service_host"), c.Arg("protocol"), c.Arg("export_path")
				m, err := c.Post(svc, "/shares/manage", wrap("share", body))
				if err != nil {
					return err
				}
				o := cli.Sub(m, "share")
				if c.Bool("wait") {
					if o, err = waitStatus(c, resShare, cli.S(o["id"]), "status", "available"); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share abandon", Help: "Remove shares from manila management, keeping them on the back end (admin)",
			Args: many("share", "Shares to abandon (name or ID)"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("share"), "share", func(ref string) error {
					id, err := c.FindID(resShare, ref)
					if err != nil {
						return err
					}
					if _, err := action(c, resShare, id, "unmanage", nil); err != nil || !c.Bool("wait") {
						return err
					}
					return waitGone(c, resShare, id)
				})
			}},
		cli.Cmd{Name: "share migration start", Help: "Migrate a share to another host (admin)",
			Args: append(shareArg("The share"), cli.Pos("host", "Destination host, as host@backend#pool")),
			Flags: []cli.Flag{
				boolFlag("writable", "The share stays writable during the migration").Req(),
				boolFlag("preserve-metadata", "Preserve the file metadata").Req(),
				boolFlag("preserve-snapshots", "Migrate the snapshots too").Req(),
				boolFlag("nondisruptive", "The clients keep access during the migration").Req(),
				cli.Bool("force-host-assisted-migration", "Do not try a driver-assisted migration"),
				cli.Str("new-share-network", "Share network of the migrated share (name or ID)"),
				cli.Str("new-share-type", "Share type of the migrated share (name or ID)"),
			},
			Run: shareMigrationStart},
		migrationCmd("complete", "Complete the migration of a share"),
		migrationCmd("cancel", "Cancel the migration of a share"),
		cli.Cmd{Name: "share migration show", Help: "Show the migration progress of a share", Out: cli.OutShow, Args: shareArg("The share"),
			Run: func(c *cli.Ctx) error {
				p, err := sharePath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p+"/migration-progress", nil)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			}},
	)
	shareArgs := shareArg("The share")
	els := exportLocationCmds("share", "share", shareArgs, func(c *cli.Ctx) (string, error) {
		p, err := sharePath(c)
		return p + "/export_locations", err
	})
	elPath := func(c *cli.Ctx) (string, error) {
		p, err := sharePath(c)
		return p + "/export_locations/" + esc(c.Arg("export_location")), err
	}
	elArgs := append(shareArg("The share"), cli.Pos("export_location", "ID of the export location"))
	els = append(els,
		cli.Cmd{Name: "share export location set", Help: "Set the metadata of an export location", Args: elArgs,
			Flags: []cli.Flag{propSetFlag},
			Run: func(c *cli.Ctx) error {
				p, err := elPath(c)
				if err != nil {
					return err
				}
				return setMetadata(c, p)
			}},
		cli.Cmd{Name: "share export location unset", Help: "Unset the metadata of an export location", Args: elArgs,
			Flags: []cli.Flag{propUnsetFlag},
			Run: func(c *cli.Ctx) error {
				p, err := elPath(c)
				if err != nil {
					return err
				}
				return unsetMetadata(c, p)
			}},
	)
	cli.Register("share", els...)
}

func atoi(what, s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, cli.Errorf("%s: %q is not an integer", what, s)
	}
	return n, nil
}

func shareList(c *cli.Ctx) error {
	q := query{"name": "name", "name-contains": "name~", "description-contains": "description~", "status": "status",
		"share-server": "share_server_id", "host": "host", "availability-zone": "availability_zone",
		"public": "is_public"}.values(c)
	if c.Bool("soft-deleted") {
		q.Set("is_soft_deleted", "true")
	}
	if v := c.Str("export-location"); v != "" {
		if cli.IsID(v) {
			q.Set("export_location_id", v)
		} else {
			q.Set("export_location_path", v)
		}
	}
	for _, x := range []struct {
		flag, key string
		r         cli.Res
	}{{"snapshot", "snapshot_id", resSnapshot}, {"share-type", "share_type_id", resType},
		{"share-network", "share_network_id", resNetwork}, {"share-group", "share_group_id", resGroup}} {
		if err := refQuery(c, q, x.flag, x.key, x.r); err != nil {
			return err
		}
	}
	if err := projectQuery(c, q); err != nil {
		return err
	}
	dictQuery(c, q, "property", "metadata")
	dictQuery(c, q, "extra-spec", "extra_specs")
	return list(c, "/shares/detail", "shares", q, shareShort, shareLong)
}

func shareDelete(c *cli.Ctx) error {
	var q url.Values
	if c.Has("share-group") {
		gid, err := c.FindID(resGroup, c.Str("share-group"))
		if err != nil {
			return err
		}
		q = url.Values{"share_group_id": {gid}}
	}
	return c.Each(c.Args("share"), "share", func(ref string) error {
		id, err := c.FindID(resShare, ref)
		if err != nil {
			return err
		}
		switch {
		case c.Bool("force"):
			_, err = action(c, resShare, id, "force_delete", nil)
		case c.Bool("soft"):
			_, err = action(c, resShare, id, "soft_delete", nil)
		default:
			err = notFound(c.DeleteQ(svc, resShare.Path+"/"+esc(id), q), resShare, id)
		}
		if err != nil || !c.Bool("wait") {
			return err
		}
		if c.Bool("soft") {
			_, err = waitStatus(c, resShare, id, "status", "available")
			return err
		}
		return waitGone(c, resShare, id)
	})
}

func shareResize(c *cli.Ctx) error {
	o, err := c.Find(resShare, c.Arg("share"))
	if err != nil {
		return err
	}
	n, err := atoi("new_size", c.Arg("new_size"))
	if err != nil {
		return err
	}
	id, size := cli.S(o["id"]), 0
	if size, err = atoi("size", cli.S(o["size"])); err != nil {
		return err
	}
	switch {
	case n > size:
		args := M{"new_size": n}
		if c.Bool("force") {
			args["force"] = true
		}
		_, err = action(c, resShare, id, "extend", args)
	case n < size:
		_, err = action(c, resShare, id, "shrink", M{"new_size": n})
	default:
		return cli.Errorf("share %s is already %d GiB", id, n)
	}
	if err != nil || !c.Bool("wait") {
		return err
	}
	_, err = waitStatus(c, resShare, id, "status", "available")
	return err
}

func shareMigrationStart(c *cli.Ctx) error {
	id, err := shareID(c)
	if err != nil {
		return err
	}
	body, err := fields(c, []field{{flag: "writable", key: "writable", kind: kBool},
		{flag: "preserve-metadata", key: "preserve_metadata", kind: kBool},
		{flag: "preserve-snapshots", key: "preserve_snapshots", kind: kBool},
		{flag: "nondisruptive", key: "nondisruptive", kind: kBool},
		{flag: "new-share-network", key: "new_share_network_id", kind: kRef, r: &resNetwork},
		{flag: "new-share-type", key: "new_share_type_id", kind: kRef, r: &resType}})
	if err != nil {
		return err
	}
	body["host"] = c.Arg("host")
	body["force_host_assisted_migration"] = c.Bool("force-host-assisted-migration")
	_, err = action(c, resShare, id, "migration_start", body)
	return err
}

func migrationCmd(verb, help string) cli.Cmd {
	return cli.Cmd{Name: "share migration " + verb, Help: help, Args: shareArg("The share"),
		Run: func(c *cli.Ctx) error {
			id, err := shareID(c)
			if err != nil {
				return err
			}
			_, err = action(c, resShare, id, "migration_"+verb, nil)
			return err
		}}
}
