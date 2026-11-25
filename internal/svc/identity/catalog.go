package identity

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

func init() {
	r := app.Register
	r("access rule delete", accessRuleDelete)
	r("access rule list", accessRuleList)
	r("access rule show", accessRuleShow)
	r("application credential create", appCredCreate)
	r("application credential delete", appCredDelete)
	r("application credential list", appCredList)
	r("application credential show", appCredShow)
	r("catalog list", catalogList)
	r("catalog show", catalogShow)
	r("credential create", credentialCreate)
	r("credential delete", credentialDelete)
	r("credential list", credentialList)
	r("credential set", credentialSet)
	r("credential show", credentialShow)
	r("endpoint add project", func(c *app.Ctx) (any, error) { return endpointProject(c, true) })
	r("endpoint remove project", func(c *app.Ctx) (any, error) { return endpointProject(c, false) })
	r("endpoint create", endpointCreate)
	r("endpoint delete", endpointDelete)
	r("endpoint list", endpointList)
	r("endpoint set", endpointSet)
	r("endpoint show", endpointShow)
	r("region create", regionCreate)
	r("region delete", regionDelete)
	r("region list", regionList)
	r("region set", regionSet)
	r("region show", regionShow)
	r("service create", serviceCreate)
	r("service delete", serviceDelete)
	r("service list", serviceList)
	r("service set", serviceSet)
	r("service show", serviceShow)
}

// ---------------- access rules ----------------

func accessRuleDelete(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	failed := 0
	items := c.Args.List("access_rule")
	for _, ac := range items {
		_, err := c.GetKey(svc, "/users/"+uid+"/access_rules/"+ac, "access_rule", nil)
		if err == nil {
			err = c.Delete(svc, "/users/"+uid+"/access_rules/"+ac)
		}
		if err != nil {
			failed++
			c.Error("Failed to delete access rule with ID '%s': %s", ac, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d access rules failed to delete.", failed, len(items))
	}
	return nil, nil
}

func accessRuleList(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	if c.Args.Truthy("user") {
		u, err := findUserOSC(c, c.Args.Str("user"), c.Args.Str("user_domain"))
		if err != nil {
			return nil, err
		}
		uid = app.Str(u["id"])
	}
	data, err := c.List(svc, "/users/"+uid+"/access_rules", "access_rules", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeListNone(data, []app.Col{{Header: "ID"}, {Header: "Service"}, {Header: "Method"}, {Header: "Path"}}), nil
}

func accessRuleShow(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	ar, err := c.GetKey(svc, "/users/"+uid+"/access_rules/"+c.Args.Str("access_rule"), "access_rule", nil)
	if err != nil {
		return nil, err
	}
	return app.ShowPairs("ID", ar["id"], "Method", ar["method"], "Path", ar["path"], "Service", ar["service"]), nil
}

// ---------------- application credentials ----------------

func rolesColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		var names []any
		for _, r := range app.ToMaps(v) {
			names = append(names, r["name"])
		}
		return output.FormatList(names, ", ")
	}}
}

