package share

import (
	"net/url"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var quotaKeys = []string{"shares", "snapshots", "gigabytes", "snapshot_gigabytes", "share_networks", "share_groups",
	"share_group_snapshots", "share_replicas", "replica_gigabytes", "per_share_gigabytes", "backups", "backup_gigabytes",
	"encryption_keys"}

var backupStatus = []string{"available", "error", "creating", "deleting", "restoring"}

func quotaFlags() []cli.Flag {
	out := make([]cli.Flag, len(quotaKeys))
	for i, k := range quotaKeys {
		out[i] = cli.Int(strings.ReplaceAll(k, "_", "-"), "New value of the "+k+" quota")
	}
	return out
}

// quotaPath resolves the project quota URL with its user and share type query.
func quotaPath(c *cli.Ctx, project, sub string) (string, url.Values, error) {
	if project == "" {
		var err error
		if project, err = c.CurrentProjectID(); err != nil {
			return "", nil, err
		}
	}
	pid, err := c.ProjectID(project, "")
	if err != nil {
		return "", nil, err
	}
	q := url.Values{}
	if c.Has("user") {
		uid, err := c.UserID(c.Str("user"), "")
		if err != nil {
			return "", nil, err
		}
		q.Set("user_id", uid)
	}
	if c.Has("share-type") {
		tid, err := c.FindID(resType, c.Str("share-type"))
		if err != nil {
			return "", nil, err
		}
		q.Set("share_type", tid)
	}
	return "/quota-sets/" + esc(pid) + sub, q, nil
}

func printSet(c *cli.Ctx, o M) error {
	delete(o, "id")
	return c.PrintObj(o)
}

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share quota show", Help: "Show the share quotas of a project or quota class", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("project", "Project (name or ID, default: current project)"), cli.Str("user", "User (name or ID)"),
				cli.Str("share-type", "Share type (name or ID)"), cli.Str("class", "Show this quota class instead"),
				cli.Bool("defaults", "Show the default quotas"), cli.Bool("detail", "Show the in_use and reserved values too"),
			},
			Excl: [][]string{{"defaults", "detail", "class"}, {"user", "share-type"}},
			Run: func(c *cli.Ctx) error {
				if v := c.Str("class"); v != "" {
					m, err := c.Get(svc, "/quota-class-sets/"+esc(v), nil)
					if err != nil {
						return err
					}
					return printSet(c, cli.Sub(m, "quota_class_set"))
				}
				sub := ""
				if c.Bool("defaults") {
					sub = "/defaults"
				} else if c.Bool("detail") {
					sub = "/detail"
				}
				p, q, err := quotaPath(c, c.Str("project"), sub)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, q)
				if err != nil {
					return err
				}
				return printSet(c, cli.Sub(m, "quota_set"))
			}},
		cli.Cmd{Name: "share quota set", Help: "Set the share quotas of a project or quota class",
			Args: arg("project", "Project (name or ID), or quota class with --class"),
			Flags: join(quotaFlags(), []cli.Flag{cli.Bool("class", "The argument is a quota class"), cli.Str("user", "User (name or ID)"),
				cli.Str("share-type", "Share type (name or ID)"), cli.Bool("force", "Set the quotas even below the current usage")}),
			Excl: [][]string{{"user", "share-type"}, {"class", "user"}, {"class", "share-type"}},
			Run: func(c *cli.Ctx) error {
				body := M{}
				for _, k := range quotaKeys {
					if f := strings.ReplaceAll(k, "_", "-"); c.Has(f) {
						body[k] = c.Int(f)
					}
				}
				if len(body) == 0 {
					return cli.Errorf("give at least one quota to set")
				}
				if c.Bool("class") {
					_, err := c.Put(svc, "/quota-class-sets/"+esc(c.Arg("project")), M{"quota_class_set": body})
					return err
				}
				if c.Bool("force") {
					body["force"] = true
				}
				p, q, err := quotaPath(c, c.Arg("project"), "")
				if err != nil {
					return err
				}
				if enc := q.Encode(); enc != "" {
					p += "?" + enc
				}
				_, err = c.Put(svc, p, M{"quota_set": body})
				return err
			}},
		cli.Cmd{Name: "share quota delete", Help: "Reset the share quotas of a project to the defaults",
			Flags: []cli.Flag{cli.Str("project", "Project (name or ID, default: current project)"), cli.Str("user", "User (name or ID)"),
				cli.Str("share-type", "Share type (name or ID)")},
			Excl: [][]string{{"user", "share-type"}},
			Run: func(c *cli.Ctx) error {
				p, q, err := quotaPath(c, c.Str("project"), "")
				if err != nil {
					return err
				}
				return c.DeleteQ(svc, p, q)
			}},
		cli.Cmd{Name: "share limits show", Help: "Show the share limits of the project", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("absolute", "Show the absolute limits (default)"), cli.Bool("rate", "Show the rate limits")},
			Excl:  [][]string{{"absolute", "rate"}},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/limits", nil)
				if err != nil {
					return err
				}
				l := cli.Sub(m, "limits")
				if c.Bool("rate") {
					var rows []M
					for _, r := range cli.Maps(l["rate"]) {
						for _, x := range cli.Maps(r["limit"]) {
							x["uri"], x["regex"] = r["uri"], r["regex"]
							rows = append(rows, x)
						}
					}
					return c.PrintList(rows, cols("verb", "uri", "regex", "value", "remaining", "unit", "next-available"))
				}
				abs := cli.Sub(l, "absolute")
				keys := make([]string, 0, len(abs))
				for k := range abs {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				rows := make([]M, len(keys))
				for i, k := range keys {
					rows[i] = M{"name": k, "value": abs[k]}
				}
				return c.PrintList(rows, cols("name", "value"))
			}},
		cli.Cmd{Name: "share availability zone list", Help: "List the share availability zones", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, "/availability-zones", "availability_zones", url.Values{}, cols("id", "name", "created_at", "updated_at"), nil)
			}},
		cli.Cmd{Name: "share service list", Help: "List the share services (admin)", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("host", "Filter by host"), cli.Str("binary", "Filter by binary"), cli.Str("zone", "Filter by availability zone"),
				cli.Str("state", "Filter by state").OneOf("up", "down"), cli.Str("status", "Filter by status").OneOf("enabled", "disabled")},
			Run: func(c *cli.Ctx) error {
				q := query{"host": "host", "binary": "binary", "zone": "zone", "state": "state", "status": "status"}.values(c)
				return list(c, "/services", "services", q, cols("id", "binary", "host", "zone", "status", "state", "updated_at", "disabled_reason", "ensuring"), nil)
			}},
		cli.Cmd{Name: "share service set", Help: "Enable or disable a share service (admin)",
			Args: []cli.Arg{cli.Pos("host", "Host of the service"), cli.Pos("binary", "Binary of the service, e.g. manila-share")},
			Flags: []cli.Flag{cli.Bool("enable", "Enable the service"), cli.Bool("disable", "Disable the service"),
				cli.Str("disable-reason", "Reason for disabling the service")},
			Excl:  [][]string{{"enable", "disable"}},
			OneOf: [][]string{{"enable", "disable"}},
			Run: func(c *cli.Ctx) error {
				body := M{"host": c.Arg("host"), "binary": c.Arg("binary")}
				if c.Bool("enable") {
					_, err := c.Put(svc, "/services/enable", body)
					return err
				}
				if v := c.Str("disable-reason"); v != "" {
					body["disabled_reason"] = v
				}
				_, err := c.Put(svc, "/services/disable", body)
				return err
			}},
		cli.Cmd{Name: "share service ensure shares", Help: "Run the ensure shares routine on a share service host (admin)",
			Args: arg("host", "Host of the share service"),
			Run: func(c *cli.Ctx) error {
				_, err := c.Post(svc, "/services/ensure-shares", M{"host": c.Arg("host")})
				return err
			}},
		cli.Cmd{Name: "share pool list", Help: "List the back end storage pools (admin)", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("host", "Filter by host"), cli.Str("backend", "Filter by back end"), cli.Str("pool", "Filter by pool"),
				cli.Str("share-type", "Filter by share type (name or ID)"), cli.Bool("detail", "Show the pool capabilities")},
			Run: func(c *cli.Ctx) error {
				q := query{"host": "host", "backend": "backend", "pool": "pool"}.values(c)
				if err := refQuery(c, q, "share-type", "share_type", resType); err != nil {
					return err
				}
				path, pc := "/scheduler-stats/pools", cols("name", "host", "backend", "pool")
				if c.Bool("detail") {
					path, pc = path+"/detail", cols("name", "host", "backend", "pool", "capabilities")
				}
				return list(c, path, "pools", q, pc, nil)
			}},

		cli.Cmd{Name: "share message list", Help: "List the user messages", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("resource-id", "Filter by resource ID"), cli.Str("resource-type", "Filter by resource type"),
				cli.Str("action-id", "Filter by action ID"), cli.Str("detail-id", "Filter by detail ID"), cli.Str("request-id", "Filter by request ID"),
				cli.Str("message-level", "Filter by level").OneOf("ERROR"), cli.Str("since", "Created after this date"),
				cli.Str("before", "Created before this date")}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"resource-id": "resource_id", "resource-type": "resource_type", "action-id": "action_id",
					"detail-id": "detail_id", "request-id": "request_id", "message-level": "message_level",
					"since": "created_since", "before": "created_before"}.values(c)
				return list(c, "/messages", "messages", q, cols("id", "resource_id", "resource_type", "action_id", "user_message", "detail_id", "created_at"), nil)
			}},
		cli.Cmd{Name: "share message show", Help: "Show a user message", Out: cli.OutShow, Args: arg("message", "ID of the message"),
			Run: showCmd(resMessage, "message")},
		cli.Cmd{Name: "share message delete", Help: "Delete user messages", Args: many("message", "IDs of the messages"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resMessage, c.Args("message")) }},

		cli.Cmd{Name: "share lock create", Help: "Lock an action on a resource", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("resource", "ID of the resource"), cli.Pos("resource_type", "Type of the resource (share, access_rule)")},
			Flags: []cli.Flag{cli.Str("resource-action", "Action to lock (default delete)").OneOf("delete", "show"),
				cli.Str("reason", "Reason of the lock")},
			Run: createCmd(resLock, []field{{flag: "resource-action", key: "resource_action"}, {flag: "reason", key: "lock_reason"}},
				func(c *cli.Ctx, body M) error {
					body["resource_id"], body["resource_type"] = c.Arg("resource"), c.Arg("resource_type")
					return nil
				})},
		cli.Cmd{Name: "share lock list", Help: "List resource locks", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("resource", "Filter by resource ID"), cli.Str("resource-type", "Filter by resource type"),
				cli.Str("resource-action", "Filter by locked action"), cli.Str("user", "Filter by user ID"),
				cli.Str("project", "Filter by project (name or ID, admin)"), cli.Str("lock-context", "Filter by lock context"),
				cli.Str("since", "Created after this date"), cli.Str("before", "Created before this date"), allFlag}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"resource": "resource_id", "resource-type": "resource_type", "resource-action": "resource_action",
					"user": "user_id", "lock-context": "lock_context", "since": "created_since", "before": "created_before"}.values(c)
				if c.Bool("all-projects") {
					q.Del("all_tenants")
					q.Set("all_projects", "true")
				}
				if c.Has("project") {
					id, err := c.ProjectID(c.Str("project"), "")
					if err != nil {
						return err
					}
					q.Set("project_id", id)
					q.Set("all_projects", "true")
				}
				return list(c, "/resource-locks", "resource_locks", q, cols("id", "resource_id", "resource_type", "resource_action", "lock_context", "lock_reason"), nil)
			}},
		cli.Cmd{Name: "share lock show", Help: "Show a resource lock", Out: cli.OutShow, Args: arg("lock", "ID of the lock"), Run: showCmd(resLock, "lock")},
		cli.Cmd{Name: "share lock set", Help: "Set resource lock properties", Args: arg("lock", "ID of the lock"),
			Flags: []cli.Flag{cli.Str("resource-action", "Action to lock").OneOf("delete", "show"), cli.Str("reason", "Reason of the lock")},
			Run:   setCmd(resLock, "lock", []field{{flag: "resource-action", key: "resource_action"}, {flag: "reason", key: "lock_reason"}}, false)},
		cli.Cmd{Name: "share lock unset", Help: "Unset resource lock properties", Args: arg("lock", "ID of the lock"),
			Flags: []cli.Flag{cli.Bool("reason", "Clear the reason of the lock")},
			Run: func(c *cli.Ctx) error {
				if !c.Bool("reason") {
					return nil
				}
				return update(c, resLock, c.Arg("lock"), M{"lock_reason": nil})
			}},
		cli.Cmd{Name: "share lock delete", Help: "Delete resource locks", Args: many("lock", "IDs of the locks"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resLock, c.Args("lock")) }},

		cli.Cmd{Name: "share transfer create", Help: "Offer a share to another project", Out: cli.OutShow, Args: shareArg("The share"),
			Flags: []cli.Flag{cli.Str("name", "Name of the transfer")},
			Run: createCmd(resTransfer, []field{{flag: "name", key: "name"}}, func(c *cli.Ctx, body M) error {
				id, err := shareID(c)
				body["share_id"] = id
				return err
			})},
		cli.Cmd{Name: "share transfer list", Help: "List share transfers", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("name", "Filter by name"), cli.Str("resource-type", "Filter by resource type"),
				cli.Str("resource", "Filter by resource ID"), cli.Str("source-project", "Filter by source project ID"), allFlag, longFlag}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "resource-type": "resource_type", "resource": "resource_id", "source-project": "source_project_id"}.values(c)
				return list(c, "/share-transfers/detail", "transfers", q, cols("id", "name", "resource_type", "resource_id"),
					cols("id", "name", "resource_type", "resource_id", "source_project_id", "destination_project_id", "accepted", "expires_at", "created_at"))
			}},
		cli.Cmd{Name: "share transfer show", Help: "Show a share transfer", Out: cli.OutShow, Args: arg("transfer", "The transfer (name or ID)"),
			Run: showCmd(resTransfer, "transfer")},
		cli.Cmd{Name: "share transfer delete", Help: "Cancel share transfers", Args: many("transfer", "Transfers to cancel (name or ID)"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resTransfer, c.Args("transfer")) }},
		cli.Cmd{Name: "share transfer accept", Help: "Accept a share transfer",
			Args:  []cli.Arg{cli.Pos("transfer", "ID of the transfer"), cli.Pos("auth_key", "Authentication key of the transfer")},
			Flags: []cli.Flag{cli.Bool("clear-rules", "Remove the access rules of the share")},
			Run: func(c *cli.Ctx) error {
				_, err := c.Post(svc, resTransfer.Path+"/"+esc(c.Arg("transfer"))+"/accept",
					M{"accept": M{"auth_key": c.Arg("auth_key"), "clear_access_rules": c.Bool("clear-rules")}})
				return err
			}},

		cli.Cmd{Name: "share backup create", Help: "Create a share backup", Out: cli.OutShow, Args: shareArg("The share to back up"),
			Flags: join(nameDescFlags("backup"), []cli.Flag{cli.KV("backup-option", "Back end backup option (repeatable)"), waitFlag}),
			Run: createCmd(resBackup, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"},
				{flag: "backup-option", key: "backup_options", kind: kKV}}, func(c *cli.Ctx, body M) error {
				id, err := shareID(c)
				body["share_id"] = id
				return err
			})},
		cli.Cmd{Name: "share backup list", Help: "List share backups", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("share", "Filter by share (name or ID)"), cli.Str("name", "Filter by name"),
				cli.Str("description", "Filter by description"), cli.Str("status", "Filter by status").OneOf(backupStatus...),
				cli.Str("host", "Filter by host (admin)"), cli.Str("availability-zone", "Filter by availability zone"), allFlag, longFlag}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "description": "description", "status": "status", "host": "host",
					"availability-zone": "availability_zone"}.values(c)
				if err := refQuery(c, q, "share", "share_id", resShare); err != nil {
					return err
				}
				return list(c, "/share-backups/detail", "share_backups", q, cols("id", "name", "share_id", "status", "size"),
					cols("id", "name", "description", "share_id", "status", "size", "backup_type", "availability_zone", "progress", "restore_progress", "created_at"))
			}},
		cli.Cmd{Name: "share backup show", Help: "Show share backup details", Out: cli.OutShow, Args: arg("backup", "The backup (name or ID)"),
			Run: showCmd(resBackup, "backup")},
		cli.Cmd{Name: "share backup set", Help: "Set share backup properties", Args: arg("backup", "The backup (name or ID)"),
			Flags: append(nameDescFlags("backup"), statusFlag("backup", backupStatus...)),
			Run:   setCmd(resBackup, "backup", nameDesc, false)},
		cli.Cmd{Name: "share backup unset", Help: "Unset share backup properties", Args: arg("backup", "The backup (name or ID)"),
			Flags: unsetFlags(nameDesc), Run: unsetCmd(resBackup, "backup", nameDesc, false)},
		cli.Cmd{Name: "share backup delete", Help: "Delete share backups", Args: many("backup", "Backups to delete (name or ID)"),
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resBackup, "backup")},
		cli.Cmd{Name: "share backup restore", Help: "Restore a share backup to its share", Args: arg("backup", "The backup (name or ID)"),
			Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				b, err := c.Find(resBackup, c.Arg("backup"))
				if err != nil {
					return err
				}
				id := cli.S(b["id"])
				if _, err := action(c, resBackup, id, "restore", nil); err != nil || !c.Bool("wait") {
					return err
				}
				_, err = waitStatus(c, resBackup, id, "status", "available")
				return err
			}},
	)
}
