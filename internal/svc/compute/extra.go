package compute

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

var fServerGroup = app.Finder{Svc: svc, Path: "/os-server-groups", Key: "server_group", ListKey: "server_groups", Resource: "ServerGroup", NoNameFilter: true}

func init() {
	r := app.Register
	r("server group create", serverGroupCreate)
	r("server group delete", serverGroupDelete)
	r("server group list", serverGroupList)
	r("server group show", serverGroupShow)
	r("server event list", serverEventList)
	r("server event show", serverEventShow)
	r("server migration list", migrationList)
	r("server migration show", migrationShow)
	r("server migration abort", migrationAbort)
	r("server migration force complete", migrationForceComplete)
	r("server volume list", serverVolumeList)
	r("server volume set", serverVolumeSet)
	r("server volume update", serverVolumeSet)
	r("usage list", usageList)
	r("usage show", usageShow)
}

// ---------------- server groups ----------------

var sgFmt = map[string]func(any) any{"member_ids": app.FList, "policies": app.FList, "rules": app.FDict}

func serverGroupShowCols(c *app.Ctx, o M) any {
	hidden := []string{"metadata", "location"}
	if c.SupportsMV(svc, "2.64") {
		hidden = append(hidden, "policies")
	} else {
		hidden = append(hidden, "policy", "rules")
	}
	return app.SDKShow(app.SDK("compute.ServerGroup", o), map[string]string{"member_ids": "members"}, hidden, sgFmt)
}

func serverGroupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	p := a.Str("policy")
	if (p == "soft-affinity" || p == "soft-anti-affinity") && !c.SupportsMV(svc, "2.15") {
		return nil, app.Errorf("--os-compute-api-version 2.15 or greater is required to support the %s policy", p)
	}
	rules := a.Dict("rules")
	if len(rules) > 0 && !c.SupportsMV(svc, "2.64") {
		return nil, app.Errorf("--os-compute-api-version 2.64 or greater is required to support the --rule option")
	}
	body := M{"name": a.Str("name")}
	if !c.SupportsMV(svc, "2.64") {
		body["policies"] = []any{p}
	} else {
		body["policy"] = p
		if len(rules) > 0 {
			body["rules"] = rules
		}
	}
	o, err := c.PostKey(svc, "/os-server-groups", "server_group", M{"server_group": body})
	if err != nil {
		return nil, err
	}
	return serverGroupShowCols(c, o), nil
}

func serverGroupDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("server_group")
	failed := 0
	for _, g := range items {
		o, err := c.Find(fServerGroup, g)
		if err == nil {
			err = c.Delete(svc, "/os-server-groups/"+app.Str(o["id"]))
		}
		if err != nil {
			failed++
			c.Error("%s", err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d server groups failed to delete.", failed, len(items))
	}
	return nil, nil
}

func serverGroupList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Bool("all_projects") {
		q.Set("all_projects", "True")
	}
	for _, k := range []string{"offset", "limit"} {
		if a.Truthy(k) {
			q.Set(k, a.Str(k))
		}
	}
	data, err := c.List(svc, "/os-server-groups", "server_groups", q)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.ServerGroup", data)
	pk, ph := "policies", "Policies"
	if c.SupportsMV(svc, "2.64") {
		pk, ph = "policy", "Policy"
	}
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: ph, Key: pk, Fmt: sgFmt[pk]}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Members", Key: "member_ids", Fmt: app.FList}, app.Col{Header: "Project Id", Key: "project_id"}, app.Col{Header: "User Id", Key: "user_id"})
	}
	return app.MakeListNone(data, cols), nil
}

func serverGroupShow(c *app.Ctx) (any, error) {
	o, err := c.Find(fServerGroup, c.Args.Str("server_group"))
	if err != nil {
		return nil, err
	}
	return serverGroupShowCols(c, o), nil
}

// ---------------- server events ----------------

var uuidLike = regexp.MustCompile(`^(urn:)?(uuid:)?\{?[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12}\}?$`)

func serverIDOrUUID(c *app.Ctx, name string) (string, error) {
	s, err := findServer(c, name)
	if err != nil {
		if _, ok := err.(*app.CommandError); ok && uuidLike.MatchString(name) {
			return name, nil
		}
		return "", err
	}
	return app.Str(s["id"]), nil
}

