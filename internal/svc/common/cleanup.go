package common

import (
	"net/url"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

type cleanupItem struct {
	typ, id, name string
	del           func() error
}

func projectCleanup(c *app.Ctx) (any, error) {
	a := c.Args
	if !a.Bool("auth_project") && !a.Truthy("project") {
		return nil, app.Errorf("local variable 'project_connect' referenced before assignment")
	}
	if a.Truthy("project") {
		p, err := findProjectSDK(c, a.Str("project"))
		if err != nil {
			return nil, err
		}
		if err := c.App.Rescope(app.Str(p["id"])); err != nil {
			return nil, err
		}
	}
	c.Info("Searching resources...")
	skip := map[string]bool{}
	for _, s := range a.List("skip_resource") {
		skip[s] = true
	}
	before := func(o M) bool {
		if a.Truthy("created_before") && app.Str(o["created_at"]) != "" && app.Str(o["created_at"]) > a.Str("created_before") {
			return false
		}
		if a.Truthy("updated_before") && app.Str(o["updated_at"]) != "" && app.Str(o["updated_at"]) > a.Str("updated_before") {
			return false
		}
		return true
	}
	pid := c.S().ProjectID()
	var items []cleanupItem
	add := func(key, typ, svc, listPath, listKey, delPrefix string, q url.Values, keep func(M) bool) {
		if skip[key] {
			return
		}
		if _, err := c.S().Endpoint(svc); err != nil {
			return
		}
		data, err := c.List(svc, listPath, listKey, q)
		if err != nil {
			return
		}
		for _, o := range data {
			if !before(o) || (keep != nil && keep(o)) {
				continue
			}
			o := o
			items = append(items, cleanupItem{typ: typ, id: app.Str(o["id"]), name: app.Str(o["name"]), del: func() error {
				return c.Delete(svc, delPrefix+"/"+app.Str(o["id"]))
			}})
		}
	}
	add("compute.server", "Server", "compute", "/servers/detail", "servers", "/servers", nil, nil)
	add("image.image", "Image", "image", "/images", "images", "/images", url.Values{"owner": {pid}}, nil)
	add("block_storage.backup", "Backup", "volume", "/backups/detail", "backups", "/backups", nil, nil)
	add("block_storage.snapshot", "Snapshot", "volume", "/snapshots/detail", "snapshots", "/snapshots", nil, nil)
	add("block_storage.volume", "Volume", "volume", "/volumes/detail", "volumes", "/volumes", nil, nil)
	q := url.Values{"project_id": {pid}}
	add("network.floating_ip", "FloatingIP", "network", "/floatingips", "floatingips", "/floatingips", q, nil)
	if !skip["network.router"] {
		if _, err := c.S().Endpoint("network"); err == nil {
			routers, _ := c.List("network", "/routers", "routers", q)
			for _, r := range routers {
				if !before(r) {
					continue
				}
				r := r
				items = append(items, cleanupItem{typ: "Router", id: app.Str(r["id"]), name: app.Str(r["name"]), del: func() error {
					ports, _ := c.List("network", "/ports", "ports", url.Values{"device_id": {app.Str(r["id"])}})
					for _, p := range ports {
						if strings.HasPrefix(app.Str(p["device_owner"]), "network:router_interface") {
							c.Put("network", "/routers/"+app.Str(r["id"])+"/remove_router_interface", M{"port_id": p["id"]})
						}
					}
					return c.Delete("network", "/routers/"+app.Str(r["id"]))
				}})
			}
		}
	}
	add("network.port", "Port", "network", "/ports", "ports", "/ports", q, func(p M) bool {
		o := app.Str(p["device_owner"])
		return strings.HasPrefix(o, "network:")
	})
	add("network.subnet", "Subnet", "network", "/subnets", "subnets", "/subnets", q, nil)
	add("network.network", "Network", "network", "/networks", "networks", "/networks", q, nil)
	add("network.security_group", "SecurityGroup", "network", "/security-groups", "security_groups", "/security-groups", q, func(s M) bool { return app.Str(s["name"]) == "default" })
	if !skip["object_store.container"] {
		if ep, err := c.S().Endpoint("object"); err == nil {
			r, err := c.S().Do(cloud.Req{Method: "GET", URL: ep + "?format=json"})
			if err == nil {
				v, _ := r.JSONAny()
				for _, ct := range app.ToMaps(v) {
					name := app.Str(ct["name"])
					items = append(items, cleanupItem{typ: "Container", id: name, name: name, del: func() error {
						or, err := c.S().Do(cloud.Req{Method: "GET", URL: ep + "/" + url.PathEscape(name) + "?format=json"})
						if err == nil {
							ov, _ := or.JSONAny()
							for _, ob := range app.ToMaps(ov) {
								c.S().Do(cloud.Req{Method: "DELETE", URL: ep + "/" + url.PathEscape(name) + "/" + app.Str(ob["name"])})
							}
						}
						_, err = c.S().Do(cloud.Req{Method: "DELETE", URL: ep + "/" + url.PathEscape(name)})
						return err
					}})
				}
			}
		}
	}
	l := app.MakeList(nil, []app.Col{{Header: "Type"}, {Header: "ID"}, {Header: "Name"}})
	for _, it := range items {
		l.Rows = append(l.Rows, []any{it.typ, it.id, it.name})
	}
	if err := output.EmitList(c.Out, l, output.Opts{Format: "table", Quote: "nonnumeric"}); err != nil {
		return nil, err
	}
	if a.Bool("dry_run") {
		return nil, nil
	}
	if !a.Bool("auto_approve") {
		for {
			ans, err := cloud.PromptPassword("These resources will be deleted. Are you sure [y/n]: ")
			if err != nil {
				return nil, err
			}
			if ans == "y" || ans == "Y" || ans == "yes" {
				break
			}
			if ans == "n" || ans == "N" || ans == "no" {
				return nil, nil
			}
		}
	}
	c.Warn("Deleting resources")
	for _, it := range items {
		if err := it.del(); err != nil {
			c.Info("Failed to delete %s %s: %s", it.typ, it.id, err)
		}
	}
	return nil, nil
}
