package volume

import (
	"net/url"
	"sort"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	connFlags := []cli.Flag{
		cli.Str("initiator", "IQN of the initiator attaching to"),
		cli.Str("ip", "IP of the system attaching to"),
		cli.Str("host", "Name of the host attaching to"),
		cli.Str("platform", "Platform type"),
		cli.Str("os-type", "OS type"),
		cli.Bool("multipath", "Use multipath"),
		cli.Bool("no-multipath", "Do not use multipath (default)"),
		cli.Str("mountpoint", "Mountpoint the volume will be attached at"),
	}
	att := []cli.Arg{cli.Pos("attachment", "Volume attachment (ID)")}
	logFlags := func(verb string) []cli.Flag {
		return []cli.Flag{
			cli.Str("host", verb+" the log level of this host (name only)"),
			cli.Str("service", verb+" the log level of this service binary").OneOf("*", "cinder-api", "cinder-volume", "cinder-scheduler", "cinder-backup"),
			cli.Str("log-prefix", "Prefix of the logger, e.g. sqlalchemy"),
		}
	}
	upDisabled := []cli.Flag{
		cli.Bool("up", "Filter by up services"),
		cli.Bool("down", "Filter by down services"),
		cli.Bool("disabled", "Filter by disabled services"),
		cli.Bool("enabled", "Filter by enabled services"),
	}
	upDisabledExcl := [][]string{{"up", "down"}, {"disabled", "enabled"}}
	tr := []cli.Arg{cli.Pos("transfer-request", "Volume transfer request (name or ID)")}

	cli.Register("volume",
		cli.Cmd{
			Name: "volume attachment create", Help: "Create a volume attachment", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("volume", "Volume (name or ID)"), cli.Pos("server", "Server (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Bool("connect", "Make an active connection using the connector options"),
				cli.Bool("no-connect", "Do not make an active connection (default)"),
				cli.Str("mode", "Attach mode: rw, ro or null (microversion 3.54)"),
			}, connFlags),
			Excl: [][]string{{"connect", "no-connect"}, {"multipath", "no-multipath"}},
			Run:  needMV("3.27", "volume attachment create", attachmentCreate),
		},
		cli.Cmd{Name: "volume attachment delete", Help: "Delete volume attachments", Args: []cli.Arg{cli.PosMany("attachment", "Volume attachment (ID)")},
			Run: needMV("3.27", "volume attachment delete", func(c *cli.Ctx) error {
				return c.Each(c.Args("attachment"), "attachment", func(id string) error { return c.Delete(svc, "/attachments/"+url.PathEscape(id)) })
			})},
		cli.Cmd{
			Name: "volume attachment complete", Help: "Mark a volume attachment as completed", Args: att,
			Run: needMV("3.44", "volume attachment complete", func(c *cli.Ctx) error {
				return action(c, "/attachments", c.Arg("attachment"), M{"os-complete": nil})
			}),
		},
		cli.Cmd{
			Name: "volume attachment list", Help: "List volume attachments", Out: cli.OutList,
			Flags: join(projectFlags, []cli.Flag{
				cli.Bool("all-projects", "Include all projects (admin only)"),
				cli.Str("volume-id", "Filter by volume (ID)"),
				cli.Str("status", "Filter by status"),
			}, pageFlags),
			Run: needMV("3.27", "volume attachment list", func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				if err := projectQuery(c, q); err != nil {
					return err
				}
				setQuery(c, q, "volume-id", "volume_id")
				setQuery(c, q, "status", "status")
				items, err := list(c, "/attachments", "attachments", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Volume ID", "volume_id", "Server ID", "instance", "Status", "status"))
			}),
		},
		cli.Cmd{
			Name: "volume attachment set", Help: "Update a volume attachment", Out: cli.OutShow,
			Args: att, Flags: connFlags,
			Excl: [][]string{{"multipath", "no-multipath"}},
			Run: needMV("3.27", "volume attachment set", func(c *cli.Ctx) error {
				m, err := c.Put(svc, "/attachments/"+url.PathEscape(c.Arg("attachment")), M{"attachment": M{"connector": connector(c)}})
				if err != nil {
					return err
				}
				return printKey(c, m, "attachment")
			}),
		},
		cli.Cmd{
			Name: "volume attachment show", Help: "Show volume attachment details", Out: cli.OutShow, Args: att,
			Run: needMV("3.27", "volume attachment show", func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/attachments/"+url.PathEscape(c.Arg("attachment")), nil)
				if err != nil {
					return err
				}
				return printKey(c, m, "attachment")
			}),
		},

		cli.Cmd{
			Name: "volume transfer request accept", Help: "Accept a volume transfer request", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("transfer-request", "Volume transfer request (ID)")},
			Flags: []cli.Flag{cli.Str("auth-key", "Authentication key of the transfer request").Req()},
			Run: func(c *cli.Ctx) error {
				m, err := c.Post(svc, transferRes(c).Path+"/"+url.PathEscape(c.Arg("transfer-request"))+"/accept", M{"accept": M{"auth_key": c.Str("auth-key")}})
				if err != nil {
					return err
				}
				return printKey(c, m, "transfer")
			},
		},
		cli.Cmd{
			Name: "volume transfer request create", Help: "Create a volume transfer request", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("volume", "Volume to transfer (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "Transfer request name"),
				cli.Bool("snapshots", "Transfer the volume with its snapshots (default) (microversion 3.55)"),
				cli.Bool("no-snapshots", "Transfer the volume without its snapshots (microversion 3.55)"),
			},
			Excl: [][]string{{"snapshots", "no-snapshots"}},
			Run: func(c *cli.Ctx) error {
				vid, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				t := M{"volume_id": vid}
				setStr(c, t, "name", "name")
				if c.Bool("snapshots") || c.Bool("no-snapshots") {
					if err := c.RequireMV(svc, "3.55", "--snapshots and --no-snapshots"); err != nil {
						return err
					}
					t["no_snapshots"] = c.Bool("no-snapshots")
				}
				m, err := c.Post(svc, transferRes(c).Path, M{"transfer": t})
				if err != nil {
					return err
				}
				return printKey(c, m, "transfer")
			},
		},
		cli.Cmd{Name: "volume transfer request delete", Help: "Delete volume transfer requests",
			Args: []cli.Arg{cli.PosMany("transfer-request", "Volume transfer request (name or ID)")},
			Run:  func(c *cli.Ctx) error { return c.DeleteAll(transferRes(c), c.Args("transfer-request")) }},
		cli.Cmd{
			Name: "volume transfer request list", Help: "List volume transfer requests", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("all-projects", "Include all projects (admin only)")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				allProjects(c, q)
				items, err := c.GetAll(svc, transferRes(c).Path, "transfers", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Volume", "volume_id"))
			},
		},
		cli.Cmd{Name: "volume transfer request show", Help: "Show volume transfer request details", Out: cli.OutShow, Args: tr,
			Run: func(c *cli.Ctx) error { return show(transferRes(c), "transfer-request")(c) }},

		cli.Cmd{
			Name: "volume service list", Help: "List volume services", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("host", "Filter by host (name only)"),
				cli.Str("service", "Filter by service binary (name only)"),
				cli.Bool("long", "List more fields"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "host", "host")
				setQuery(c, q, "service", "binary")
				items, err := c.GetAll(svc, "/os-services", "services", q)
				if err != nil {
					return err
				}
				cols := cli.Cols("Binary", "binary", "Host", "host", "Zone", "zone", "Status", "status", "State", "state", "Updated At", "updated_at")
				if c.MVAtLeast(svc, "3.7") {
					cols = append(cols, cli.Col{Title: "Cluster", Key: "cluster"})
				}
				if c.MVAtLeast(svc, "3.49") {
					cols = append(cols, cli.Col{Title: "Backend State", Key: "backend_state"})
				}
				if c.Bool("long") {
					cols = append(cols, cli.Col{Title: "Disabled Reason", Key: "disabled_reason"})
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "volume service set", Help: "Set volume service properties",
			Args: []cli.Arg{cli.Pos("host", "Host name"), cli.Pos("service", "Service binary name")},
			Flags: []cli.Flag{
				cli.Bool("enable", "Enable the service"),
				cli.Bool("disable", "Disable the service"),
				cli.Str("disable-reason", "Reason for disabling the service (with --disable)"),
			},
			Excl: [][]string{{"enable", "disable"}},
			Run: func(c *cli.Ctx) error {
				if c.Has("disable-reason") && !c.Bool("disable") {
					return cli.Errorf("--disable-reason requires --disable")
				}
				body := M{"host": c.Arg("host"), "binary": c.Arg("service")}
				op := ""
				switch {
				case c.Bool("enable"):
					op = "enable"
				case c.Has("disable-reason"):
					op, body["disabled_reason"] = "disable-log-reason", c.Str("disable-reason")
				case c.Bool("disable"):
					op = "disable"
				default:
					return nil
				}
				_, err := c.Put(svc, "/os-services/"+op, body)
				return err
			},
		},
		cli.Cmd{
			Name: "volume host set", Help: "Freeze or thaw a volume host",
			Args: []cli.Arg{cli.Pos("host", "Volume host name")},
			Flags: []cli.Flag{
				cli.Bool("disable", "Freeze and disable the host"),
				cli.Bool("enable", "Thaw and enable the host"),
			},
			Excl: [][]string{{"disable", "enable"}},
			Run: func(c *cli.Ctx) error {
				op := ""
				switch {
				case c.Bool("enable"):
					op = "thaw"
				case c.Bool("disable"):
					op = "freeze"
				default:
					return nil
				}
				_, err := c.Put(svc, "/os-services/"+op, M{"host": c.Arg("host")})
				return err
			},
		},
		cli.Cmd{
			Name: "volume backend capability show", Help: "Show the capabilities of a volume backend", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("host", "Backend host (host@backend-name)")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/capabilities/"+url.PathEscape(c.Arg("host")), nil)
				if err != nil {
					return err
				}
				props := cli.Sub(m, "properties")
				var rows []M
				for _, k := range sortedKeys(props) {
					p, _ := props[k].(M)
					rows = append(rows, M{"key": k, "title": p["title"], "type": p["type"], "description": p["description"]})
				}
				return c.PrintList(rows, cli.Cols("Title", "title", "Key", "key", "Type", "type", "Description", "description"))
			},
		},
		cli.Cmd{
			Name: "volume backend pool list", Help: "List volume backend pools", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("long", "Show the pool capabilities")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				cols := cli.Cols("Name", "name")
				if c.Bool("long") {
					q.Set("detail", "true")
					cols = append(cols, cli.Col{Title: "Capabilities", Key: "capabilities"})
				}
				items, err := c.GetAll(svc, "/scheduler-stats/get_pools", "pools", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},

		cli.Cmd{
			Name: "volume message delete", Help: "Delete volume failure messages",
			Args: []cli.Arg{cli.PosMany("message", "Message (ID)")},
			Run: needMV("3.3", "volume message delete", func(c *cli.Ctx) error {
				return c.Each(c.Args("message"), "message", func(id string) error { return c.Delete(svc, "/messages/"+url.PathEscape(id)) })
			}),
		},
		cli.Cmd{
			Name: "volume message list", Help: "List volume failure messages", Out: cli.OutList,
			Flags: join(projectFlags, pageFlags),
			Run: needMV("3.3", "volume message list", func(c *cli.Ctx) error {
				q := url.Values{}
				if err := projectQuery(c, q); err != nil {
					return err
				}
				items, err := list(c, "/messages", "messages", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Event ID", "event_id", "Resource Type", "resource_type",
					"Resource UUID", "resource_uuid", "Message Level", "message_level", "User Message", "user_message",
					"Request ID", "request_id", "Created At", "created_at", "Guaranteed Until", "guaranteed_until"))
			}),
		},
		cli.Cmd{
			Name: "volume message show", Help: "Show a volume failure message", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("message", "Message (ID)")},
			Run: needMV("3.3", "volume message show", func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/messages/"+url.PathEscape(c.Arg("message")), nil)
				if err != nil {
					return err
				}
				return printKey(c, m, "message")
			}),
		},

		cli.Cmd{
			Name: "block storage cluster list", Help: "List block storage clusters", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("cluster", "Filter by cluster name"),
				cli.Str("binary", "Filter by binary"),
				cli.Int("num-hosts", "Filter by number of hosts"),
				cli.Int("num-down-hosts", "Filter by number of down hosts"),
				cli.Bool("long", "List more fields"),
			}, upDisabled),
			Excl: upDisabledExcl,
			Run: needMV("3.7", "block storage cluster list", func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "cluster", "name")
				setQuery(c, q, "binary", "binary")
				setQuery(c, q, "num-hosts", "num_hosts")
				setQuery(c, q, "num-down-hosts", "num_down_hosts")
				boolQuery(c, q, "up", "down", "is_up")
				boolQuery(c, q, "disabled", "enabled", "disabled")
				path := "/clusters"
				cols := cli.Cols("Name", "name", "Binary", "binary", "State", "state", "Status", "status")
				if c.Bool("long") {
					path += "/detail"
					cols = append(cols, cli.Cols("Num Hosts", "num_hosts", "Num Down Hosts", "num_down_hosts", "Last Heartbeat", "last_heartbeat",
						"Disabled Reason", "disabled_reason", "Created At", "created_at", "Updated At", "updated_at")...)
				}
				items, err := c.GetAll(svc, path, "clusters", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			}),
		},
		cli.Cmd{
			Name: "block storage cluster set", Help: "Enable or disable a block storage cluster",
			Args: []cli.Arg{cli.Pos("cluster", "Cluster name")},
			Flags: []cli.Flag{
				cli.Str("binary", "Cluster binary").Def("cinder-volume"),
				cli.Bool("enable", "Enable the cluster"),
				cli.Bool("disable", "Disable the cluster"),
				cli.Str("disable-reason", "Reason for disabling the cluster (with --disable)"),
			},
			Excl: [][]string{{"enable", "disable"}},
			Run: needMV("3.7", "block storage cluster set", func(c *cli.Ctx) error {
				if c.Has("disable-reason") && !c.Bool("disable") {
					return cli.Errorf("--disable-reason requires --disable")
				}
				op := "enable"
				body := M{"name": c.Arg("cluster"), "binary": c.Str("binary")}
				if c.Bool("disable") {
					op = "disable"
					setStr(c, body, "disable-reason", "disabled_reason")
				} else if !c.Bool("enable") {
					return nil
				}
				_, err := c.Put(svc, "/clusters/"+op, body)
				return err
			}),
		},
		cli.Cmd{
			Name: "block storage cluster show", Help: "Show block storage cluster details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("cluster", "Cluster name")},
			Flags: []cli.Flag{cli.Str("binary", "Cluster binary")},
			Run: needMV("3.7", "block storage cluster show", func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "binary", "binary")
				m, err := c.Get(svc, "/clusters/"+url.PathEscape(c.Arg("cluster")), q)
				if err != nil {
					return err
				}
				return printKey(c, m, "cluster")
			}),
		},
		cli.Cmd{
			Name: "block storage log level list", Help: "List the log levels of block storage services", Out: cli.OutList,
			Flags: logFlags("List"),
			Run: needMV("3.32", "block storage log level list", func(c *cli.Ctx) error {
				m, err := c.Put(svc, "/os-services/get-log", logBody(c))
				if err != nil {
					return err
				}
				var rows []M
				for _, e := range cli.Maps(m["log_levels"]) {
					lv := cli.Sub(e, "levels")
					for _, k := range sortedKeys(lv) {
						rows = append(rows, M{"binary": e["binary"], "host": e["host"], "prefix": k, "level": lv[k]})
					}
				}
				return c.PrintList(rows, cli.Cols("Binary", "binary", "Host", "host", "Prefix", "prefix", "Level", "level"))
			}),
		},
		cli.Cmd{
			Name: "block storage log level set", Help: "Set the log level of block storage services",
			Args:  []cli.Arg{cli.Pos("level", "Log level: INFO, WARNING, ERROR or DEBUG")},
			Flags: logFlags("Set"),
			Run: needMV("3.32", "block storage log level set", func(c *cli.Ctx) error {
				b := logBody(c)
				b["level"] = c.Arg("level")
				_, err := c.Put(svc, "/os-services/set-log", b)
				return err
			}),
		},
		cli.Cmd{
			Name: "block storage resource filter list", Help: "List block storage resource filters", Out: cli.OutList,
			Run: needMV("3.33", "block storage resource filter list", func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/resource_filters", "resource_filters", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Resource", "resource", "Filters", "filters"))
			}),
		},
		cli.Cmd{
			Name: "block storage resource filter show", Help: "Show the filters of a block storage resource type", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("resource", "Resource type, e.g. volume")},
			Run: needMV("3.33", "block storage resource filter show", func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/resource_filters", "resource_filters", url.Values{"resource": {c.Arg("resource")}})
				if err != nil {
					return err
				}
				if len(items) == 0 {
					return &cli.NotFoundError{What: "resource filter", Ref: c.Arg("resource")}
				}
				return printObj(c, items[0])
			}),
		},
		manageable("volume", "volumes"),
		manageable("snapshot", "snapshots"),
		cli.Cmd{
			Name: "block storage cleanup", Help: "Clean up block storage resources of failed services", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("cluster", "Cluster to clean up"),
				cli.Str("host", "Host to clean up (name only)"),
				cli.Str("binary", "Service binary"),
				cli.Str("resource-id", "Resource to clean up (UUID)"),
				cli.Str("resource-type", "Resource type to clean up").OneOf("Volume", "Snapshot"),
				cli.Int("service-id", "Service ID (database ID, not UUID)"),
			}, upDisabled),
			Excl: upDisabledExcl,
			Run: needMV("3.24", "block storage cleanup", func(c *cli.Ctx) error {
				b := M{}
				setStr(c, b, "cluster", "cluster_name")
				setStr(c, b, "host", "host")
				setStr(c, b, "binary", "binary")
				setStr(c, b, "resource-id", "resource_id")
				setStr(c, b, "resource-type", "resource_type")
				if c.Has("service-id") {
					b["service_id"] = c.Int("service-id")
				}
				setBool(c, b, "up", "down", "is_up")
				setBool(c, b, "disabled", "enabled", "disabled")
				m, err := c.Post(svc, "/workers/cleanup", b)
				if err != nil {
					return err
				}
				var rows []M
				for key, st := range map[string]string{"cleaning": "Cleaning", "unavailable": "Unavailable"} {
					for _, s := range cli.Maps(m[key]) {
						s["status"] = st
						rows = append(rows, s)
					}
				}
				return c.PrintList(rows, cli.Cols("ID", "id", "Cluster Name", "cluster_name", "Host", "host", "Binary", "binary", "Status", "status"))
			}),
		},
	)
}