func serverEventList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	paginated := true
	for _, k := range []string{"marker", "limit"} {
		if a.Truthy(k) {
			if !c.SupportsMV(svc, "2.58") {
				return nil, app.Errorf("--os-compute-api-version 2.58 or greater is required to support the --%s option", k)
			}
			q.Set(k, a.Str(k))
			if k == "limit" {
				paginated = false
			}
		}
	}
	if a.Truthy("changes_since") {
		if !c.SupportsMV(svc, "2.58") {
			return nil, app.Errorf("--os-compute-api-version 2.58 or greater is required to support the --changes-since option")
		}
		if _, err := parseISO(a.Str("changes_since")); err != nil {
			return nil, app.Errorf("Invalid changes-since value: %s", a.Str("changes_since"))
		}
		q.Set("changes-since", a.Str("changes_since"))
	}
	if a.Truthy("changes_before") {
		if !c.SupportsMV(svc, "2.66") {
			return nil, app.Errorf("--os-compute-api-version 2.66 or greater is required to support the --changes-before option")
		}
		if _, err := parseISO(a.Str("changes_before")); err != nil {
			return nil, app.Errorf("Invalid changes-before value: %s", a.Str("changes_before"))
		}
		q.Set("changes-before", a.Str("changes_before"))
	}
	sid, err := serverIDOrUUID(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	path := "/servers/" + sid + "/os-instance-actions"
	var data []M
	if paginated {
		data, err = c.List(svc, path, "instanceActions", q)
	} else {
		data, err = c.ListPage(svc, path, "instanceActions", q)
	}
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.ServerAction", data)
	for _, d := range data {
		d["server_id"] = sid
	}
	cols := []app.Col{{Header: "Request ID", Key: "request_id"}, {Header: "Server ID", Key: "server_id"}, {Header: "Action", Key: "action"}, {Header: "Start Time", Key: "start_time"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Message", Key: "message"}, app.Col{Header: "Project ID", Key: "project_id"}, app.Col{Header: "User ID", Key: "user_id"})
	}
	return app.MakeListNone(data, cols), nil
}

func serverEventShow(c *app.Ctx) (any, error) {
	a := c.Args
	sid, err := serverIDOrUUID(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	o, err := c.SDKFetch(svc, "/servers/"+sid+"/os-instance-actions/"+a.Str("request_id"), "instanceAction", "ServerAction", nil)
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.ServerAction", o)
	hidden := []string{"name", "server_id", "links", "location", "finish_time"}
	if !c.SupportsMV(svc, "2.58") {
		hidden = append(hidden, "updated_at")
	}
	fmtEvent := func(e M) M {
		ev := app.SDK("compute.ServerActionEvent", e)
		out := M{}
		for k, v := range ev {
			if k != "id" && k != "name" && k != "location" {
				out[k] = v
			}
		}
		return out
	}
	return app.SDKShow(d, nil, hidden, map[string]func(any) any{"events": func(v any) any {
		var evs []any
		for _, e := range app.ToMaps(v) {
			evs = append(evs, fmtEvent(e))
		}
		if evs == nil {
			evs = []any{}
		}
		return output.FuncColumn{V: evs, H: func(v any) string { return output.FormatListOfDicts(app.Slice(v)) }}
	}}), nil
}

// ---------------- migrations ----------------

func migrationList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.IsSet("host") {
		q.Set("host", a.Str("host"))
	}
	if a.IsSet("status") {
		q.Set("status", a.Str("status"))
	}
	if a.Truthy("server") {
		s, err := findServer(c, a.Str("server"))
		if err != nil {
			return nil, err
		}
		q.Set("instance_uuid", app.Str(s["id"]))
	}
	if a.Truthy("type") {
		t := a.Str("type")
		if t == "cold-migration" {
			t = "migration"
		}
		q.Set("migration_type", t)
	}
	paginated := true
	for _, x := range []struct{ dest, key, mv, opt string }{{"marker", "marker", "2.59", "--marker"}, {"limit", "limit", "2.59", "--limit"}, {"changes_since", "changes-since", "2.59", "--changes-since"}, {"changes_before", "changes-before", "2.66", "--changes-before"}} {
		if a.Truthy(x.dest) {
			if !c.SupportsMV(svc, x.mv) {
				return nil, app.Errorf("--os-compute-api-version %s or greater is required to support the %s option", x.mv, x.opt)
			}
			q.Set(x.key, a.Str(x.dest))
			if x.dest == "limit" {
				paginated = false
			}
		}
	}
	if a.Truthy("project") {
		if !c.SupportsMV(svc, "2.80") {
			return nil, app.Errorf("--os-compute-api-version 2.80 or greater is required to support the --project option")
		}
		id, err := findProjectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.Truthy("user") {
		if !c.SupportsMV(svc, "2.80") {
			return nil, app.Errorf("--os-compute-api-version 2.80 or greater is required to support the --user option")
		}
		id, err := findUserID(c, a.Str("user"), a.Str("user_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("user_id", id)
	}
	var data []M
	var err error
	if paginated {
		data, err = c.List(svc, "/os-migrations", "migrations", q)
	} else {
		data, err = c.ListPage(svc, "/os-migrations", "migrations", q)
	}
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.Migration", data)
	hs := []string{"Source Node", "Dest Node", "Source Compute", "Dest Compute", "Dest Host", "Status", "Server UUID", "Old Flavor", "New Flavor", "Created At", "Updated At"}
	ks := []string{"source_node", "dest_node", "source_compute", "dest_compute", "dest_host", "status", "server_id", "old_flavor_id", "new_flavor_id", "created_at", "updated_at"}
	ins := func(i int, h, k string) {
		hs = append(hs[:i], append([]string{h}, hs[i:]...)...)
		ks = append(ks[:i], append([]string{k}, ks[i:]...)...)
	}
	if c.SupportsMV(svc, "2.59") {
		ins(0, "UUID", "uuid")
	}
	if c.SupportsMV(svc, "2.23") {
		ins(0, "Id", "id")
		ins(len(hs)-2, "Type", "migration_type")
	}
	if c.SupportsMV(svc, "2.80") {
		if a.Truthy("project") {
			ins(len(hs)-2, "Project", "project_id")
		}
		if a.Truthy("user") {
			ins(len(hs)-2, "User", "user_id")
		}
	}
	var cols []app.Col
	for i := range hs {
		cols = append(cols, app.Col{Header: hs[i], Key: ks[i]})
	}
	return app.MakeListNone(data, cols), nil
}

func isDigit(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil && s != ""
}

func checkMigrationArg(c *app.Ctx, mvNeeded, what, uuidWhat string) error {
	if !c.SupportsMV(svc, mvNeeded) {
		return app.Errorf("--os-compute-api-version %s or greater is required to support the server migration %s command", mvNeeded, what)
	}
	m := c.Args.Str("migration")
	if !isDigit(m) {
		if !uuidLike.MatchString(m) {
			return app.Errorf("The <migration> argument must be an ID or UUID")
		}
		if !c.SupportsMV(svc, "2.59") {
			return app.Errorf("--os-compute-api-version 2.59 or greater is required to %s server migrations by UUID", uuidWhat)
		}
	}
	return nil
}

func migrationByUUID(c *app.Ctx, sid, mig string) (M, error) {
	data, err := c.List(svc, "/servers/"+sid+"/migrations", "migrations", nil)
	if err != nil {
		return nil, err
	}
	for _, m := range data {
		if app.Str(m["uuid"]) == mig {
			return m, nil
		}
	}
	return nil, app.Errorf("In-progress live migration %s is not found for server %s", mig, sid)
}

func migrationShow(c *app.Ctx) (any, error) {
	if err := checkMigrationArg(c, "2.24", "show", "retrieve"); err != nil {
		return nil, err
	}
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	sid := app.Str(s["id"])
	mig := c.Args.Str("migration")
	var o M
	if !isDigit(mig) {
		o, err = migrationByUUID(c, sid, mig)
	} else {
		o, err = c.GetKey(svc, "/servers/"+sid+"/migrations/"+mig, "migration", nil)
	}
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.ServerMigration", o)
	hs := []string{"ID", "Server UUID", "Status", "Source Compute", "Source Node", "Dest Compute", "Dest Host", "Dest Node", "Memory Total Bytes", "Memory Processed Bytes", "Memory Remaining Bytes", "Disk Total Bytes", "Disk Processed Bytes", "Disk Remaining Bytes", "Created At", "Updated At"}
	ks := []string{"id", "server_id", "status", "source_compute", "source_node", "dest_compute", "dest_host", "dest_node", "memory_total_bytes", "memory_processed_bytes", "memory_remaining_bytes", "disk_total_bytes", "disk_processed_bytes", "disk_remaining_bytes", "created_at", "updated_at"}
	if c.SupportsMV(svc, "2.59") {
		hs, ks = append(hs, "UUID"), append(ks, "uuid")
	}
	if c.SupportsMV(svc, "2.80") {
		hs, ks = append(hs, "User ID", "Project ID"), append(ks, "user_id", "project_id")
	}
	var kv []any
	for i := range hs {
		kv = append(kv, hs[i], d[ks[i]])
	}
	return app.ShowPairs(kv...), nil
}

func migrationAbort(c *app.Ctx) (any, error) {
	if err := checkMigrationArg(c, "2.24", "abort", "abort"); err != nil {
		return nil, err
	}
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	sid := app.Str(s["id"])
	mid := c.Args.Str("migration")
	if !isDigit(mid) {
		m, err := migrationByUUID(c, sid, mid)
		if err != nil {
			return nil, err
		}
		mid = app.Str(m["id"])
	}
	return nil, c.Delete(svc, "/servers/"+sid+"/migrations/"+mid)
}

func migrationForceComplete(c *app.Ctx) (any, error) {
	if !c.SupportsMV(svc, "2.22") {
		return nil, app.Errorf("--os-compute-api-version 2.22 or greater is required to support the server migration force complete command")
	}
	m := c.Args.Str("migration")
	if !isDigit(m) {
		if !uuidLike.MatchString(m) {
			return nil, app.Errorf("The <migration> argument must be an ID or UUID")
		}
		if !c.SupportsMV(svc, "2.59") {
			return nil, app.Errorf("--os-compute-api-version 2.59 or greater is required to abort server migrations by UUID")
		}
	}
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	sid := app.Str(s["id"])
	if !isDigit(m) {
		mm, err := migrationByUUID(c, sid, m)
		if err != nil {
			return nil, err
		}
		m = app.Str(mm["id"])
	}
	_, err = c.Post(svc, "/servers/"+sid+"/migrations/"+m+"/action", M{"force_complete": nil})
	return nil, err
}

// ---------------- server volumes ----------------

func serverVolumeList(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	data, err := c.List(svc, "/servers/"+app.Str(s["id"])+"/os-volume_attachments", "volumeAttachments", nil)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.VolumeAttachment", data)
	for _, d := range data {
		d["server_id"] = s["id"]
	}
	var cols []app.Col
	if !c.SupportsMV(svc, "2.89") {
		cols = append(cols, app.Col{Header: "ID", Key: "id"})
	}
	cols = append(cols, app.Col{Header: "Device", Key: "device"}, app.Col{Header: "Server ID", Key: "server_id"}, app.Col{Header: "Volume ID", Key: "volume_id"})
	if c.SupportsMV(svc, "2.70") {
		cols = append(cols, app.Col{Header: "Tag", Key: "tag"})
	}
	if c.SupportsMV(svc, "2.79") {
		cols = append(cols, app.Col{Header: "Delete On Termination?", Key: "delete_on_termination"})
	}
	if c.SupportsMV(svc, "2.89") {
		cols = append(cols, app.Col{Header: "Attachment ID", Key: "attachment_id"}, app.Col{Header: "BlockDeviceMapping UUID", Key: "bdm_id"})
	}
	return app.MakeListNone(data, cols), nil
}

func serverVolumeSet(c *app.Ctx) (any, error) {
	a := c.Args
	if !a.IsSet("delete_on_termination") {
		return nil, nil
	}
	if !c.SupportsMV(svc, "2.85") {
		return nil, app.Errorf("--os-compute-api-version 2.85 or greater is required to support the -delete-on-termination or --preserve-on-termination option")
	}
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	vid, err := c.FindID(fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	_, err = c.Put(svc, "/servers/"+app.Str(s["id"])+"/os-volume_attachments/"+vid, M{"volumeAttachment": M{"volumeId": vid, "delete_on_termination": a.Bool("delete_on_termination")}})
	return nil, err
}

// ---------------- usage ----------------

func floatColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		f, _ := strconv.ParseFloat(app.Str(v), 64)
		r, _ := strconv.ParseFloat(fmt.Sprintf("%.2f", f), 64)
		return output.PyStr(r)
	}}
}

func countColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if v == nil {
			return "None"
		}
		return strconv.Itoa(len(app.Slice(v)))
	}}
}

