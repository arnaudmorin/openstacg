// Package common implements the cross-service commands (quota, limits,
// availability zones, extensions, versions, configuration, ...).
package common

import (
	"fmt"
	"net/url"
	"runtime"
	"sort"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
	"gopenstackclient/internal/spec"
)

type M = app.M

func init() {
	app.RegisterNoAuth("command list", commandList)
	app.RegisterNoAuth("module list", moduleList)
	app.RegisterNoAuth("configuration show", configurationShow)
	r := app.Register
	r("availability zone list", azList)
	r("extension list", extensionList)
	r("extension show", extensionShow)
	r("limits show", limitsShow)
	r("versions show", versionsShow)
}

func endpointEnabled(c *app.Ctx, svc string) bool {
	_, err := c.S().Endpoint(svc)
	return err == nil
}

// ---------------- command list / module list ----------------

func commandList(c *app.Ctx) (any, error) {
	groups := map[string][]string{}
	for _, cmd := range c.App.Commands() {
		if cmd.Group == "" {
			continue
		}
		g := "openstack." + cmd.Group
		groups[g] = append(groups[g], cmd.Name)
	}
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	l := app.MakeList(nil, []app.Col{{Header: "Command Group"}, {Header: "Commands"}})
	for _, g := range names {
		if c.Args.Truthy("group") && !strings.Contains(g, c.Args.Str("group")) {
			continue
		}
		cmds := groups[g]
		sort.Strings(cmds)
		var v any
		if c.Args.Str("formatter") == "table" {
			v = strings.Join(cmds, "\n")
		} else {
			var l []any
			for _, x := range cmds {
				l = append(l, x)
			}
			v = l
		}
		l.Rows = append(l.Rows, []any{g, v})
	}
	return l, nil
}

func moduleList(c *app.Ctx) (any, error) {
	data := map[string]any{"openstackclient": app.Version}
	if c.Args.Bool("all") {
		data["go"] = strings.TrimPrefix(runtime.Version(), "go")
	}
	return app.ShowMap(data), nil
}

// ---------------- configuration ----------------

func configurationShow(c *app.Ctx) (any, error) {
	cfg, err := c.App.Config()
	if err != nil {
		return nil, err
	}
	info := map[string]any{}
	for k, v := range cfg.Extra {
		if k == "auth" || k == "profile" {
			continue
		}
		info[k] = v
	}
	info["auth_type"] = cfg.AuthType
	if cfg.RegionName != "" {
		info["region_name"] = cfg.RegionName
	}
	info["interface"] = cfg.Interface
	info["verify"] = cfg.Verify
	if cfg.CACert != "" {
		info["cacert"] = cfg.CACert
	}
	defaults := map[string]string{"identity": "3", "compute": "2.1", "image": "2", "network": "2.0", "object": "1", "volume": "3"}
	for svc, d := range defaults {
		v := cfg.APIVersions[svc]
		if v == "" {
			v = d
		}
		key := svc + "_api_version"
		if svc == "object" {
			key = "object_store_api_version"
		}
		info[key] = v
	}
	if cfg.Name != "" {
		info["cloud"] = cfg.Name
	}
	secret := map[string]bool{"password": true, "token": true, "application_credential_secret": true, "client_secret": true, "passcode": true, "access_token": true}
	mask := c.Args.Bool("mask")
	for k, v := range cfg.Auth {
		if mask && secret[strings.ToLower(k)] {
			info["auth."+k] = "<redacted>"
		} else {
			info["auth."+k] = v
		}
	}
	return app.ShowMap(info), nil
}

// ---------------- availability zones ----------------

