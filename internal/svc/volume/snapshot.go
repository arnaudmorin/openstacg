package volume

import (
	"errors"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	snapStates := []string{"available", "error", "creating", "deleting", "error_deleting"}
	cli.Register("volume",
		cli.Cmd{
			Name: "volume snapshot create", Help: "Create a volume snapshot", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("snapshot-name", "Name of the new snapshot")},
			Flags: []cli.Flag{
				cli.Str("volume", "Volume to snapshot (name or ID) (default: <snapshot-name>)"),
				cli.Str("description", "Snapshot description"),
				cli.Bool("force", "Snapshot an in-use volume"),
				cli.KV("property", "Property to set (repeatable)"),
				cli.KV("remote-source", "Attribute of an existing backend snapshot to manage (admin only) (repeatable)"),
			},
			Excl: [][]string{{"force", "remote-source"}},
			Run:  snapshotCreate,
		},
		cli.Cmd{
			Name: "volume snapshot delete", Help: "Delete volume snapshots",
			Args: []cli.Arg{cli.PosMany("snapshot", "Snapshot (name or ID)")},
			Flags: []cli.Flag{
				cli.Bool("force", "Force the removal regardless of state"),
				cli.Bool("remote", "Unmanage the snapshot instead of deleting it"),
			},
			Excl: [][]string{{"force", "remote"}},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("snapshot"), "snapshot", func(ref string) error {
					id, err := c.FindID(resSnapshot, ref)
					if err != nil {
						return err
					}
					switch {
					case c.Bool("remote"):
						return action(c, "/snapshots", id, M{"os-unmanage": nil})
					case c.Bool("force"):
						return action(c, "/snapshots", id, M{"os-force_delete": nil})
					}
					return c.Delete(svc, "/snapshots/"+id)
				})
			},
		},
		cli.Cmd{
			Name: "volume snapshot list", Help: "List volume snapshots", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("all-projects", "Include all projects (admin only)"),
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Str("status", "Filter by status").OneOf(snapStates...),
				cli.Str("volume", "Filter by volume (name or ID)"),
			}, projectFlags, pageFlags),
			Run: snapshotList,
		},
		cli.Cmd{
			Name: "volume snapshot set", Help: "Set volume snapshot properties",
			Args: []cli.Arg{cli.Pos("snapshot", "Snapshot (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
				cli.Bool("no-property", "Remove all properties (with --property: replace them)"),
				cli.KV("property", "Property to set (repeatable)"),
				cli.Str("state", "Reset the snapshot state (admin only)").OneOf(snapStates...),
				cli.Str("update-status", "Update the status of a creating or deleting snapshot").OneOf(snapStates...),
				cli.Str("progress", "Progress of the snapshot, e.g. 50% (with --update-status)"),
			},
			Run: snapshotSet,
		},
		cli.Cmd{Name: "volume snapshot show", Help: "Show volume snapshot details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("snapshot", "Snapshot (name or ID)")}, Run: show(resSnapshot, "snapshot")},
		cli.Cmd{
			Name: "volume snapshot unset", Help: "Unset volume snapshot properties",
			Args:  []cli.Arg{cli.Pos("snapshot", "Snapshot (name or ID)")},
			Flags: []cli.Flag{cli.List("property", "Property to remove (repeatable)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resSnapshot, c.Arg("snapshot"))
				if err != nil {
					return err
				}
				s := &steps{c: c}
				for _, k := range c.List("property") {
					s.do("unset property "+k, c.Delete(svc, "/snapshots/"+id+"/metadata/"+url.PathEscape(k)))
				}
				return s.err()
			},
		},

		cli.Cmd{
			Name: "volume backup create", Help: "Create a volume backup", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("volume", "Volume to back up (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "Backup name"),
				cli.Str("description", "Backup description"),
				cli.Str("container", "Backup container name"),
				cli.Str("snapshot", "Snapshot to back up (name or ID)"),
				cli.Bool("force", "Back up an in-use volume"),
				cli.Bool("incremental", "Perform an incremental backup"),
				cli.Bool("no-incremental", "Perform a full backup (default)"),
				cli.KV("property", "Property to set (repeatable)"),
				cli.Str("availability-zone", "Availability zone of the backup"),
			},
			Excl: [][]string{{"incremental", "no-incremental"}},
			Run:  backupCreate,
		},
		cli.Cmd{
			Name: "volume backup delete", Help: "Delete volume backups",
			Args:  []cli.Arg{cli.PosMany("backup", "Backup (name or ID)")},
			Flags: []cli.Flag{cli.Bool("force", "Force the removal regardless of state")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("backup"), "backup", func(ref string) error {
					id, err := c.FindID(resBackup, ref)
					if err != nil {
						return err
					}
					if c.Bool("force") {
						return action(c, "/backups", id, M{"os-force_delete": nil})
					}
					return c.Delete(svc, "/backups/"+id)
				})
			},
		},
		cli.Cmd{
			Name: "volume backup list", Help: "List volume backups", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("name", "Filter by name"),
				cli.Str("status", "Filter by status").OneOf("creating", "available", "deleting", "error", "restoring", "error_restoring"),
				cli.Str("volume", "Filter by volume (name or ID)"),
				cli.Bool("all-projects", "Include all projects (admin only)"),
			}, projectFlags, pageFlags),
			Run: backupList,
		},
		cli.Cmd{
			Name: "volume backup record export", Help: "Export volume backup details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("backup", "Backup (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resBackup, c.Arg("backup"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/backups/"+id+"/export_record", nil)
				if err != nil {
					return err
				}
				return printKey(c, m, "backup-record")
			},
		},
		cli.Cmd{
			Name: "volume backup record import", Help: "Import volume backup details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("backup-service", "Backup service containing the backup"), cli.Pos("backup-metadata", "Encoded backup metadata from export")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Post(svc, "/backups/import_record", M{"backup-record": M{"backup_service": c.Arg("backup-service"), "backup_url": c.Arg("backup-metadata")}})
				if err != nil {
					return err
				}
				return printKey(c, m, "backup")
			},
		},
		cli.Cmd{
			Name: "volume backup restore", Help: "Restore a volume backup", Out: cli.OutShow,
			Args: []cli.Arg{
				cli.Pos("backup", "Backup to restore (name or ID)"),
				cli.PosOpt("volume", "Volume to restore to (name or ID of an existing volume, name of a new one)"),
			},
			Flags: []cli.Flag{cli.Bool("force", "Restore to an existing volume")},
			Run:   backupRestore,
		},
		cli.Cmd{
			Name: "volume backup set", Help: "Set volume backup properties",
			Args: []cli.Arg{cli.Pos("backup", "Backup (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
				cli.Str("state", "Reset the backup state (admin only)").OneOf("available", "error"),
				cli.Bool("no-property", "Remove all properties (with --property: replace them)"),
				cli.KV("property", "Property to set (repeatable)"),
			},
			Run: backupSet,
		},
		cli.Cmd{Name: "volume backup show", Help: "Show volume backup details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("backup", "Backup (name or ID)")}, Run: show(resBackup, "backup")},
		cli.Cmd{
			Name: "volume backup unset", Help: "Unset volume backup properties",
			Args:  []cli.Arg{cli.Pos("backup", "Backup (name or ID)")},
			Flags: []cli.Flag{cli.List("property", "Property to remove (repeatable)")},
			Run: needMV("3.43", "volume backup unset", func(c *cli.Ctx) error {
				b, err := c.Find(resBackup, c.Arg("backup"))
				if err != nil {
					return err
				}
				md := cli.Sub(b, "metadata")
				for _, k := range c.List("property") {
					if _, ok := md[k]; !ok {
						c.Warn("backup has no property %q", k)
					}
					delete(md, k)
				}
				_, err = c.Put(svc, "/backups/"+cli.S(b["id"]), M{"backup": M{"metadata": md}})
				return err
			}),
		},
	)
}

