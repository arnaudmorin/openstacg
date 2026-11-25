package identity

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	ifaces := []string{"admin", "public", "internal"}
	epProject := func(name, help string, add bool) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args:  []cli.Arg{cli.Pos("endpoint", "Endpoint (ID)"), cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project"), c.Str("project-domain"))
				if err != nil {
					return err
				}
				return putOrDelete(c, "/OS-EP-FILTER/projects/"+url.PathEscape(pid)+"/endpoints/"+url.PathEscape(c.Arg("endpoint")), add)
			},
		}
	}
	epgProject := func(name, help string, add bool) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args:  []cli.Arg{cli.Pos("endpointgroup", "Endpoint group (name or ID)"), cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: func(c *cli.Ctx) error {
				gid, err := c.FindID(resEPGroup, c.Arg("endpointgroup"))
				if err != nil {
					return err
				}
				pid, err := c.ProjectID(c.Arg("project"), c.Str("project-domain"))
				if err != nil {
					return err
				}
				return putOrDelete(c, resEPGroup.Path+"/"+url.PathEscape(gid)+"/projects/"+url.PathEscape(pid), add)
			},
		}
	}
	regionFlags := []cli.Flag{cli.Str("parent-region", "Parent region ID"), cli.Str("description", "Region description")}
	serviceFlags := []cli.Flag{
		cli.Str("name", "Service name"),
		cli.Str("description", "Service description"),
		cli.Bool("enable", "Enable service"),
		cli.Bool("disable", "Disable service"),
	}
	limitID := []cli.Arg{cli.Pos("limit-id", "Limit ID")}

	cli.Register("identity",
		cli.Cmd{
			Name: "catalog list", Help: "List the services of the token catalog", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("Name", "name", "Type", "type", "Endpoints", "endpoints")
				cols[2].Fmt = func(v any, _ M) any { return endpointsText(v) }
				cat, err := catalog(c)
				if err != nil {
					return err
				}
				return c.PrintList(cat, cols)
			},
		},
		cli.Cmd{
			Name: "catalog show", Help: "Show a service of the token catalog", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("service", "Service (type or name)")},
			Run: func(c *cli.Ctx) error {
				want := c.Arg("service")
				cat, err := catalog(c)
				if err != nil {
					return err
				}
				for _, s := range cat {
					if cli.S(s["type"]) == want || cli.S(s["name"]) == want {
						return c.PrintPairs("endpoints", endpointsText(s["endpoints"]), "id", s["id"], "name", s["name"], "type", s["type"])
					}
				}
				return &cli.NotFoundError{What: "service in the catalog", Ref: want}
			},
		},

		epProject("endpoint add project", "Associate a project to an endpoint", true),
		cli.Cmd{
			Name: "endpoint contains project", Help: "Check that a project is associated to an endpoint (exit 1 if not)",
			Args:  []cli.Arg{cli.Pos("endpoint", "Endpoint (ID)"), cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project"), c.Str("project-domain"))
				if err != nil {
					return err
				}
				return check(c, "/OS-EP-FILTER/projects/"+url.PathEscape(pid)+"/endpoints/"+url.PathEscape(c.Arg("endpoint")), "HEAD",
					c.Arg("project")+" associated to endpoint "+c.Arg("endpoint"), c.Arg("project")+" not associated to endpoint "+c.Arg("endpoint"))
			},
		},
		epProject("endpoint remove project", "Dissociate a project from an endpoint", false),
		cli.Cmd{
			Name: "endpoint create", Help: "Create an endpoint", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("service", "Service (type, name or ID)"), cli.Pos("interface", "Interface: admin, public or internal"), cli.Pos("url", "Endpoint URL")},
			Flags: []cli.Flag{
				cli.Str("region", "Region ID"),
				cli.Bool("enable", "Enable endpoint (default)"),
				cli.Bool("disable", "Disable endpoint"),
			},
			Excl: [][]string{{"enable", "disable"}},
			Run:  endpointCreate,
		},
		cli.Cmd{Name: "endpoint delete", Help: "Delete endpoints", Args: []cli.Arg{cli.PosMany("endpoint", "Endpoint (ID)")}, Run: delIDs(resEndpoint, "endpoint")},
		cli.Cmd{
			Name: "endpoint list", Help: "List endpoints", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("service", "Filter by service (type, name or ID)"),
				cli.Str("interface", "Filter by interface").OneOf(ifaces...),
				cli.Str("region", "Filter by region ID"),
				cli.Str("endpoint", "List the projects associated to this endpoint (ID)"),
				cli.Str("project", "List the endpoints associated to this project (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("endpoint-group", "List the endpoints of this endpoint group (name or ID)"),
				cli.Str("policy", "List the endpoints associated to this policy (ID)"),
			},
			Excl: [][]string{{"endpoint", "project", "endpoint-group", "policy"}},
			Run:  endpointList,
		},
		cli.Cmd{
			Name: "endpoint set", Help: "Set endpoint properties",
			Args: []cli.Arg{cli.Pos("endpoint", "Endpoint (ID)")},
			Flags: []cli.Flag{
				cli.Str("region", "New region ID"),
				cli.Str("interface", "New interface").OneOf(ifaces...),
				cli.Str("url", "New URL"),
				cli.Str("service", "New service (type, name or ID)"),
				cli.Bool("enable", "Enable endpoint"),
				cli.Bool("disable", "Disable endpoint"),
			},
			Excl: [][]string{{"enable", "disable"}},
			Run: func(c *cli.Ctx) error {
				attrs, err := endpointAttrs(c)
				if err != nil {
					return err
				}
				_, err = patch(c, resEndpoint, c.Arg("endpoint"), attrs)
				return err
			},
		},
		cli.Cmd{
			Name: "endpoint show", Help: "Show endpoint details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("endpoint", "Endpoint (ID)")},
			Run: func(c *cli.Ctx) error {
				e, err := c.Find(resEndpoint, c.Arg("endpoint"))
				if err != nil {
					return err
				}
				s, err := c.GetRes(resService, cli.S(e["service_id"]))
				if err != nil {
					return err
				}
				return endpointShow(c, e, s)
			},
		},

		epgProject("endpoint group add project", "Add a project to an endpoint group", true),
		epgProject("endpoint group remove project", "Remove a project from an endpoint group", false),
		cli.Cmd{
			Name: "endpoint group contains project", Help: "Check that a project is in an endpoint group (exit 1 if not)",
			Args:  []cli.Arg{cli.Pos("endpointgroup", "Endpoint group (name or ID)"), cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: func(c *cli.Ctx) error {
				gid, err := c.FindID(resEPGroup, c.Arg("endpointgroup"))
				if err != nil {
					return err
				}
				pid, err := c.ProjectID(c.Arg("project"), c.Str("project-domain"))
				if err != nil {
					return err
				}
				return check(c, resEPGroup.Path+"/"+url.PathEscape(gid)+"/projects/"+url.PathEscape(pid), "HEAD",
					c.Arg("project")+" in endpoint group "+c.Arg("endpointgroup"), c.Arg("project")+" not in endpoint group "+c.Arg("endpointgroup"))
			},
		},
		cli.Cmd{
			Name: "endpoint group create", Help: "Create an endpoint group", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Endpoint group name"), cli.Pos("filters", "JSON filters, or a file containing them")},
			Flags: []cli.Flag{cli.Str("description", "Endpoint group description")},
			Run: func(c *cli.Ctx) error {
				f, err := readJSON(c.Arg("filters"))
				if err != nil {
					return err
				}
				attrs := M{"name": c.Arg("name"), "filters": f}
				setStr(c, attrs, "description", "description")
				o, err := create(c, resEPGroup, attrs)
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{Name: "endpoint group delete", Help: "Delete endpoint groups", Args: []cli.Arg{cli.PosMany("endpointgroup", "Endpoint group (name or ID)")}, Run: del(resEPGroup, "endpointgroup")},
		cli.Cmd{
			Name: "endpoint group list", Help: "List endpoint groups", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("endpointgroup", "List the projects of this endpoint group (name or ID)"),
				cli.Str("project", "List the endpoint groups of this project (name or ID)"),
				cli.Str("domain", "Domain the project belongs to (name or ID)"),
			},
			Excl: [][]string{{"endpointgroup", "project"}},
			Run:  endpointGroupList,
		},
		cli.Cmd{
			Name: "endpoint group set", Help: "Set endpoint group properties",
			Args: []cli.Arg{cli.Pos("endpointgroup", "Endpoint group (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("filters", "New JSON filters, or a file containing them"),
				cli.Str("description", "New description"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resEPGroup, c.Arg("endpointgroup"))
				if err != nil {
					return err
				}
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				if c.Has("filters") {
					if attrs["filters"], err = readJSON(c.Str("filters")); err != nil {
						return err
					}
				}
				_, err = patch(c, resEPGroup, id, attrs)
				return err
			},
		},
		cli.Cmd{Name: "endpoint group show", Help: "Show endpoint group details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("endpointgroup", "Endpoint group (name or ID)")}, Run: show(resEPGroup, "endpointgroup")},

		cli.Cmd{
			Name: "region create", Help: "Create a region", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("region", "New region ID")}, Flags: regionFlags,
			Run: func(c *cli.Ctx) error {
				attrs := regionAttrs(c)
				attrs["id"] = c.Arg("region")
				o, err := create(c, resRegion, attrs)
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{Name: "region delete", Help: "Delete regions", Args: []cli.Arg{cli.PosMany("region", "Region ID")}, Run: delIDs(resRegion, "region")},
		cli.Cmd{
			Name: "region list", Help: "List regions", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("parent-region", "Filter by parent region ID")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "parent-region", "parent_region_id")
				items, err := c.GetAll(svc, "/regions", "regions", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Region", "id", "Parent Region", "parent_region_id", "Description", "description"))
			},
		},
		cli.Cmd{
			Name: "region set", Help: "Set region properties",
			Args: []cli.Arg{cli.Pos("region", "Region ID")}, Flags: regionFlags,
			Run: func(c *cli.Ctx) error {
				_, err := patch(c, resRegion, c.Arg("region"), regionAttrs(c))
				return err
			},
		},
		cli.Cmd{Name: "region show", Help: "Show region details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("region", "Region ID")}, Run: get(resRegion, "region")},

		cli.Cmd{
			Name: "service create", Help: "Create a service", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("type", "Service type (compute, image, identity, volume...)")}, Flags: serviceFlags,
			Excl: [][]string{{"enable", "disable"}},
			Run: func(c *cli.Ctx) error {
				attrs := serviceAttrs(c)
				attrs["type"] = c.Arg("type")
				o, err := create(c, resService, attrs)
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{
			Name: "service delete", Help: "Delete services",
			Args: []cli.Arg{cli.PosMany("service", "Service (type, name or ID)")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("service"), "service", func(ref string) error {
					id, err := serviceID(c, ref)
					if err != nil {
						return err
					}
					return c.Delete(svc, "/services/"+url.PathEscape(id))
				})
			},
		},
		cli.Cmd{
			Name: "service list", Help: "List services", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("long", "List more fields")},
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("ID", "id", "Name", "name", "Type", "type")
				if c.Bool("long") {
					cols = append(cols, cli.Cols("Description", "description", "Enabled", "enabled")...)
				}
				items, err := c.GetAll(svc, "/services", "services", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "service set", Help: "Set service properties",
			Args:  []cli.Arg{cli.Pos("service", "Service (type, name or ID)")},
			Flags: append(serviceFlags, cli.Str("type", "New service type")),
			Excl:  [][]string{{"enable", "disable"}},
			Run: func(c *cli.Ctx) error {
				id, err := serviceID(c, c.Arg("service"))
				if err != nil {
					return err
				}
				attrs := serviceAttrs(c)
				setStr(c, attrs, "type", "type")
				_, err = patch(c, resService, id, attrs)
				return err
			},
		},
		cli.Cmd{
			Name: "service show", Help: "Show service details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("service", "Service (type, name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := findService(c, c.Arg("service"))
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},

		cli.Cmd{
			Name: "policy create", Help: "Create a policy", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("rules", "Policy rules file (\"-\" for stdin)")},
			Flags: []cli.Flag{cli.Str("type", "MIME type of the rules").Def("application/json")},
			Run: func(c *cli.Ctx) error {
				blob, err := cli.ReadFile(c.Arg("rules"))
				if err != nil {
					return err
				}
				o, err := create(c, resPolicy, M{"blob": string(blob), "type": c.Str("type")})
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{Name: "policy delete", Help: "Delete policies", Args: []cli.Arg{cli.PosMany("policy", "Policy ID")}, Run: delIDs(resPolicy, "policy")},
		cli.Cmd{
			Name: "policy list", Help: "List policies", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("long", "List more fields")},
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("ID", "id", "Type", "type")
				if c.Bool("long") {
					cols = append(cols, cli.Cols("Rules", "blob")...)
				}
				items, err := c.GetAll(svc, "/policies", "policies", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "policy set", Help: "Set policy properties",
			Args:  []cli.Arg{cli.Pos("policy", "Policy ID")},
			Flags: []cli.Flag{cli.Str("type", "New MIME type of the rules"), cli.Str("rules", "New policy rules file (\"-\" for stdin)")},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "type", "type")
				if c.Has("rules") {
					blob, err := cli.ReadFile(c.Str("rules"))
					if err != nil {
						return err
					}
					attrs["blob"] = string(blob)
				}
				_, err := patch(c, resPolicy, c.Arg("policy"), attrs)
				return err
			},
		},
		cli.Cmd{Name: "policy show", Help: "Show policy details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("policy", "Policy ID")}, Run: get(resPolicy, "policy")},

		cli.Cmd{
			Name: "limit create", Help: "Create a project limit", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("resource-name", "Name of the resource to limit")},
			Flags: []cli.Flag{
				cli.Str("project", "Project (name or ID)"),
				cli.Str("domain", "Domain (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("service", "Service owning the resource (type, name or ID)").Req(),
				cli.Int("resource-limit", "Limit value").Req(),
				cli.Str("region", "Region ID"),
				cli.Str("description", "Limit description"),
			},
			OneOf: [][]string{{"project", "domain"}},
			Run:   limitCreate,
		},
		cli.Cmd{Name: "limit delete", Help: "Delete limits", Args: []cli.Arg{cli.PosMany("limit-id", "Limit ID")}, Run: delIDs(resLimit, "limit-id")},
		cli.Cmd{
			Name: "limit list", Help: "List project limits", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("service", "Filter by service (type, name or ID)"),
				cli.Str("resource-name", "Filter by resource name"),
				cli.Str("region", "Filter by region ID"),
				cli.Str("project", "Filter by project (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("domain", "Filter by domain (name or ID)"),
			},
			Excl: [][]string{{"project", "domain"}},
			Run:  limitList,
		},
		cli.Cmd{
			Name: "limit set", Help: "Update a limit", Out: cli.OutShow,
			Args:  limitID,
			Flags: []cli.Flag{cli.Str("description", "New description"), cli.Int("resource-limit", "New limit value")},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "description", "description")
				if c.Has("resource-limit") {
					attrs["resource_limit"] = c.Int("resource-limit")
				}
				o, err := patch(c, resLimit, c.Arg("limit-id"), attrs)
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{Name: "limit show", Help: "Show limit details", Out: cli.OutShow, Args: limitID, Run: get(resLimit, "limit-id")},
		cli.Cmd{
			Name: "limit model show", Help: "Show the limit enforcement model", Out: cli.OutShow,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/limits/model", nil)
				if err != nil {
					return err
				}
				return printObj(c, cli.Sub(m, "model"))
			},
		},
	)
}

func delIDs(r cli.Res, arg string) func(*cli.Ctx) error {
	return delIn(r, arg, "", func(_ *cli.Ctx, ref, _ string) (string, error) { return ref, nil })
}

func endpointsText(v any) string {
	var b strings.Builder
	for _, ep := range cli.Maps(v) {
		region := cli.S(ep["region_id"])
		if region == "" {
			region = cli.S(ep["region"])
		}
		if region == "" {
			region = "<none>"
		}
		b.WriteString(region + "\n  " + cli.S(ep["interface"]) + ": " + cli.S(ep["url"]) + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func endpointAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "region", "region_id")
	setStr(c, attrs, "interface", "interface")
	setStr(c, attrs, "url", "url")
	setBool(c, attrs, "enable", "disable", "enabled")
	if c.Has("service") {
		id, err := serviceID(c, c.Str("service"))
		if err != nil {
			return nil, err
		}
		attrs["service_id"] = id
	}
	return attrs, nil
}

func endpointShow(c *cli.Ctx, e, s M) error {
	delete(e, "links")
	e["service_name"], e["service_type"] = s["name"], s["type"]
	return c.PrintObj(e)
}

func endpointCreate(c *cli.Ctx) error {
	iface := c.Arg("interface")
	if iface != "admin" && iface != "public" && iface != "internal" {
		return cli.Errorf("interface must be admin, public or internal")
	}
	s, err := findService(c, c.Arg("service"))
	if err != nil {
		return err
	}
	attrs, err := endpointAttrs(c)
	if err != nil {
		return err
	}
	attrs["service_id"], attrs["interface"], attrs["url"] = s["id"], iface, c.Arg("url")
	o, err := create(c, resEndpoint, attrs)
	if err != nil {
		return err
	}
	return endpointShow(c, o, s)
}

func endpointList(c *cli.Ctx) error {
	if e := c.Str("endpoint"); e != "" {
		items, err := c.GetAll(svc, "/OS-EP-FILTER/endpoints/"+url.PathEscape(e)+"/projects", "projects", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cli.Cols("ID", "id", "Name", "name"))
	}
	services, err := c.GetAll(svc, "/services", "services", nil)
	if err != nil {
		return err
	}
	byID := map[string]M{}
	for _, s := range services {
		byID[cli.S(s["id"])] = s
	}
	q := url.Values{}
	if ref := c.Str("service"); ref != "" {
		id, err := matchService(services, ref)
		if err != nil {
			return err
		}
		q.Set("service_id", id)
	}
	setQuery(c, q, "interface", "interface")
	setQuery(c, q, "region", "region_id")
	path := "/endpoints"
	switch {
	case c.Has("project"):
		pid, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		path = "/OS-EP-FILTER/projects/" + url.PathEscape(pid) + "/endpoints"
	case c.Has("endpoint-group"):
		gid, err := c.FindID(resEPGroup, c.Str("endpoint-group"))
		if err != nil {
			return err
		}
		path = resEPGroup.Path + "/" + url.PathEscape(gid) + "/endpoints"
	case c.Has("policy"):
		path = "/policies/" + url.PathEscape(c.Str("policy")) + "/OS-ENDPOINT-POLICY/endpoints"
	}
	items, err := c.GetAll(svc, path, "endpoints", q)
	if err != nil {
		return err
	}
	svcCol := func(key string) func(any, M) any {
		return func(v any, _ M) any { return byID[cli.S(v)][key] }
	}
	cols := cli.Cols("ID", "id", "Region", "region_id", "Service Name", "service_id", "Service Type", "service_id", "Enabled", "enabled", "Interface", "interface", "URL", "url")
	cols[2].Fmt, cols[3].Fmt = svcCol("name"), svcCol("type")
	return c.PrintList(items, cols)
}

func matchService(services []M, ref string) (string, error) {
	for _, key := range []string{"id", "name", "type"} {
		var found []string
		for _, s := range services {
			if cli.S(s[key]) == ref {
				found = append(found, cli.S(s["id"]))
			}
		}
		switch len(found) {
		case 0:
			continue
		case 1:
			return found[0], nil
		}
		return "", cli.Errorf("several services match %q, use an ID", ref)
	}
	return "", &cli.NotFoundError{What: "service", Ref: ref}
}

func endpointGroupList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description")
	switch {
	case c.Has("endpointgroup"):
		id, err := c.FindID(resEPGroup, c.Str("endpointgroup"))
		if err != nil {
			return err
		}
		items, err := c.GetAll(svc, resEPGroup.Path+"/"+url.PathEscape(id)+"/projects", "projects", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cols)
	case c.Has("project"):
		pid, err := c.ProjectID(c.Str("project"), c.Str("domain"))
		if err != nil {
			return err
		}
		items, err := c.GetAll(svc, "/OS-EP-FILTER/projects/"+url.PathEscape(pid)+"/endpoint_groups", "endpoint_groups", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cols)
	}
	items, err := c.GetAll(svc, resEPGroup.Path, "endpoint_groups", nil)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func regionAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "parent-region", "parent_region_id")
	setStr(c, attrs, "description", "description")
	return attrs
}

func serviceAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "enable", "disable", "enabled")
	return attrs
}