func manageable(kind, plural string) cli.Cmd {
	return cli.Cmd{
		Name: "block storage " + kind + " manageable list", Help: "List manageable " + plural, Out: cli.OutList,
		Args: []cli.Arg{cli.PosOpt("host", "Host of the "+plural+" (host@backend-name#pool)")},
		Flags: []cli.Flag{
			cli.Str("cluster", "Cluster of the "+plural+" (cluster@backend-name#pool) (microversion 3.17)"),
			cli.Bool("long", "List more fields"),
			cli.Str("marker", "Start listing after this reference"),
			cli.Int("limit", "Maximum number of entries to return"),
			cli.Int("offset", "Number of entries to skip after the marker"),
			cli.Str("sort", "Sort keys and directions: <key>[:<asc|desc>][,...]"),
		},
		Run: needMV("3.8", "block storage "+kind+" manageable list", func(c *cli.Ctx) error {
			if (c.Arg("host") == "") == !c.Has("cluster") {
				return cli.Errorf("one of <host> or --cluster is required")
			}
			q := url.Values{}
			if h := c.Arg("host"); h != "" {
				q.Set("host", h)
			}
			if c.Has("cluster") {
				if err := c.RequireMV(svc, "3.17", "--cluster"); err != nil {
					return err
				}
				q.Set("cluster", c.Str("cluster"))
			}
			for _, k := range []string{"marker", "limit", "offset", "sort"} {
				setQuery(c, q, k, k)
			}
			path := "/manageable_" + plural
			cols := cli.Cols("reference", "reference", "size", "size", "safe_to_manage", "safe_to_manage")
			if kind == "snapshot" {
				cols = append(cols, cli.Col{Title: "source_reference", Key: "source_reference"})
			}
			if c.Bool("long") {
				path += "/detail"
				cols = append(cols, cli.Cols("reason_not_safe", "reason_not_safe", "cinder_id", "cinder_id", "extra_info", "extra_info")...)
			}
			items, err := c.GetPage(svc, path, "manageable-"+plural, q)
			if err != nil {
				return err
			}
			return c.PrintList(items, cols)
		}),
	}
}

