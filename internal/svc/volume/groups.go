package volume

import (
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
)

var (
	fGroup     = app.Finder{Svc: svc, Path: "/groups", ListPath: "/groups/detail", Key: "group", ListKey: "groups", Resource: "Group"}
	fGroupType = app.Finder{Svc: svc, Path: "/group_types", Key: "group_type", ListKey: "group_types", Resource: "GroupType"}
	fGroupSnap = app.Finder{Svc: svc, Path: "/group_snapshots", Key: "group_snapshot", ListKey: "group_snapshots", Resource: "GroupSnapshot", NameFilter: "name"}
)

func needLegacy(c *app.Ctx, v, what string) error {
	if !legacyGE(c, v) {
		return app.Errorf("--os-volume-api-version %s or greater is required to support the '%s' command", v, what)
	}
	return nil
}

func cols(o M, pairs ...string) any {
	var kv []any
	for i := 0; i+1 < len(pairs); i += 2 {
		v, ok := o[pairs[i+1]]
		if !ok {
			v = ""
		}
		kv = append(kv, pairs[i], v)
	}
	return app.ShowPairs(kv...)
}

func formatGroup(g M) any {
	return cols(g, "ID", "id", "Status", "status", "Name", "name", "Description", "description", "Group Type", "group_type", "Volume Types", "volume_types",
		"Availability Zone", "availability_zone", "Created At", "created_at", "Volumes", "volumes", "Group Snapshot ID", "group_snapshot_id", "Source Group ID", "source_group_id")
}

func formatGroupType(g M) any {
	var kv []any
	for _, p := range [][2]string{{"ID", "id"}, {"Name", "name"}, {"Description", "description"}, {"Is Public", "is_public"}, {"Properties", "group_specs"}} {
		v, ok := g[p[1]]
		if !ok {
			v = ""
		}
		if p[1] == "group_specs" {
			v = app.FDict(v)
		}
		kv = append(kv, p[0], v)
	}
	return app.ShowPairs(kv...)
}

func getGroup(c *app.Ctx, id string, q url.Values) (M, error) {
	o, err := lreq(c, "GET", "/groups/"+id, nil, q)
	if err != nil {
		return nil, err
	}
	return app.ToMapAny(o["group"]), nil
}

