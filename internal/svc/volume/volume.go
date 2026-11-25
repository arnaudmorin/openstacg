// Package volume implements the Block Storage v3 (Cinder) commands.
package volume

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

type M = app.M

const svc = "volume"

// legacy returns headers for python-cinderclient requests (microversion 3.0
// unless --os-volume-api-version was given).
func legacy(c *app.Ctx) map[string]string {
	v := c.S().Cfg.APIVersions[svc]
	if !strings.Contains(v, ".") || v == "3.0" {
		// python-cinderclient does not send a microversion header for 3.0
		return app.NoMV()
	}
	h := cloud.MicroversionHeaders(svc, v)
	h["__nomv"] = "1"
	return h
}

// legacyMV returns the cinderclient api version.
func legacyMV(c *app.Ctx) string {
	v := c.S().Cfg.APIVersions[svc]
	if !strings.Contains(v, ".") {
		return "3.0"
	}
	return v
}

func legacyGE(c *app.Ctx, v string) bool { return cloud.VersionGE(legacyMV(c), v) }

// lreq performs a cinderclient-style request.
func lreq(c *app.Ctx, method, path string, body any, q url.Values) (M, error) {
	r, err := c.Request(svc, method, path, body, q, legacy(c))
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

func laction(c *app.Ctx, id string, body M) error {
	_, err := lreq(c, "POST", "/volumes/"+id+"/action", body, nil)
	return err
}

var (
	fVolume   = app.Finder{Svc: svc, Path: "/volumes", ListPath: "/volumes/detail", Key: "volume", ListKey: "volumes", Resource: "Volume", NameFilter: "name"}
	fSnapshot = app.Finder{Svc: svc, Path: "/snapshots", ListPath: "/snapshots/detail", Key: "snapshot", ListKey: "snapshots", Resource: "Snapshot", NameFilter: "name"}
	fBackup   = app.Finder{Svc: svc, Path: "/backups", ListPath: "/backups/detail", Key: "backup", ListKey: "backups", Resource: "Backup", NameFilter: "name"}
	fType     = app.Finder{Svc: svc, Path: "/types", Key: "volume_type", ListKey: "volume_types", Resource: "Type", NameFilter: "name"}
)

// lfind mimics osc_lib utils.find_resource with cinderclient managers.
func lfind(c *app.Ctx, f app.Finder, name string) (M, error) {
	if f.Path == "/types" {
		return lfindTypes(c, f, name)
	}
	r, err := c.Request(svc, "GET", f.Path+"/"+url.PathEscape(name), nil, nil, legacy(c))
	if err == nil {
		m, _ := r.JSON()
		if o, ok := m[f.Key].(M); ok {
			return o, nil
		}
	} else if !cloud.IsNotFound(err) {
		if he, ok := err.(*cloud.HTTPError); !ok || he.Status != 400 {
			return nil, err
		}
	}
	lp := f.ListPath
	if lp == "" {
		lp = f.Path
	}
	q := url.Values{}
	if f.Path == "/volumes" || f.Path == "/snapshots" || f.Path == "/backups" {
		q.Set("all_tenants", "1")
		q.Set("name", name)
	}
	r, err = c.Request(svc, "GET", lp, nil, q, legacy(c))
	if err != nil {
		return nil, err
	}
	m, _ := r.JSON()
	var matches []M
	for _, it := range app.ToMaps(m[f.ListKey]) {
		if app.Str(it["name"]) == name || app.Str(it["display_name"]) == name {
			matches = append(matches, it)
		}
	}
	res := strings.ToLower(f.Resource)
	if res == "type" {
		res = "volumetype"
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, app.Errorf("No %s with a name or ID of '%s' exists.", res, name)
	}
	return nil, app.Errorf("More than one %s exists with the name '%s'.", res, name)
}

func sfind(c *app.Ctx, f app.Finder, name string) (M, error) { return c.Find(f, name) }

func projectID(c *app.Ctx, name, domain string) (string, error) {
	q := url.Values{}
	if domain != "" {
		d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, domain)
		if err != nil {
			return "", err
		}
		q.Set("domain_id", app.Str(d["id"]))
	}
	p, err := c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "project", OSCStyle: true, NameFilter: "name", Query: q}, name)
	if err != nil {
		if he, ok := err.(*cloud.HTTPError); ok && he.Status == 403 {
			return name, nil
		}
		return "", err
	}
	return app.Str(p["id"]), nil
}

