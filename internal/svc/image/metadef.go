package image

import (
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

func init() {
	r := app.Register
	r("image metadef namespace create", func(c *app.Ctx) (any, error) {
		o, err := c.Post(svc, "/metadefs/namespaces", nsBody(c))
		if err != nil {
			return nil, err
		}
		return app.ShowMap(formatNamespace(o)), nil
	})
	r("image metadef namespace delete", func(c *app.Ctx) (any, error) {
		items := c.Args.List("namespace")
		failed := 0
		for _, ns := range items {
			o, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(ns), nil)
			if err == nil {
				err = c.Delete(svc, "/metadefs/namespaces/"+pyQuote(app.Str(o["namespace"])))
			}
			if err != nil {
				failed++
				c.Error("Failed to delete namespace with name or ID '%s': %s", ns, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d namespace failed to delete.", failed, len(items))
		}
		return nil, nil
	})
	r("image metadef namespace list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		for _, k := range []string{"resource_types", "visibility"} {
			if c.Args.IsSet(k) {
				q.Set(k, c.Args.Str(k))
			}
		}
		data, err := c.List(svc, "/metadefs/namespaces", "namespaces", q)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("image.MetadefNamespace", data), []app.Col{{Header: "namespace", Key: "namespace"}}), nil
	})
	r("image metadef namespace set", func(c *app.Ctx) (any, error) {
		cur, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace")), nil)
		if err != nil {
			return nil, err
		}
		body := nsBody(c)
		for _, k := range []string{"namespace", "visibility", "protected", "display_name", "description"} {
			if _, ok := body[k]; !ok && cur[k] != nil {
				body[k] = cur[k]
			}
		}
		_, err = c.Put(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace")), body)
		return nil, err
	})
	r("image metadef namespace show", func(c *app.Ctx) (any, error) {
		o, err := c.SDKFetch(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace")), "", "MetadefNamespace", c.Args.Str("namespace"))
		if err != nil {
			return nil, err
		}
		return app.ShowMap(formatNamespace(o)), nil
	})
	r("image metadef resource type list", func(c *app.Ctx) (any, error) {
		r, err := c.Get(svc, "/metadefs/resource_types", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("image.MetadefResourceType", app.ToMaps(r["resource_types"])), []app.Col{{Header: "Name", Key: "name"}}), nil
	})
	r("image metadef resource type association create", func(c *app.Ctx) (any, error) {
		a := c.Args
		body := M{"name": a.Str("name")}
		if a.Truthy("properties_target") {
			body["properties_target"] = a.Str("properties_target")
		}
		o, err := c.Post(svc, "/metadefs/namespaces/"+pyQuote(a.Str("namespace"))+"/resource_types", body)
		if err != nil {
			return nil, err
		}
		d := app.SDK("image.MetadefResourceTypeAssociation", o)
		return app.SDKShow(d, nil, []string{"location"}, nil), nil
	})
	r("image metadef resource type association delete", func(c *app.Ctx) (any, error) {
		a := c.Args
		ns := a.Str("metadef_namespace")
		failed := 0
		for _, rt := range a.List("name") {
			err := func() error {
				n, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(ns), nil)
				if err != nil {
					return err
				}
				prot := app.Truthy(n["protected"])
				if prot && a.Bool("force") {
					n["protected"] = false
					if _, err := c.Put(svc, "/metadefs/namespaces/"+pyQuote(app.Str(n["namespace"])), n); err != nil {
						return err
					}
				}
				derr := c.Delete(svc, "/metadefs/namespaces/"+pyQuote(app.Str(n["namespace"]))+"/resource_types/"+rt)
				if prot {
					n["protected"] = true
					if _, err := c.Put(svc, "/metadefs/namespaces/"+pyQuote(app.Str(n["namespace"])), n); err != nil && derr == nil {
						derr = err
					}
				}
				return derr
			}()
			if err != nil {
				failed++
				c.Error("Failed to delete resource type with name or ID '%s': %s", rt, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d resource type failed to delete.", failed, len(ns))
		}
		return nil, nil
	})
	r("image metadef resource type association list", func(c *app.Ctx) (any, error) {
		r, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("metadef_namespace"))+"/resource_types", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("image.MetadefResourceTypeAssociation", app.ToMaps(r["resource_type_associations"])), []app.Col{{Header: "Name", Key: "name"}}), nil
	})
	r("image metadef object create", func(c *app.Ctx) (any, error) {
		n, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace")), nil)
		if err != nil {
			return nil, err
		}
		o, err := c.Post(svc, "/metadefs/namespaces/"+pyQuote(app.Str(n["namespace"]))+"/objects", M{"name": c.Args.Str("name")})
		if err != nil {
			return nil, err
		}
		return formatObject(o), nil
	})
	r("image metadef object show", func(c *app.Ctx) (any, error) {
		o, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace"))+"/objects/"+c.Args.Str("object"), nil)
		if err != nil {
			return nil, err
		}
		return formatObject(o), nil
	})
	r("image metadef object delete", func(c *app.Ctx) (any, error) {
		a := c.Args
		ns := a.Str("namespace")
		objs := a.List("objects")
		if len(objs) == 0 {
			return nil, c.Delete(svc, "/metadefs/namespaces/"+pyQuote(ns)+"/objects")
		}
		failed := 0
		for _, o := range objs {
			obj, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(ns)+"/objects/"+o, nil)
			if err == nil {
				err = c.Delete(svc, "/metadefs/namespaces/"+pyQuote(ns)+"/objects/"+app.Str(obj["name"]))
			}
			if err != nil {
				failed++
				c.Error("Failed to delete object with name or ID '%s': %s", o, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d object failed to delete.", failed, len(ns))
		}
		return nil, nil
	})
	r("image metadef object list", func(c *app.Ctx) (any, error) {
		r, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace"))+"/objects", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("image.MetadefObject", app.ToMaps(r["objects"])), []app.Col{{Header: "name", Key: "name"}, {Header: "description", Key: "description"}}), nil
	})
	r("image metadef object update", func(c *app.Ctx) (any, error) {
		a := c.Args
		path := "/metadefs/namespaces/" + a.Str("namespace") + "/objects/" + a.Str("object")
		o, err := c.Get(svc, path, nil)
		if err != nil {
			return nil, err
		}
		if a.Truthy("name") {
			o["name"] = a.Str("name")
		}
		_, err = c.Put(svc, path, o)
		return nil, err
	})
	r("image metadef object property show", func(c *app.Ctx) (any, error) {
		a := c.Args
		o, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(a.Str("namespace"))+"/objects/"+a.Str("object"), nil)
		if err != nil {
			return nil, err
		}
		p, ok := app.ToMapAny(o["properties"])[a.Str("property")].(M)
		if !ok {
			return nil, app.Errorf("Property %s not found in object %s.", a.Str("property"), a.Str("object"))
		}
		p["name"] = a.Str("property")
		return app.ShowMap(p), nil
	})
	r("image metadef property create", func(c *app.Ctx) (any, error) {
		a := c.Args
		body := M{"name": a.Raw("name"), "title": a.Raw("title"), "type": a.Raw("type")}
		var schema M
		if err := json.Unmarshal([]byte(a.Str("schema")), &schema); err != nil {
			return nil, app.Errorf("Failed to load JSON schema: %s", err)
		}
		for k, v := range schema {
			body[k] = v
		}
		o, err := c.Post(svc, "/metadefs/namespaces/"+pyQuote(a.Str("namespace"))+"/properties", body)
		if err != nil {
			return nil, err
		}
		o["namespace_name"] = a.Str("namespace")
		return app.ShowMap(formatProperty(o)), nil
	})
	r("image metadef property delete", func(c *app.Ctx) (any, error) {
		a := c.Args
		ns := a.Str("namespace")
		props := a.List("properties")
		if len(props) == 0 {
			return nil, c.Delete(svc, "/metadefs/namespaces/"+pyQuote(ns)+"/properties")
		}
		failed := 0
		for _, p := range props {
			if err := c.Delete(svc, "/metadefs/namespaces/"+pyQuote(ns)+"/properties/"+p); err != nil {
				failed++
				c.Error("Failed to delete property with name or ID '%s' from namespace '%s': %s", p, ns, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d properties failed to delete.", failed, len(ns))
		}
		return nil, nil
	})
	r("image metadef property list", func(c *app.Ctx) (any, error) {
		r, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(c.Args.Str("namespace"))+"/properties", nil)
		if err != nil {
			return nil, err
		}
		var data []M
		props := app.ToMapAny(r["properties"])
		for _, k := range output.KeysInOrder(props) {
			p := app.ToMapAny(props[k])
			m := M{"name": k}
			for kk, v := range p {
				m[kk] = v
			}
			data = append(data, app.SDK("image.MetadefProperty", m))
		}
		if data == nil {
			data = []M{}
		}
		return app.MakeListNone(data, []app.Col{{Header: "name", Key: "name"}, {Header: "title", Key: "title"}, {Header: "type", Key: "type"}}), nil
	})
	r("image metadef property set", func(c *app.Ctx) (any, error) {
		a := c.Args
		path := "/metadefs/namespaces/" + a.Str("namespace") + "/properties/" + a.Str("property")
		o, err := c.Get(svc, path, nil)
		if err != nil {
			return nil, err
		}
		o["namespace_name"] = a.Str("namespace")
		body := M{}
		for k, v := range formatProperty(o) {
			body[k] = v
		}
		for _, k := range []string{"name", "title", "type"} {
			if a.IsSet(k) {
				body[k] = a.Str(k)
			}
		}
		if a.Truthy("schema") {
			var schema M
			if err := json.Unmarshal([]byte(a.Str("schema")), &schema); err != nil {
				return nil, app.Errorf("Failed to load JSON schema: %s", err)
			}
			for k, v := range schema {
				body[k] = v
			}
		}
		delete(body, "namespace_name")
		if v, ok := body["is_readonly"]; ok {
			body["readonly"] = v
			delete(body, "is_readonly")
		}
		_, err = c.Put(svc, path, body)
		return nil, err
	})
	r("image metadef property show", func(c *app.Ctx) (any, error) {
		a := c.Args
		o, err := c.Get(svc, "/metadefs/namespaces/"+pyQuote(a.Str("namespace"))+"/properties/"+a.Str("property"), nil)
		if err != nil {
			return nil, err
		}
		o["namespace_name"] = a.Str("namespace")
		return app.ShowMap(formatProperty(o)), nil
	})
	// cache
	r("cached image list", func(c *app.Ctx) (any, error) {
		r, err := c.Get(svc, "/cache", nil)
		if err != nil {
			return nil, err
		}
		var data []M
		for _, k := range output.KeysInOrder(r) {
			switch k {
			case "cached_images":
				for _, im := range app.ToMaps(r[k]) {
					o := M{}
					for kk, v := range im {
						o[kk] = v
					}
					o["state"] = "cached"
					o["last_accessed"] = tsISO(im["last_accessed"])
					o["last_modified"] = tsISO(im["last_modified"])
					data = append(data, o)
				}
			case "queued_images":
				for _, id := range app.Slice(r[k]) {
					data = append(data, M{"image_id": id, "state": "queued", "last_accessed": "N/A", "last_modified": "N/A", "size": "N/A", "hits": "N/A"})
				}
			}
		}
		if data == nil {
			data = []M{}
		}
		return app.MakeList(data, []app.Col{{Header: "ID", Key: "image_id"}, {Header: "State", Key: "state"}, {Header: "Last Accessed (UTC)", Key: "last_accessed"},
			{Header: "Last Modified (UTC)", Key: "last_modified"}, {Header: "Size", Key: "size"}, {Header: "Hits", Key: "hits"}}), nil
	})
	r("cached image queue", func(c *app.Ctx) (any, error) {
		items := c.Args.List("images")
		failed := 0
		for _, n := range items {
			im, err := findImage(c, n)
			if err == nil {
				_, err = c.Request(svc, "PUT", "/cache/"+app.Str(im["id"]), nil, nil, nil)
			}
			if err != nil {
				failed++
				c.Error("Failed to queue image with name or ID '%s': %s", n, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("Failed to queue %d of %d images", failed, len(items))
		}
		return nil, nil
	})
	r("cached image delete", func(c *app.Ctx) (any, error) {
		items := c.Args.List("images")
		failed := 0
		for _, n := range items {
			im, err := findImage(c, n)
			if err == nil {
				err = c.Delete(svc, "/cache/"+app.Str(im["id"]))
			}
			if err != nil {
				failed++
				c.Error("Failed to delete image with name or ID '%s': %s", n, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("Failed to delete %d of %d images.", failed, len(items))
		}
		return nil, nil
	})
	r("cached image clear", func(c *app.Ctx) (any, error) {
		t := c.Args.Str("target")
		hdr := map[string]string{}
		if t != "" && t != "both" {
			hdr["x-image-cache-clear-target"] = t
		}
		if _, err := c.Request(svc, "DELETE", "/cache", nil, nil, hdr); err != nil {
			c.Error("Failed to clear image cache")
			return nil, app.Errorf("Failed to clear image cache")
		}
		return nil, nil
	})
	// tasks
	r("image task show", func(c *app.Ctx) (any, error) {
		o, err := c.Get(svc, "/tasks/"+c.Args.Str("task"), nil)
		if err != nil {
			return nil, err
		}
		d := app.SDK("image.Task", o)
		show := []string{"created_at", "expires_at", "id", "input", "message", "owner_id", "result", "status", "type", "updated_at"}
		info := map[string]any{}
		props := M{}
		isShow := map[string]bool{}
		for _, f := range show {
			info[f] = d[f]
			isShow[f] = true
		}
		for k, v := range d {
			if isShow[k] || k == "location" || k == "name" || k == "schema" {
				continue
			}
			props[k] = v
		}
		info["properties"] = app.FDict(props)
		return app.ShowMap(info), nil
	})
	r("image task list", func(c *app.Ctx) (any, error) {
		q := url.Values{}
		for _, k := range []string{"sort_key", "sort_dir", "limit", "marker", "type", "status"} {
			if c.Args.IsSet(k) {
				q.Set(k, c.Args.Str(k))
			}
		}
		data, err := c.List(svc, "/tasks", "tasks", q)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("image.Task", data), []app.Col{{Header: "ID", Key: "id"}, {Header: "Type", Key: "type"}, {Header: "Status", Key: "status"}, {Header: "Owner", Key: "owner_id"}}), nil
	})
}

func tsISO(v any) string {
	f, _ := strconv.ParseFloat(app.Str(v), 64)
	sec := int64(f)
	t := time.Unix(sec, int64((f-float64(sec))*1e9)).UTC()
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05")
	}
	return t.Format("2006-01-02T15:04:05.000000")
}

func nsBody(c *app.Ctx) M {
	a := c.Args
	body := M{}
	for _, k := range []string{"namespace", "display_name", "description"} {
		if a.IsSet(k) {
			body[k] = a.Str(k)
		}
	}
	if a.IsSet("is_protected") {
		body["protected"] = a.Raw("is_protected")
	}
	if a.IsSet("visibility") {
		body["visibility"] = a.Str("visibility")
	}
	return body
}

func formatNamespace(o M) map[string]any {
	show := map[string]bool{"created_at": true, "description": true, "display_name": true, "namespace": true, "owner": true, "protected": true, "schema": true, "updated_at": true, "visibility": true}
	info := map[string]any{}
	for k, v := range o {
		if v == nil {
			continue
		}
		switch {
		case show[k]:
			info[k] = v
		case k == "resource_type_associations":
			var names []any
			for _, rt := range app.ToMaps(v) {
				names = append(names, rt["name"])
			}
			if names == nil {
				names = []any{}
			}
			info[k] = names
		case k == "properties":
			var names []any
			for _, kk := range output.KeysInOrder(app.ToMapAny(v)) {
				names = append(names, kk)
			}
			if names == nil {
				names = []any{}
			}
			info[k] = names
		}
	}
	return info
}

func formatObject(o M) any {
	d := app.SDK("image.MetadefObject", o)
	var kv []any
	for _, f := range []string{"created_at", "description", "name", "namespace_name", "properties", "required", "updated_at"} {
		v, ok := d[f]
		if !ok {
			v = ""
		}
		kv = append(kv, f, v)
	}
	return app.ShowPairs(kv...)
}

func formatProperty(o M) map[string]any {
	d := M{}
	for k, v := range o {
		if v != nil {
			d[k] = v
		}
	}
	if v, ok := d["readonly"]; ok {
		d["is_readonly"] = v
	}
	out := map[string]any{}
	for _, k := range []string{"namespace_name", "name", "type", "title", "description", "operators", "default", "is_readonly", "minimum", "maximum", "enum", "pattern",
		"min_length", "max_length", "items", "require_unique_items", "min_items", "max_items", "allow_additional_items"} {
		if v, ok := d[k]; ok {
			out[k] = v
		}
	}
	return out
}
