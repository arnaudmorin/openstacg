package share

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var snapshotStatus = []string{"available", "error", "creating", "deleting", "error_deleting", "manage_starting",
	"manage_error", "unmanage_starting", "unmanage_error", "restoring", "backup_creating", "backup_restoring"}

var accessCols = cols("id", "access_type", "access_to", "access_level", "state", "access_key", "created_at", "updated_at")

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share access create", Help: "Grant access to a share", Out: cli.OutShow,
			Args: append(shareArg("The share"), cli.Pos("access_type", "Access type (ip, user, cert, cephx)"), cli.Pos("access_to", "Who gets access")),
			Flags: []cli.Flag{
				cli.Str("access-level", "Access level").OneOf("rw", "ro"),
				cli.KV("property", "Metadata of the rule (repeatable)"),
				cli.Bool("lock-visibility", "Hide the access_to and access_key fields from other users"),
				cli.Bool("lock-deletion", "Prevent other users from deleting the rule"),
				cli.Str("lock-reason", "Reason of the locks"),
				waitFlag,
			},
			Run: accessCreate},
		cli.Cmd{Name: "share access delete", Help: "Revoke access to a share",
			Args:  append(shareArg("The share"), cli.Pos("id", "ID of the access rule")),
			Flags: []cli.Flag{cli.Bool("unrestrict", "Remove the deletion lock of the rule too"), waitFlag},
			Run: func(c *cli.Ctx) error {
				id, err := shareID(c)
				if err != nil {
					return err
				}
				args := M{"access_id": c.Arg("id")}
				if c.Bool("unrestrict") {
					args["unrestrict"] = true
				}
				if _, err := action(c, resShare, id, "deny_access", args); err != nil || !c.Bool("wait") {
					return err
				}
				return waitGone(c, resAccess, c.Arg("id"))
			}},
		cli.Cmd{Name: "share access list", Help: "List the access rules of a share", Out: cli.OutList, Args: shareArg("The share"),
			Flags: []cli.Flag{
				cli.Str("access-type", "Filter by access type"), cli.Str("access-to", "Filter by who has access"),
				cli.Str("access-level", "Filter by access level").OneOf("rw", "ro"),
				cli.Str("access-key", "Filter by access key"), cli.KV("property", "Filter by metadata (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := shareID(c)
				if err != nil {
					return err
				}
				q := query{"access-type": "access_type", "access-to": "access_to", "access-level": "access_level", "access-key": "access_key"}.values(c)
				q.Set("share_id", id)
				dictQuery(c, q, "property", "metadata")
				return list(c, resAccess.Path, resAccess.ListKey, q, accessCols, nil)
			}},
		cli.Cmd{Name: "share access show", Help: "Show an access rule", Out: cli.OutShow, Args: arg("id", "ID of the access rule"),
			Run: func(c *cli.Ctx) error {
				o, err := c.GetRes(resAccess, c.Arg("id"))
				if err != nil {
					return notFound(err, resAccess, c.Arg("id"))
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share access set", Help: "Set access rule properties", Args: arg("id", "ID of the access rule"),
			Flags: []cli.Flag{cli.Str("access-level", "New access level").OneOf("rw", "ro"), cli.KV("property", "Metadata to set (repeatable)")},
			Run: func(c *cli.Ctx) error {
				p := resAccess.Path + "/" + esc(c.Arg("id"))
				if c.Has("access-level") {
					if _, err := c.Put(svc, p, M{"update_access": M{"access_level": c.Str("access-level")}}); err != nil {
						return notFound(err, resAccess, c.Arg("id"))
					}
				}
				if !c.Has("property") {
					return nil
				}
				_, err := c.Put(svc, p+"/metadata", M{"metadata": c.KVAny("property")})
				return err
			}},
		cli.Cmd{Name: "share access unset", Help: "Unset access rule metadata", Args: arg("id", "ID of the access rule"),
			Flags: []cli.Flag{propUnsetFlag},
			Run:   func(c *cli.Ctx) error { return unsetMetadata(c, resAccess.Path+"/"+esc(c.Arg("id"))) }},

		cli.Cmd{Name: "share snapshot create", Help: "Create a snapshot of a share", Out: cli.OutShow, Args: shareArg("The share to snapshot"),
			Flags: join(nameDescFlags("snapshot"), []cli.Flag{cli.Bool("force", "Snapshot a share that is in use"), propSetFlag, waitFlag}),
			Run: createCmd(resSnapshot, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"},
				{flag: "property", key: "metadata", kind: kKV}}, func(c *cli.Ctx, body M) error {
				id, err := shareID(c)
				body["share_id"] = id
				if c.Bool("force") {
					body["force"] = true
				}
				return err
			})},
		cli.Cmd{Name: "share snapshot list", Help: "List share snapshots", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("description", "Filter by description"),
				cli.Str("name-contains", "Filter by a part of the name"), cli.Str("description-contains", "Filter by a part of the description"),
				cli.Str("status", "Filter by status").OneOf(snapshotStatus...), cli.Str("share", "Filter by share (name or ID)"),
				cli.Str("project", "Filter by project (name or ID, admin)"), cli.KV("property", "Filter by metadata (repeatable)"),
				allFlag, longFlag,
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "description": "description", "name-contains": "name~",
					"description-contains": "description~", "status": "status"}.values(c)
				if err := refQuery(c, q, "share", "share_id", resShare); err != nil {
					return err
				}
				if err := projectQuery(c, q); err != nil {
					return err
				}
				dictQuery(c, q, "property", "metadata")
				return list(c, "/snapshots/detail", "snapshots", q, cols("id", "share_id", "status", "name", "size"),
					cols("id", "share_id", "status", "name", "description", "size", "share_size", "share_proto", "project_id", "created_at"))
			}},
		cli.Cmd{Name: "share snapshot show", Help: "Show share snapshot details", Out: cli.OutShow, Args: arg("snapshot", "The snapshot (name or ID)"),
			Run: showCmd(resSnapshot, "snapshot")},
		cli.Cmd{Name: "share snapshot set", Help: "Set share snapshot properties", Args: arg("snapshot", "The snapshot (name or ID)"),
			Flags: append(nameDescFlags("snapshot"), propSetFlag, statusFlag("snapshot", snapshotStatus...)),
			Run:   setCmd(resSnapshot, "snapshot", nameDesc, true)},
		cli.Cmd{Name: "share snapshot unset", Help: "Unset share snapshot properties", Args: arg("snapshot", "The snapshot (name or ID)"),
			Flags: append(unsetFlags(nameDesc), propUnsetFlag), Run: unsetCmd(resSnapshot, "snapshot", nameDesc, true)},
		cli.Cmd{Name: "share snapshot delete", Help: "Delete share snapshots", Args: many("snapshot", "Snapshots to delete (name or ID)"),
			Flags: []cli.Flag{forceFlag, waitFlag}, Run: deleteCmd(resSnapshot, "snapshot")},
		cli.Cmd{Name: "share snapshot adopt", Help: "Bring an existing snapshot under manila management (admin)", Out: cli.OutShow,
			Args:  append(shareArg("The share of the snapshot"), cli.Pos("provider_location", "Back end identifier of the snapshot")),
			Flags: join(nameDescFlags("snapshot"), []cli.Flag{cli.KV("driver-option", "Driver option (repeatable)"), propSetFlag, waitFlag}),
			Run: func(c *cli.Ctx) error {
				body, err := fields(c, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"},
					{flag: "driver-option", key: "driver_options", kind: kKV}, {flag: "property", key: "metadata", kind: kKV}})
				if err != nil {
					return err
				}
				if body["share_id"], err = shareID(c); err != nil {
					return err
				}
				body["provider_location"] = c.Arg("provider_location")
				m, err := c.Post(svc, "/snapshots/manage", wrap("snapshot", body))
				if err != nil {
					return err
				}
				o := cli.Sub(m, "snapshot")
				if c.Bool("wait") {
					if o, err = waitStatus(c, resSnapshot, cli.S(o["id"]), "status", "available"); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share snapshot abandon", Help: "Remove snapshots from manila management (admin)",
			Args: many("snapshot", "Snapshots to abandon (name or ID)"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("snapshot"), "snapshot", func(ref string) error {
					id, err := c.FindID(resSnapshot, ref)
					if err != nil {
						return err
					}
					if _, err := action(c, resSnapshot, id, "unmanage", nil); err != nil || !c.Bool("wait") {
						return err
					}
					return waitGone(c, resSnapshot, id)
				})
			}},

		cli.Cmd{Name: "share snapshot instance list", Help: "List share snapshot instances (admin)", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("snapshot", "Filter by snapshot (name or ID)"), longFlag},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := refQuery(c, q, "snapshot", "snapshot_id", resSnapshot); err != nil {
					return err
				}
				return list(c, "/snapshot-instances/detail", "snapshot_instances", q, cols("id", "snapshot_id", "status"),
					cols("id", "snapshot_id", "status", "share_id", "share_instance_id", "progress", "provider_location", "created_at", "updated_at"))
			}},
		cli.Cmd{Name: "share snapshot instance show", Help: "Show a share snapshot instance (admin)", Out: cli.OutShow,
			Args: arg("instance", "ID of the snapshot instance"), Run: showCmd(resSnapInstance, "instance")},
		cli.Cmd{Name: "share snapshot instance set", Help: "Reset the status of a share snapshot instance (admin)",
			Args: arg("instance", "ID of the snapshot instance"), Flags: []cli.Flag{statusFlag("snapshot instance", snapshotStatus...).Req()},
			Run: func(c *cli.Ctx) error { return resetStatus(c, resSnapInstance, c.Arg("instance")) }},
	)
}

func accessCreate(c *cli.Ctx) error {
	id, err := shareID(c)
	if err != nil {
		return err
	}
	args := M{"access_type": c.Arg("access_type"), "access_to": c.Arg("access_to")}
	if v := c.Str("access-level"); v != "" {
		args["access_level"] = v
	}
	if c.Has("property") {
		args["metadata"] = c.KVAny("property")
	}
	if c.Bool("lock-visibility") {
		args["lock_visibility"] = true
	}
	if c.Bool("lock-deletion") {
		args["lock_deletion"] = true
	}
	if v := c.Str("lock-reason"); v != "" {
		args["lock_reason"] = v
	}
	m, err := action(c, resShare, id, "allow_access", args)
	if err != nil {
		return err
	}
	o := cli.Sub(m, "access")
	if c.Bool("wait") {
		if o, err = waitStatus(c, resAccess, cli.S(o["id"]), "state", "active"); err != nil {
			return err
		}
	}
	return c.PrintObj(clean(o))
}
