package volume

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	cli.Register("volume",
		cli.Cmd{
			Name: "volume create", Help: "Create a volume", Out: cli.OutShow,
			Args: []cli.Arg{cli.PosOpt("name", "Volume name")},
			Flags: []cli.Flag{
				cli.Int("size", "Volume size in GB (required unless --snapshot, --source or --backup is given)"),
				cli.Str("type", "Volume type (name or ID)"),
				cli.Str("image", "Use this image as source (name or ID)"),
				cli.Str("snapshot", "Use this snapshot as source (name or ID)"),
				cli.Str("source", "Volume to clone (name or ID)"),
				cli.Str("backup", "Restore this backup to the volume (name or ID)"),
				cli.KV("remote-source", "Attribute of an existing backend volume to manage (admin only) (repeatable)"),
				cli.Str("description", "Volume description"),
				cli.Str("availability-zone", "Availability zone"),
				cli.Str("consistency-group", "Consistency group of the volume (name or ID)"),
				cli.KV("property", "Property to set (repeatable)"),
				cli.KV("hint", "Scheduler hint (repeatable; same_host and different_host accumulate)"),
				cli.Bool("bootable", "Mark the volume as bootable"),
				cli.Bool("non-bootable", "Mark the volume as non-bootable (default)"),
				cli.Bool("read-only", "Set the volume to read-only access mode"),
				cli.Bool("read-write", "Set the volume to read-write access mode (default)"),
				cli.Str("host", "Host of the volume to manage (host@backend#pool), with --remote-source"),
				cli.Str("cluster", "Cluster of the volume to manage (cluster@backend#pool), with --remote-source"),
			},
			Excl: [][]string{{"image", "snapshot", "source", "backup", "remote-source"}, {"bootable", "non-bootable"},
				{"read-only", "read-write"}, {"host", "cluster"}},
			Run: volumeCreate,
		},
		cli.Cmd{
			Name: "volume delete", Help: "Delete volumes",
			Args: []cli.Arg{cli.PosMany("volume", "Volume (name or ID)")},
			Flags: []cli.Flag{
				cli.Bool("force", "Force the removal regardless of state"),
				cli.Bool("cascade", "Remove the volume snapshots too"),
				cli.Bool("purge", "Alias for --cascade"),
				cli.Bool("remote", "Unmanage the volume instead of deleting it"),
			},
			Excl: [][]string{{"force", "cascade", "purge", "remote"}},
			Run:  volumeDelete,
		},
		cli.Cmd{
			Name: "volume list", Help: "List volumes", Out: cli.OutList,
			Flags: join(projectFlags, []cli.Flag{
				cli.Str("user", "Filter by user (name or ID) (admin only)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
				cli.Str("name", "Filter by name"),
				cli.Str("status", "Filter by status"),
				cli.KV("property", "Filter by property (repeatable)"),
				cli.Bool("all-projects", "Include all projects (admin only)"),
				cli.Bool("long", "List more fields"),
			}, pageFlags),
			Run: volumeList,
		},
		cli.Cmd{
			Name: "volume migrate", Help: "Migrate a volume to another host",
			Args: []cli.Arg{cli.Pos("volume", "Volume (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("host", "Destination host (host@backend#pool)").Req(),
				cli.Bool("force-host-copy", "Use generic host-based migration, bypassing driver optimizations"),
				cli.Bool("lock-volume", "Lock the volume state during the migration"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				return action(c, "/volumes", id, M{"os-migrate_volume": M{"host": c.Str("host"),
					"force_host_copy": c.Bool("force-host-copy"), "lock_volume": c.Bool("lock-volume")}})
			},
		},
		cli.Cmd{
			Name: "volume set", Help: "Set volume properties",
			Args: []cli.Arg{cli.Pos("volume", "Volume (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Int("size", "Extend the volume to this size in GB"),
				cli.Str("description", "New description"),
				cli.Bool("no-property", "Remove all properties (with --property: replace them)"),
				cli.KV("property", "Property to set (repeatable)"),
				cli.KV("image-property", "Image property to set (repeatable)"),
				cli.Str("state", "Reset the volume state (admin only)").OneOf("available", "error", "creating", "deleting",
					"in-use", "attaching", "detaching", "error_deleting", "maintenance"),
				cli.Bool("attached", "Reset the attach status to attached (admin only)"),
				cli.Bool("detached", "Reset the attach status to detached (admin only)"),
				cli.Str("type", "Retype the volume (name or ID)"),
				cli.Str("migration-policy", "Migration policy when retyping (default: never)").OneOf("never", "on-demand"),
				cli.Bool("bootable", "Mark the volume as bootable"),
				cli.Bool("non-bootable", "Mark the volume as non-bootable"),
				cli.Bool("read-only", "Set the volume to read-only access mode"),
				cli.Bool("read-write", "Set the volume to read-write access mode"),
				cli.Bool("reserve", "Reserve the volume for an attach (available to attaching)"),
				cli.Bool("unreserve", "Cancel a reservation (attaching to available)"),
				cli.Bool("begin-detaching", "Start a detach (in-use to detaching)"),
				cli.Bool("roll-detaching", "Cancel a detach (detaching to in-use)"),
			},
			Excl: [][]string{{"attached", "detached"}, {"bootable", "non-bootable"}, {"read-only", "read-write"},
				{"reserve", "unreserve", "begin-detaching", "roll-detaching"}},
			Run: volumeSet,
		},
		cli.Cmd{Name: "volume show", Help: "Show volume details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("volume", "Volume (name or ID)")}, Run: show(resVolume, "volume")},
		cli.Cmd{
			Name: "volume unset", Help: "Unset volume properties",
			Args: []cli.Arg{cli.Pos("volume", "Volume (name or ID)")},
			Flags: []cli.Flag{
				cli.List("property", "Property to remove (repeatable)"),
				cli.List("image-property", "Image property to remove (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				s := &steps{c: c}
				for _, k := range c.List("property") {
					s.do("unset property "+k, c.Delete(svc, "/volumes/"+id+"/metadata/"+url.PathEscape(k)))
				}
				for _, k := range c.List("image-property") {
					s.do("unset image property "+k, action(c, "/volumes", id, M{"os-unset_image_metadata": M{"key": k}}))
				}
				return s.err()
			},
		},
		cli.Cmd{
			Name: "volume summary", Help: "Show a summary of all volumes", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Bool("all-projects", "Include all projects (admin only)")},
			Run: needMV("3.12", "volume summary", func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				m, err := c.Get(svc, "/volumes/summary", q)
				if err != nil {
					return err
				}
				return printKey(c, m, "volume-summary")
			}),
		},
		cli.Cmd{
			Name: "volume revert", Help: "Revert a volume to its latest snapshot",
			Args: []cli.Arg{cli.Pos("snapshot", "Snapshot to revert to (name or ID)")},
			Run: needMV("3.40", "volume revert", func(c *cli.Ctx) error {
				s, err := c.Find(resSnapshot, c.Arg("snapshot"))
				if err != nil {
					return err
				}
				return action(c, "/volumes", cli.S(s["volume_id"]), M{"revert": M{"snapshot_id": s["id"]}})
			}),
		},
	)
}

func volumeCreate(c *cli.Ctx) error {
	remote := c.Has("remote-source")
	if !remote && !c.Has("size") && !c.Has("snapshot") && !c.Has("source") && !c.Has("backup") {
		return cli.Errorf("--size is required unless --snapshot, --source, --backup or --remote-source is given")
	}
	if (c.Has("host") || c.Has("cluster")) != remote {
		return cli.Errorf("--remote-source requires one of --host or --cluster, and they are only valid with it")
	}
	v := M{}
	if n := c.Arg("name"); n != "" {
		v["name"] = n
	}
	setStr(c, v, "description", "description")
	setStr(c, v, "type", "volume_type")
	setStr(c, v, "availability-zone", "availability_zone")
	if p := c.KVAny("property"); p != nil {
		v["metadata"] = p
	}
	if remote {
		for _, f := range []string{"size", "consistency-group", "hint", "read-only", "read-write"} {
			if c.Has(f) {
				return cli.Errorf("--%s is not supported with --remote-source", f)
			}
		}
		v["ref"] = c.KVAny("remote-source")
		setStr(c, v, "host", "host")
		if c.Has("cluster") {
			v["cluster"] = c.Str("cluster")
		}
		setBool(c, v, "bootable", "non-bootable", "bootable")
		m, err := c.Post(svc, "/manageable_volumes", M{"volume": v})
		if err != nil {
			return err
		}
		return printKey(c, m, "volume")
	}
	if c.Has("size") {
		v["size"] = c.Int("size")
	}
	var err error
	ref := func(flag, key string, r cli.Res) {
		if err == nil && c.Has(flag) {
			v[key], err = c.FindID(r, c.Str(flag))
		}
	}
	ref("source", "source_volid", resVolume)
	ref("snapshot", "snapshot_id", resSnapshot)
	ref("image", "imageRef", resImage)
	ref("consistency-group", "consistencygroup_id", resCG)
	if c.Has("backup") {
		ref("backup", "backup_id", resBackup)
	}
	if err != nil {
		return err
	}
	body := M{"volume": v}
	if h := hints(c.List("hint")); h != nil {
		body["OS-SCH-HNT:scheduler_hints"] = h
	}
	m, err := c.Post(svc, "/volumes", body)
	if err != nil {
		return err
	}
	o := cli.Sub(m, "volume")
	id := cli.S(o["id"])
	if c.Has("bootable") || c.Has("non-bootable") || c.Has("read-only") || c.Has("read-write") {
		if err := waitAvailable(c, id); err != nil {
			return fmt.Errorf("cannot set bootable/read-only flags: %w", err)
		}
		s := &steps{c: c}
		if c.Has("bootable") || c.Has("non-bootable") {
			s.do("set bootable", action(c, "/volumes", id, M{"os-set_bootable": M{"bootable": c.Bool("bootable")}}))
			o["bootable"] = fmt.Sprint(c.Bool("bootable"))
		}
		if c.Has("read-only") || c.Has("read-write") {
			s.do("set read-only", action(c, "/volumes", id, M{"os-update_readonly_flag": M{"readonly": c.Bool("read-only")}}))
		}
		if err := s.err(); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func hints(kvs []string) M {
	if len(kvs) == 0 {
		return nil
	}
	h := M{}
	for _, kv := range kvs {
		k, v, _ := strings.Cut(kv, "=")
		if k == "same_host" || k == "different_host" {
			l, _ := h[k].([]any)
			h[k] = append(l, v)
		} else {
			h[k] = v
		}
	}
	return h
}

func volumeDelete(c *cli.Ctx) error {
	return c.Each(c.Args("volume"), "volume", func(ref string) error {
		id, err := c.FindID(resVolume, ref)
		if err != nil {
			return err
		}
		switch {
		case c.Bool("remote"):
			return action(c, "/volumes", id, M{"os-unmanage": nil})
		case c.Bool("force"):
			return action(c, "/volumes", id, M{"os-force_delete": nil})
		}
		q := url.Values{}
		if c.Bool("cascade") || c.Bool("purge") {
			q.Set("cascade", "true")
		}
		_, err = c.Do(svc, cloud.Req{Method: "DELETE", URL: "/volumes/" + id, Query: q})
		return err
	})
}

func volumeList(c *cli.Ctx) error {
	q := url.Values{}
	allProjects(c, q)
	if err := projectQuery(c, q); err != nil {
		return err
	}
	if c.Has("user") {
		id, err := c.UserID(c.Str("user"), c.Str("user-domain"))
		if err != nil {
			return err
		}
		q.Set("user_id", id)
	}
	setQuery(c, q, "name", "name")
	setQuery(c, q, "status", "status")
	dictQuery(q, "metadata", c.KVAny("property"))
	items, err := list(c, "/volumes/detail", "volumes", q)
	if err != nil {
		return err
	}
	att := cli.Col{Title: "Attached to", Key: "attachments", Fmt: func(v any, _ M) any {
		var s []string
		for _, a := range cli.Maps(v) {
			s = append(s, fmt.Sprintf("Attached to %s on %s", cli.S(a["server_id"]), cli.S(a["device"])))
		}
		return strings.Join(s, " ")
	}}
	cols := append(cli.Cols("ID", "id", "Name", "name", "Status", "status", "Size", "size"), att)
	if c.Bool("long") {
		cols = append(cli.Cols("ID", "id", "Name", "name", "Status", "status", "Size", "size", "Type", "volume_type", "Bootable", "bootable"),
			att, cli.Col{Title: "Properties", Key: "metadata"})
	}
	return c.PrintList(items, cols)
}

func volumeSet(c *cli.Ctx) error {
	id, err := c.FindID(resVolume, c.Arg("volume"))
	if err != nil {
		return err
	}
	s := &steps{c: c}
	act := func(what string, body M) { s.do(what, action(c, "/volumes", id, body)) }
	if c.Has("size") {
		act("extend volume", M{"os-extend": M{"new_size": c.Int("size")}})
	}
	if p := c.KVAny("property"); p != nil || c.Bool("no-property") {
		if p == nil {
			p = M{}
		}
		var err error
		if c.Bool("no-property") {
			_, err = c.Put(svc, "/volumes/"+id+"/metadata", M{"metadata": p})
		} else {
			_, err = c.Post(svc, "/volumes/"+id+"/metadata", M{"metadata": p})
		}
		s.do("set properties", err)
	}
	if p := c.KVAny("image-property"); p != nil {
		act("set image properties", M{"os-set_image_metadata": M{"metadata": p}})
	}
	if c.Has("state") {
		act("reset state", M{"os-reset_status": M{"status": c.Str("state")}})
	}
	if c.Bool("attached") || c.Bool("detached") {
		st := "detached"
		if c.Bool("attached") {
			st = "attached"
		}
		act("reset attach status", M{"os-reset_status": M{"attach_status": st}})
	}
	if c.Bool("bootable") || c.Bool("non-bootable") {
		act("set bootable", M{"os-set_bootable": M{"bootable": c.Bool("bootable")}})
	}
	if c.Bool("read-only") || c.Bool("read-write") {
		act("set read-only", M{"os-update_readonly_flag": M{"readonly": c.Bool("read-only")}})
	}
	for _, f := range []string{"reserve", "unreserve", "begin-detaching", "roll-detaching"} {
		if c.Bool(f) {
			act(f, M{"os-" + strings.ReplaceAll(f, "-", "_"): nil})
		}
	}
	if c.Has("type") {
		policy := c.Str("migration-policy")
		if policy == "" {
			policy = "never"
		}
		act("retype", M{"os-retype": M{"new_type": c.Str("type"), "migration_policy": policy}})
	} else if c.Has("migration-policy") {
		c.Warn("--migration-policy has no effect without --type")
	}
	upd := M{}
	setStr(c, upd, "name", "name")
	setStr(c, upd, "description", "description")
	if len(upd) > 0 {
		_, err := c.Put(svc, "/volumes/"+id, M{"volume": upd})
		s.do("update volume", err)
	}
	return s.err()
}
