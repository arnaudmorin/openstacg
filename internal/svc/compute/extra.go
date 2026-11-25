package compute

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	sgArg := []cli.Arg{cli.Pos("server-group", "Server group (name or ID)")}
	srvArg := cli.Pos("server", "Server (name or ID)")
	migArgs := []cli.Arg{srvArg, cli.Pos("migration", "Migration (ID or UUID)")}
	volSet := cli.Cmd{
		Help: "Update a volume attachment (microversion 2.85)",
		Args: []cli.Arg{srvArg, cli.Pos("volume", "Volume (name or ID)")},
		Flags: []cli.Flag{
			cli.Bool("delete-on-termination", "Delete the volume when the server is destroyed"),
			cli.Bool("preserve-on-termination", "Preserve the volume when the server is destroyed"),
		},
		Excl: [][]string{{"delete-on-termination", "preserve-on-termination"}},
		Run:  volSetRun,
	}
	volUpdate := volSet
	volSet.Name, volUpdate.Name, volUpdate.Help = "server volume set", "server volume update", "Deprecated alias of 'server volume set'"
	usageRange := []cli.Flag{
		cli.Str("start", "Start date, e.g. 2012-01-20 (default: 4 weeks ago)"),
		cli.Str("end", "End date, e.g. 2012-01-20 (default: tomorrow)"),
	}
	cli.Register("compute",
		cli.Cmd{
			Name: "server group create", Help: "Create a server group", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New server group name")},
			Flags: []cli.Flag{
				cli.Str("policy", "Scheduling policy (soft-* need microversion 2.15)").Def("affinity").
					OneOf("affinity", "anti-affinity", "soft-affinity", "soft-anti-affinity"),
				cli.KV("rule", "Policy rule, e.g. max_server_per_host=2 (microversion 2.64)"),
			},
			Run: sgCreate,
		},
		cli.Cmd{Name: "server group delete", Help: "Delete server groups", Args: []cli.Arg{cli.PosMany("server-group", "Server group (name or ID)")},
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resSrvGroup, c.Args("server-group")) }},
		cli.Cmd{
			Name: "server group list", Help: "List server groups", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("all-projects", "List server groups of all projects (admin only)"),
				cli.Bool("long", "List more fields"),
				cli.Int("limit", "Maximum number of server groups to return"),
				cli.Int("offset", "Index of the first server group to return"),
			},
			Run: sgList,
		},
		cli.Cmd{Name: "server group show", Help: "Show server group details", Out: cli.OutShow, Args: sgArg, Run: func(c *cli.Ctx) error {
			o, err := c.Find(resSrvGroup, c.Arg("server-group"))
			if err != nil {
				return err
			}
			return c.PrintObj(o)
		}},

		cli.Cmd{
			Name: "server event list", Help: "List the actions of a server", Out: cli.OutList,
			Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Str("changes-since", "Only actions changed at or after this ISO 8601 time (microversion 2.58)"),
				cli.Str("changes-before", "Only actions changed at or before this ISO 8601 time (microversion 2.66)"),
				cli.Int("limit", "Maximum number of actions to return (microversion 2.58)"),
				cli.Str("marker", "Last request ID of the previous page (microversion 2.58)"),
			},
			Run: evtList,
		},
		cli.Cmd{
			Name: "server event show", Help: "Show a server action and its events", Out: cli.OutShow,
			Args: []cli.Arg{srvArg, cli.Pos("request-id", "Request ID of the action")},
			Run: func(c *cli.Ctx) error {
				sid, err := c.FindID(resServer, c.Arg("server"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+sid+"/os-instance-actions/"+url.PathEscape(c.Arg("request-id")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "instanceAction"))
			},
		},

		cli.Cmd{
			Name: "server migration list", Help: "List migrations", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("server", "Filter by server (name or ID)"),
				cli.Str("host", "Filter by source or destination host"),
				cli.Str("status", "Filter by status"),
				cli.Str("type", "Filter by type").OneOf("evacuation", "live-migration", "cold-migration", "resize"),
				cli.Int("limit", "Maximum number of migrations to return (microversion 2.59)"),
				cli.Str("marker", "Last migration UUID of the previous page (microversion 2.59)"),
				cli.Str("changes-since", "Only migrations changed at or after this ISO 8601 time (microversion 2.59)"),
				cli.Str("changes-before", "Only migrations changed at or before this ISO 8601 time (microversion 2.66)"),
				cli.Str("project", "Filter by project (name or ID, microversion 2.80)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("user", "Filter by user (name or ID, microversion 2.80)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
			},
			Run: migList,
		},
		cli.Cmd{Name: "server migration show", Help: "Show an in-progress live migration (microversion 2.24)", Out: cli.OutShow, Args: migArgs, Run: migShow},
		cli.Cmd{Name: "server migration abort", Help: "Abort an in-progress live migration (microversion 2.24)", Args: migArgs, Run: func(c *cli.Ctx) error {
			sid, mid, err := migIDs(c, "2.24")
			if err != nil {
				return err
			}
			return c.Delete(svc, "/servers/"+sid+"/migrations/"+mid)
		}},
		cli.Cmd{Name: "server migration force complete", Help: "Force an in-progress live migration to complete (microversion 2.22)", Args: migArgs, Run: func(c *cli.Ctx) error {
			sid, mid, err := migIDs(c, "2.22")
			if err != nil {
				return err
			}
			_, err = c.Post(svc, "/servers/"+sid+"/migrations/"+mid+"/action", M{"force_complete": nil})
			return err
		}},

		cli.Cmd{Name: "server volume list", Help: "List the volumes attached to a server", Out: cli.OutList, Args: []cli.Arg{srvArg}, Run: volList},
		volSet, volUpdate,

		cli.Cmd{Name: "usage list", Help: "List resource usage per project", Out: cli.OutList, Flags: usageRange, Run: usgList},
		cli.Cmd{
			Name: "usage show", Help: "Show resource usage of a project", Out: cli.OutShow,
			Flags: append([]cli.Flag{
				cli.Str("project", "Project (name or ID, default: current project)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
			}, usageRange...),
			Run: usgShow,
		},
	)
}