func snapshotCreate(c *cli.Ctx) error {
	ref := c.Str("volume")
	if ref == "" {
		ref = c.Arg("snapshot-name")
	}
	vid, err := c.FindID(resVolume, ref)
	if err != nil {
		return err
	}
	s := M{"volume_id": vid, "name": c.Arg("snapshot-name")}
	setStr(c, s, "description", "description")
	if p := c.KVAny("property"); p != nil {
		s["metadata"] = p
	}
	path := "/snapshots"
	if c.Has("remote-source") {
		path, s["ref"] = "/manageable_snapshots", c.KVAny("remote-source")
	} else if c.Bool("force") {
		s["force"] = true
	}
	m, err := c.Post(svc, path, M{"snapshot": s})
	if err != nil {
		return err
	}
	return printKey(c, m, "snapshot")
}

func snapshotList(c *cli.Ctx) error {
	q := url.Values{}
	allProjects(c, q)
	if err := projectQuery(c, q); err != nil {
		return err
	}
	setQuery(c, q, "name", "name")
	setQuery(c, q, "status", "status")
	if c.Has("volume") {
		id, err := c.FindID(resVolume, c.Str("volume"))
		if err != nil {
			return err
		}
		q.Set("volume_id", id)
	}
	items, err := list(c, "/snapshots/detail", "snapshots", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description", "Status", "status", "Size", "size")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Created At", "created_at", "Volume", "volume_id", "Properties", "metadata")...)
	}
	return c.PrintList(items, cols)
}

