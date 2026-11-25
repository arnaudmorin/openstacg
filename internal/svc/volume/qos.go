package volume

import (
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
)

var (
	fQoS   = app.Finder{Svc: svc, Path: "/qos-specs", Key: "qos_specs", ListKey: "qos_specs", Resource: "QoSSpecs"}
	fCG    = app.Finder{Svc: svc, Path: "/consistencygroups", ListPath: "/consistencygroups/detail", Key: "consistencygroup", ListKey: "consistencygroups", Resource: "ConsistencyGroup"}
	fCGSnp = app.Finder{Svc: svc, Path: "/cgsnapshots", ListPath: "/cgsnapshots/detail", Key: "cgsnapshot", ListKey: "cgsnapshots", Resource: "Cgsnapshot"}
)

func findCG(c *app.Ctx, name string) (M, error) { return lfind(c, fCG, name) }

func init() {
	r := app.Register
	r("volume qos associate", func(c *app.Ctx) (any, error) {
		q, err := lfind(c, fQoS, c.Args.Str("qos_spec"))
		if err != nil {
			return nil, err
		}
		t, err := findType(c, c.Args.Str("volume_type"))
		if err != nil {
			return nil, err
		}
		_, err = lreq(c, "GET", "/qos-specs/"+app.Str(q["id"])+"/associate", nil, url.Values{"vol_type_id": {app.Str(t["id"])}})
		return nil, err
	})
	r("volume qos create", func(c *app.Ctx) (any, error) {
		specs := M{"consumer": c.Args.Str("consumer")}
		for k, v := range c.Args.Dict("property") {
			specs[k] = v
		}
		body := M{"name": c.Args.Str("name")}
		for k, v := range specs {
			body[k] = v
		}
		o, err := lreq(c, "POST", "/qos-specs", M{"qos_specs": body}, nil)
		if err != nil {
			return nil, err
		}
		return showInfo(app.ToMapAny(o["qos_specs"]), func(i map[string]any) {
			i["properties"] = app.FDict(i["specs"])
			delete(i, "specs")
		}), nil
	})
	r("volume qos delete", func(c *app.Ctx) (any, error) {
		return nil, deleteLoop(c, c.Args.List("qos_specs"), "Failed to delete QoS specification with name or ID '%s': %s", "%d of %d QoS specifications failed to delete.", func(n string) error {
			q, err := lfind(c, fQoS, n)
			if err != nil {
				return err
			}
			_, err = lreq(c, "DELETE", "/qos-specs/"+app.Str(q["id"]), nil, url.Values{"force": {app.PyBool(c.Args.Bool("force"))}})
			return err
		})
	})
	r("volume qos disassociate", func(c *app.Ctx) (any, error) {
		q, err := lfind(c, fQoS, c.Args.Str("qos_spec"))
		if err != nil {
			return nil, err
		}
		id := app.Str(q["id"])
		if c.Args.Truthy("volume_type") {
			t, err := findType(c, c.Args.Str("volume_type"))
			if err != nil {
				return nil, err
			}
			_, err = lreq(c, "GET", "/qos-specs/"+id+"/disassociate", nil, url.Values{"vol_type_id": {app.Str(t["id"])}})
			return nil, err
		} else if c.Args.Bool("all") {
			_, err = lreq(c, "GET", "/qos-specs/"+id+"/disassociate_all", nil, nil)
		}
		return nil, err
	})
	r("volume qos list", func(c *app.Ctx) (any, error) {
		o, err := lreq(c, "GET", "/qos-specs", nil, nil)
		if err != nil {
			return nil, err
		}
		specs := app.ToMaps(o["qos_specs"])
		for _, q := range specs {
			a, err := lreq(c, "GET", "/qos-specs/"+app.Str(q["id"])+"/associations", nil, nil)
			if err != nil {
				if strings.Contains(err.Error(), "404") {
					q["associations"] = nil
					continue
				}
				return nil, err
			}
			var names []any
			for _, x := range app.ToMaps(a["qos_associations"]) {
				names = append(names, x["name"])
			}
			if names != nil {
				q["associations"] = names
			}
		}
		return app.MakeList(specs, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Consumer", Key: "consumer"},
			{Header: "Associations", Key: "associations", Fmt: app.FList}, {Header: "Properties", Key: "specs", Fmt: app.FDict}}), nil
	})
	r("volume qos set", func(c *app.Ctx) (any, error) {
		q, err := lfind(c, fQoS, c.Args.Str("qos_spec"))
		if err != nil {
			return nil, err
		}
		id := app.Str(q["id"])
		result := 0
		if c.Args.Bool("no_property") {
			var keys []any
			for _, k := range app.SortedKeysOf(app.ToMapAny(q["specs"])) {
				keys = append(keys, k)
			}
			if _, err := lreq(c, "PUT", "/qos-specs/"+id+"/delete_keys", M{"keys": keys}, nil); err != nil {
				c.Error("Failed to clean qos properties: %s", err)
				result++
			}
		}
		if p := c.Args.Dict("property"); len(p) > 0 {
			if _, err := lreq(c, "PUT", "/qos-specs/"+id, M{"qos_specs": p}, nil); err != nil {
				c.Error("Failed to set qos property: %s", err)
				result++
			}
		}
		if result > 0 {
			return nil, app.Errorf("One or more of the set operations failed")
		}
		return nil, nil
	})
	r("volume qos show", func(c *app.Ctx) (any, error) {
		q, err := lfind(c, fQoS, c.Args.Str("qos_spec"))
		if err != nil {
			return nil, err
		}
		a, err := lreq(c, "GET", "/qos-specs/"+app.Str(q["id"])+"/associations", nil, nil)
		if err != nil {
			return nil, err
		}
		var names []any
		for _, x := range app.ToMaps(a["qos_associations"]) {
			names = append(names, x["name"])
		}
		return showInfo(q, func(i map[string]any) {
			if names != nil {
				i["associations"] = app.FList(names)
			}
			i["properties"] = app.FDict(i["specs"])
			delete(i, "specs")
		}), nil
	})
	r("volume qos unset", func(c *app.Ctx) (any, error) {
		q, err := lfind(c, fQoS, c.Args.Str("qos_spec"))
		if err != nil {
			return nil, err
		}
		if p := c.Args.List("property"); len(p) > 0 {
			var keys []any
			for _, k := range p {
				keys = append(keys, k)
			}
			_, err = lreq(c, "PUT", "/qos-specs/"+app.Str(q["id"])+"/delete_keys", M{"keys": keys}, nil)
		}
		return nil, err
	})

	// consistency groups
	findVols := func(c *app.Ctx) (int, string) {
		failed := 0
		ids := ""
		for _, v := range c.Args.List("volumes") {
			o, err := lfind(c, fVolume, v)
			if err != nil {
				failed++
				c.Error("Failed to find volume with name or ID '%s':%s", v, err)
				continue
			}
			ids += app.Str(o["id"]) + ","
		}
		return failed, ids
	}
	cgUpdate := func(c *app.Ctx, key, verb string) (any, error) {
		failed, ids := findVols(c)
		if failed > 0 {
			c.Error("%d of %d volumes failed to %s.", failed, len(c.Args.List("volumes")), verb)
		}
		if ids != "" {
			g, err := findCG(c, c.Args.Str("consistency_group"))
			if err != nil {
				return nil, err
			}
			_, err = lreq(c, "PUT", "/consistencygroups/"+app.Str(g["id"]), M{"consistencygroup": M{key: strings.TrimRight(ids, ",")}}, nil)
			return nil, err
		}
		return nil, nil
	}
	r("consistency group add volume", func(c *app.Ctx) (any, error) { return cgUpdate(c, "add_volumes", "add") })
	r("consistency group remove volume", func(c *app.Ctx) (any, error) { return cgUpdate(c, "remove_volumes", "remove") })
	r("consistency group create", func(c *app.Ctx) (any, error) {
		a := c.Args
		var o M
		var err error
		if a.Truthy("volume_type") {
			t, err := findType(c, a.Str("volume_type"))
			if err != nil {
				return nil, err
			}
			o, err = lreq(c, "POST", "/consistencygroups", M{"consistencygroup": M{"name": a.Raw("name"), "description": a.Raw("description"), "volume_types": t["id"],
				"user_id": nil, "project_id": nil, "availability_zone": a.Raw("availability_zone"), "status": "creating"}}, nil)
			if err != nil {
				return nil, err
			}
		} else {
			if a.Truthy("availability_zone") {
				c.Warn("'--availability-zone' option will not work if creating consistency group from source")
			}
			var src, snap any
			if a.Truthy("source") {
				g, err := findCG(c, a.Str("source"))
				if err != nil {
					return nil, err
				}
				src = g["id"]
			} else if a.Truthy("snapshot") {
				s, err := lfind(c, fCGSnp, a.Str("snapshot"))
				if err != nil {
					return nil, err
				}
				snap = s["id"]
			}
			o, err = lreq(c, "POST", "/consistencygroups/create_from_src", M{"consistencygroup-from-src": M{"name": a.Raw("name"), "description": a.Raw("description"),
				"cgsnapshot_id": snap, "source_cgid": src, "user_id": nil, "project_id": nil, "status": "creating"}}, nil)
			if err != nil {
				return nil, err
			}
		}
		return app.ShowMap(toMapAny(app.ToMapAny(o["consistencygroup"]))), nil
	})
	r("consistency group delete", func(c *app.Ctx) (any, error) {
		items := c.Args.List("consistency_groups")
		failed := 0
		for _, n := range items {
			g, err := findCG(c, n)
			if err == nil {
				_, err = lreq(c, "POST", "/consistencygroups/"+app.Str(g["id"])+"/delete", M{"consistencygroup": M{"force": c.Args.Bool("force")}}, nil)
			}
			if err != nil {
				failed++
				c.Error("Failed to delete consistency group with name or ID '%s':%s", n, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d consistency groups failed to delete.", failed, len(items))
		}
		return nil, nil
	})
	r("consistency group list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		if c.Args.Bool("all_projects") {
			q.Set("all_tenants", "True")
		}
		o, err := lreq(c, "GET", "/consistencygroups/detail", nil, q)
		if err != nil {
			return nil, err
		}
		cols := []app.Col{{Header: "ID"}, {Header: "Status"}, {Header: "Name"}}
		if c.Args.Bool("long") {
			cols = []app.Col{{Header: "ID"}, {Header: "Status"}, {Header: "Availability Zone"}, {Header: "Name"}, {Header: "Description"}, {Header: "Volume Types", Fmt: app.FList}}
		}
		return app.MakeList(app.ToMaps(o["consistencygroups"]), cols), nil
	})
	r("consistency group set", func(c *app.Ctx) (any, error) {
		upd := M{}
		for _, k := range []string{"name", "description"} {
			if c.Args.Truthy(k) {
				upd[k] = c.Args.Str(k)
			}
		}
		if len(upd) == 0 {
			return nil, nil
		}
		g, err := findCG(c, c.Args.Str("consistency_group"))
		if err != nil {
			return nil, err
		}
		_, err = lreq(c, "PUT", "/consistencygroups/"+app.Str(g["id"]), M{"consistencygroup": upd}, nil)
		return nil, err
	})
	r("consistency group show", func(c *app.Ctx) (any, error) {
		g, err := findCG(c, c.Args.Str("consistency_group"))
		if err != nil {
			return nil, err
		}
		return app.ShowMap(toMapAny(g)), nil
	})
	r("consistency group snapshot create", func(c *app.Ctx) (any, error) {
		a := c.Args
		cg := a.Str("consistency_group")
		if cg == "" {
			cg = a.Str("snapshot_name")
		}
		g, err := findCG(c, cg)
		if err != nil {
			return nil, err
		}
		o, err := lreq(c, "POST", "/cgsnapshots", M{"cgsnapshot": M{"consistencygroup_id": g["id"], "name": a.Raw("snapshot_name"), "description": a.Raw("description"),
			"user_id": nil, "project_id": nil, "status": "creating"}}, nil)
		if err != nil {
			return nil, err
		}
		return app.ShowMap(toMapAny(app.ToMapAny(o["cgsnapshot"]))), nil
	})
	r("consistency group snapshot delete", func(c *app.Ctx) (any, error) {
		items := c.Args.List("consistency_group_snapshot")
		failed := 0
		for _, n := range items {
			s, err := lfind(c, fCGSnp, n)
			if err == nil {
				_, err = lreq(c, "DELETE", "/cgsnapshots/"+app.Str(s["id"]), nil, nil)
			}
			if err != nil {
				failed++
				c.Error("Failed to delete consistency group snapshot with name or ID '%s': %s", n, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d consistency group snapshots failed to delete.", failed, len(items))
		}
		return nil, nil
	})
	r("consistency group snapshot list", func(c *app.Ctx) (any, error) {
		a := c.Args
		var cgid any
		if a.Truthy("consistency_group") {
			g, err := findCG(c, a.Str("consistency_group"))
			if err != nil {
				return nil, err
			}
			cgid = g["id"]
		}
		q := url.Values{}
		cinderSearch(q, [][2]any{{"all_tenants", a.Bool("all_projects")}, {"status", a.Raw("status")}, {"consistencygroup_id", cgid}})
		o, err := lreq(c, "GET", "/cgsnapshots/detail", nil, q)
		if err != nil {
			return nil, err
		}
		cols := []app.Col{{Header: "ID"}, {Header: "Status"}, {Header: "Name"}}
		if a.Bool("long") {
			cols = []app.Col{{Header: "ID"}, {Header: "Status"}, {Header: "ConsistencyGroup ID"}, {Header: "Name"}, {Header: "Description"}, {Header: "Created At"}}
		}
		return app.MakeList(app.ToMaps(o["cgsnapshots"]), cols), nil
	})
	r("consistency group snapshot show", func(c *app.Ctx) (any, error) {
		s, err := lfind(c, fCGSnp, c.Args.Str("consistency_group_snapshot"))
		if err != nil {
			return nil, err
		}
		return app.ShowMap(toMapAny(s)), nil
	})

	// hosts / backends
	r("volume host set", func(c *app.Ctx) (any, error) {
		if c.Args.Bool("enable") {
			if _, err := lreq(c, "PUT", "/os-services/thaw", M{"host": c.Args.Str("host")}, nil); err != nil {
				return nil, err
			}
		}
		if c.Args.Bool("disable") {
			if _, err := lreq(c, "PUT", "/os-services/freeze", M{"host": c.Args.Str("host")}, nil); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	r("volume backend capability show", func(c *app.Ctx) (any, error) {
		o, err := c.Get(svc, "/capabilities/"+c.Args.Str("host"), nil)
		if err != nil {
			return nil, err
		}
		props := app.ToMapAny(o["properties"])
		var rows []M
		for _, k := range app.KeysInOrderOf(props) {
			d := app.ToMapAny(props[k])
			d["key"] = k
			rows = append(rows, d)
		}
		return app.MakeList(rows, []app.Col{{Header: "Title"}, {Header: "Key"}, {Header: "Type"}, {Header: "Description"}}), nil
	})
	r("volume backend pool list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		if c.Args.Bool("long") {
			q.Set("detail", "True")
		}
		o, err := c.Get(svc, "/scheduler-stats/get_pools", q)
		if err != nil {
			return nil, err
		}
		data := app.SDKList("volume.Pools", app.ToMaps(o["pools"]))
		cols := []app.Col{{Header: "Name", Key: "name"}}
		if c.Args.Bool("long") {
			cols = append(cols, app.Col{Header: "Capabilities", Key: "capabilities", Fmt: app.FDict})
		}
		return app.MakeListNone(data, cols), nil
	})

	// attachments
	r("volume attachment create", attachmentCreate)
	r("volume attachment delete", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.27") {
			return nil, app.Errorf("--os-volume-api-version 3.27 or greater is required to support the 'volume attachment delete' command")
		}
		return nil, c.Delete(svc, "/attachments/"+c.Args.Str("attachment"))
	})
	r("volume attachment set", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.27") {
			return nil, app.Errorf("--os-volume-api-version 3.27 or greater is required to support the 'volume attachment set' command")
		}
		o, err := c.PutKey(svc, "/attachments/"+c.Args.Str("attachment"), "attachment", M{"attachment": M{"connector": connector(c)}})
		if err != nil {
			return nil, err
		}
		return formatAttachment(o), nil
	})
	r("volume attachment complete", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.44") {
			return nil, app.Errorf("--os-volume-api-version 3.44 or greater is required to support the 'volume attachment complete' command")
		}
		_, err := c.Post(svc, "/attachments/"+c.Args.Str("attachment")+"/action", M{"os-complete": nil})
		return nil, err
	})
	r("volume attachment list", func(c *app.Ctx) (any, error) {
		a := c.Args
		if !c.SupportsMV(svc, "3.27") {
			return nil, app.Errorf("--os-volume-api-version 3.27 or greater is required to support the 'volume attachment list' command")
		}
		var pid any
		if a.Truthy("project") {
			id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
			if err != nil {
				return nil, err
			}
			pid = id
		}
		q := url.Values{}
		cinderSearch(q, [][2]any{{"all_tenants", pid != nil || a.Bool("all_projects")}, {"project_id", pid}, {"status", a.Raw("status")}, {"volume_id", a.Raw("volume_id")}})
		if a.Truthy("marker") {
			q.Set("marker", a.Str("marker"))
		}
		if a.Truthy("limit") {
			q.Set("limit", a.Str("limit"))
		}
		data, err := c.List(svc, "/attachments", "attachments", q)
		if err != nil {
			return nil, err
		}
		data = app.SDKList("volume.Attachment", data)
		return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Volume ID", Key: "volume_id"}, {Header: "Server ID", Key: "instance"}, {Header: "Status", Key: "status"}}), nil
	})
	r("volume attachment show", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.27") {
			return nil, app.Errorf("--os-volume-api-version 3.27 or greater is required to support the 'volume attachment show' command")
		}
		o, err := c.GetKey(svc, "/attachments/"+c.Args.Str("attachment"), "attachment", nil)
		if err != nil {
			return nil, err
		}
		return formatAttachment(o), nil
	})
}

