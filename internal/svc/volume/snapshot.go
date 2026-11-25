package volume

import (
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

func init() {
	r := app.Register
	r("volume snapshot create", snapshotCreate)
	r("volume snapshot delete", snapshotDelete)
	r("volume snapshot list", snapshotList)
	r("volume snapshot set", snapshotSet)
	r("volume snapshot show", func(c *app.Ctx) (any, error) {
		s, err := sfind(c, fSnapshot, c.Args.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		return formatSnapshot(s), nil
	})
	r("volume snapshot unset", func(c *app.Ctx) (any, error) {
		s, err := sfind(c, fSnapshot, c.Args.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		for _, k := range c.Args.List("properties") {
			if _, err := lreq(c, "DELETE", "/snapshots/"+app.Str(s["id"])+"/metadata/"+k, nil, nil); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	r("volume backup create", backupCreate)
	r("volume backup delete", backupDelete)
	r("volume backup list", backupList)
	r("volume backup restore", backupRestore)
	r("volume backup set", backupSet)
	r("volume backup unset", backupUnset)
	r("volume backup show", backupShow)
	r("volume backup record export", func(c *app.Ctx) (any, error) {
		b, err := lfind(c, fBackup, c.Args.Str("backup"))
		if err != nil {
			return nil, err
		}
		o, err := lreq(c, "GET", "/backups/"+app.Str(b["id"])+"/export_record", nil, nil)
		if err != nil {
			return nil, err
		}
		rec := app.ToMapAny(o["backup-record"])
		info := map[string]any{}
		for k, v := range rec {
			info[k] = v
		}
		if c.Args.Str("formatter") == "table" {
			info["Backup Service"] = info["backup_service"]
			info["Metadata"] = info["backup_url"]
			delete(info, "backup_service")
			delete(info, "backup_url")
		}
		return app.ShowMap(info), nil
	})
	r("volume backup record import", func(c *app.Ctx) (any, error) {
		o, err := lreq(c, "POST", "/backups/import_record", M{"backup-record": M{"backup_service": c.Args.Str("backup_service"), "backup_url": c.Args.Str("backup_metadata")}}, nil)
		if err != nil {
			return nil, err
		}
		return showInfo(app.ToMapAny(o["backup"]), nil), nil // links popped by showInfo
	})
	r("volume type create", typeCreate)
	r("volume type delete", func(c *app.Ctx) (any, error) {
		return nil, deleteLoop(c, c.Args.List("volume_types"), "Failed to delete volume type with name or ID '%s': %s", "%d of %d volume types failed to delete.", func(n string) error {
			t, err := lfind(c, fType, n)
			if err != nil {
				return err
			}
			_, err = lreq(c, "DELETE", "/types/"+app.Str(t["id"]), nil, nil)
			return err
		})
	})
	r("volume type list", typeList)
	r("volume type set", typeSet)
	r("volume type show", typeShow)
	r("volume type unset", typeUnset)
}

// ---------------- snapshots ----------------

func formatSnapshot(raw M) any {
	info := app.SDKOriginal("volume.Snapshot", raw)
	ignored := map[string]bool{"location": true, "consumes_quota": true, "force": true, "group_snapshot_id": true, "os-extended-snapshot-attributes:progress": true,
		"os-extended-snapshot-attributes:project_id": true, "updated_at": true, "user_id": true, "links": true}
	data := map[string]any{}
	for k, v := range info {
		if !ignored[k] {
			data[k] = v
		}
	}
	data["properties"] = app.FDict(data["metadata"])
	delete(data, "metadata")
	return app.ShowMap(data)
}

func snapshotCreate(c *app.Ctx) (any, error) {
	a := c.Args
	vol := a.Str("volume")
	if vol == "" {
		vol = a.Str("snapshot_name")
	}
	v, err := sfind(c, fVolume, vol)
	if err != nil {
		return nil, err
	}
	var o M
	if a.Truthy("remote_source") {
		if a.Bool("force") {
			c.Warn("'--force' option will not work when you create new volume snapshot from an existing remote volume snapshot")
		}
		o, err = c.PostKey(svc, "/manageable_snapshots", "snapshot", M{"snapshot": M{"volume_id": v["id"], "ref": a.Dict("remote_source"), "name": a.Raw("snapshot_name"),
			"description": a.Raw("description"), "metadata": a.Raw("properties")}})
	} else {
		o, err = c.PostKey(svc, "/snapshots", "snapshot", M{"snapshot": M{"volume_id": v["id"], "force": a.Bool("force"), "name": a.Raw("snapshot_name"),
			"description": a.Raw("description"), "metadata": a.Raw("properties")}})
	}
	if err != nil {
		return nil, err
	}
	return formatSnapshot(o), nil
}

func snapshotDelete(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("remote") && a.Bool("force") {
		return nil, app.Errorf("The --force option is not supported with the --remote parameter.")
	}
	return nil, deleteLoop(c, a.List("snapshots"), "Failed to delete snapshot with name or ID '%s': %s", "%d of %d snapshots failed to delete.", func(n string) error {
		s, err := sfind(c, fSnapshot, n)
		if err != nil {
			return err
		}
		id := app.Str(s["id"])
		switch {
		case a.Bool("remote"):
			_, err = c.Post(svc, "/snapshots/"+id+"/action", M{"os-unmanage": nil})
		case a.Bool("force"):
			_, err = c.Post(svc, "/snapshots/"+id+"/action", M{"os-force_delete": nil})
		default:
			err = c.Delete(svc, "/snapshots/"+id)
		}
		return err
	})
}

func volumeCache(c *app.Ctx) map[string]string {
	cache := map[string]string{}
	if vs, err := c.List(svc, "/volumes/detail", "volumes", nil); err == nil {
		for _, v := range vs {
			cache[app.Str(v["id"])] = app.Str(v["name"])
		}
	}
	return cache
}

func volumeIDColumn(cache map[string]string) func(any) any {
	return func(v any) any {
		return output.FuncColumn{V: v, H: func(v any) string {
			if n, ok := cache[app.Str(v)]; ok {
				return n
			}
			return output.PyStr(v)
		}}
	}
}

func snapshotList(c *app.Ctx) (any, error) {
	a := c.Args
	cache := volumeCache(c)
	q := url.Values{}
	if a.Truthy("volume") {
		v, err := sfind(c, fVolume, a.Str("volume"))
		if err != nil {
			return nil, err
		}
		q.Set("volume_id", app.Str(v["id"]))
	}
	all := a.Bool("all_projects")
	if a.Truthy("project") {
		id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
		all = true
	}
	if all {
		q.Set("all_tenants", "True")
	}
	for _, k := range []string{"name", "status", "marker", "limit"} {
		if a.IsSet(k) {
			q.Set(k, a.Str(k))
		}
	}
	var data []M
	var err error
	if a.IsSet("limit") {
		data, err = c.ListPage(svc, "/snapshots/detail", "snapshots", q)
	} else {
		data, err = c.List(svc, "/snapshots/detail", "snapshots", q)
	}
	if err != nil {
		return nil, err
	}
	data = app.SDKList("volume.Snapshot", data)
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Description", Key: "description"}, {Header: "Status", Key: "status"}, {Header: "Size", Key: "size"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Created At", Key: "created_at"}, app.Col{Header: "Volume", Key: "volume_id", Fmt: volumeIDColumn(cache)}, app.Col{Header: "Properties", Key: "metadata", Fmt: app.FDict})
	}
	if data == nil {
		data = []M{}
	}
	return app.MakeListNone(data, cols), nil
}

func snapshotSet(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := sfind(c, fSnapshot, a.Str("snapshot"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	result := 0
	if a.Bool("no_property") {
		for _, k := range output.KeysInOrder(app.ToMapAny(s["metadata"])) {
			if _, err := lreq(c, "DELETE", "/snapshots/"+id+"/metadata/"+k, nil, nil); err != nil {
				c.Error("Failed to clean snapshot properties: %s", err)
				result++
				break
			}
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		if _, err := lreq(c, "POST", "/snapshots/"+id+"/metadata", M{"metadata": p}, nil); err != nil {
			c.Error("Failed to set snapshot property: %s", err)
			result++
		}
	}
	if a.Truthy("state") {
		if _, err := c.Post(svc, "/snapshots/"+id+"/action", M{"os-reset_status": M{"status": a.Str("state")}}); err != nil {
			c.Error("Failed to set snapshot state: %s", err)
			result++
		}
	}
	upd := M{}
	for _, k := range []string{"name", "description"} {
		if a.Truthy(k) {
			upd[k] = a.Str(k)
		}
	}
	if len(upd) > 0 {
		if _, err := c.Put(svc, "/snapshots/"+id, M{"snapshot": upd}); err != nil {
			c.Error("Failed to update snapshot name or description: %s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("One or more of the set operations failed")
	}
	return nil, nil
}

// ---------------- backups ----------------

func backupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	v, err := sfind(c, fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	body := M{"volume_id": v["id"], "container": a.Raw("container"), "name": a.Raw("name"), "description": a.Raw("description"), "force": a.Bool("force"), "incremental": a.Bool("incremental")}
	if a.Truthy("snapshot") {
		s, err := sfind(c, fSnapshot, a.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		body["snapshot_id"] = s["id"]
	}
	if a.Truthy("properties") {
		if !c.SupportsMV(svc, "3.43") {
			return nil, app.Errorf("--os-volume-api-version 3.43 or greater is required to support the --property option")
		}
		body["metadata"] = a.Dict("properties")
	}
	if a.Truthy("availability_zone") {
		if !c.SupportsMV(svc, "3.51") {
			return nil, app.Errorf("--os-volume-api-version 3.51 or greater is required to support the --availability-zone option")
		}
		body["availability_zone"] = a.Str("availability_zone")
	}
	o, err := c.PostKey(svc, "/backups", "backup", M{"backup": body})
	if err != nil {
		return nil, err
	}
	d := app.SDK("volume.Backup", o)
	for k, v := range body {
		if d[k] == nil && k != "incremental" {
			d[k] = v
		}
	}
	return app.ShowPairs("id", d["id"], "name", d["name"], "volume_id", d["volume_id"]), nil
}

func backupDelete(c *app.Ctx) (any, error) {
	a := c.Args
	return nil, deleteLoop(c, a.List("backups"), "Failed to delete backup with name or ID '%s': %s", "%d of %d backups failed to delete.", func(n string) error {
		b, err := sfind(c, fBackup, n)
		if err != nil {
			return err
		}
		if a.Bool("force") {
			_, err = c.Post(svc, "/backups/"+app.Str(b["id"])+"/action", M{"os-force_delete": nil})
		} else {
			err = c.Delete(svc, "/backups/"+app.Str(b["id"]))
		}
		return err
	})
}

func backupList(c *app.Ctx) (any, error) {
	a := c.Args
	cache := volumeCache(c)
	q := url.Values{}
	for _, k := range []string{"name", "status"} {
		if a.IsSet(k) {
			q.Set(k, a.Str(k))
		}
	}
	if a.Truthy("volume") {
		v, err := sfind(c, fVolume, a.Str("volume"))
		if err != nil {
			if _, ok := err.(*app.CommandError); !ok {
				return nil, err
			}
			q.Set("volume_id", a.Str("volume"))
		} else {
			q.Set("volume_id", app.Str(v["id"]))
		}
	}
	q.Set("all_tenants", app.PyBool(a.Bool("all_projects")))
	if a.Truthy("marker") {
		b, err := sfind(c, fBackup, a.Str("marker"))
		if err != nil {
			return nil, err
		}
		q.Set("marker", app.Str(b["id"]))
	}
	if a.IsSet("limit") {
		q.Set("limit", a.Str("limit"))
	}
	data, err := c.List(svc, "/backups/detail", "backups", q)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("volume.Backup", data)
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Description", Key: "description"}, {Header: "Status", Key: "status"},
		{Header: "Size", Key: "size"}, {Header: "Incremental", Key: "is_incremental"}, {Header: "Created At", Key: "created_at"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Availability Zone", Key: "availability_zone"}, app.Col{Header: "Volume", Key: "volume_id", Fmt: volumeIDColumn(cache)}, app.Col{Header: "Container", Key: "container"})
	}
	if data == nil {
		data = []M{}
	}
	return app.MakeListNone(data, cols), nil
}

func backupRestore(c *app.Ctx) (any, error) {
	a := c.Args
	b, err := sfind(c, fBackup, a.Str("backup"))
	if err != nil {
		return nil, err
	}
	var volName, volID any
	if v, err := sfind(c, fVolume, a.Str("volume")); err != nil {
		volName = a.Raw("volume")
	} else {
		volID = v["id"]
		if !a.Bool("force") {
			return nil, app.Errorf("Volume '%s' already exists; if you want to restore the backup to it you need to specify the '--force' option", a.Str("volume"))
		}
	}
	body := M{}
	if volID != nil {
		body["volume_id"] = volID
	}
	if volName != nil {
		body["name"] = volName
	}
	o, err := c.PostKey(svc, "/backups/"+app.Str(b["id"])+"/restore", "restore", M{"restore": body})
	if err != nil {
		return nil, err
	}
	return app.ShowPairs("id", o["backup_id"], "volume_id", o["volume_id"], "volume_name", o["volume_name"]), nil
}

func backupSet(c *app.Ctx) (any, error) {
	a := c.Args
	b, err := sfind(c, fBackup, a.Str("backup"))
	if err != nil {
		return nil, err
	}
	id := app.Str(b["id"])
	result := 0
	if a.Truthy("state") {
		if _, err := c.Post(svc, "/backups/"+id+"/action", M{"os-reset_status": M{"status": a.Str("state")}}); err != nil {
			c.Error("Failed to set backup state: %s", err)
			result++
		}
	}
	upd := M{}
	for _, k := range []string{"name", "description"} {
		if a.Truthy(k) {
			if !c.SupportsMV(svc, "3.9") {
				return nil, app.Errorf("--os-volume-api-version 3.9 or greater is required to support the --%s option", k)
			}
			upd[k] = a.Str(k)
		}
	}
	if a.Bool("no_property") && !c.SupportsMV(svc, "3.43") {
		return nil, app.Errorf("--os-volume-api-version 3.43 or greater is required to support the --no-property option")
	}
	if len(a.Dict("properties")) > 0 && !c.SupportsMV(svc, "3.43") {
		return nil, app.Errorf("--os-volume-api-version 3.43 or greater is required to support the --property option")
	}
	if c.SupportsMV(svc, "3.43") {
		md := M{}
		if !a.Bool("no_property") {
			for k, v := range app.ToMapAny(b["metadata"]) {
				md[k] = v
			}
		}
		for k, v := range a.Dict("properties") {
			md[k] = v
		}
		upd["metadata"] = md
	}
	if len(upd) > 0 {
		if _, err := c.Put(svc, "/backups/"+id, M{"backup": upd}); err != nil {
			c.Error("%s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("One or more of the set operations failed")
	}
	return nil, nil
}

func backupUnset(c *app.Ctx) (any, error) {
	a := c.Args
	if !c.SupportsMV(svc, "3.43") {
		return nil, app.Errorf("--os-volume-api-version 3.43 or greater is required to support the --property option")
	}
	b, err := sfind(c, fBackup, a.Str("backup"))
	if err != nil {
		return nil, err
	}
	md := M{}
	for k, v := range app.ToMapAny(b["metadata"]) {
		md[k] = v
	}
	for _, k := range a.List("properties") {
		if _, ok := md[k]; !ok {
			c.Warn("'%s' is not a valid property for backup '%s'", k, a.Str("backup"))
			continue
		}
		delete(md, k)
	}
	for _, k := range output.SortedKeys(md) {
		if err := c.Delete(svc, "/backups/"+app.Str(b["id"])+"/metadata/"+k); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func backupShow(c *app.Ctx) (any, error) {
	b, err := sfind(c, fBackup, c.Args.Str("backup"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("volume.Backup", b)
	var kv []any
	for _, k := range []string{"availability_zone", "container", "created_at", "data_timestamp", "description", "encryption_key_id", "fail_reason", "has_dependent_backups", "id",
		"is_incremental", "metadata", "name", "object_count", "project_id", "size", "snapshot_id", "status", "updated_at", "user_id", "volume_id"} {
		v, ok := d[k]
		if !ok {
			v = ""
		}
		kv = append(kv, k, v)
	}
	return app.ShowPairs(kv...), nil
}

// ---------------- volume types ----------------

func typeProperties(c *app.Ctx) M {
	a := c.Args
	p := M{}
	for k, v := range a.Dict("properties") {
		p[k] = v
	}
	if a.Bool("multiattach") {
		p["multiattach"] = "<is> True"
	}
	if a.Bool("cacheable") {
		p["cacheable"] = "<is> True"
	}
	if a.Bool("replicated") {
		p["replication_enabled"] = "<is> True"
	}
	if az := a.List("availability_zones"); len(az) > 0 {
		p["RESKEY:availability_zones"] = strings.Join(az, ",")
	}
	return p
}

func encryptionBody(c *app.Ctx, create bool) M {
	a := c.Args
	if create {
		loc := "front-end"
		if a.Truthy("encryption_control_location") {
			loc = a.Str("encryption_control_location")
		}
		return M{"provider": a.Raw("encryption_provider"), "cipher": a.Raw("encryption_cipher"), "key_size": a.Raw("encryption_key_size"), "control_location": loc}
	}
	body := M{}
	for _, k := range []string{"provider", "cipher", "key_size", "control_location"} {
		if a.IsSet("encryption_" + k) {
			body[k] = a.Raw("encryption_" + k)
		}
	}
	return body
}

func hasEncryptionOpts(c *app.Ctx) bool {
	a := c.Args
	return a.Truthy("encryption_provider") || a.Truthy("encryption_cipher") || a.Truthy("encryption_key_size") || a.Truthy("encryption_control_location")
}

func typeCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("project") && !(a.IsSet("is_public") && !a.Bool("is_public")) {
		return nil, app.Errorf("--project is only allowed with --private")
	}
	body := M{"name": a.Str("name"), "description": a.Raw("description"), "os-volume-type-access:is_public": true}
	if a.IsSet("is_public") {
		body["os-volume-type-access:is_public"] = a.Bool("is_public")
	}
	o, err := lreq(c, "POST", "/types", M{"volume_type": body}, nil)
	if err != nil {
		return nil, err
	}
	t := app.ToMapAny(o["volume_type"])
	info := map[string]any{}
	for k, v := range t {
		if k != "extra_specs" && k != "os-volume-type-access:is_public" {
			info[k] = v
		}
	}
	id := app.Str(t["id"])
	if a.Truthy("project") {
		err := func() error {
			pid, err := projectID(c, a.Str("project"), a.Str("project_domain"))
			if err != nil {
				return err
			}
			_, err = lreq(c, "POST", "/types/"+id+"/action", M{"addProjectAccess": M{"project": pid}}, nil)
			return err
		}()
		if err != nil {
			c.Error("Failed to add project %s access to type: %s", a.Str("project"), err)
		}
	}
	if p := typeProperties(c); len(p) > 0 {
		r, err := lreq(c, "POST", "/types/"+id+"/extra_specs", M{"extra_specs": p}, nil)
		if err != nil {
			return nil, err
		}
		info["properties"] = app.FDict(r["extra_specs"])
	}
	if hasEncryptionOpts(c) {
		err := func() error {
			if !a.Truthy("encryption_provider") {
				return app.Errorf("'--encryption-provider' should be specified while creating a new encryption type")
			}
			r, err := lreq(c, "POST", "/types/"+id+"/encryption", M{"encryption": encryptionBody(c, true)}, nil)
			if err != nil {
				return err
			}
			enc := M{}
			for k, v := range app.ToMapAny(r["encryption"]) {
				if k != "volume_type_id" {
					enc[k] = v
				}
			}
			info["encryption"] = app.FDict(enc)
			return nil
		}()
		if err != nil {
			c.Error("Failed to set encryption information for this volume type: %s", err)
		}
	}
	return app.ShowMap(info), nil
}

func encryptionColumn(data map[string]M) func(any) any {
	return func(v any) any {
		return output.FuncColumn{V: v, H: func(v any) string {
			if e, ok := data[app.Str(v)]; ok && len(e) > 0 {
				return output.FormatDict(e, "")
			}
			return "-"
		}, M: func(v any) any {
			if e, ok := data[app.Str(v)]; ok {
				return e
			}
			return nil
		}}
	}
}

func typeList(c *app.Ctx) (any, error) {
	a := c.Args
	var data []M
	if a.Bool("default") {
		o, err := lreq(c, "GET", "/types/default", nil, nil)
		if err != nil {
			return nil, err
		}
		data = []M{app.ToMapAny(o["volume_type"])}
	} else {
		q := url.Values{}
		if p := typeProperties(c); len(p) > 0 {
			if !legacyGE(c, "3.52") {
				return nil, app.Errorf("--os-volume-api-version 3.52 or greater is required to use the '--property' option or any of the alias options")
			}
			q.Set("extra_specs", output.PyRepr(p))
		}
		if a.IsSet("is_public") {
			q.Set("is_public", app.PyBool(a.Bool("is_public")))
		} else {
			q.Set("is_public", "None")
		}
		o, err := lreq(c, "GET", "/types", nil, q)
		if err != nil {
			return nil, err
		}
		data = app.ToMaps(o["volume_types"])
	}
	var cols []app.Col
	if a.Bool("long") {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Is Public", Key: "is_public"}, {Header: "Description", Key: "description"}, {Header: "Properties", Key: "extra_specs", Fmt: app.FDict}}
	} else {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Is Public", Key: "is_public"}}
	}
	if a.Bool("encryption_type") {
		enc := map[string]M{}
		o, err := lreq(c, "GET", "/types", nil, nil)
		if err != nil {
			return nil, err
		}
		for _, t := range app.ToMaps(o["volume_types"]) {
			r, err := lreq(c, "GET", "/types/"+app.Str(t["id"])+"/encryption", nil, nil)
			if err != nil || len(r) == 0 {
				continue
			}
			e := M{}
			for k, v := range r {
				switch k {
				case "deleted", "created_at", "updated_at", "deleted_at", "volume_type_id":
				default:
					e[k] = v
				}
			}
			enc[app.Str(r["volume_type_id"])] = e
		}
		cols = append(cols, app.Col{Header: "Encryption", Key: "id", Fmt: encryptionColumn(enc)})
	}
	return app.MakeList(data, cols), nil
}

func findType(c *app.Ctx, name string) (M, error) {
	f := fType
	return lfindTypes(c, f, name)
}

// lfindTypes: cinderclient lists types with is_public=None.
func lfindTypes(c *app.Ctx, f app.Finder, name string) (M, error) {
	r, err := c.Request(svc, "GET", "/types/"+url.PathEscape(name), nil, nil, legacy(c))
	if err == nil {
		m, _ := r.JSON()
		if o, ok := m["volume_type"].(M); ok {
			return o, nil
		}
	}
	o, err := lreq(c, "GET", "/types", nil, url.Values{"is_public": {"None"}, "name": {name}})
	if err != nil {
		return nil, err
	}
	var matches []M
	for _, t := range app.ToMaps(o["volume_types"]) {
		if app.Str(t["name"]) == name {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, app.Errorf("No volumetype with a name or ID of '%s' exists.", name)
	}
	return nil, app.Errorf("More than one volumetype exists with the name '%s'.", name)
}

func typeSet(c *app.Ctx) (any, error) {
	a := c.Args
	t, err := findType(c, a.Str("volume_type"))
	if err != nil {
		return nil, err
	}
	id := app.Str(t["id"])
	result := 0
	upd := M{}
	for _, k := range []string{"name", "description"} {
		if a.Truthy(k) {
			upd[k] = a.Str(k)
		}
	}
	if a.IsSet("is_public") {
		upd["is_public"] = a.Bool("is_public")
	}
	if len(upd) > 0 {
		if _, err := lreq(c, "PUT", "/types/"+id, M{"volume_type": upd}, nil); err != nil {
			c.Error("Failed to update volume type name or description: %s", err)
			result++
		}
	}
	if p := typeProperties(c); len(p) > 0 {
		if _, err := lreq(c, "POST", "/types/"+id+"/extra_specs", M{"extra_specs": p}, nil); err != nil {
			c.Error("Failed to set volume type properties: %s", err)
			result++
		}
	}
	if a.Truthy("project") {
		err := func() error {
			pid, err := projectID(c, a.Str("project"), a.Str("project_domain"))
			if err != nil {
				return err
			}
			_, err = lreq(c, "POST", "/types/"+id+"/action", M{"addProjectAccess": M{"project": pid}}, nil)
			return err
		}()
		if err != nil {
			c.Error("Failed to set volume type access to project: %s", err)
			result++
		}
	}
	if hasEncryptionOpts(c) {
		err := func() error {
			_, err := lreq(c, "PUT", "/types/"+id+"/encryption/provider", M{"encryption": encryptionBody(c, false)}, nil)
			if err != nil && strings.Contains(err.Error(), "404") {
				c.Warn("No existing encryption type found, creating new encryption type for this volume type ...")
				if !a.Truthy("encryption_provider") {
					return app.Errorf("'--encryption-provider' should be specified while creating a new encryption type")
				}
				_, err = lreq(c, "POST", "/types/"+id+"/encryption", M{"encryption": encryptionBody(c, true)}, nil)
			}
			return err
		}()
		if err != nil {
			c.Error("Failed to set encryption information for this volume type: %s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("Command Failed: One or more of the operations failed")
	}
	return nil, nil
}

func typeShow(c *app.Ctx) (any, error) {
	a := c.Args
	t, err := findType(c, a.Str("volume_type"))
	if err != nil {
		return nil, err
	}
	info := map[string]any{}
	for k, v := range t {
		info[k] = v
	}
	es := info["extra_specs"]
	if es == nil {
		es = M{}
	}
	delete(info, "extra_specs")
	info["properties"] = app.FDict(es)
	var access any
	if !app.Truthy(t["is_public"]) {
		o, err := lreq(c, "GET", "/types/"+app.Str(t["id"])+"/os-volume-type-access", nil, nil)
		if err != nil {
			c.Error("Failed to get access project list for volume type %s: %s", a.Str("volume_type"), err)
		} else {
			var ids []any
			for _, x := range app.ToMaps(o["volume_type_access"]) {
				ids = append(ids, x["project_id"])
			}
			if ids == nil {
				ids = []any{}
			}
			access = app.FList(ids)
		}
	}
	info["access_project_ids"] = access
	if a.Bool("encryption_type") {
		r, err := lreq(c, "GET", "/types/"+app.Str(t["id"])+"/encryption", nil, nil)
		if err != nil {
			c.Error("Failed to display the encryption information of this volume type: %s", err)
		} else {
			e := M{}
			for k, v := range r {
				if k != "volume_type_id" {
					e[k] = v
				}
			}
			info["encryption"] = app.FDict(e)
		}
	}
	delete(info, "os-volume-type-access:is_public")
	return app.ShowMap(info), nil
}

func typeUnset(c *app.Ctx) (any, error) {
	a := c.Args
	t, err := findType(c, a.Str("volume_type"))
	if err != nil {
		return nil, err
	}
	id := app.Str(t["id"])
	result := 0
	for _, k := range a.List("properties") {
		if _, err := lreq(c, "DELETE", "/types/"+id+"/extra_specs/"+k, nil, nil); err != nil {
			c.Error("Failed to unset volume type properties: %s", err)
			result++
			break
		}
	}
	if a.Truthy("project") {
		err := func() error {
			pid, err := projectID(c, a.Str("project"), a.Str("project_domain"))
			if err != nil {
				return err
			}
			_, err = lreq(c, "POST", "/types/"+id+"/action", M{"removeProjectAccess": M{"project": pid}}, nil)
			return err
		}()
		if err != nil {
			c.Error("Failed to remove volume type access from project: %s", err)
			result++
		}
	}
	if a.Bool("encryption_type") {
		if _, err := lreq(c, "DELETE", "/types/"+id+"/encryption/provider", nil, nil); err != nil {
			c.Error("Failed to remove the encryption type for this volume type: %s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("Command Failed: One or more of the operations failed")
	}
	return nil, nil
}