func usageRange(c *app.Ctx) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	start, end := now.Add(-28*24*time.Hour), now.Add(24*time.Hour)
	var err error
	if c.Args.Truthy("start") {
		if start, err = time.Parse("2006-01-02", c.Args.Str("start")); err != nil {
			return start, end, app.Errorf("time data '%s' does not match format '%%Y-%%m-%%d'", c.Args.Str("start"))
		}
	}
	if c.Args.Truthy("end") {
		if end, err = time.Parse("2006-01-02", c.Args.Str("end")); err != nil {
			return start, end, app.Errorf("time data '%s' does not match format '%%Y-%%m-%%d'", c.Args.Str("end"))
		}
	}
	return start, end, nil
}

func isoFmt(t time.Time) string {
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05")
	}
	return t.Format("2006-01-02T15:04:05.000000")
}

func usageCols(cache map[string]string) []app.Col {
	return []app.Col{
		{Header: "Project", Key: "project_id", Fmt: func(v any) any {
			return output.FuncColumn{V: v, H: func(v any) string {
				p := app.Str(v)
				if p == "" {
					return ""
				}
				if n, ok := cache[p]; ok {
					return n
				}
				return p
			}}
		}},
		{Header: "Servers", Key: "server_usages", Fmt: countColumn},
		{Header: "RAM MB-Hours", Key: "total_memory_mb_usage", Fmt: floatColumn},
		{Header: "CPU Hours", Key: "total_vcpus_usage", Fmt: floatColumn},
		{Header: "Disk GB-Hours", Key: "total_local_gb_usage", Fmt: floatColumn},
	}
}