func azList(c *app.Ctx) (any, error) {
	a := c.Args
	long := a.Bool("long")
	all := !a.Bool("compute") && !a.Bool("volume") && !a.Bool("network")
	var rows []M
	if a.Bool("compute") || all {
		o, err := c.GetKey("compute", "/os-availability-zone/detail", "", nil)
		if err != nil {
			if he, ok := err.(*cloud.HTTPError); ok && he.Status == 403 {
				o, err = c.Get("compute", "/os-availability-zone", nil)
			}
			if err != nil {
				return nil, err
			}
		}
		for _, z := range app.ToMaps(o["availabilityZoneInfo"]) {
			st := "not available"
			if app.Truthy(app.ToMapAny(z["zoneState"])["available"]) {
				st = "available"
			}
			info := M{"zone_name": z["zoneName"], "zone_status": st}
			if !long {
				rows = append(rows, info)
				continue
			}
			hosts := app.ToMapAny(z["hosts"])
			if len(hosts) > 0 {
				for _, h := range app.KeysInOrderOf(hosts) {
					svcs := app.ToMapAny(hosts[h])
					for _, s := range app.KeysInOrderOf(svcs) {
						stt := app.ToMapAny(svcs[s])
						en := "disabled"
						if app.Truthy(stt["active"]) {
							en = "enabled"
						}
						face := "XXX"
						if app.Truthy(stt["available"]) {
							face = ":-)"
						}
						rows = append(rows, M{"zone_name": z["zoneName"], "zone_status": st, "host_name": h, "service_name": s,
							"service_status": fmt.Sprintf("%s %s %s", en, face, output.PyStr(stt["updated_at"]))})
					}
				}
			} else {
				info["host_name"], info["service_name"], info["service_status"] = "", "", ""
				rows = append(rows, info)
			}
		}
	}
	if a.Bool("volume") || all {
		o, err := c.Get("volume", "/os-availability-zone", nil)
		if err != nil {
			if a.Bool("volume") {
				c.Warn("Availability zones list not supported by Block Storage API")
			}
		} else {
			for _, z := range app.ToMaps(o["availabilityZoneInfo"]) {
				st := "not available"
				if app.Truthy(app.ToMapAny(z["zoneState"])["available"]) {
					st = "available"
				}
				rows = append(rows, M{"zone_name": z["zoneName"], "zone_status": st})
			}
		}
	}
	if a.Bool("network") || all {
		ext, err := c.Find(app.Finder{Svc: "network", Path: "/extensions", Key: "extension", ListKey: "extensions", Resource: "Extension", NoNameFilter: true, NameKey: "name"}, "Availability Zone")
		if err != nil || ext == nil {
			if a.Bool("network") {
				c.Warn("Availability zones list not supported by Network API")
			}
		} else {
			data, err := c.List("network", "/availability_zones", "availability_zones", nil)
			if err != nil {
				return nil, err
			}
			for _, z := range data {
				st := app.Str(z["state"])
				var stv any = z["state"]
				if st == "unavailable" {
					stv = "not available"
				}
				rows = append(rows, M{"zone_name": z["name"], "zone_status": stv, "zone_resource": z["resource"]})
			}
		}
	}
	cols := []app.Col{{Header: "Zone Name"}, {Header: "Zone Status"}}
	if long {
		cols = append(cols, app.Col{Header: "Zone Resource"}, app.Col{Header: "Host Name"}, app.Col{Header: "Service Name"}, app.Col{Header: "Service Status"})
	}
	if rows == nil {
		rows = []M{}
	}
	return app.MakeList(rows, cols), nil
}

// ---------------- extensions ----------------

func extensionList(c *app.Ctx) (any, error) {
	a := c.Args
	all := !a.Bool("identity") && !a.Bool("compute") && !a.Bool("volume") && !a.Bool("network")
	var data []M
	add := func(flag, svc, msg string, sdk string) {
		if !(a.Bool(flag) || all) {
			return
		}
		o, err := c.Get(svc, "/extensions", nil)
		if err != nil {
			c.Warn("%s", msg)
			return
		}
		raw := o["extensions"]
		if svc == "identity" {
			raw = app.ToMapAny(raw)["values"]
		}
		for _, e := range app.ToMaps(raw) {
			if sdk != "" {
				data = append(data, app.SDK(sdk, e))
			} else {
				data = append(data, e)
			}
		}
	}
	add("identity", "identity", "Extensions list not supported by Identity API", "")
	add("compute", "compute", "Extensions list not supported by Compute API", "compute.Extension")
	add("volume", "volume", "Extensions list not supported by Block Storage API", "volume.Extension")
	add("network", "network", "Failed to retrieve extensions list from Network API", "network.Extension")
	cols := []app.Col{{Header: "Name"}, {Header: "Alias"}, {Header: "Description"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Namespace"}, app.Col{Header: "Updated At"}, app.Col{Header: "Links"})
	}
	if data == nil {
		data = []M{}
	}
	return app.MakeList(data, cols), nil
}

func extensionShow(c *app.Ctx) (any, error) {
	e, err := c.Find(app.Finder{Svc: "network", Path: "/extensions", Key: "extension", ListKey: "extensions", Resource: "Extension", NoNameFilter: true, NameKey: "name"}, c.Args.Str("extension"))
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.Extension", e)
	return app.SDKShow(d, map[string]string{"updated": "updated_at"}, []string{"id", "links", "location"}, nil), nil
}

// ---------------- limits ----------------

func limitsShow(c *app.Ctx) (any, error) {
	a := c.Args
	var pid string
	if a.IsSet("project") {
		q := url.Values{}
		if a.IsSet("domain") {
			d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, a.Str("domain"))
			if err != nil {
				return nil, err
			}
			q.Set("domain_id", app.Str(d["id"]))
		}
		p, err := c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "project", OSCStyle: true, NameFilter: "name", Query: q}, a.Str("project"))
		if err != nil {
			return nil, err
		}
		pid = app.Str(p["id"])
	}
	var compute, volume M
	if endpointEnabled(c, "compute") {
		q := url.Values{"reserved": {app.PyBool(a.Bool("is_reserved"))}}
		if pid != "" {
			q.Set("tenant_id", pid)
		}
		o, err := c.GetKey("compute", "/limits", "limits", q)
		if err != nil {
			return nil, err
		}
		compute = o
	}
	if endpointEnabled(c, "volume") {
		q := url.Values{}
		if pid != "" {
			q.Set("project_id", pid)
		}
		o, err := c.GetKey("volume", "/limits", "limits", q)
		if err != nil {
			return nil, err
		}
		volume = o
	}
	if a.Bool("is_absolute") {
		info := map[string]any{}
		absolute := func(res string, l M) {
			if l == nil {
				return
			}
			for k, v := range app.SDKAka(res, app.SDK(res, app.ToMapAny(l["absolute"]))) {
				if k != "id" && k != "name" && k != "location" {
					info[k] = v
				}
			}
		}
		absolute("compute.AbsoluteLimits", compute)
		absolute("volume.AbsoluteLimit", volume)
		l := app.MakeList(nil, []app.Col{{Header: "Name"}, {Header: "Value"}})
		for _, k := range output.SortedKeys(info) {
			l.Rows = append(l.Rows, []any{k, info[k]})
		}
		return l, nil
	}
	l := app.MakeList(nil, []app.Col{{Header: "Verb"}, {Header: "URI"}, {Header: "Value"}, {Header: "Remain"}, {Header: "Unit"}, {Header: "Next Available"}})
	for _, lim := range []M{compute, volume} {
		if lim == nil {
			continue
		}
		for _, rl := range app.ToMaps(lim["rate"]) {
			for _, x := range app.ToMaps(rl["limit"]) {
				next := x["next-available"]
				if !app.Truthy(next) {
					next = x["next_available"]
				}
				l.Rows = append(l.Rows, []any{x["verb"], rl["uri"], x["value"], x["remaining"], x["unit"], next})
			}
		}
	}
	return l, nil
}

