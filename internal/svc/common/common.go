// Package common implements the cross-service commands: availability zones,
// quotas, limits, extensions, versions, configuration and command list.
package common

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

func init() {
	cli.Register("common",
		cli.Cmd{
			Name: "availability zone list", Help: "List availability zones", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("compute", "List compute availability zones"),
				cli.Bool("network", "List network availability zones"),
				cli.Bool("volume", "List volume availability zones"),
				cli.Bool("long", "List more fields"),
			},
			Run: azList,
		},
		cli.Cmd{
			Name: "extension list", Help: "List API extensions", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("compute", "List Compute API extensions"),
				cli.Bool("identity", "List Identity API extensions"),
				cli.Bool("network", "List Network API extensions"),
				cli.Bool("volume", "List Block Storage API extensions"),
				cli.Bool("long", "List more fields"),
			},
			Run: extensionList,
		},
		cli.Cmd{
			Name: "extension show", Help: "Show a Network API extension", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("extension", "Extension (alias or name)")},
			Run:  extensionShow,
		},
		cli.Cmd{
			Name: "limits show", Help: "Show compute and block storage limits", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("absolute", "Show absolute limits"),
				cli.Bool("rate", "Show rate limits (block storage rate-limit middleware only)"),
				cli.Bool("reserved", "Include reservations count (with --absolute)"),
				cli.Str("project", "Show limits of this project (name or ID, with --absolute)"),
				cli.Str("domain", "Domain the project belongs to (name or ID)"),
			},
			Excl: [][]string{{"absolute", "rate"}},
			Run:  limitsShow,
		},
		cli.Cmd{
			Name: "versions show", Help: "Show the API versions of the catalog services", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("all-interfaces", "Show all interfaces"),
				cli.Str("interface", "Interface to show").Def("public"),
				cli.Str("region-name", "Region to show"),
				cli.Str("service", "Service type to show"),
				cli.Str("status", "Version status to show, e.g. CURRENT, SUPPORTED, DEPRECATED"),
			},
			Excl: [][]string{{"all-interfaces", "interface"}},
			Run:  versionsShow,
		},
		cli.Cmd{
			Name: "configuration show", Help: "Show the resolved configuration", Out: cli.OutShow, NoAuth: true,
			Flags: []cli.Flag{
				cli.Bool("mask", "Mask secrets (default)"),
				cli.Bool("unmask", "Show secrets in clear text"),
			},
			Excl: [][]string{{"mask", "unmask"}},
			Run:  configurationShow,
		},
		cli.Cmd{
			Name: "command list", Help: "List the available commands", Out: cli.OutList, NoAuth: true,
			Flags: []cli.Flag{cli.Str("group", "Only show command groups containing this text")},
			Run:   commandList,
		},
	)
	registerQuota()
}

func hasEndpoint(c *cli.Ctx, svc string) bool {
	_, err := c.Endpoint(svc)
	return err == nil
}