func usageList(c *app.Ctx) (any, error) {
	start, end, err := usageRange(c)
	if err != nil {
		return nil, err
	}
	data, err := c.List(svc, "/os-simple-tenant-usage?start="+url.QueryEscape(isoFmt(start))+"&end="+url.QueryEscape(isoFmt(end))+"&detailed=True", "tenant_usages", nil)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.Usage", data)
	cache := map[string]string{}
	if ps, err := c.List("identity", "/projects", "projects", nil); err == nil {
		for _, p := range ps {
			cache[app.Str(p["id"])] = app.Str(p["name"])
		}
	}
	if c.Args.Str("formatter") == "table" && len(data) > 0 {
		fmt.Fprintf(c.Out, "Usage from %s to %s: \n", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}
	return app.MakeListNone(data, usageCols(cache)), nil
}

func usageShow(c *app.Ctx) (any, error) {
	start, end, err := usageRange(c)
	if err != nil {
		return nil, err
	}
	project := c.S().ProjectID()
	if c.Args.Truthy("project") {
		p, err := c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "project", OSCStyle: true, NameFilter: "name"}, c.Args.Str("project"))
		if err != nil {
			return nil, err
		}
		project = app.Str(p["id"])
	}
	o, err := c.GetKey(svc, "/os-simple-tenant-usage/"+project+"?start="+url.QueryEscape(isoFmt(start))+"&end="+url.QueryEscape(isoFmt(end)), "tenant_usage", nil)
	if err != nil {
		return nil, err
	}
	if c.Args.Str("formatter") == "table" {
		fmt.Fprintf(c.Out, "Usage from %s to %s on project %s: \n", start.Format("2006-01-02"), end.Format("2006-01-02"), project)
	}
	l := app.MakeListNone([]M{app.SDK("compute.Usage", o)}, usageCols(nil))
	var kv []any
	for i := range l.Columns {
		kv = append(kv, l.Columns[i], l.Rows[0][i])
	}
	return app.ShowPairs(kv...), nil
}