func userID(c *app.Ctx, name, domain string) (string, error) {
	q := url.Values{}
	if domain != "" {
		d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, domain)
		if err != nil {
			return "", err
		}
		q.Set("domain_id", app.Str(d["id"]))
	}
	u, err := c.Find(app.Finder{Svc: "identity", Path: "/users", Key: "user", ListKey: "users", Resource: "user", OSCStyle: true, NameFilter: "name", Query: q}, name)
	if err != nil {
		return "", err
	}
	return app.Str(u["id"]), nil
}

// showInfo renders a cinderclient resource (._info) sorted, without links.
func showInfo(o M, extra func(map[string]any)) any {
	info := map[string]any{}
	for k, v := range o {
		if k != "links" {
			info[k] = v
		}
	}
	if extra != nil {
		extra(info)
	}
	return app.ShowMap(info)
}

func deleteLoop(c *app.Ctx, items []string, logFmt, summary string, fn func(string) error) error {
	failed := 0
	for _, i := range items {
		if err := fn(i); err != nil {
			failed++
			c.Error(logFmt, i, err)
		}
	}
	if failed > 0 {
		return app.Errorf(summary, failed, len(items))
	}
	return nil
}

// ---------------- volumes ----------------

// formatVolume mimics volume.v3.volume._format_volume.
func formatVolume(raw M) any {
	info := app.SDKOriginal("volume.Volume", raw)
	ignored := map[string]bool{"location": true, "OS-SCH-HNT:scheduler_hints": true, "imageRef": true, "os-volume-replication:driver_data": true,
		"os-volume-replication:extended_status": true, "links": true, "backup_id": true}
	optional := map[string]bool{"consistencygroup_id": true, "encryption_key_id": true, "volume_image_metadata": true}
	data := map[string]any{}
	for k, v := range info {
		if ignored[k] || (optional[k] && v == nil) {
			continue
		}
		data[k] = v
	}
	data["properties"] = app.FDict(data["metadata"])
	delete(data, "metadata")
	data["type"] = data["volume_type"]
	delete(data, "volume_type")
	return app.ShowMap(data)
}

func init() {
	r := app.Register
	r("volume create", volumeCreate)
	r("volume delete", volumeDelete)
	r("volume list", volumeList)
	r("volume migrate", volumeMigrate)
	r("volume set", volumeSet)
	r("volume show", func(c *app.Ctx) (any, error) {
		v, err := sfind(c, fVolume, c.Args.Str("volume"))
		if err != nil {
			return nil, err
		}
		return formatVolume(v), nil
	})
	r("volume unset", volumeUnset)
	r("volume summary", volumeSummary)
	r("volume revert", volumeRevert)
}

func waitAvailable(c *app.Ctx, id string) bool {
	for {
		v, err := c.GetKey(svc, "/volumes/"+id, "volume", nil)
		if err != nil {
			return false
		}
		switch strings.ToLower(app.Str(v["status"])) {
		case "available":
			return true
		case "error":
			return false
		}
		time.Sleep(time.Second)
	}
}

func volumeCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if !a.IsSet("snapshot") && !a.IsSet("source") && !a.IsSet("backup") && !a.IsSet("remote_source") && !a.IsSet("size") {
		return nil, app.Errorf("--size is a required option if none of --snapshot, --backup, --source, or --remote-source are provided.")
	}
	var size any = a.Raw("size")
	if (a.Truthy("host") || a.Truthy("cluster")) && !a.Truthy("remote_source") {
		return nil, app.Errorf("The --host and --cluster options are only supported with --remote-source parameter.")
	}
	if a.Truthy("backup") && !c.SupportsMV(svc, "3.47") {
		return nil, app.Errorf("--os-volume-api-version 3.47 or greater is required to create a volume from backup.")
	}
	if a.Truthy("remote_source") {
		if a.Truthy("size") || a.Truthy("consistency_group") || a.Truthy("hint") || a.IsSet("read_only") {
			return nil, app.Errorf("The --size, --consistency-group, --hint, --read-only and --read-write options are not supported with the --remote-source parameter.")
		}
		if a.Truthy("cluster") && !c.SupportsMV(svc, "3.16") {
			return nil, app.Errorf("--os-volume-api-version 3.16 or greater is required to support the cluster parameter.")
		}
		if a.Truthy("cluster") && a.Truthy("host") {
			return nil, app.Errorf("Only one of --host or --cluster needs to be specified to manage a volume.")
		}
		if !a.Truthy("cluster") && !a.Truthy("host") {
			return nil, app.Errorf("One of --host or --cluster needs to be specified to manage a volume.")
		}
		body := M{"host": a.Raw("host"), "ref": a.Dict("remote_source"), "name": a.Raw("name"), "description": a.Raw("description"),
			"volume_type": a.Raw("type"), "availability_zone": a.Raw("availability_zone"), "metadata": a.Raw("properties"), "bootable": a.Raw("bootable")}
		if a.Truthy("cluster") {
			body["cluster"] = a.Str("cluster")
		}
		o, err := c.PostKey(svc, "/manageable_volumes", "volume", M{"volume": body})
		if err != nil {
			return nil, err
		}
		return formatVolume(o), nil
	}
	var source, snapshot, backup, cg, image any
	maxSize := func(v any) {
		cur := 0
		if size != nil {
			fmt.Sscan(app.Str(size), &cur)
		}
		n := 0
		fmt.Sscan(app.Str(v), &n)
		if n > cur {
			size = n
		} else {
			size = cur
		}
	}
	if a.Truthy("source") {
		v, err := sfind(c, fVolume, a.Str("source"))
		if err != nil {
			return nil, err
		}
		source = v["id"]
		maxSize(v["size"])
	}
	if a.Truthy("consistency_group") {
		g, err := findCG(c, a.Str("consistency_group"))
		if err != nil {
			return nil, err
		}
		cg = g["id"]
	}
	if a.Truthy("image") {
		im, err := c.Find(app.Finder{Svc: "image", Path: "/images", ListKey: "images", Resource: "Image", NameFilter: "name"}, a.Str("image"))
		if err != nil {
			return nil, err
		}
		image = im["id"]
	}
	if a.Truthy("snapshot") {
		s, err := sfind(c, fSnapshot, a.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		snapshot = s["id"]
		maxSize(s["size"])
	}
	if a.Truthy("backup") {
		b, err := sfind(c, fBackup, a.Str("backup"))
		if err != nil {
			return nil, err
		}
		backup = b["id"]
		maxSize(b["size"])
	}
	body := M{"size": size, "snapshot_id": snapshot, "name": a.Raw("name"), "description": a.Raw("description"), "volume_type": a.Raw("type"),
		"availability_zone": a.Raw("availability_zone"), "metadata": a.Raw("properties"), "imageRef": image, "source_volid": source,
		"consistencygroup_id": cg, "backup_id": backup}
	req := M{"volume": body}
	if h := a.Raw("hint"); h != nil {
		req["OS-SCH-HNT:scheduler_hints"] = h
	}
	o, err := c.PostKey(svc, "/volumes", "volume", req)
	if err != nil {
		return nil, err
	}
	id := app.Str(o["id"])
	if a.IsSet("bootable") {
		err := func() error {
			if !waitAvailable(c, id) {
				return app.Errorf("Volume status is not available for setting boot state")
			}
			_, err := c.Post(svc, "/volumes/"+id+"/action", M{"os-set_bootable": M{"bootable": a.Bool("bootable")}})
			return err
		}()
		if err != nil {
			c.Error("Failed to set volume bootable property: %s", err)
		}
	}
	if a.IsSet("read_only") {
		err := func() error {
			if !waitAvailable(c, id) {
				return app.Errorf("Volume status is not available for setting itread only.")
			}
			_, err := c.Post(svc, "/volumes/"+id+"/action", M{"os-update_readonly_flag": M{"readonly": a.Bool("read_only")}})
			return err
		}()
		if err != nil {
			c.Error("Failed to set volume read-only access mode flag: %s", err)
		}
	}
	return formatVolume(o), nil
}