func toMapAny(m M) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func connector(c *app.Ctx) M {
	a := c.Args
	return M{"initiator": a.Raw("initiator"), "ip": a.Raw("ip"), "platform": a.Raw("platform"), "host": a.Raw("host"), "os_type": a.Raw("os_type"),
		"multipath": a.Bool("multipath"), "mountpoint": a.Raw("mountpoint")}
}

func formatAttachment(o M) any {
	d := app.SDK("volume.Attachment", o)
	return app.ShowPairs("ID", d["id"], "Volume ID", d["volume_id"], "Instance ID", d["instance"], "Status", d["status"], "Attach Mode", d["attach_mode"],
		"Attached At", d["attached_at"], "Detached At", d["detached_at"], "Properties", app.FDict(d["connection_info"]))
}

func attachmentCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if !c.SupportsMV(svc, "3.27") {
		return nil, app.Errorf("--os-volume-api-version 3.27 or greater is required to support the 'volume attachment create' command")
	}
	if a.Truthy("mode") && !c.SupportsMV(svc, "3.54") {
		return nil, app.Errorf("--os-volume-api-version 3.54 or greater is required to support the '--mode' option")
	}
	conn := M{}
	if a.Bool("connect") {
		conn = connector(c)
	} else if a.Truthy("initiator") || a.Truthy("ip") || a.Truthy("platform") || a.Truthy("host") || a.Bool("multipath") || a.Truthy("mountpoint") {
		return nil, app.Errorf("You must specify the --connect option for any of the connection-specific options such as --initiator to be valid")
	}
	v, err := sfind(c, fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	s, err := c.Find(app.Finder{Svc: "compute", Path: "/servers", ListPath: "/servers/detail", Key: "server", ListKey: "servers", Resource: "Server", NameFilter: "name"}, a.Str("server"))
	if err != nil {
		return nil, err
	}
	body := M{"volume_uuid": v["id"], "connector": conn, "instance_uuid": s["id"]}
	if a.Truthy("mode") {
		body["mode"] = a.Str("mode")
	}
	o, err := c.PostKey(svc, "/attachments", "attachment", M{"attachment": body})
	if err != nil {
		return nil, err
	}
	return formatAttachment(o), nil
}
