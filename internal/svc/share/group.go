package share

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var groupNameDesc = []field{{flag: "name", key: "name"}, {flag: "description", key: "description"}}

var groupStatus = []string{"available", "error", "creating", "deleting"}

var replicaStates = []string{"active", "in_sync", "out_of_sync", "error"}

func replicaArg() []cli.Arg { return arg("replica", "ID of the share replica") }

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share group create", Help: "Create a share group", Out: cli.OutShow,
			Flags: join(nameDescFlags("share group"), []cli.Flag{
				cli.List("share-type", "Share type of the group (name or ID, repeatable)"),
				cli.Str("share-group-type", "Share group type (name or ID)"),
				cli.Str("share-network", "Share network (name or ID)"),
				cli.Str("source-share-group-snapshot", "Create the group from this group snapshot (name or ID)"),
				cli.Str("availability-zone", "Availability zone of the group"), waitFlag}),
			Run: createCmd(resGroup, append(append([]field{}, groupNameDesc...),
				field{flag: "share-group-type", key: "share_group_type_id", kind: kRef, r: &resGroupType},
				field{flag: "share-network", key: "share_network_id", kind: kRef, r: &resNetwork},
				field{flag: "source-share-group-snapshot", key: "source_share_group_snapshot_id", kind: kRef, r: &resGroupSnapshot},
				field{flag: "availability-zone", key: "availability_zone"}),
				func(c *cli.Ctx, body M) error {
					var ids []string
					for _, ref := range c.List("share-type") {
						id, err := c.FindID(resType, ref)
						if err != nil {
							return err
						}
						ids = append(ids, id)
					}
					if ids != nil {
						body["share_types"] = ids
					}
					return nil
				})},
		cli.Cmd{Name: "share group list", Help: "List share groups", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("description", "Filter by description"),
				cli.Str("name-contains", "Filter by a part of the name"), cli.Str("description-contains", "Filter by a part of the description"),
				cli.Str("status", "Filter by status").OneOf(groupStatus...), cli.Str("share-server", "Filter by share server ID (admin)"),
				cli.Str("share-group-type", "Filter by share group type (name or ID)"),
				cli.Str("snapshot", "Filter by source group snapshot (name or ID)"), cli.Str("host", "Filter by host (admin)"),
				cli.Str("share-network", "Filter by share network (name or ID)"), cli.Str("project", "Filter by project (name or ID, admin)"),
				allFlag, longFlag,
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "description": "description", "name-contains": "name~", "description-contains": "description~",
					"status": "status", "share-server": "share_server_id", "host": "host"}.values(c)
				for _, x := range []struct {
					flag, key string
					r         cli.Res
				}{{"share-group-type", "share_group_type_id", resGroupType}, {"snapshot", "source_share_group_snapshot_id", resGroupSnapshot},
					{"share-network", "share_network_id", resNetwork}} {
					if err := refQuery(c, q, x.flag, x.key, x.r); err != nil {
						return err
					}
				}
				if err := projectQuery(c, q); err != nil {
					return err
				}
				return list(c, "/share-groups/detail", "share_groups", q, cols("id", "name", "status", "description"),
					cols("id", "name", "status", "description", "share_group_type_id", "share_types", "share_network_id",
						"availability_zone", "host", "project_id", "created_at"))
			}},
		cli.Cmd{Name: "share group show", Help: "Show share group details", Out: cli.OutShow, Args: arg("share_group", "The share group (name or ID)"),
			Run: showCmd(resGroup, "share_group")},
		cli.Cmd{Name: "share group set", Help: "Set share group properties", Args: arg("share_group", "The share group (name or ID)"),
			Flags: append(nameDescFlags("share group"), statusFlag("share group", groupStatus...)),
			Run:   setCmd(resGroup, "share_group", groupNameDesc, false)},
		cli.Cmd{Name: "share group unset", Help: "Unset share group properties", Args: arg("share_group", "The share group (name or ID)"),
			Flags: unsetFlags(groupNameDesc), Run: unsetCmd(resGroup, "share_group", groupNameDesc, false)},
		cli.Cmd{Name: "share group delete", Help: "Delete share groups", Args: many("share_group", "Share groups to delete (name or ID)"),
			Flags: []cli.Flag{forceFlag, waitFlag}, Run: deleteCmd(resGroup, "share_group")},

		cli.Cmd{Name: "share group snapshot create", Help: "Create a share group snapshot", Out: cli.OutShow,
			Args:  arg("share_group", "The share group (name or ID)"),
			Flags: append(nameDescFlags("share group snapshot"), waitFlag),
			Run: createCmd(resGroupSnapshot, groupNameDesc, func(c *cli.Ctx, body M) error {
				id, err := c.FindID(resGroup, c.Arg("share_group"))
				body["share_group_id"] = id
				return err
			})},
		cli.Cmd{Name: "share group snapshot list", Help: "List share group snapshots", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("name", "Filter by name"), cli.Str("description", "Filter by description"),
				cli.Str("status", "Filter by status").OneOf(groupStatus...), cli.Str("share-group", "Filter by share group (name or ID)"),
				allFlag, longFlag}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "description": "description", "status": "status"}.values(c)
				if err := refQuery(c, q, "share-group", "share_group_id", resGroup); err != nil {
					return err
				}
				return list(c, "/share-group-snapshots/detail", "share_group_snapshots", q, cols("id", "name", "status", "description"),
					cols("id", "name", "status", "description", "share_group_id", "members", "project_id", "created_at"))
			}},
		cli.Cmd{Name: "share group snapshot show", Help: "Show share group snapshot details", Out: cli.OutShow,
			Args: arg("snapshot", "The share group snapshot (name or ID)"), Run: showCmd(resGroupSnapshot, "snapshot")},
		cli.Cmd{Name: "share group snapshot set", Help: "Set share group snapshot properties", Args: arg("snapshot", "The share group snapshot (name or ID)"),
			Flags: append(nameDescFlags("share group snapshot"), statusFlag("share group snapshot", groupStatus...)),
			Run:   setCmd(resGroupSnapshot, "snapshot", groupNameDesc, false)},
		cli.Cmd{Name: "share group snapshot unset", Help: "Unset share group snapshot properties", Args: arg("snapshot", "The share group snapshot (name or ID)"),
			Flags: unsetFlags(groupNameDesc), Run: unsetCmd(resGroupSnapshot, "snapshot", groupNameDesc, false)},
		cli.Cmd{Name: "share group snapshot delete", Help: "Delete share group snapshots", Args: many("snapshot", "Share group snapshots to delete (name or ID)"),
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resGroupSnapshot, "snapshot")},
		cli.Cmd{Name: "share group snapshot members list", Help: "List the members of a share group snapshot", Out: cli.OutList,
			Args: arg("snapshot", "The share group snapshot (name or ID)"),
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resGroupSnapshot, c.Arg("snapshot"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, resGroupSnapshot.Path+"/"+esc(id)+"/members", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["share_group_snapshot_members"]), cols("id", "share_id", "size", "share_protocol", "created_at"))
			}},

		cli.Cmd{Name: "share replica create", Help: "Create a share replica", Out: cli.OutShow, Args: shareArg("The share to replicate"),
			Flags: []cli.Flag{cli.Str("availability-zone", "Availability zone of the replica"),
				cli.Str("share-network", "Share network of the replica (name or ID)"),
				cli.KV("scheduler-hint", "Scheduler hint, e.g. only_host=<host> (repeatable)"), propSetFlag, waitFlag},
			Run: func(c *cli.Ctx) error {
				body, err := fields(c, []field{{flag: "availability-zone", key: "availability_zone"},
					{flag: "share-network", key: "share_network_id", kind: kRef, r: &resNetwork},
					{flag: "scheduler-hint", key: "scheduler_hints", kind: kKV}, {flag: "property", key: "metadata", kind: kKV}})
				if err != nil {
					return err
				}
				if body["share_id"], err = shareID(c); err != nil {
					return err
				}
				o, err := create(c, resReplica, body)
				if err != nil {
					return err
				}
				if c.Bool("wait") {
					if o, err = waitStatus(c, resReplica, cli.S(o["id"]), "status", "available"); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "share replica list", Help: "List share replicas", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("share", "Filter by share (name or ID)"), longFlag},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := refQuery(c, q, "share", "share_id", resShare); err != nil {
					return err
				}
				return list(c, "/share-replicas/detail", "share_replicas", q, cols("id", "status", "replica_state", "share_id", "host", "availability_zone"),
					cols("id", "status", "replica_state", "share_id", "host", "availability_zone", "share_network_id",
						"share_server_id", "cast_rules_to_readonly", "updated_at"))
			}},
		cli.Cmd{Name: "share replica show", Help: "Show a share replica", Out: cli.OutShow, Args: replicaArg(), Run: showCmd(resReplica, "replica")},
		cli.Cmd{Name: "share replica delete", Help: "Delete share replicas", Args: many("replica", "IDs of the share replicas"),
			Flags: []cli.Flag{forceFlag, waitFlag}, Run: deleteCmd(resReplica, "replica")},
		cli.Cmd{Name: "share replica promote", Help: "Promote a share replica to active", Args: replicaArg(),
			Flags: []cli.Flag{cli.Int("quiesce-wait-time", "Seconds to wait for the old active replica to quiesce"), waitFlag},
			Run: func(c *cli.Ctx) error {
				var args any
				if c.Has("quiesce-wait-time") {
					args = M{"quiesce_wait_time": c.Int("quiesce-wait-time")}
				}
				id := c.Arg("replica")
				if _, err := action(c, resReplica, id, "promote", args); err != nil || !c.Bool("wait") {
					return err
				}
				_, err := waitStatus(c, resReplica, id, "replica_state", "active")
				return err
			}},
		cli.Cmd{Name: "share replica resync", Help: "Resync a share replica", Args: replicaArg(),
			Run: func(c *cli.Ctx) error {
				_, err := action(c, resReplica, c.Arg("replica"), "resync", nil)
				return err
			}},
		cli.Cmd{Name: "share replica set", Help: "Set share replica properties", Args: replicaArg(),
			Flags: []cli.Flag{statusFlag("share replica", instanceStatus...),
				cli.Str("replica-state", "Reset the replica state (admin)").OneOf(replicaStates...), propSetFlag},
			Run: func(c *cli.Ctx) error {
				id := c.Arg("replica")
				if err := resetStatus(c, resReplica, id); err != nil {
					return err
				}
				if c.Has("replica-state") {
					if _, err := action(c, resReplica, id, "reset_replica_state", M{"replica_state": c.Str("replica-state")}); err != nil {
						return err
					}
				}
				return setMetadata(c, resReplica.Path+"/"+esc(id))
			}},
		cli.Cmd{Name: "share replica unset", Help: "Unset share replica metadata", Args: replicaArg(), Flags: []cli.Flag{propUnsetFlag},
			Run: func(c *cli.Ctx) error { return unsetMetadata(c, resReplica.Path+"/"+esc(c.Arg("replica"))) }},
	)
	cli.Register("share", exportLocationCmds("share replica", "share replica", replicaArg(), func(c *cli.Ctx) (string, error) {
		return resReplica.Path + "/" + esc(c.Arg("replica")) + "/export-locations", nil
	})...)
}