// ---------------- versions ----------------

var statusMap = map[string]string{"stable": "CURRENT", "current": "CURRENT", "supported": "SUPPORTED", "deprecated": "DEPRECATED", "experimental": "EXPERIMENTAL"}

func versionsShow(c *app.Ctx) (any, error) {
	a := c.Args
	s := c.S()
	iface := a.Str("interface")
	if a.Bool("is_all_interfaces") {
		iface = ""
	}
	want := strings.ToUpper(a.Str("status"))
	l := app.MakeList(nil, []app.Col{{Header: "Region Name"}, {Header: "Service Type"}, {Header: "Version"}, {Header: "Status"}, {Header: "Endpoint"}, {Header: "Min Microversion"}, {Header: "Max Microversion"}})
	verRe := strings.NewReplacer("v", "")
	for _, e := range app.ToMaps(s.Catalog) {
		st := app.Str(e["type"])
		if a.Truthy("service") && a.Str("service") != st {
			continue
		}
		for _, ep := range app.ToMaps(e["endpoints"]) {
			if iface != "" && app.Str(ep["interface"]) != iface {
				continue
			}
			region := app.Str(ep["region_id"])
			if a.Truthy("region_name") && a.Str("region_name") != region {
				continue
			}
			u := app.Str(ep["url"])
			r, err := s.Do(cloud.Req{Method: "GET", URL: unversioned(u), OK: []int{200, 300}})
			if err != nil {
				continue
			}
			m, _ := r.JSON()
			var vals []M
			switch vs := m["versions"].(type) {
			case M:
				vals = app.ToMaps(vs["values"])
			case []any:
				vals = app.ToMaps(vs)
			}
			if v, ok := m["version"].(M); ok {
				vals = append(vals, v)
			}
			for _, v := range vals {
				status := strings.ToUpper(app.Str(v["status"]))
				if mm, ok := statusMap[strings.ToLower(status)]; ok {
					status = mm
				}
				if want != "" && want != status {
					continue
				}
				href := ""
				for _, lk := range app.ToMaps(v["links"]) {
					if lk["rel"] == "self" {
						href = app.Str(lk["href"])
					}
				}
				id := verRe.Replace(app.Str(v["id"]))
				var minv, maxv any
				if x := app.Str(v["min_version"]); x != "" {
					minv = x
				}
				if x := app.Str(v["version"]); x != "" {
					maxv = x
				}
				l.Rows = append(l.Rows, []any{region, st, id, status, href, minv, maxv})
			}
		}
	}
	return l, nil
}

func unversioned(u string) string {
	parts := strings.Split(strings.TrimRight(u, "/"), "/")
	for i, p := range parts {
		if i > 2 && len(p) > 1 && p[0] == 'v' && (p[1] >= '0' && p[1] <= '9') {
			return strings.Join(parts[:i], "/") + "/"
		}
	}
	return strings.TrimRight(u, "/") + "/"
}

var _ = spec.Commands