var appCredCols = []app.Col{
	{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Description", Key: "description"},
	{Header: "Project ID", Key: "project_id"}, {Header: "Roles", Key: "roles", Fmt: rolesColumn},
	{Header: "Unrestricted", Key: "unrestricted"}, {Header: "Access Rules", Key: "access_rules"}, {Header: "Expires At", Key: "expires_at"},
}

func formatAppCred(o M, secret bool) any {
	cs := appCredCols
	if secret {
		cs = append(append([]app.Col{}, cs...), app.Col{Header: "Secret", Key: "secret"})
	}
	l := app.MakeListNone([]M{o}, cs)
	return app.ShowPairs(flatten(l.Columns, l.Rows[0])...)
}

func flatten(cols []string, vals []any) []any {
	var kv []any
	for i := range cols {
		kv = append(kv, cols[i], vals[i])
	}
	return kv
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12}$`)

func isUUIDLike(v string) bool {
	s := strings.Trim(strings.ReplaceAll(strings.ReplaceAll(v, "urn:", ""), "uuid:", ""), "{}")
	return uuidRe.MatchString(s)
}

func appCredCreate(c *app.Ctx) (any, error) {
	a := c.Args
	uid := c.S().UserID()
	roles := []any{}
	for _, r := range a.List("role") {
		if isUUIDLike(r) {
			roles = append(roles, M{"id": r})
		} else {
			roles = append(roles, M{"name": r})
		}
	}
	var expires any
	if a.Truthy("expiration") {
		t, err := time.Parse("2006-01-02T15:04:05", a.Str("expiration"))
		if err != nil {
			return nil, app.Errorf("time data '%s' does not match format '%%Y-%%m-%%dT%%H:%%M:%%S'", a.Str("expiration"))
		}
		expires = t.Format("2006-01-02T15:04:05.000000")
	}
	unrestricted := a.Bool("unrestricted")
	if a.Bool("restricted") {
		unrestricted = false
	}
	var rules any = []any{}
	if a.Truthy("access_rules") {
		var v any
		if err := json.Unmarshal([]byte(a.Str("access_rules")), &v); err != nil {
			data, err := os.ReadFile(a.Str("access_rules"))
			if err != nil {
				return nil, app.Errorf("Access rules is not valid JSON string or file does not exist.")
			}
			if err := json.Unmarshal(data, &v); err != nil {
				return nil, app.Errorf("%s", err)
			}
		}
		rules = v
	}
	body := M{"name": a.Str("name"), "roles": roles, "expires_at": expires, "description": a.Raw("description"), "secret": a.Raw("secret"), "unrestricted": unrestricted, "access_rules": rules}
	o, err := c.PostKey(svc, "/users/"+uid+"/application_credentials", "application_credential", M{"application_credential": body})
	if err != nil {
		return nil, err
	}
	return formatAppCred(o, true), nil
}

func findAppCred(c *app.Ctx, uid, name string) (M, error) {
	f := finder("/users/"+uid+"/application_credentials", "application_credential", "application_credentials", "ApplicationCredential")
	f.GetQuery = url.Values{"user_id": {uid}}
	f.NoNameFilter = true
	return c.Find(f, name)
}

func appCredDelete(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	return nil, multi(c, c.Args.List("application_credential"), "application credential", func(n string) error {
		o, err := findAppCred(c, uid, n)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/users/"+uid+"/application_credentials/"+app.Str(o["id"]))
	})
}

func appCredList(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	if c.Args.Truthy("user") {
		var err error
		if uid, err = userIDSDK(c, c.Args.Str("user"), c.Args.Str("user_domain"), true); err != nil {
			return nil, err
		}
	}
	data, err := c.List(svc, "/users/"+uid+"/application_credentials", "application_credentials", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeListNone(data, append([]app.Col{}, appCredCols...)), nil
}

func appCredShow(c *app.Ctx) (any, error) {
	uid := c.S().UserID()
	o, err := findAppCred(c, uid, c.Args.Str("application_credential"))
	if err != nil {
		return nil, err
	}
	return formatAppCred(o, false), nil
}

// ---------------- catalog ----------------

func endpointsColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		ret := ""
		for _, ep := range app.ToMaps(v) {
			region := app.Str(ep["region_id"])
			if region == "" {
				region = app.Str(ep["region"])
			}
			if region == "" {
				region = "<none>"
			}
			ret += region + "\n"
			ret += "  " + app.Str(ep["interface"]) + ": " + app.Str(ep["url"]) + "\n"
		}
		return ret
	}}
}

func catalogList(c *app.Ctx) (any, error) {
	return app.MakeList(app.ToMaps(c.S().Catalog), []app.Col{{Header: "Name", Key: "name"}, {Header: "Type", Key: "type"}, {Header: "Endpoints", Key: "endpoints", Fmt: endpointsColumn}}), nil
}

func catalogShow(c *app.Ctx) (any, error) {
	want := c.Args.Str("service")
	for _, s := range app.ToMaps(c.S().Catalog) {
		if app.Str(s["name"]) == want || app.Str(s["type"]) == want {
			d := map[string]any{}
			for k, v := range s {
				if k != "links" {
					d[k] = v
				}
			}
			d["endpoints"] = endpointsColumn(s["endpoints"])
			return app.ShowMap(d), nil
		}
	}
	c.Error("service %s not found\n", want)
	return &output.ShowOne{}, nil
}

// ---------------- credentials ----------------

func formatCredential(o M) any {
	n := []string{"blob", "id", "project_id", "type", "user_id"}
	return cols(o, n, n)
}

func credentialCreate(c *app.Ctx) (any, error) {
	a := c.Args
	u, err := sdkFind(c, fUser, a.Str("user"), "")
	if err != nil {
		return nil, err
	}
	var project any
	if a.Truthy("project") {
		p, err := sdkFind(c, fProject, a.Str("project"), "")
		if err != nil {
			return nil, err
		}
		project = p["id"]
	}
	o, err := c.PostKey(svc, "/credentials", "credential", M{"credential": M{"user_id": u["id"], "type": a.Str("type"), "blob": a.Str("data"), "project_id": project}})
	if err != nil {
		return nil, err
	}
	return formatCredential(o), nil
}

func credentialDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("credential")
	failed := 0
	for _, i := range items {
		if err := c.Delete(svc, "/credentials/"+i); err != nil {
			failed++
			c.Error("Failed to delete credentials with ID '%s': %s", i, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d credential failed to delete.", failed, len(items))
	}
	return nil, nil
}

func credentialList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("user") {
		did := ""
		if a.Truthy("user_domain") {
			d, err := sdkFind(c, fDomain, a.Str("user_domain"), "")
			if err != nil {
				return nil, err
			}
			did = app.Str(d["id"])
		}
		u, err := sdkFind(c, fUser, a.Str("user"), did)
		if err != nil {
			return nil, err
		}
		q.Set("user_id", app.Str(u["id"]))
	}
	if a.Truthy("type") {
		q.Set("type", a.Str("type"))
	}
	data, err := c.List(svc, "/credentials", "credentials", q)
	if err != nil {
		return nil, err
	}
	return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Type", Key: "type"}, {Header: "User ID", Key: "user_id"}, {Header: "Data", Key: "blob"}, {Header: "Project ID", Key: "project_id"}}), nil
}

func credentialSet(c *app.Ctx) (any, error) {
	a := c.Args
	u, err := sdkFind(c, fUser, a.Str("user"), "")
	if err != nil {
		return nil, err
	}
	var project any
	if a.Truthy("project") {
		p, err := sdkFind(c, fProject, a.Str("project"), "")
		if err != nil {
			return nil, err
		}
		project = p["id"]
	}
	body := M{"user": u["id"], "type": a.Raw("type"), "blob": a.Raw("data"), "project": project}
	// openstacksdk ignores unknown attributes "user"/"project": only type/blob are sent
	b := M{"type": body["type"], "blob": body["blob"]}
	_, err = c.Patch(svc, "/credentials/"+a.Str("credential"), M{"credential": b})
	return nil, err
}

func credentialShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/credentials/"+c.Args.Str("credential"), "credential", nil)
	if err != nil {
		return nil, err
	}
	return formatCredential(o), nil
}

// ---------------- endpoints ----------------

// findServiceSDK mimics common.find_service_sdk
func findServiceSDK(c *app.Ctx, nameTypeOrID string) (M, error) {
	s, err := c.Find(fService, nameTypeOrID)
	if err == nil {
		return s, nil
	}
	if strings.HasPrefix(err.Error(), "More than one") {
		return nil, err
	}
	if _, ok := err.(*app.CommandError); !ok {
		return nil, err
	}
	data, err := c.List(svc, "/services", "services", url.Values{"type": {nameTypeOrID}})
	if err != nil {
		return nil, err
	}
	switch len(data) {
	case 0:
		return nil, app.Errorf("No service with a type, name or ID of '%s' exists.", nameTypeOrID)
	case 1:
		return data[0], nil
	}
	return nil, app.Errorf("Multiple service matches found for '%s', use an ID to be more specific.", nameTypeOrID)
}

func formatEndpoint(e, s M) any {
	return app.ShowPairs("enabled", e["enabled"], "id", e["id"], "interface", e["interface"], "region", e["region_id"], "region_id", e["region_id"],
		"service_id", e["service_id"], "url", e["url"], "service_name", s["name"], "service_type", s["type"])
}

func endpointProject(c *app.Ctx, add bool) (any, error) {
	a := c.Args
	e, err := oscFind(c, fEndpoint, a.Str("endpoint"), "")
	if err != nil {
		return nil, err
	}
	p, err := findProjectOSC(c, a.Str("project"), a.Str("project_domain"))
	if err != nil {
		return nil, err
	}
	path := "/OS-EP-FILTER/projects/" + app.Str(p["id"]) + "/endpoints/" + app.Str(e["id"])
	if add {
		_, err = c.Request(svc, "PUT", path, nil, nil, nil)
	} else {
		err = c.Delete(svc, path)
	}
	return nil, err
}

func endpointCreate(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServiceSDK(c, a.Str("service"))
	if err != nil {
		return nil, err
	}
	body := M{"service_id": s["id"], "url": a.Str("url"), "interface": a.Str("interface"), "enabled": a.Bool("enabled")}
	if a.Truthy("region") {
		r, err := c.GetKey(svc, "/regions/"+a.Str("region"), "region", nil)
		if err != nil {
			return nil, err
		}
		body["region_id"] = r["id"]
	}
	e, err := c.PostKey(svc, "/endpoints", "endpoint", M{"endpoint": body})
	if err != nil {
		return nil, err
	}
	return formatEndpoint(e, s), nil
}

func endpointDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("endpoint")
	failed := 0
	for _, i := range items {
		e, err := c.Find(fEndpoint, i)
		if err == nil {
			err = c.Delete(svc, "/endpoints/"+app.Str(e["id"]))
		}
		if err != nil {
			failed++
			c.Error("Failed to delete endpoint with ID '%s': %s", i, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d endpoints failed to delete.", failed, len(items))
	}
	return nil, nil
}

func endpointList(c *app.Ctx) (any, error) {
	a := c.Args
	var endpoint M
	if a.Truthy("endpoint") {
		var err error
		if endpoint, err = c.Find(fEndpoint, a.Str("endpoint")); err != nil {
			return nil, err
		}
	}
	var project M
	if a.Truthy("project") {
		var err error
		if project, err = sdkFind(c, fProject, a.Str("project"), a.Str("project_domain")); err != nil {
			return nil, err
		}
	}
	if endpoint != nil {
		data, err := c.List(svc, "/OS-EP-FILTER/endpoints/"+app.Str(endpoint["id"])+"/projects", "projects", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}}), nil
	}
	q := url.Values{}
	if a.Truthy("service") {
		s, err := findServiceSDK(c, a.Str("service"))
		if err != nil {
			return nil, err
		}
		q.Set("service_id", app.Str(s["id"]))
	}
	if a.Truthy("interface") {
		q.Set("interface", a.Str("interface"))
	}
	if a.Truthy("region") {
		r, err := c.GetKey(svc, "/regions/"+a.Str("region"), "region", nil)
		if err != nil {
			return nil, err
		}
		q.Set("region_id", app.Str(r["id"]))
	}
	var data []M
	var err error
	if project != nil {
		data, err = c.List(svc, "/OS-EP-FILTER/projects/"+app.Str(project["id"])+"/endpoints", "endpoints", nil)
	} else {
		data, err = c.List(svc, "/endpoints", "endpoints", q)
	}
	if err != nil {
		return nil, err
	}
	for _, ep := range data {
		s, err := c.Find(fService, app.Str(ep["service_id"]))
		if err != nil {
			return nil, err
		}
		ep["service_name"] = s["name"]
		ep["service_type"] = s["type"]
	}
	return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Region", Key: "region_id"}, {Header: "Service Name", Key: "service_name"},
		{Header: "Service Type", Key: "service_type"}, {Header: "Enabled", Key: "enabled"}, {Header: "Interface", Key: "interface"}, {Header: "URL", Key: "url"}}), nil
}

func endpointSet(c *app.Ctx) (any, error) {
	a := c.Args
	e, err := c.Find(fEndpoint, a.Str("endpoint"))
	if err != nil {
		return nil, err
	}
	body := M{}
	if a.Truthy("service") {
		s, err := findServiceSDK(c, a.Str("service"))
		if err != nil {
			return nil, err
		}
		body["service_id"] = s["id"]
	}
	if a.Bool("enabled") {
		body["enabled"] = true
	}
	if a.Bool("disabled") {
		body["enabled"] = false
	}
	for _, k := range []string{"url", "interface"} {
		if a.Truthy(k) {
			body[k] = a.Str(k)
		}
	}
	if a.Truthy("region") {
		body["region_id"] = a.Str("region")
	}
	_, err = c.Patch(svc, "/endpoints/"+app.Str(e["id"]), M{"endpoint": body})
	return nil, err
}

func endpointShow(c *app.Ctx) (any, error) {
	e, err := c.Find(fEndpoint, c.Args.Str("endpoint"))
	if err != nil {
		return nil, err
	}
	s, err := findServiceSDK(c, app.Str(e["service_id"]))
	if err != nil {
		return nil, err
	}
	return formatEndpoint(e, s), nil
}

// ---------------- regions ----------------

func formatRegion(o M) any {
	return app.ShowPairs("region", o["id"], "description", o["description"], "parent_region", o["parent_region_id"])
}

func regionCreate(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.PostKey(svc, "/regions", "region", M{"region": M{"id": a.Str("region"), "parent_region_id": a.Raw("parent_region"), "description": a.Raw("description")}})
	if err != nil {
		return nil, err
	}
	return formatRegion(o), nil
}

func regionDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("region")
	failed := 0
	for _, i := range items {
		if err := c.Delete(svc, "/regions/"+i); err != nil {
			failed++
			c.Error("Failed to delete region with ID '%s': %s", i, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d regions failed to delete.", failed, len(items))
	}
	return nil, nil
}

func regionList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/regions", "regions", cloud.Q("parent_region_id", c.Args.Str("parent_region")))
	if err != nil {
		return nil, err
	}
	return app.MakeListNone(data, []app.Col{{Header: "Region", Key: "id"}, {Header: "Parent Region", Key: "parent_region_id"}, {Header: "Description", Key: "description"}}), nil
}

func regionSet(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("parent_region") {
		body["parent_region_id"] = a.Str("parent_region")
	}
	_, err := c.Patch(svc, "/regions/"+a.Str("region"), M{"region": body})
	return nil, err
}

func regionShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/regions/"+c.Args.Str("region"), "region", nil)
	if err != nil {
		return nil, err
	}
	return formatRegion(o), nil
}

// ---------------- services ----------------

func formatService(o M) any {
	return app.ShowPairs("id", o["id"], "name", o["name"], "type", o["type"], "enabled", o["enabled"], "description", o["description"])
}

func serviceCreate(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.PostKey(svc, "/services", "service", M{"service": M{"name": a.Raw("name"), "type": a.Str("type"), "description": a.Raw("description"), "enabled": a.Bool("is_enabled")}})
	if err != nil {
		return nil, err
	}
	return formatService(o), nil
}

func serviceDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("service")
	failed := 0
	for _, i := range items {
		s, err := findServiceSDK(c, i)
		if err == nil {
			err = c.Delete(svc, "/services/"+app.Str(s["id"]))
		}
		if err != nil {
			failed++
			c.Error("Failed to delete consumer with type, name or ID '%s': %s", i, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d services failed to delete.", failed, len(items))
	}
	return nil, nil
}

func serviceList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/services", "services", nil)
	if err != nil {
		return nil, err
	}
	for i := range data {
		data[i] = app.SDK("identity.Service", data[i])
	}
	cs := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Type", Key: "type"}}
	if c.Args.Bool("long") {
		cs = append(cs, app.Col{Header: "Description", Key: "description"}, app.Col{Header: "Enabled", Key: "is_enabled"})
	}
	return app.MakeListNone(data, cs), nil
}

func serviceSet(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServiceSDK(c, a.Str("service"))
	if err != nil {
		return nil, err
	}
	body := M{}
	for _, k := range []string{"type", "name", "description"} {
		if a.Truthy(k) {
			body[k] = a.Str(k)
		}
	}
	if a.IsSet("is_enabled") {
		body["enabled"] = a.Bool("is_enabled")
	}
	_, err = c.Patch(svc, "/services/"+app.Str(s["id"]), M{"service": body})
	return nil, err
}

func serviceShow(c *app.Ctx) (any, error) {
	s, err := findServiceSDK(c, c.Args.Str("service"))
	if err != nil {
		return nil, err
	}
	return formatService(s), nil
}