func services(c *cli.Ctx, svcs ...string) []string {
	var out []string
	for _, s := range svcs {
		if c.Bool(s) {
			out = append(out, s)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, s := range svcs {
		if hasEndpoint(c, s) {
			out = append(out, s)
		}
	}
	return out
}

func zoneStatus(z M) string {
	if cli.Truthy(cli.Dig(z, "zoneState", "available")) {
		return "available"
	}
	return "not available"
}

func azList(c *cli.Ctx) error {
	long := c.Bool("long")
	explicit := c.Bool("compute") || c.Bool("volume") || c.Bool("network")
	var rows []M
	for _, s := range services(c, "compute", "volume", "network") {
		var err error
		switch s {
		case "compute":
			var m M
			if long {
				m, err = c.Get(s, "/os-availability-zone/detail", nil)
			}
			if !long || cloud.IsStatus(err, 403) {
				m, err = c.Get(s, "/os-availability-zone", nil)
			}
			for _, z := range cli.Maps(m["availabilityZoneInfo"]) {
				row := M{"zone_name": z["zoneName"], "zone_status": zoneStatus(z)}
				hosts := cli.Sub(z, "hosts")
				if !long || len(hosts) == 0 {
					rows = append(rows, row)
					continue
				}
				for _, h := range sortedKeys(hosts) {
					svcs := cli.Sub(hosts, h)
					for _, name := range sortedKeys(svcs) {
						st := cli.Sub(svcs, name)
						en, face := "disabled", "XXX"
						if cli.Truthy(st["active"]) {
							en = "enabled"
						}
						if cli.Truthy(st["available"]) {
							face = ":-)"
						}
						rows = append(rows, M{"zone_name": z["zoneName"], "zone_status": row["zone_status"], "host_name": h,
							"service_name": name, "service_status": fmt.Sprintf("%s %s %s", en, face, cli.S(st["updated_at"]))})
					}
				}
			}
		case "volume":
			var m M
			m, err = c.Get(s, "/os-availability-zone", nil)
			for _, z := range cli.Maps(m["availabilityZoneInfo"]) {
				rows = append(rows, M{"zone_name": z["zoneName"], "zone_status": zoneStatus(z)})
			}
		case "network":
			var items []M
			items, err = c.GetAll(s, "/availability_zones", "availability_zones", nil)
			for _, z := range items {
				st := cli.S(z["state"])
				if st == "unavailable" {
					st = "not available"
				}
				rows = append(rows, M{"zone_name": z["name"], "zone_status": st, "zone_resource": z["resource"]})
			}
		}
		if err != nil {
			if explicit && !cloud.IsStatus(err, 404) {
				return err
			}
			c.Warn("cannot list %s availability zones: %v", s, err)
		}
	}
	cols := cli.Cols("Zone Name", "zone_name", "Zone Status", "zone_status")
	if long {
		cols = append(cols, cli.Cols("Zone Resource", "zone_resource", "Host Name", "host_name", "Service Name", "service_name",
			"Service Status", "service_status")...)
	}
	return c.PrintList(rows, cols)
}

func sortedKeys(m M) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func extensionList(c *cli.Ctx) error {
	var svcs []string
	for _, s := range []string{"identity", "compute", "volume", "network"} {
		if c.Bool(s) {
			svcs = append(svcs, s)
		}
	}
	explicit := len(svcs) > 0
	if !explicit {
		svcs = services(c, "compute", "volume", "network")
	}
	var items []M
	for _, s := range svcs {
		m, err := c.Get(s, "/extensions", nil)
		if err != nil {
			if explicit {
				c.Warn("cannot list %s extensions: %v", s, err)
			}
			continue
		}
		raw := m["extensions"]
		if v, ok := raw.(M); ok {
			raw = v["values"]
		}
		items = append(items, cli.Maps(raw)...)
	}
	cols := cli.Cols("Name", "name", "Alias", "alias", "Description", "description")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Namespace", "namespace", "Updated At", "updated", "Links", "links")...)
	}
	return c.PrintList(items, cols)
}

func extensionShow(c *cli.Ctx) error {
	ref := c.Arg("extension")
	m, err := c.Get("network", "/extensions/"+url.PathEscape(ref), nil)
	if err == nil {
		return c.PrintObj(cli.Sub(m, "extension"))
	}
	if !cloud.IsNotFound(err) {
		return err
	}
	e, err := c.Find(cli.Res{Svc: "network", Path: "/extensions", Key: "extension", ListKey: "extensions", Name: "extension", NoFilter: true}, ref)
	if err != nil {
		return err
	}
	return c.PrintObj(e)
}

func limitsShow(c *cli.Ctx) error {
	if !c.Bool("absolute") && !c.Bool("rate") {
		return cli.Errorf("one of --absolute or --rate is required")
	}
	pid, err := c.ProjectID(c.Str("project"), c.Str("domain"))
	if err != nil {
		return err
	}
	if c.Bool("rate") {
		if !hasEndpoint(c, "volume") {
			return c.PrintList(nil, rateCols)
		}
		m, err := c.Get("volume", "/limits", nil)
		if err != nil {
			return err
		}
		var rows []M
		for _, rl := range cli.Maps(cli.Dig(m, "limits", "rate")) {
			for _, x := range cli.Maps(rl["limit"]) {
				x["uri"] = rl["uri"]
				if x["next-available"] == nil {
					x["next-available"] = x["next_available"]
				}
				rows = append(rows, x)
			}
		}
		return c.PrintList(rows, rateCols)
	}
	var rows []M
	if hasEndpoint(c, "compute") {
		q := url.Values{}
		if c.Bool("reserved") {
			if c.MVAtLeast("compute", "2.57") {
				c.UseMV("compute", "2.56")
			}
			q.Set("reserved", "1")
		}
		if pid != "" {
			q.Set("tenant_id", pid)
		}
		m, err := c.Get("compute", "/limits", q)
		if err != nil {
			return err
		}
		rows = append(rows, pairs(cli.Sub(cli.Sub(m, "limits"), "absolute"))...)
	}
	if hasEndpoint(c, "volume") {
		q := url.Values{}
		if pid != "" {
			if !c.MVAtLeast("volume", "3.39") {
				return c.RequireMV("volume", "3.39", "--project")
			}
			q.Set("project_id", pid)
		}
		m, err := c.Get("volume", "/limits", q)
		if err != nil {
			return err
		}
		rows = append(rows, pairs(cli.Sub(cli.Sub(m, "limits"), "absolute"))...)
	}
	return c.PrintList(rows, cli.Cols("Name", "name", "Value", "value"))
}

var rateCols = cli.Cols("Verb", "verb", "URI", "uri", "Value", "value", "Remain", "remaining", "Unit", "unit", "Next Available", "next-available")

func pairs(m M) []M {
	out := make([]M, 0, len(m))
	for _, k := range sortedKeys(m) {
		out = append(out, M{"name": k, "value": m[k]})
	}
	return out
}

var serviceAliases = map[string][]string{
	"volume":        {"block-storage", "volumev3", "volumev2", "block-store"},
	"block-storage": {"volume", "volumev3", "volumev2", "block-store"},
	"object-store":  {"object", "swift"},
	"image":         {"glance"}, "compute": {"nova"}, "network": {"neutron"}, "identity": {"keystone"}, "placement": {"placement"},
}

func versionsShow(c *cli.Ctx) error {
	s, err := c.Session()
	if err != nil {
		return err
	}
	iface := c.Str("interface")
	if c.Bool("all-interfaces") {
		iface = ""
	}
	want := strings.ToUpper(c.Str("status"))
	svcOK := func(t string) bool {
		w := c.Str("service")
		if w == "" || w == t {
			return true
		}
		for _, a := range serviceAliases[w] {
			if a == t {
				return true
			}
		}
		return false
	}
	seen := map[string][]M{}
	var rows []M
	for _, e := range cli.Maps(s.Catalog()) {
		st := cli.S(e["type"])
		if !svcOK(st) {
			continue
		}
		for _, ep := range cli.Maps(e["endpoints"]) {
			region := cli.S(ep["region_id"])
			if region == "" {
				region = cli.S(ep["region"])
			}
			if (iface != "" && cli.S(ep["interface"]) != iface) || (c.Has("region-name") && c.Str("region-name") != region) {
				continue
			}
			root := unversioned(cli.S(ep["url"]))
			vals, ok := seen[root]
			if !ok {
				vals = discover(s, root)
				seen[root] = vals
			}
			for _, v := range vals {
				status := strings.ToUpper(cli.S(v["status"]))
				if status == "STABLE" {
					status = "CURRENT"
				}
				if want != "" && want != status {
					continue
				}
				href := ""
				for _, l := range cli.Maps(v["links"]) {
					if l["rel"] == "self" {
						href = cli.S(l["href"])
					}
				}
				rows = append(rows, M{"region": region, "type": st, "id": strings.TrimPrefix(cli.S(v["id"]), "v"), "status": status,
					"href": href, "min_version": v["min_version"], "version": v["version"]})
			}
		}
	}
	return c.PrintList(rows, cli.Cols("Region Name", "region", "Service Type", "type", "Version", "id", "Status", "status",
		"Endpoint", "href", "Min Microversion", "min_version", "Max Microversion", "version"))
}

func discover(s *cloud.Session, root string) []M {
	r, err := s.Do(cloud.Req{Method: "GET", URL: root, OK: []int{200, 300}})
	if err != nil {
		return nil
	}
	m, _ := r.JSON()
	var vals []M
	switch vs := m["versions"].(type) {
	case M:
		vals = cli.Maps(vs["values"])
	case []any:
		vals = cli.Maps(vs)
	}
	if v, ok := m["version"].(M); ok {
		vals = append(vals, v)
	}
	for _, v := range vals {
		for _, k := range []string{"min_version", "version"} {
			if cli.S(v[k]) == "" {
				v[k] = nil
			}
		}
	}
	return vals
}

func unversioned(u string) string {
	parts := strings.Split(strings.TrimRight(u, "/"), "/")
	for i, p := range parts {
		if i > 2 && len(p) > 1 && p[0] == 'v' && p[1] >= '0' && p[1] <= '9' {
			return strings.Join(parts[:i], "/") + "/"
		}
	}
	return strings.TrimRight(u, "/") + "/"
}

var secretKeys = map[string]bool{"password": true, "token": true, "application_credential_secret": true, "passcode": true}

func configurationShow(c *cli.Ctx) error {
	cfg, err := c.Config()
	if err != nil {
		return err
	}
	o := M{"auth_type": cfg.AuthType, "interface": cfg.Interface, "verify": cfg.Verify}
	for k, v := range map[string]string{"cloud": cfg.Name, "region_name": cfg.RegionName, "cacert": cfg.CACert, "cert": cfg.Cert,
		"key": cfg.Key, "default_domain": cfg.DefaultDom} {
		if v != "" {
			o[k] = v
		}
	}
	for k, v := range cfg.APIVersions {
		o[k+"_api_version"] = v
	}
	for k, v := range cfg.Endpoints {
		o[k+"_endpoint_override"] = v
	}
	for k, v := range cfg.Auth {
		if secretKeys[k] && !c.Bool("unmask") {
			v = "<redacted>"
		}
		o["auth."+k] = v
	}
	return c.PrintObj(o)
}

func commandList(c *cli.Ctx) error {
	groups := map[string][]string{}
	for _, n := range cli.Commands() {
		g := strings.Fields(n)[0]
		groups[g] = append(groups[g], n)
	}
	var rows []M
	for _, g := range sortedKeys(toM(groups)) {
		if w := c.Str("group"); w != "" && !strings.Contains(g, w) {
			continue
		}
		rows = append(rows, M{"group": g, "commands": groups[g]})
	}
	return c.PrintList(rows, cli.Cols("Command Group", "group", "Commands", "commands"))
}

func toM(m map[string][]string) M {
	out := M{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