func volumeDelete(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("remote") && (a.Bool("force") || a.Bool("purge")) {
		return nil, app.Errorf("The --force and --purge options are not supported with the --remote parameter.")
	}
	return nil, deleteLoop(c, a.List("volumes"), "Failed to delete volume with name or ID '%s': %s", "%d of %d volumes failed to delete.", func(n string) error {
		v, err := sfind(c, fVolume, n)
		if err != nil {
			return err
		}
		id := app.Str(v["id"])
		switch {
		case a.Bool("remote"):
			_, err = c.Post(svc, "/volumes/"+id+"/action", M{"os-unmanage": nil})
		case a.Bool("force"):
			_, err = c.Post(svc, "/volumes/"+id+"/action", M{"os-force_delete": nil})
		default:
			q := url.Values{"cascade": {app.PyBool(a.Bool("purge"))}, "force": {"False"}}
			_, err = c.Request(svc, "DELETE", "/volumes/"+id, nil, q, nil)
		}
		return err
	})
}

func attachmentsColumn(cache map[string]string) func(any) any {
	return func(v any) any {
		return output.FuncColumn{V: v, H: func(v any) string {
			msg := ""
			for _, at := range app.ToMaps(v) {
				srv := app.Str(at["server_id"])
				if n, ok := cache[srv]; ok {
					srv = n
				}
				msg += fmt.Sprintf("Attached to %s on %s ", srv, app.Str(at["device"]))
			}
			return msg
		}}
	}
}

// cinderSearch builds cinderclient query parameters from search_opts.
func cinderSearch(q url.Values, opts [][2]any) {
	for _, kv := range opts {
		k := kv[0].(string)
		switch v := kv[1].(type) {
		case nil:
		case bool:
			if v {
				q.Set(k, "True")
			}
		case string:
			if v != "" {
				q.Set(k, v)
			}
		case map[string]any:
			if len(v) > 0 {
				q.Set(k, output.PyRepr(v))
			}
		default:
			q.Set(k, app.Str(v))
		}
	}
}

func volumeList(c *app.Ctx) (any, error) {
	a := c.Args
	var pid, uid any
	if a.Truthy("project") {
		id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		pid = id
	}
	if a.Truthy("user") {
		id, err := userID(c, a.Str("user"), a.Str("user_domain"))
		if err != nil {
			return nil, err
		}
		uid = id
	}
	all := a.Truthy("project") || a.Bool("all_projects")
	q := url.Values{}
	cinderSearch(q, [][2]any{{"all_tenants", all}, {"project_id", pid}, {"user_id", uid}, {"name", a.Raw("name")}, {"status", a.Raw("status")}, {"metadata", a.Dict("properties")}})
	if a.Truthy("marker") {
		q.Set("marker", a.Str("marker"))
	}
	if a.Truthy("limit") {
		q.Set("limit", a.Str("limit"))
	}
	r, err := c.Request(svc, "GET", "/volumes/detail", nil, q, legacy(c))
	if err != nil {
		return nil, err
	}
	m, _ := r.JSON()
	data := app.ToMaps(m["volumes"])
	cache := map[string]string{}
	for _, v := range data {
		if app.Str(v["status"]) == "in-use" {
			if ss, err := c.List("compute", "/servers/detail", "servers", nil); err == nil {
				for _, s := range ss {
					cache[app.Str(s["id"])] = app.Str(s["name"])
				}
			}
			break
		}
	}
	att := attachmentsColumn(cache)
	var cols []app.Col
	if a.Bool("long") {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Status", Key: "status"}, {Header: "Size", Key: "size"},
			{Header: "Type", Key: "volume_type"}, {Header: "Bootable", Key: "bootable"}, {Header: "Attached to", Key: "attachments", Fmt: att}, {Header: "Properties", Key: "metadata", Fmt: app.FDict}}
	} else {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Status", Key: "status"}, {Header: "Size", Key: "size"}, {Header: "Attached to", Key: "attachments", Fmt: att}}
	}
	// backward_compat_col_lister: -c "Display Name" -> Name
	for i, cc := range a.List("columns") {
		if cc == "Display Name" {
			l := a.List("columns")
			l[i] = "Name"
			var la []any
			for _, x := range l {
				la = append(la, x)
			}
			a.Set("columns", la)
			for j := range cols {
				if cols[j].Header == "Name" {
					cols[j].Header = "Display Name"
				}
			}
			la[i] = "Display Name"
		}
	}
	return app.MakeList(data, cols), nil
}