func snapshotSet(c *cli.Ctx) error {
	if c.Has("progress") && !c.Has("update-status") {
		return cli.Errorf("--progress requires --update-status")
	}
	id, err := c.FindID(resSnapshot, c.Arg("snapshot"))
	if err != nil {
		return err
	}
	s := &steps{c: c}
	if p := c.KVAny("property"); p != nil || c.Bool("no-property") {
		if p == nil {
			p = M{}
		}
		if c.Bool("no-property") {
			_, err = c.Put(svc, "/snapshots/"+id+"/metadata", M{"metadata": p})
		} else {
			_, err = c.Post(svc, "/snapshots/"+id+"/metadata", M{"metadata": p})
		}
		s.do("set properties", err)
	}
	if c.Has("state") {
		s.do("reset state", action(c, "/snapshots", id, M{"os-reset_status": M{"status": c.Str("state")}}))
	}
	if c.Has("update-status") {
		u := M{"status": c.Str("update-status")}
		setStr(c, u, "progress", "progress")
		s.do("update status", action(c, "/snapshots", id, M{"os-update_snapshot_status": u}))
	}
	upd := M{}
	setStr(c, upd, "name", "name")
	setStr(c, upd, "description", "description")
	if len(upd) > 0 {
		_, err := c.Put(svc, "/snapshots/"+id, M{"snapshot": upd})
		s.do("update snapshot", err)
	}
	return s.err()
}

func backupCreate(c *cli.Ctx) error {
	vid, err := c.FindID(resVolume, c.Arg("volume"))
	if err != nil {
		return err
	}
	b := M{"volume_id": vid}
	setStr(c, b, "name", "name")
	setStr(c, b, "description", "description")
	setStr(c, b, "container", "container")
	if c.Bool("force") {
		b["force"] = true
	}
	if c.Bool("incremental") {
		b["incremental"] = true
	}
	if c.Has("snapshot") {
		if b["snapshot_id"], err = c.FindID(resSnapshot, c.Str("snapshot")); err != nil {
			return err
		}
	}
	if p := c.KVAny("property"); p != nil {
		b["metadata"] = p
	}
	if c.Has("availability-zone") {
		b["availability_zone"] = c.Str("availability-zone")
	}
	m, err := c.Post(svc, "/backups", M{"backup": b})
	if err != nil {
		return err
	}
	return printKey(c, m, "backup")
}

func backupList(c *cli.Ctx) error {
	q := url.Values{}
	allProjects(c, q)
	if err := projectQuery(c, q); err != nil {
		return err
	}
	setQuery(c, q, "name", "name")
	setQuery(c, q, "status", "status")
	if c.Has("volume") {
		id, err := c.FindID(resVolume, c.Str("volume"))
		if err != nil {
			return err
		}
		q.Set("volume_id", id)
	}
	items, err := list(c, "/backups/detail", "backups", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description", "Status", "status", "Size", "size",
		"Incremental", "is_incremental", "Created At", "created_at")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Availability Zone", "availability_zone", "Volume", "volume_id", "Container", "container")...)
	}
	return c.PrintList(items, cols)
}

func backupRestore(c *cli.Ctx) error {
	bid, err := c.FindID(resBackup, c.Arg("backup"))
	if err != nil {
		return err
	}
	r := M{}
	if ref := c.Arg("volume"); ref != "" {
		id, err := c.FindID(resVolume, ref)
		var nf *cli.NotFoundError
		switch {
		case err == nil:
			if !c.Bool("force") {
				return cli.Errorf("volume %q already exists, use --force to restore the backup to it", ref)
			}
			r["volume_id"] = id
		case errors.As(err, &nf):
			r["name"] = ref
		default:
			return err
		}
	}
	m, err := c.Post(svc, "/backups/"+bid+"/restore", M{"restore": r})
	if err != nil {
		return err
	}
	return printKey(c, m, "restore")
}

func backupSet(c *cli.Ctx) error {
	s := &steps{c: c}
	upd := M{}
	setStr(c, upd, "name", "name")
	setStr(c, upd, "description", "description")
	props := c.Has("property") || c.Bool("no-property")
	var id string
	var err error
	if props && !c.Bool("no-property") {
		b, err := c.Find(resBackup, c.Arg("backup"))
		if err != nil {
			return err
		}
		id = cli.S(b["id"])
		md := cli.Sub(b, "metadata")
		for k, v := range c.KVAny("property") {
			md[k] = v
		}
		upd["metadata"] = md
	} else {
		if id, err = c.FindID(resBackup, c.Arg("backup")); err != nil {
			return err
		}
		if props {
			md := c.KVAny("property")
			if md == nil {
				md = M{}
			}
			upd["metadata"] = md
		}
	}
	if c.Has("state") {
		s.do("reset state", action(c, "/backups", id, M{"os-reset_status": M{"status": c.Str("state")}}))
	}
	if len(upd) > 0 {
		_, err := c.Put(svc, "/backups/"+id, M{"backup": upd})
		s.do("update backup", err)
	}
	return s.err()
}