func limitCreate(c *cli.Ctx) error {
	sid, err := serviceID(c, c.Str("service"))
	if err != nil {
		return err
	}
	l := M{"service_id": sid, "resource_name": c.Arg("resource-name"), "resource_limit": c.Int("resource-limit")}
	if c.Has("domain") {
		l["domain_id"], err = c.DomainID(c.Str("domain"))
	} else {
		l["project_id"], err = c.ProjectFlag("project")
	}
	if err != nil {
		return err
	}
	setStr(c, l, "region", "region_id")
	setStr(c, l, "description", "description")
	m, err := c.Post(svc, "/limits", M{"limits": []M{l}})
	if err != nil {
		return err
	}
	ls := cli.Maps(m["limits"])
	if len(ls) == 0 {
		return cli.Errorf("no limit returned")
	}
	return printObj(c, ls[0])
}

func limitList(c *cli.Ctx) error {
	q := url.Values{}
	if c.Has("service") {
		id, err := serviceID(c, c.Str("service"))
		if err != nil {
			return err
		}
		q.Set("service_id", id)
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	if c.Has("domain") {
		id, err := c.DomainID(c.Str("domain"))
		if err != nil {
			return err
		}
		q.Set("domain_id", id)
	}
	setQuery(c, q, "resource-name", "resource_name")
	setQuery(c, q, "region", "region_id")
	items, err := c.GetAll(svc, "/limits", "limits", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cli.Cols("ID", "id", "Project ID", "project_id", "Domain ID", "domain_id", "Service ID", "service_id", "Resource Name", "resource_name",
		"Resource Limit", "resource_limit", "Description", "description", "Region ID", "region_id"))
}

func catalog(c *cli.Ctx) ([]M, error) {
	s, err := c.Session()
	if err != nil {
		return nil, err
	}
	return cli.Maps(s.Catalog()), nil
}