func volumeMigrate(c *app.Ctx) (any, error) {
	a := c.Args
	v, err := sfind(c, fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	body := M{"host": a.Raw("host"), "force_host_copy": a.Bool("force_host_copy"), "lock_volume": a.Bool("lock_volume")}
	_, err = c.Post(svc, "/volumes/"+app.Str(v["id"])+"/action", M{"os-migrate_volume": body})
	return nil, err
}

func volumeSet(c *app.Ctx) (any, error) {
	a := c.Args
	v, err := lfind(c, fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	id := app.Str(v["id"])
	result := 0
	fail := func(f string, err error) {
		c.Error(f, err)
		result++
	}
	if a.Truthy("retype_policy") {
		c.Warn("The '--retype-policy' option has been deprecated in favor of '--migration-policy' option. The '--retype-policy' option will be removed in a future release. Please use '--migration-policy' instead.")
	}
	if a.Truthy("size") {
		err := func() error {
			cur := 0
			fmt.Sscan(app.Str(v["size"]), &cur)
			if a.Int("size") <= cur {
				return app.Errorf("New size must be greater than %s GB", app.Str(v["size"]))
			}
			st := app.Str(v["status"])
			if st != "available" && st != "in-use" {
				return app.Errorf("Volume is in %s state, it must be available or in-use before size can be extended.", st)
			}
			if st == "in-use" && !legacyGE(c, "3.42") {
				return app.Errorf("--os-volume-api-version 3.42 or greater is required to extend in-use volumes.")
			}
			return laction(c, id, M{"os-extend": M{"new_size": a.Int("size")}})
		}()
		if err != nil {
			fail("Failed to set volume size: %s", err)
		}
	}
	if a.Bool("no_property") {
		for _, k := range output.KeysInOrder(app.ToMapAny(v["metadata"])) {
			if _, err := lreq(c, "DELETE", "/volumes/"+id+"/metadata/"+k, nil, nil); err != nil {
				fail("Failed to clean volume properties: %s", err)
				break
			}
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		if _, err := lreq(c, "POST", "/volumes/"+id+"/metadata", M{"metadata": p}, nil); err != nil {
			fail("Failed to set volume properties: %s", err)
		}
	}
	if p := a.Dict("image_properties"); len(p) > 0 {
		if err := laction(c, id, M{"os-set_image_metadata": M{"metadata": p}}); err != nil {
			fail("Failed to set image properties: %s", err)
		}
	}
	if a.Truthy("state") {
		if err := laction(c, id, M{"os-reset_status": M{"status": a.Str("state")}}); err != nil {
			fail("Failed to set volume state: %s", err)
		}
	}
	if a.Bool("attached") {
		if err := laction(c, id, M{"os-reset_status": M{"attach_status": "attached"}}); err != nil {
			fail("Failed to set volume attach-status: %s", err)
		}
	}
	if a.Bool("detached") {
		if err := laction(c, id, M{"os-reset_status": M{"attach_status": "detached"}}); err != nil {
			fail("Failed to set volume attach-status: %s", err)
		}
	}
	if a.IsSet("bootable") {
		if err := laction(c, id, M{"os-set_bootable": M{"bootable": a.Bool("bootable")}}); err != nil {
			fail("Failed to set volume bootable property: %s", err)
		}
	}
	if a.IsSet("read_only") {
		if err := laction(c, id, M{"os-update_readonly_flag": M{"readonly": a.Bool("read_only")}}); err != nil {
			fail("Failed to set volume read-only access mode flag: %s", err)
		}
	}
	policy := a.Str("migration_policy")
	if policy == "" {
		policy = a.Str("retype_policy")
	}
	if a.Truthy("type") {
		mp := "never"
		if policy != "" {
			mp = policy
		}
		err := func() error {
			t, err := lfind(c, fType, a.Str("type"))
			if err != nil {
				return err
			}
			return laction(c, id, M{"os-retype": M{"new_type": t["id"], "migration_policy": mp}})
		}()
		if err != nil {
			fail("Failed to set volume type: %s", err)
		}
	} else if policy != "" {
		opt := "--retype-policy"
		if a.Truthy("migration_policy") {
			opt = "--migration-policy"
		}
		c.Warn("'%s' option will not work without '--type' option", opt)
	}
	upd := M{}
	if a.Truthy("name") {
		upd["display_name"] = a.Str("name")
	}
	if a.Truthy("description") {
		upd["display_description"] = a.Str("description")
	}
	if len(upd) > 0 {
		if _, err := lreq(c, "PUT", "/volumes/"+id, M{"volume": upd}, nil); err != nil {
			fail("Failed to update volume display name or display description: %s", err)
		}
	}
	if result > 0 {
		return nil, app.Errorf("One or more of the set operations failed")
	}
	return nil, nil
}

func volumeUnset(c *app.Ctx) (any, error) {
	a := c.Args
	v, err := lfind(c, fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	id := app.Str(v["id"])
	result := 0
	for _, k := range a.List("properties") {
		if _, err := lreq(c, "DELETE", "/volumes/"+id+"/metadata/"+k, nil, nil); err != nil {
			c.Error("Failed to unset volume properties: %s", err)
			result++
			break
		}
	}
	for _, k := range a.List("image_properties") {
		if err := laction(c, id, M{"os-unset_image_metadata": M{"key": k}}); err != nil {
			c.Error("Failed to unset image properties: %s", err)
			result++
			break
		}
	}
	if result > 0 {
		return nil, app.Errorf("One or more of the unset operations failed")
	}
	return nil, nil
}

func volumeSummary(c *app.Ctx) (any, error) {
	if !c.SupportsMV(svc, "3.12") {
		return nil, app.Errorf("--os-volume-api-version 3.12 or greater is required to support the 'volume summary' command")
	}
	q := url.Values{}
	if c.Args.Bool("all_projects") {
		q.Set("all_tenants", "True")
	}
	r, err := c.Get(svc, "/volumes/summary", q)
	if err != nil {
		return nil, err
	}
	s := app.SDK("volume.BlockStorageSummary", app.ToMapAny(r["volume-summary"]))
	kv := []any{"Total Count", s["total_count"], "Total Size", s["total_size"]}
	if c.SupportsMV(svc, "3.36") {
		kv = append(kv, "Metadata", app.FDict(s["metadata"]))
	}
	return app.ShowPairs(kv...), nil
}

func volumeRevert(c *app.Ctx) (any, error) {
	if !c.SupportsMV(svc, "3.40") {
		return nil, app.Errorf("--os-volume-api-version 3.40 or greater is required to support the 'volume revert snapshot' command")
	}
	s, err := sfind(c, fSnapshot, c.Args.Str("snapshot"))
	if err != nil {
		return nil, err
	}
	v, err := sfind(c, fVolume, app.Str(s["volume_id"]))
	if err != nil {
		return nil, err
	}
	_, err = c.Post(svc, "/volumes/"+app.Str(v["id"])+"/action", M{"revert": M{"snapshot_id": s["id"]}})
	return nil, err
}
