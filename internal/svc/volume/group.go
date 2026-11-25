package volume

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	grp := []cli.Arg{cli.Pos("group", "Volume group (name or ID)")}
	gtype := []cli.Arg{cli.Pos("group-type", "Volume group type (name or ID)")}
	gsnap := []cli.Arg{cli.Pos("snapshot", "Volume group snapshot (name or ID)")}
	idStatusName := cli.Cols("ID", "id", "Status", "status", "Name", "name")
	allProj := cli.Bool("all-projects", "Include all projects (admin only)")

	cli.Register("volume",
		cli.Cmd{
			Name: "volume group create", Help: "Create a volume group", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("volume-group-type", "Volume group type (name or ID)"),
				cli.List("volume-type", "Volume type (name or ID) (repeatable, required with --volume-group-type)"),
				cli.Str("source-group", "Create from this volume group (name or ID)"),
				cli.Str("group-snapshot", "Create from this group snapshot (name or ID)"),
				cli.Str("name", "Group name"),
				cli.Str("description", "Group description"),
				cli.Str("availability-zone", "Availability zone (not with --source-group or --group-snapshot)"),
			},
			Excl: [][]string{{"volume-group-type", "source-group", "group-snapshot"}},
			Run:  groupCreate,
		},
		cli.Cmd{
			Name: "volume group delete", Help: "Delete a volume group",
			Args:  grp,
			Flags: []cli.Flag{cli.Bool("force", "Delete the group and its volumes")},
			Run: needMV("3.13", "volume group delete", func(c *cli.Ctx) error {
				id, err := c.FindID(resGroup, c.Arg("group"))
				if err != nil {
					return err
				}
				return action(c, "/groups", id, M{"delete": M{"delete-volumes": c.Bool("force")}})
			}),
		},
		cli.Cmd{
			Name: "volume group failover", Help: "Fail over the replication of a volume group",
			Args: grp,
			Flags: []cli.Flag{
				cli.Bool("allow-attached-volume", "Allow a group with attached volumes to be failed over"),
				cli.Bool("disallow-attached-volume", "Disallow a group with attached volumes to be failed over (default)"),
				cli.Str("secondary-backend-id", "Secondary backend ID"),
			},
			Excl: [][]string{{"allow-attached-volume", "disallow-attached-volume"}},
			Run: needMV("3.38", "volume group failover", func(c *cli.Ctx) error {
				id, err := c.FindID(resGroup, c.Arg("group"))
				if err != nil {
					return err
				}
				f := M{"allow_attached_volume": c.Bool("allow-attached-volume")}
				setStr(c, f, "secondary-backend-id", "secondary_backend_id")
				return action(c, "/groups", id, M{"failover_replication": f})
			}),
		},
		cli.Cmd{
			Name: "volume group list", Help: "List volume groups", Out: cli.OutList,
			Flags: []cli.Flag{allProj},
			Run: needMV("3.13", "volume group list", func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				items, err := c.GetAll(svc, "/groups/detail", "groups", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, idStatusName)
			}),
		},
		cli.Cmd{
			Name: "volume group set", Help: "Set volume group properties",
			Args: grp,
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
				cli.Bool("enable-replication", "Enable replication"),
				cli.Bool("disable-replication", "Disable replication"),
				cli.Str("state", "Reset the group state (admin only)"),
			},
			Excl: [][]string{{"enable-replication", "disable-replication"}},
			Run: needMV("3.13", "volume group set", func(c *cli.Ctx) error {
				id, err := c.FindID(resGroup, c.Arg("group"))
				if err != nil {
					return err
				}
				if c.Has("state") {
					if err := action(c, "/groups", id, M{"reset_status": M{"status": c.Str("state")}}); err != nil {
						return err
					}
				}
				if c.Bool("enable-replication") || c.Bool("disable-replication") {
					op := "disable_replication"
					if c.Bool("enable-replication") {
						op = "enable_replication"
					}
					if err := action(c, "/groups", id, M{op: M{}}); err != nil {
						return err
					}
				}
				upd := M{}
				setStr(c, upd, "name", "name")
				setStr(c, upd, "description", "description")
				if len(upd) == 0 {
					return nil
				}
				_, err = c.Put(svc, "/groups/"+id, M{"group": upd})
				return err
			}),
		},
		cli.Cmd{
			Name: "volume group show", Help: "Show volume group details", Out: cli.OutShow,
			Args: grp,
			Flags: []cli.Flag{
				cli.Bool("volumes", "Show the volumes of the group"),
				cli.Bool("no-volumes", "Do not show the volumes of the group (default)"),
				cli.Bool("replication-targets", "Show the replication targets of the group"),
				cli.Bool("no-replication-targets", "Do not show the replication targets (default)"),
			},
			Excl: [][]string{{"volumes", "no-volumes"}, {"replication-targets", "no-replication-targets"}},
			Run:  needMV("3.13", "volume group show", groupShow),
		},
		cli.Cmd{
			Name: "volume group snapshot create", Help: "Create a volume group snapshot", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("volume-group", "Volume group to snapshot (name or ID)")},
			Flags: []cli.Flag{cli.Str("name", "Snapshot name"), cli.Str("description", "Snapshot description")},
			Run: needMV("3.14", "volume group snapshot create", func(c *cli.Ctx) error {
				gid, err := c.FindID(resGroup, c.Arg("volume-group"))
				if err != nil {
					return err
				}
				s := M{"group_id": gid}
				setStr(c, s, "name", "name")
				setStr(c, s, "description", "description")
				m, err := c.Post(svc, "/group_snapshots", M{"group_snapshot": s})
				if err != nil {
					return err
				}
				return printKey(c, m, "group_snapshot")
			}),
		},
		cli.Cmd{
			Name: "volume group snapshot delete", Help: "Delete volume group snapshots",
			Args: []cli.Arg{cli.PosMany("snapshot", "Volume group snapshot (name or ID)")},
			Run: needMV("3.14", "volume group snapshot delete", func(c *cli.Ctx) error {
				return c.DeleteAll(resGroupSnap, c.Args("snapshot"))
			}),
		},
		cli.Cmd{
			Name: "volume group snapshot list", Help: "List volume group snapshots", Out: cli.OutList,
			Flags: []cli.Flag{allProj},
			Run: needMV("3.14", "volume group snapshot list", func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				items, err := c.GetAll(svc, "/group_snapshots/detail", "group_snapshots", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, idStatusName)
			}),
		},
		cli.Cmd{
			Name: "volume group snapshot set", Help: "Set volume group snapshot properties",
			Args:  gsnap,
			Flags: []cli.Flag{cli.Str("state", "Reset the group snapshot state (admin only)").Req()},
			Run: needMV("3.19", "volume group snapshot set", func(c *cli.Ctx) error {
				id, err := c.FindID(resGroupSnap, c.Arg("snapshot"))
				if err != nil {
					return err
				}
				return action(c, "/group_snapshots", id, M{"reset_status": M{"status": c.Str("state")}})
			}),
		},
		cli.Cmd{Name: "volume group snapshot show", Help: "Show volume group snapshot details", Out: cli.OutShow, Args: gsnap,
			Run: needMV("3.14", "volume group snapshot show", show(resGroupSnap, "snapshot"))},
		cli.Cmd{
			Name: "volume group type create", Help: "Create a volume group type", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Volume group type name")},
			Flags: []cli.Flag{
				cli.Str("description", "Volume group type description"),
				cli.Bool("public", "Available to all projects (default)"),
				cli.Bool("private", "Not available to other projects"),
			},
			Excl: [][]string{{"public", "private"}},
			Run: needMV("3.11", "volume group type create", func(c *cli.Ctx) error {
				t := M{"name": c.Arg("name"), "is_public": !c.Bool("private")}
				setStr(c, t, "description", "description")
				m, err := c.Post(svc, "/group_types", M{"group_type": t})
				if err != nil {
					return err
				}
				return printKey(c, m, "group_type")
			}),
		},
		cli.Cmd{Name: "volume group type delete", Help: "Delete volume group types", Args: []cli.Arg{cli.PosMany("group-type", "Volume group type (name or ID)")},
			Run: needMV("3.11", "volume group type delete", func(c *cli.Ctx) error { return c.DeleteAll(resGroupType, c.Args("group-type")) })},
		cli.Cmd{
			Name: "volume group type list", Help: "List volume group types", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("default", "List the default volume group type")},
			Run: needMV("3.11", "volume group type list", func(c *cli.Ctx) error {
				var items []M
				if c.Bool("default") {
					m, err := c.Get(svc, "/group_types/default", nil)
					if err != nil {
						return err
					}
					items = []M{cli.Sub(m, "group_type")}
				} else {
					var err error
					if items, err = c.GetAll(svc, "/group_types", "group_types", nil); err != nil {
						return err
					}
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Is Public", "is_public", "Properties", "group_specs"))
			}),
		},
		cli.Cmd{
			Name: "volume group type set", Help: "Set volume group type properties",
			Args: gtype,
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
				cli.Bool("public", "Make the type available to all projects"),
				cli.Bool("private", "Make the type unavailable to other projects"),
				cli.Bool("no-property", "Remove all properties (with --property: replace them)"),
				cli.KV("property", "Property to add or modify (repeatable)"),
			},
			Excl: [][]string{{"public", "private"}},
			Run:  needMV("3.11", "volume group type set", groupTypeSet),
		},
		cli.Cmd{Name: "volume group type show", Help: "Show volume group type details", Out: cli.OutShow, Args: gtype,
			Run: needMV("3.11", "volume group type show", show(resGroupType, "group-type"))},
		cli.Cmd{
			Name: "volume group type unset", Help: "Unset volume group type properties",
			Args:  gtype,
			Flags: []cli.Flag{cli.List("property", "Property to remove (repeatable)")},
			Run: needMV("3.11", "volume group type unset", func(c *cli.Ctx) error {
				id, err := c.FindID(resGroupType, c.Arg("group-type"))
				if err != nil {
					return err
				}
				s := &steps{c: c}
				for _, k := range c.List("property") {
					s.do("unset property "+k, c.Delete(svc, "/group_types/"+id+"/group_specs/"+url.PathEscape(k)))
				}
				return s.err()
			}),
		},

		cli.Cmd{
			Name: "consistency group add volume", Help: "Add volumes to a consistency group",
			Args: []cli.Arg{cli.Pos("consistency-group", "Consistency group (name or ID)"), cli.PosMany("volume", "Volume (name or ID)")},
			Run:  func(c *cli.Ctx) error { return cgVolumes(c, "add_volumes") },
		},
		cli.Cmd{
			Name: "consistency group create", Help: "Create a consistency group", Out: cli.OutShow,
			Args: []cli.Arg{cli.PosOpt("name", "Consistency group name")},
			Flags: []cli.Flag{
				cli.Str("volume-type", "Volume type (name or ID)"),
				cli.Str("source", "Create from this consistency group (name or ID)"),
				cli.Str("snapshot", "Create from this consistency group snapshot (name or ID)"),
				cli.Str("description", "Consistency group description"),
				cli.Str("availability-zone", "Availability zone (not with --source or --snapshot)"),
			},
			Excl: [][]string{{"volume-type", "source", "snapshot"}},
			Run:  cgCreate,
		},
		cli.Cmd{
			Name: "consistency group delete", Help: "Delete consistency groups",
			Args:  []cli.Arg{cli.PosMany("consistency-group", "Consistency group (name or ID)")},
			Flags: []cli.Flag{cli.Bool("force", "Delete in a state other than error or available")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("consistency-group"), "consistency group", func(ref string) error {
					id, err := c.FindID(resCG, ref)
					if err != nil {
						return err
					}
					_, err = c.Post(svc, "/consistencygroups/"+id+"/delete", M{"consistencygroup": M{"force": c.Bool("force")}})
					return err
				})
			},
		},
		cli.Cmd{
			Name: "consistency group list", Help: "List consistency groups", Out: cli.OutList,
			Flags: []cli.Flag{allProj, cli.Bool("long", "List more fields")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				items, err := c.GetAll(svc, "/consistencygroups/detail", "consistencygroups", q)
				if err != nil {
					return err
				}
				cols := idStatusName
				if c.Bool("long") {
					cols = cli.Cols("ID", "id", "Status", "status", "Availability Zone", "availability_zone", "Name", "name",
						"Description", "description", "Volume Types", "volume_types")
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "consistency group remove volume", Help: "Remove volumes from a consistency group",
			Args: []cli.Arg{cli.Pos("consistency-group", "Consistency group (name or ID)"), cli.PosMany("volume", "Volume (name or ID)")},
			Run:  func(c *cli.Ctx) error { return cgVolumes(c, "remove_volumes") },
		},
		cli.Cmd{
			Name: "consistency group set", Help: "Set consistency group properties",
			Args:  []cli.Arg{cli.Pos("consistency-group", "Consistency group (name or ID)")},
			Flags: []cli.Flag{cli.Str("name", "New name"), cli.Str("description", "New description")},
			Run: func(c *cli.Ctx) error {
				upd := M{}
				setStr(c, upd, "name", "name")
				setStr(c, upd, "description", "description")
				if len(upd) == 0 {
					return nil
				}
				id, err := c.FindID(resCG, c.Arg("consistency-group"))
				if err != nil {
					return err
				}
				_, err = c.Put(svc, "/consistencygroups/"+id, M{"consistencygroup": upd})
				return err
			},
		},
		cli.Cmd{Name: "consistency group show", Help: "Show consistency group details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("consistency-group", "Consistency group (name or ID)")}, Run: show(resCG, "consistency-group")},
		cli.Cmd{
			Name: "consistency group snapshot create", Help: "Create a consistency group snapshot", Out: cli.OutShow,
			Args: []cli.Arg{cli.PosOpt("snapshot-name", "Snapshot name")},
			Flags: []cli.Flag{
				cli.Str("consistency-group", "Consistency group to snapshot (name or ID) (default: <snapshot-name>)"),
				cli.Str("description", "Snapshot description"),
			},
			Run: func(c *cli.Ctx) error {
				ref := c.Str("consistency-group")
				if ref == "" {
					ref = c.Arg("snapshot-name")
				}
				gid, err := c.FindID(resCG, ref)
				if err != nil {
					return err
				}
				s := M{"consistencygroup_id": gid}
				if n := c.Arg("snapshot-name"); n != "" {
					s["name"] = n
				}
				setStr(c, s, "description", "description")
				m, err := c.Post(svc, "/cgsnapshots", M{"cgsnapshot": s})
				if err != nil {
					return err
				}
				return printKey(c, m, "cgsnapshot")
			},
		},
		cli.Cmd{Name: "consistency group snapshot delete", Help: "Delete consistency group snapshots",
			Args: []cli.Arg{cli.PosMany("consistency-group-snapshot", "Consistency group snapshot (name or ID)")},
			Run:  del(resCGSnapshot, "consistency-group-snapshot")},
		cli.Cmd{
			Name: "consistency group snapshot list", Help: "List consistency group snapshots", Out: cli.OutList,
			Flags: []cli.Flag{
				allProj,
				cli.Bool("long", "List more fields"),
				cli.Str("status", "Filter by status").OneOf("available", "error", "creating", "deleting", "error_deleting"),
				cli.Str("consistency-group", "Filter by consistency group (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				setQuery(c, q, "status", "status")
				if c.Has("consistency-group") {
					id, err := c.FindID(resCG, c.Str("consistency-group"))
					if err != nil {
						return err
					}
					q.Set("consistencygroup_id", id)
				}
				items, err := c.GetAll(svc, "/cgsnapshots/detail", "cgsnapshots", q)
				if err != nil {
					return err
				}
				cols := idStatusName
				if c.Bool("long") {
					cols = cli.Cols("ID", "id", "Status", "status", "ConsistencyGroup ID", "consistencygroup_id", "Name", "name",
						"Description", "description", "Created At", "created_at")
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{Name: "consistency group snapshot show", Help: "Show consistency group snapshot details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("consistency-group-snapshot", "Consistency group snapshot (name or ID)")},
			Run:  show(resCGSnapshot, "consistency-group-snapshot")},
	)
}

func groupCreate(c *cli.Ctx) error {
	g := M{}
	setStr(c, g, "name", "name")
	setStr(c, g, "description", "description")
	if c.Has("volume-group-type") {
		if len(c.List("volume-type")) == 0 {
			return cli.Errorf("--volume-type is required with --volume-group-type")
		}
		var err error
		if g["group_type"], err = c.FindID(resGroupType, c.Str("volume-group-type")); err != nil {
			return err
		}
		var types []string
		for _, t := range c.List("volume-type") {
			id, err := typeID(c, t)
			if err != nil {
				return err
			}
			types = append(types, id)
		}
		g["volume_types"] = types
		setStr(c, g, "availability-zone", "availability_zone")
		m, err := c.Post(svc, "/groups", M{"group": g})
		if err != nil {
			return err
		}
		return printKey(c, m, "group")
	}
	if !c.Has("source-group") && !c.Has("group-snapshot") {
		return cli.Errorf("one of --volume-group-type, --source-group or --group-snapshot is required")
	}
	if c.Has("availability-zone") {
		c.Warn("--availability-zone is ignored when creating a group from a source")
	}
	var err error
	if c.Has("source-group") {
		g["source_group_id"], err = c.FindID(resGroup, c.Str("source-group"))
	} else {
		g["group_snapshot_id"], err = c.FindID(resGroupSnap, c.Str("group-snapshot"))
	}
	if err != nil {
		return err
	}
	m, err := c.Post(svc, "/groups/action", M{"create-from-src": g})
	if err != nil {
		return err
	}
	return printKey(c, m, "group")
}

func groupShow(c *cli.Ctx) error {
	id, err := c.FindID(resGroup, c.Arg("group"))
	if err != nil {
		return err
	}
	q := url.Values{}
	if c.Bool("volumes") {
		q.Set("list_volume", "true")
	}
	m, err := c.Get(svc, "/groups/"+id, q)
	if err != nil {
		return err
	}
	g := cli.Sub(m, "group")
	if c.Bool("replication-targets") {
		r, err := c.Post(svc, "/groups/"+id+"/action", M{"list_replication_targets": M{}})
		if err != nil {
			return err
		}
		g["replication_targets"] = r["replication_targets"]
	}
	return printObj(c, g)
}

func groupTypeSet(c *cli.Ctx) error {
	var id string
	var err error
	s := &steps{c: c}
	if c.Bool("no-property") {
		t, err := c.Find(resGroupType, c.Arg("group-type"))
		if err != nil {
			return err
		}
		id = cli.S(t["id"])
		for _, k := range keys(cli.Sub(t, "group_specs")) {
			s.do("remove property "+k, c.Delete(svc, "/group_types/"+id+"/group_specs/"+url.PathEscape(k)))
		}
	} else if id, err = c.FindID(resGroupType, c.Arg("group-type")); err != nil {
		return err
	}
	upd := M{}
	setStr(c, upd, "name", "name")
	setStr(c, upd, "description", "description")
	setBool(c, upd, "public", "private", "is_public")
	if len(upd) > 0 {
		_, err := c.Put(svc, "/group_types/"+id, M{"group_type": upd})
		s.do("update group type", err)
	}
	if p := c.KVAny("property"); p != nil {
		_, err := c.Post(svc, "/group_types/"+id+"/group_specs", M{"group_specs": p})
		s.do("set properties", err)
	}
	return s.err()
}

func cgVolumes(c *cli.Ctx, key string) error {
	var ids []string
	err := c.Each(c.Args("volume"), "volume", func(ref string) error {
		id, err := c.FindID(resVolume, ref)
		if err == nil {
			ids = append(ids, id)
		}
		return err
	})
	if len(ids) == 0 {
		return err
	}
	gid, gerr := c.FindID(resCG, c.Arg("consistency-group"))
	if gerr != nil {
		return gerr
	}
	if _, perr := c.Put(svc, "/consistencygroups/"+gid, M{"consistencygroup": M{key: strings.Join(ids, ",")}}); perr != nil {
		return perr
	}
	return err
}

func cgCreate(c *cli.Ctx) error {
	g := M{}
	if n := c.Arg("name"); n != "" {
		g["name"] = n
	}
	setStr(c, g, "description", "description")
	var err error
	switch {
	case c.Has("volume-type"):
		tid, err := typeID(c, c.Str("volume-type"))
		if err != nil {
			return err
		}
		g["volume_types"] = tid
		setStr(c, g, "availability-zone", "availability_zone")
		m, err := c.Post(svc, "/consistencygroups", M{"consistencygroup": g})
		if err != nil {
			return err
		}
		return printKey(c, m, "consistencygroup")
	case c.Has("source"):
		g["source_cgid"], err = c.FindID(resCG, c.Str("source"))
	case c.Has("snapshot"):
		g["cgsnapshot_id"], err = c.FindID(resCGSnapshot, c.Str("snapshot"))
	default:
		return cli.Errorf("one of --volume-type, --source or --snapshot is required")
	}
	if err != nil {
		return err
	}
	if c.Has("availability-zone") {
		c.Warn("--availability-zone is ignored when creating a consistency group from a source")
	}
	m, err := c.Post(svc, "/consistencygroups/create_from_src", M{"consistencygroup-from-src": g})
	if err != nil {
		return err
	}
	return printKey(c, m, "consistencygroup")
}