func sgCreate(c *cli.Ctx) error {
	p := c.Str("policy")
	if p == "soft-affinity" || p == "soft-anti-affinity" {
		if err := c.RequireMV(svc, "2.15", "policy "+p); err != nil {
			return err
		}
	}
	if err := xtraMV(c, "2.64", "rule"); err != nil {
		return err
	}
	body := M{"name": c.Arg("name")}
	if c.MVAtLeast(svc, "2.64") {
		body["policy"] = p
		if r := c.KV("rule"); r != nil {
			rules := M{}
			for k, v := range r {
				if n, err := strconv.Atoi(v); err == nil {
					rules[k] = n
				} else {
					rules[k] = v
				}
			}
			body["rules"] = rules
		}
	} else {
		body["policies"] = []string{p}
	}
	m, err := c.Post(svc, "/os-server-groups", M{"server_group": body})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, "server_group"))
}

func sgList(c *cli.Ctx) error {
	q := url.Values{}
	if c.Bool("all-projects") {
		q.Set("all_projects", "true")
	}
	for _, k := range []string{"limit", "offset"} {
		if c.Has(k) {
			q.Set(k, c.Str(k))
		}
	}
	items, err := c.GetAll(svc, "/os-server-groups", "server_groups", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Name", "name", "Policies", "policies")
	if c.MVAtLeast(svc, "2.64") {
		cols[2] = cli.Col{Title: "Policy", Key: "policy"}
	}
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Members", "members", "Project Id", "project_id", "User Id", "user_id")...)
	}
	return c.PrintList(items, cols)
}

func xtraQuery(c *cli.Ctx, q url.Values, flags ...string) {
	for _, f := range flags {
		if c.Has(f) {
			q.Set(f, c.Str(f))
		}
	}
}

func evtList(c *cli.Ctx) error {
	if err := xtraMV(c, "2.58", "limit", "marker", "changes-since"); err != nil {
		return err
	}
	if err := xtraMV(c, "2.66", "changes-before"); err != nil {
		return err
	}
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	q := url.Values{}
	xtraQuery(c, q, "limit", "marker", "changes-since", "changes-before")
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	items, err := get(svc, "/servers/"+sid+"/os-instance-actions", "instanceActions", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("Request ID", "request_id", "Server ID", "instance_uuid", "Action", "action", "Start Time", "start_time")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Message", "message", "Project ID", "project_id", "User ID", "user_id")...)
	}
	return c.PrintList(items, cols)
}