func connector(c *cli.Ctx) M {
	conn := M{"multipath": c.Bool("multipath")}
	for _, f := range []string{"initiator", "ip", "host", "platform", "mountpoint"} {
		setStr(c, conn, f, f)
	}
	setStr(c, conn, "os-type", "os_type")
	return conn
}

func attachmentCreate(c *cli.Ctx) error {
	conn := M{}
	if c.Bool("connect") {
		conn = connector(c)
	} else {
		for _, f := range []string{"initiator", "ip", "host", "platform", "os-type", "multipath", "mountpoint"} {
			if c.Has(f) {
				return cli.Errorf("--%s requires --connect", f)
			}
		}
	}
	vid, err := c.FindID(resVolume, c.Arg("volume"))
	if err != nil {
		return err
	}
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	a := M{"volume_uuid": vid, "instance_uuid": sid, "connector": conn}
	if c.Has("mode") {
		if err := c.RequireMV(svc, "3.54", "--mode"); err != nil {
			return err
		}
		a["mode"] = c.Str("mode")
	}
	m, err := c.Post(svc, "/attachments", M{"attachment": a})
	if err != nil {
		return err
	}
	return printKey(c, m, "attachment")
}

func logBody(c *cli.Ctx) M {
	b := M{}
	setStr(c, b, "service", "binary")
	setStr(c, b, "host", "server")
	setStr(c, b, "log-prefix", "prefix")
	return b
}

func sortedKeys(m M) []string {
	k := keys(m)
	sort.Strings(k)
	return k
}