func init() {
	r := app.Register
	r("volume group create", groupCreate)
	r("volume group delete", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.13", "volume group delete"); err != nil {
			return nil, err
		}
		g, err := lfind(c, fGroup, c.Args.Str("group"))
		if err != nil {
			return nil, err
		}
		_, err = lreq(c, "POST", "/groups/"+app.Str(g["id"])+"/action", M{"delete": M{"delete-volumes": c.Args.Bool("force")}}, nil)
		return nil, err
	})
	r("volume group set", groupSet)
	r("volume group list", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.13", "volume group list"); err != nil {
			return nil, err
		}
		q := url.Values{}
		cinderSearch(q, [][2]any{{"all_tenants", c.Args.Bool("all_projects")}})
		o, err := lreq(c, "GET", "/groups/detail", nil, q)
		if err != nil {
			return nil, err
		}
		return app.MakeList(app.ToMaps(o["groups"]), []app.Col{{Header: "ID", Key: "id"}, {Header: "Status", Key: "status"}, {Header: "Name", Key: "name"}}), nil
	})
	r("volume group show", groupShow)
	r("volume group failover", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.38", "volume group failover"); err != nil {
			return nil, err
		}
		g, err := lfind(c, fGroup, c.Args.Str("group"))
		if err != nil {
			return nil, err
		}
		_, err = lreq(c, "POST", "/groups/"+app.Str(g["id"])+"/action", M{"failover_replication": M{"allow_attached_volume": c.Args.Bool("allow_attached_volume"),
			"secondary_backend_id": c.Args.Raw("secondary_backend_id")}}, nil)
		return nil, err
	})
	r("volume group snapshot create", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.14") {
			return nil, app.Errorf("--os-volume-api-version 3.14 or greater is required to support the 'volume group snapshot create' command")
		}
		f := fGroup
		f.ListPath = "/groups"
		f.NameFilter = "name"
		g, err := c.Find(f, c.Args.Str("volume_group"))
		if err != nil {
			return nil, err
		}
		o, err := c.PostKey(svc, "/group_snapshots", "group_snapshot", M{"group_snapshot": M{"group_id": g["id"], "name": c.Args.Raw("name"), "description": c.Args.Raw("description")}})
		if err != nil {
			return nil, err
		}
		return formatGroupSnapshot(o), nil
	})
	r("volume group snapshot delete", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.14") {
			return nil, app.Errorf("--os-volume-api-version 3.14 or greater is required to support the 'volume group snapshot delete' command")
		}
		s, err := c.Find(fGroupSnap, c.Args.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		return nil, c.Delete(svc, "/group_snapshots/"+app.Str(s["id"]))
	})
	r("volume group snapshot list", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.14") {
			return nil, app.Errorf("--os-volume-api-version 3.14 or greater is required to support the 'volume group snapshot list' command")
		}
		q := url.Values{}
		if c.Args.Bool("all_projects") {
			q.Set("all_tenants", "True")
		}
		data, err := c.List(svc, "/group_snapshots/detail", "group_snapshots", q)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("volume.GroupSnapshot", data), []app.Col{{Header: "ID", Key: "id"}, {Header: "Status", Key: "status"}, {Header: "Name", Key: "name"}}), nil
	})
	r("volume group snapshot show", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.14") {
			return nil, app.Errorf("--os-volume-api-version 3.14 or greater is required to support the 'volume group snapshot show' command")
		}
		f := fGroupSnap
		f.ListPath = "/group_snapshots/detail"
		s, err := c.Find(f, c.Args.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		return formatGroupSnapshot(s), nil
	})
	r("volume group type create", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.11", "volume group type create"); err != nil {
			return nil, err
		}
		o, err := lreq(c, "POST", "/group_types", M{"group_type": M{"name": c.Args.Str("name"), "description": c.Args.Raw("description"), "is_public": c.Args.Bool("is_public")}}, nil)
		if err != nil {
			return nil, err
		}
		return formatGroupType(app.ToMapAny(o["group_type"])), nil
	})
	r("volume group type delete", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.11", "volume group type delete"); err != nil {
			return nil, err
		}
		g, err := lfind(c, fGroupType, c.Args.Str("group_type"))
		if err != nil {
			return nil, err
		}
		_, err = lreq(c, "DELETE", "/group_types/"+app.Str(g["id"]), nil, nil)
		return nil, err
	})
	r("volume group type set", groupTypeSet)
	r("volume group type unset", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.11", "volume group type unset"); err != nil {
			return nil, err
		}
		g, err := lfind(c, fGroupType, c.Args.Str("group_type"))
		if err != nil {
			return nil, err
		}
		for _, k := range c.Args.List("properties") {
			if _, err := lreq(c, "DELETE", "/group_types/"+app.Str(g["id"])+"/group_specs/"+k, nil, nil); err != nil {
				return nil, err
			}
		}
		g, err = lfind(c, fGroupType, c.Args.Str("group_type"))
		if err != nil {
			return nil, err
		}
		return formatGroupType(g), nil
	})
	r("volume group type list", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.11", "volume group type list"); err != nil {
			return nil, err
		}
		var data []M
		if c.Args.Bool("show_default") {
			o, err := lreq(c, "GET", "/group_types/default", nil, nil)
			if err != nil {
				return nil, err
			}
			data = []M{app.ToMapAny(o["group_type"])}
		} else {
			o, err := lreq(c, "GET", "/group_types", nil, nil)
			if err != nil {
				return nil, err
			}
			data = app.ToMaps(o["group_types"])
		}
		return app.MakeList(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Is Public", Key: "is_public"}, {Header: "Properties", Key: "group_specs"}}), nil
	})
	r("volume group type show", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.11", "volume group type show"); err != nil {
			return nil, err
		}
		g, err := lfind(c, fGroupType, c.Args.Str("group"))
		if err != nil {
			return nil, err
		}
		return formatGroupType(g), nil
	})
	// messages
	r("volume message delete", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.3", "volume message delete"); err != nil {
			return nil, err
		}
		ids := c.Args.List("message_ids")
		failed := 0
		for _, id := range ids {
			if _, err := lreq(c, "DELETE", "/messages/"+id, nil, nil); err != nil {
				c.Error("Failed to delete message: %s", id)
				failed++
			}
		}
		if failed > 0 {
			return nil, app.Errorf("Failed to delete %d of %d messages.", failed, len(ids))
		}
		return nil, nil
	})
	r("volume message list", func(c *app.Ctx) (any, error) {
		a := c.Args
		if err := needLegacy(c, "3.3", "volume message list"); err != nil {
			return nil, err
		}
		q := url.Values{}
		if a.Truthy("project") {
			id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
			if err != nil {
				return nil, err
			}
			q.Set("project_id", id)
		}
		if a.Truthy("marker") {
			q.Set("marker", a.Str("marker"))
		}
		if a.Truthy("limit") {
			q.Set("limit", a.Str("limit"))
		}
		o, err := lreq(c, "GET", "/messages", nil, q)
		if err != nil {
			return nil, err
		}
		var cl []app.Col
		for _, h := range []string{"ID", "Event ID", "Resource Type", "Resource UUID", "Message Level", "User Message", "Request ID", "Created At", "Guaranteed Until"} {
			cl = append(cl, app.Col{Header: h})
		}
		return app.MakeList(app.ToMaps(o["messages"]), cl), nil
	})
	r("volume message show", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.3", "volume message show"); err != nil {
			return nil, err
		}
		o, err := lreq(c, "GET", "/messages/"+c.Args.Str("message_id"), nil, nil)
		if err != nil {
			return nil, err
		}
		return app.ShowMap(toMapAny(app.ToMapAny(o["message"]))), nil
	})
	// services
	r("volume service list", func(c *app.Ctx) (any, error) {
		a := c.Args
		q := url.Values{}
		if a.IsSet("host") {
			q.Set("host", a.Str("host"))
		}
		if a.IsSet("service") {
			q.Set("binary", a.Str("service"))
		}
		data, err := c.List(svc, "/os-services", "services", q)
		if err != nil {
			return nil, err
		}
		data = app.SDKList("volume.Service", data)
		cl := []app.Col{{Header: "Binary", Key: "binary"}, {Header: "Host", Key: "host"}, {Header: "Zone", Key: "availability_zone"}, {Header: "Status", Key: "status"},
			{Header: "State", Key: "state"}, {Header: "Updated At", Key: "updated_at"}}
		if c.SupportsMV(svc, "3.7") {
			cl = append(cl, app.Col{Header: "Cluster", Key: "cluster"})
		}
		if c.SupportsMV(svc, "3.49") {
			cl = append(cl, app.Col{Header: "Backend State", Key: "backend_state"})
		}
		if a.Bool("long") {
			cl = append(cl, app.Col{Header: "Disabled Reason", Key: "disabled_reason"})
		}
		return app.MakeListNone(data, cl), nil
	})
	r("volume service set", func(c *app.Ctx) (any, error) {
		a := c.Args
		if a.Truthy("disable_reason") && !a.Bool("disable") {
			return nil, app.Errorf("Cannot specify option --disable-reason without --disable specified.")
		}
		data, err := c.List(svc, "/os-services", "services", url.Values{"host": {a.Str("host")}})
		if err != nil {
			return nil, err
		}
		var found M
		for _, s := range data {
			if app.Str(s["binary"]) == a.Str("service") {
				found = s
			}
		}
		if found == nil {
			return nil, app.Errorf("No Service found for %s", a.Str("service"))
		}
		body := M{"host": found["host"], "binary": found["binary"]}
		if a.Bool("enable") {
			if _, err := c.Put(svc, "/os-services/enable", body); err != nil {
				return nil, err
			}
		}
		if a.Bool("disable") {
			action := "disable"
			if a.Truthy("disable_reason") {
				action = "disable-log-reason"
				body["disabled_reason"] = a.Str("disable_reason")
			}
			if _, err := c.Put(svc, "/os-services/"+action, body); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	// transfers
	r("volume transfer request accept", func(c *app.Ctx) (any, error) {
		base := transferBase(c)
		id := c.Args.Str("transfer_request")
		if t, err := lfind(c, transferFinder(c), id); err == nil {
			id = app.Str(t["id"])
		} else if _, ok := err.(*app.CommandError); !ok {
			return nil, err
		}
		o, err := lreq(c, "POST", base+"/"+id+"/accept", M{"accept": M{"auth_key": c.Args.Str("auth_key")}}, nil)
		if err != nil {
			return nil, err
		}
		return showInfo(app.ToMapAny(o["transfer"]), nil), nil
	})
	r("volume transfer request create", func(c *app.Ctx) (any, error) {
		a := c.Args
		body := M{}
		if a.IsSet("snapshots") {
			if !legacyGE(c, "3.55") {
				return nil, app.Errorf("--os-volume-api-version 3.55 or greater is required to support the '--(no-)snapshots' option")
			}
			body["no_snapshots"] = !a.Bool("snapshots")
		}
		v, err := lfind(c, fVolume, a.Str("volume"))
		if err != nil {
			return nil, err
		}
		body["volume_id"] = v["id"]
		body["name"] = a.Raw("name")
		o, err := lreq(c, "POST", transferBase(c), M{"transfer": body}, nil)
		if err != nil {
			return nil, err
		}
		return showInfo(app.ToMapAny(o["transfer"]), nil), nil
	})
	r("volume transfer request delete", func(c *app.Ctx) (any, error) {
		return nil, deleteLoop(c, c.Args.List("transfer_request"), "Failed to delete volume transfer request with name or ID '%s': %s", "%d of %d volume transfer requests failed to delete", func(n string) error {
			t, err := lfind(c, transferFinder(c), n)
			if err != nil {
				return err
			}
			_, err = lreq(c, "DELETE", transferBase(c)+"/"+app.Str(t["id"]), nil, nil)
			return err
		})
	})
	r("volume transfer request list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		cinderSearch(q, [][2]any{{"all_tenants", c.Args.Bool("all_projects")}})
		o, err := lreq(c, "GET", transferBase(c)+"/detail", nil, q)
		if err != nil {
			return nil, err
		}
		return app.MakeList(app.ToMaps(o["transfers"]), []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Volume", Key: "volume_id"}}), nil
	})
	r("volume transfer request show", func(c *app.Ctx) (any, error) {
		t, err := lfind(c, transferFinder(c), c.Args.Str("transfer_request"))
		if err != nil {
			return nil, err
		}
		return showInfo(t, nil), nil
	})
}

func transferBase(c *app.Ctx) string {
	if legacyGE(c, "3.55") {
		return "/volume-transfers"
	}
	return "/os-volume-transfer"
}

func transferFinder(c *app.Ctx) app.Finder {
	b := transferBase(c)
	return app.Finder{Svc: svc, Path: b, ListPath: b + "/detail", Key: "transfer", ListKey: "transfers", Resource: "VolumeTransfer"}
}

func formatGroupSnapshot(o M) any {
	d := app.SDK("volume.GroupSnapshot", o)
	return app.ShowPairs("ID", d["id"], "Status", d["status"], "Name", d["name"], "Description", d["description"], "Group", d["group_id"], "Group Type", d["group_type_id"])
}

func groupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("volume_group_type_legacy") {
		c.Warn("Passing volume group type and volume types as positional arguments is deprecated. Use the --volume-group-type and --volume-type option arguments instead.")
	}
	gt := a.Str("volume_group_type")
	if gt == "" {
		gt = a.Str("volume_group_type_legacy")
	}
	types := append(a.List("volume_types"), a.List("volume_types_legacy")...)
	if gt != "" {
		if err := needLegacy(c, "3.13", "volume group create"); err != nil {
			return nil, err
		}
		if len(types) == 0 {
			return nil, app.Errorf("--volume-types is a required argument when creating a group from group type.")
		}
		g, err := lfind(c, fGroupType, gt)
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, t := range types {
			o, err := findType(c, t)
			if err != nil {
				return nil, err
			}
			ids = append(ids, app.Str(o["id"]))
		}
		var vt []any
		for _, id := range strings.Split(strings.Join(ids, ","), ",") {
			vt = append(vt, id)
		}
		o, err := lreq(c, "POST", "/groups", M{"group": M{"name": a.Raw("name"), "description": a.Raw("description"), "group_type": g["id"], "volume_types": vt,
			"availability_zone": a.Raw("availability_zone")}}, nil)
		if err != nil {
			return nil, err
		}
		grp, err := getGroup(c, app.Str(app.ToMapAny(o["group"])["id"]), nil)
		if err != nil {
			return nil, err
		}
		return formatGroup(grp), nil
	}
	if !legacyGE(c, "3.14") {
		return nil, app.Errorf("--os-volume-api-version 3.14 or greater is required to support the 'volume group create [--source-group|--group-snapshot]' command")
	}
	if !a.IsSet("source_group") && !a.IsSet("group_snapshot") {
		return nil, app.Errorf("Either --source-group <source_group> or '--group-snapshot <group_snapshot>' needs to be provided to run the 'volume group create [--source-group|--group-snapshot]' command")
	}
	if a.Truthy("availability_zone") {
		c.Warn("'--availability-zone' option will not work if creating group from source.")
	}
	var src, snap any
	if a.Truthy("source_group") {
		g, err := lfind(c, fGroup, a.Str("source_group"))
		if err != nil {
			return nil, err
		}
		src = g["id"]
	}
	if a.Truthy("group_snapshot") {
		s, err := lfind(c, app.Finder{Svc: svc, Path: "/group_snapshots", ListPath: "/group_snapshots/detail", Key: "group_snapshot", ListKey: "group_snapshots", Resource: "GroupSnapshot"}, a.Str("group_snapshot"))
		if err != nil {
			return nil, err
		}
		snap = s["id"]
	}
	o, err := lreq(c, "POST", "/groups/action", M{"create-from-src": M{"name": a.Raw("name"), "description": a.Raw("description"), "group_snapshot_id": snap, "source_group_id": src}}, nil)
	if err != nil {
		return nil, err
	}
	grp, err := getGroup(c, app.Str(app.ToMapAny(o["group"])["id"]), nil)
	if err != nil {
		return nil, err
	}
	return formatGroup(grp), nil
}

func groupSet(c *app.Ctx) (any, error) {
	a := c.Args
	if err := needLegacy(c, "3.13", "volume group set"); err != nil {
		return nil, err
	}
	g, err := lfind(c, fGroup, a.Str("group"))
	if err != nil {
		return nil, err
	}
	id := app.Str(g["id"])
	if a.IsSet("enable_replication") {
		if !legacyGE(c, "3.38") {
			return nil, app.Errorf("--os-volume-api-version 3.38 or greater is required to support the '--enable-replication' or '--disable-replication' options")
		}
		action := "disable_replication"
		if a.Bool("enable_replication") {
			action = "enable_replication"
		}
		if _, err := lreq(c, "POST", "/groups/"+id+"/action", M{action: M{}}, nil); err != nil {
			return nil, err
		}
	}
	upd := M{}
	for _, k := range []string{"name", "description"} {
		if a.IsSet(k) {
			upd[k] = a.Str(k)
		}
	}
	if len(upd) > 0 {
		o, err := lreq(c, "PUT", "/groups/"+id, M{"group": upd}, nil)
		if err != nil {
			return nil, err
		}
		if ng, ok := o["group"].(M); ok {
			g = ng
		}
	}
	return formatGroup(g), nil
}

func groupShow(c *app.Ctx) (any, error) {
	a := c.Args
	if err := needLegacy(c, "3.13", "volume group show"); err != nil {
		return nil, err
	}
	q := url.Values{}
	if a.IsSet("show_volumes") {
		if !legacyGE(c, "3.25") {
			return nil, app.Errorf("--os-volume-api-version 3.25 or greater is required to support the '--(no-)volumes' option")
		}
		q.Set("list_volume", app.PyBool(a.Bool("show_volumes")))
	}
	if a.IsSet("show_replication_targets") && !legacyGE(c, "3.38") {
		return nil, app.Errorf("--os-volume-api-version 3.38 or greater is required to support the '--(no-)replication-targets' option")
	}
	g, err := lfind(c, fGroup, a.Str("group"))
	if err != nil {
		return nil, err
	}
	g, err = getGroup(c, app.Str(g["id"]), q)
	if err != nil {
		return nil, err
	}
	if a.Bool("show_replication_targets") {
		if _, err := lreq(c, "POST", "/groups/"+app.Str(g["id"])+"/action", M{"list_replication_targets": M{}}, nil); err != nil {
			return nil, err
		}
	}
	return formatGroup(g), nil
}

func groupTypeSet(c *app.Ctx) (any, error) {
	a := c.Args
	if err := needLegacy(c, "3.11", "volume group type set"); err != nil {
		return nil, err
	}
	g, err := lfind(c, fGroupType, a.Str("group_type"))
	if err != nil {
		return nil, err
	}
	id := app.Str(g["id"])
	errs := 0
	upd := M{}
	for _, k := range []string{"name", "description"} {
		if a.IsSet(k) {
			upd[k] = a.Str(k)
		}
	}
	if a.IsSet("is_public") {
		upd["is_public"] = a.Bool("is_public")
	}
	if len(upd) > 0 {
		o, err := lreq(c, "PUT", "/group_types/"+id, M{"group_type": upd}, nil)
		if err != nil {
			c.Error("Failed to update group type: %s", err)
			errs++
		} else if ng, ok := o["group_type"].(M); ok {
			g = ng
		}
	}
	if a.Bool("no_property") {
		o, err := lreq(c, "GET", "/group_types/"+id+"/group_specs", nil, nil)
		if err == nil {
			for _, k := range app.SortedKeysOf(app.ToMapAny(o["group_specs"])) {
				if _, err = lreq(c, "DELETE", "/group_types/"+id+"/group_specs/"+k, nil, nil); err != nil {
					break
				}
			}
		}
		if err != nil {
			c.Error("Failed to clear group type properties: %s", err)
			errs++
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		if _, err := lreq(c, "POST", "/group_types/"+id+"/group_specs", M{"group_specs": p}, nil); err != nil {
			c.Error("Failed to set group type properties: %s", err)
			errs++
		}
	}
	if errs > 0 {
		return nil, app.Errorf("")
	}
	return formatGroupType(g), nil
}