func migList(c *cli.Ctx) error {
	if err := xtraMV(c, "2.59", "limit", "marker", "changes-since"); err != nil {
		return err
	}
	if err := xtraMV(c, "2.66", "changes-before"); err != nil {
		return err
	}
	if err := xtraMV(c, "2.80", "project", "user"); err != nil {
		return err
	}
	q := url.Values{}
	xtraQuery(c, q, "host", "status", "limit", "marker", "changes-since", "changes-before")
	if c.Has("server") {
		sid, err := c.FindID(resServer, c.Str("server"))
		if err != nil {
			return err
		}
		q.Set("instance_uuid", sid)
	}
	if t := c.Str("type"); t != "" {
		if t == "cold-migration" {
			t = "migration"
		}
		q.Set("migration_type", t)
	}
	if c.Has("project") {
		pid, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", pid)
	}
	if c.Has("user") {
		uid, err := c.UserID(c.Str("user"), c.Str("user-domain"))
		if err != nil {
			return err
		}
		q.Set("user_id", uid)
	}
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	items, err := get(svc, "/os-migrations", "migrations", q)
	if err != nil {
		return err
	}
	var cols []cli.Col
	if c.MVAtLeast(svc, "2.23") {
		cols = cli.Cols("Id", "id")
	}
	if c.MVAtLeast(svc, "2.59") {
		cols = append(cols, cli.Cols("UUID", "uuid")...)
	}
	cols = append(cols, cli.Cols("Source Node", "source_node", "Dest Node", "dest_node", "Source Compute", "source_compute",
		"Dest Compute", "dest_compute", "Dest Host", "dest_host", "Status", "status", "Server UUID", "instance_uuid",
		"Old Flavor", "old_instance_type_id", "New Flavor", "new_instance_type_id")...)
	if c.MVAtLeast(svc, "2.23") {
		cols = append(cols, cli.Cols("Type", "migration_type")...)
	}
	if c.Has("project") {
		cols = append(cols, cli.Cols("Project", "project_id")...)
	}
	if c.Has("user") {
		cols = append(cols, cli.Cols("User", "user_id")...)
	}
	cols = append(cols, cli.Cols("Created At", "created_at", "Updated At", "updated_at")...)
	return c.PrintList(items, cols)
}

func migLookup(c *cli.Ctx, mv string) (sid, mig string, byUUID bool, err error) {
	if err = c.RequireMV(svc, mv, c.Cmd.Name); err != nil {
		return
	}
	mig = c.Arg("migration")
	if _, e := strconv.ParseUint(mig, 10, 64); e != nil {
		if !cli.IsID(mig) {
			return "", "", false, cli.Errorf("<migration> must be an ID or a UUID")
		}
		if err = c.RequireMV(svc, "2.59", "migration UUID"); err != nil {
			return
		}
		byUUID = true
	}
	sid, err = c.FindID(resServer, c.Arg("server"))
	return
}

func migByUUID(c *cli.Ctx, sid, uuid string) (M, error) {
	items, err := c.GetAll(svc, "/servers/"+sid+"/migrations", "migrations", nil)
	if err != nil {
		return nil, err
	}
	for _, m := range items {
		if cli.S(m["uuid"]) == uuid {
			return m, nil
		}
	}
	return nil, cli.Errorf("no in-progress live migration %s for server %s", uuid, sid)
}

func migIDs(c *cli.Ctx, mv string) (string, string, error) {
	sid, mig, byUUID, err := migLookup(c, mv)
	if err != nil || !byUUID {
		return sid, mig, err
	}
	m, err := migByUUID(c, sid, mig)
	if err != nil {
		return "", "", err
	}
	return sid, cli.S(m["id"]), nil
}

func migShow(c *cli.Ctx) error {
	sid, mig, byUUID, err := migLookup(c, "2.24")
	if err != nil {
		return err
	}
	var o M
	if byUUID {
		o, err = migByUUID(c, sid, mig)
	} else {
		var m M
		m, err = c.Get(svc, "/servers/"+sid+"/migrations/"+mig, nil)
		o = cli.Sub(m, "migration")
	}
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func volList(c *cli.Ctx) error {
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	items, err := c.GetAll(svc, "/servers/"+sid+"/os-volume_attachments", "volumeAttachments", nil)
	if err != nil {
		return err
	}
	var cols []cli.Col
	if !c.MVAtLeast(svc, "2.89") {
		cols = cli.Cols("ID", "id")
	}
	cols = append(cols, cli.Cols("Device", "device", "Server ID", "serverId", "Volume ID", "volumeId")...)
	if c.MVAtLeast(svc, "2.70") {
		cols = append(cols, cli.Cols("Tag", "tag")...)
	}
	if c.MVAtLeast(svc, "2.79") {
		cols = append(cols, cli.Cols("Delete On Termination?", "delete_on_termination")...)
	}
	if c.MVAtLeast(svc, "2.89") {
		cols = append(cols, cli.Cols("Attachment ID", "attachment_id", "BlockDeviceMapping UUID", "bdm_uuid")...)
	}
	return c.PrintList(items, cols)
}

func volSetRun(c *cli.Ctx) error {
	if !c.Has("delete-on-termination") && !c.Has("preserve-on-termination") {
		return nil
	}
	if err := c.RequireMV(svc, "2.85", "--delete-on-termination/--preserve-on-termination"); err != nil {
		return err
	}
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	vid, err := c.FindID(resVolume, c.Arg("volume"))
	if err != nil {
		return err
	}
	_, err = c.Put(svc, "/servers/"+sid+"/os-volume_attachments/"+vid,
		M{"volumeAttachment": M{"volumeId": vid, "delete_on_termination": c.Bool("delete-on-termination")}})
	return err
}

func usgRange(c *cli.Ctx) (url.Values, string, error) {
	now := time.Now().UTC()
	t := [2]time.Time{now.AddDate(0, 0, -28), now.AddDate(0, 0, 1)}
	for i, f := range []string{"start", "end"} {
		if v := c.Str(f); v != "" {
			d, err := time.Parse(time.DateOnly, v)
			if err != nil {
				return nil, "", cli.Errorf("--%s: %q is not a YYYY-MM-DD date", f, v)
			}
			t[i] = d
		}
	}
	const iso = "2006-01-02T15:04:05.000000"
	q := url.Values{"start": {t[0].Format(iso)}, "end": {t[1].Format(iso)}}
	return q, fmt.Sprintf("Usage from %s to %s", t[0].Format(time.DateOnly), t[1].Format(time.DateOnly)), nil
}

func usgCols(names map[string]string) []cli.Col {
	hours := func(v any, _ M) any {
		f, _ := strconv.ParseFloat(cli.S(v), 64)
		return strconv.FormatFloat(f, 'f', 2, 64)
	}
	return []cli.Col{
		{Title: "Project", Key: "tenant_id", Fmt: func(v any, _ M) any {
			if n := names[cli.S(v)]; n != "" {
				return n
			}
			return v
		}},
		{Title: "Servers", Key: "server_usages", Fmt: func(v any, _ M) any { s, _ := v.([]any); return len(s) }},
		{Title: "RAM MB-Hours", Key: "total_memory_mb_usage", Fmt: hours},
		{Title: "CPU Hours", Key: "total_vcpus_usage", Fmt: hours},
		{Title: "Disk GB-Hours", Key: "total_local_gb_usage", Fmt: hours},
	}
}

func usgTable(c *cli.Ctx) bool { f := c.Str("format"); return f == "" || f == "table" }

func usgList(c *cli.Ctx) error {
	q, title, err := usgRange(c)
	if err != nil {
		return err
	}
	q.Set("detailed", "1")
	items, err := c.GetAll(svc, "/os-simple-tenant-usage", "tenant_usages", q)
	if err != nil {
		return err
	}
	names := map[string]string{}
	if len(items) > 0 {
		if ps, err := c.GetAll("identity", "/projects", "projects", nil); err == nil {
			for _, p := range ps {
				names[cli.S(p["id"])] = cli.S(p["name"])
			}
		}
		if usgTable(c) {
			fmt.Fprintln(c.Out, title+":")
		}
	}
	return c.PrintList(items, usgCols(names))
}

func usgShow(c *cli.Ctx) error {
	q, title, err := usgRange(c)
	if err != nil {
		return err
	}
	pid, err := c.ProjectFlag("project")
	if err != nil {
		return err
	}
	if pid == "" {
		s, err := c.Session()
		if err != nil {
			return err
		}
		pid = s.ProjectID()
	}
	m, err := c.Get(svc, "/os-simple-tenant-usage/"+url.PathEscape(pid), q)
	if err != nil {
		return err
	}
	o := cli.Sub(m, "tenant_usage")
	if o["tenant_id"] == nil {
		o["tenant_id"] = pid
	}
	if usgTable(c) {
		fmt.Fprintf(c.Out, "%s on project %s:\n", title, pid)
	}
	var kv []any
	for _, col := range usgCols(nil) {
		kv = append(kv, col.Title, col.Fmt(o[col.Key], o))
	}
	return c.PrintPairs(kv...)
}
