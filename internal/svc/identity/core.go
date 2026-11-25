package identity

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
)

func init() {
	r := app.Register
	r("domain create", domainCreate)
	r("domain delete", domainDelete)
	r("domain list", domainList)
	r("domain set", domainSet)
	r("domain show", domainShow)
	r("project create", projectCreate)
	r("project delete", projectDelete)
	r("project list", projectList)
	r("project set", projectSet)
	r("project show", projectShow)
	r("user create", userCreate)
	r("user delete", userDelete)
	r("user list", userList)
	r("user set", userSet)
	r("user password set", userPasswordSet)
	r("user show", userShow)
	r("group add user", groupAddUser)
	r("group contains user", groupContainsUser)
	r("group create", groupCreate)
	r("group delete", groupDelete)
	r("group list", groupList)
	r("group remove user", groupRemoveUser)
	r("group set", groupSet)
	r("group show", groupShow)
	r("role add", func(c *app.Ctx) (any, error) { return nil, roleAddRemove(c, true) })
	r("role remove", func(c *app.Ctx) (any, error) { return nil, roleAddRemove(c, false) })
	r("role create", roleCreate)
	r("role delete", roleDelete)
	r("role list", roleList)
	r("role set", roleSet)
	r("role show", roleShow)
	r("role assignment list", roleAssignmentList)
	r("implied role create", impliedRoleCreate)
	r("implied role delete", impliedRoleDelete)
	r("implied role list", impliedRoleList)
}

// ---------------- domain ----------------

func formatDomain(d M) any {
	return cols(d, []string{"id", "name", "enabled", "description", "options"}, []string{"id", "name", "enabled", "description", "options"})
}

func domainCreate(c *app.Ctx) (any, error) {
	a := c.Args
	options := M{}
	if a.IsSet("immutable") {
		options["immutable"] = a.Bool("immutable")
	}
	body := M{"name": a.Str("name"), "description": a.Raw("description"), "options": options, "enabled": a.Bool("is_enabled")}
	d, err := c.PostKey(svc, "/domains", "domain", M{"domain": body})
	if err != nil {
		if isConflict(err) && a.Bool("or_show") {
			d, err = sdkFind(c, fDomain, a.Str("name"), "")
			if err != nil {
				return nil, err
			}
			c.Info("Returning existing domain %s", app.Str(d["name"]))
		} else {
			return nil, err
		}
	}
	return formatDomain(d), nil
}

func domainDelete(c *app.Ctx) (any, error) {
	return nil, multi(c, c.Args.List("domain"), "domain", func(n string) error {
		d, err := sdkFind(c, fDomain, n, "")
		if err != nil {
			return err
		}
		return c.Delete(svc, "/domains/"+app.Str(d["id"]))
	})
}

func domainList(c *app.Ctx) (any, error) {
	q := cloud.Q("name", c.Args.Str("name"))
	if c.Args.Bool("is_enabled") {
		q.Set("enabled", "True")
	}
	data, err := c.List(svc, "/domains", "domains", q)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Enabled", Key: "enabled"}, {Header: "Description", Key: "description"}}), nil
}

func domainSet(c *app.Ctx) (any, error) {
	a := c.Args
	d, err := sdkFind(c, fDomain, a.Str("domain"), "")
	if err != nil {
		return nil, err
	}
	body := M{}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.IsSet("is_enabled") {
		body["enabled"] = a.Bool("is_enabled")
	}
	if a.IsSet("immutable") {
		body["options"] = M{"immutable": a.Bool("immutable")}
	}
	_, err = c.Patch(svc, "/domains/"+app.Str(d["id"]), M{"domain": body})
	return nil, err
}

func domainShow(c *app.Ctx) (any, error) {
	d, err := sdkFind(c, fDomain, c.Args.Str("domain"), "")
	if err != nil {
		return nil, err
	}
	return formatDomain(d), nil
}

// ---------------- project ----------------

func projectCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{"name": a.Str("name"), "description": a.Raw("description"), "enabled": a.Bool("enabled")}
	domain := ""
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		domain = app.Str(d["id"])
		body["domain_id"] = domain
	}
	if a.Truthy("parent") {
		p, err := oscFind(c, fProject, a.Str("parent"), "")
		if err != nil {
			return nil, err
		}
		body["parent_id"] = p["id"]
	}
	for k, v := range a.Dict("properties") {
		if k == "is_domain" {
			switch strings.ToLower(app.Str(v)) {
			case "true":
				v = true
			case "false":
				v = false
			case "none":
				v = nil
			}
		}
		body[k] = v
	}
	tags := uniqStr(a.List("tags"))
	body["tags"] = tags
	options := M{}
	if a.IsSet("immutable") {
		options["immutable"] = a.Bool("immutable")
	}
	body["options"] = options
	p, err := c.PostKey(svc, "/projects", "project", M{"project": dropNil(body)})
	if err != nil {
		if isConflict(err) && a.Bool("or_show") {
			p, err = oscFind(c, fProject, a.Str("name"), domain)
			if err != nil {
				return nil, err
			}
			c.Info("Returning existing project %s", app.Str(p["name"]))
		} else {
			return nil, err
		}
	}
	return showKS(p), nil
}

func uniqStr(l []string) []any {
	seen := map[string]bool{}
	out := []any{}
	for _, x := range l {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func projectDelete(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		did = app.Str(d["id"])
	}
	return nil, multi(c, a.List("projects"), "project", func(n string) error {
		p, err := oscFind(c, fProject, n, did)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/projects/"+app.Str(p["id"]))
	})
}

func projectList(c *app.Ctx) (any, error) {
	a := c.Args
	columns := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}}
	if a.Bool("long") {
		columns = append(columns, app.Col{Header: "Domain ID", Key: "domain_id"}, app.Col{Header: "Description", Key: "description"}, app.Col{Header: "Enabled", Key: "enabled"})
	}
	q := url.Values{}
	domainID := ""
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		domainID = app.Str(d["id"])
		q.Set("domain_id", domainID)
	}
	if a.Truthy("parent") {
		p, err := findProjectOSC(c, a.Str("parent"), "")
		if err != nil {
			return nil, err
		}
		q.Set("parent_id", app.Str(p["id"]))
	}
	userID := ""
	if a.Truthy("user") {
		u, err := oscFind(c, fUser, a.Str("user"), domainID)
		if err != nil {
			return nil, err
		}
		userID = app.Str(u["id"])
	}
	if a.IsSet("is_enabled") {
		q.Set("is_enabled", pyBool(a.Bool("is_enabled")))
	}
	tagArgs(c, q)
	if a.Bool("my_projects") {
		q = url.Values{}
		userID = c.S().UserID()
	}
	var data []M
	var err error
	if userID != "" {
		data, err = c.List(svc, "/users/"+userID+"/projects", "projects", q)
	} else {
		data, err = c.List(svc, "/projects", "projects", q)
		if err != nil && isForbidden(err) && len(q) == 0 {
			data, err = c.List(svc, "/users/"+c.S().UserID()+"/projects", "projects", nil)
		}
	}
	if err != nil {
		return nil, err
	}
	if s := a.Str("sort"); s != "" {
		data, err = sortItems(data, s)
		if err != nil {
			return nil, err
		}
	}
	return app.MakeList(data, columns), nil
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// sortItems mimics osc_lib utils.sort_items("key1:asc,key2:desc").
func sortItems(items []M, spec string) ([]M, error) {
	keys := strings.Split(spec, ",")
	out := append([]M{}, items...)
	for i := len(keys) - 1; i >= 0; i-- {
		k, dir, _ := strings.Cut(keys[i], ":")
		if dir != "" && dir != "asc" && dir != "desc" {
			return nil, app.Errorf("Specify sort direction: asc or desc. Got %s", dir)
		}
		rev := dir == "desc"
		sort.SliceStable(out, func(x, y int) bool {
			a, b := app.Str(out[x][k]), app.Str(out[y][k])
			if rev {
				return a > b
			}
			return a < b
		})
	}
	return out, nil
}

func projectSet(c *app.Ctx) (any, error) {
	a := c.Args
	p, err := findProjectOSC(c, a.Str("project"), a.Str("domain"))
	if err != nil {
		return nil, err
	}
	body := M{}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.IsSet("enabled") {
		body["enabled"] = a.Bool("enabled")
	}
	if a.IsSet("immutable") {
		body["options"] = M{"immutable": a.Bool("immutable")}
	}
	for k, v := range a.Dict("properties") {
		body[k] = v
	}
	updateTags(c, p, body)
	_, err = c.Patch(svc, "/projects/"+app.Str(p["id"]), M{"project": body})
	return nil, err
}

// updateTags mimics tag.update_tags_in_args.
func updateTags(c *app.Ctx, obj M, body M) {
	a := c.Args
	cur := []string{}
	for _, t := range app.Slice(obj["tags"]) {
		cur = append(cur, app.Str(t))
	}
	if a.Bool("clear_tags") {
		body["tags"] = []any{}
		cur = nil
	}
	if rm := a.List("remove_tag"); len(rm) > 0 {
		set := map[string]bool{}
		for _, t := range cur {
			set[t] = true
		}
		for _, t := range rm {
			delete(set, t)
		}
		body["tags"] = sortedSet(set)
		return
	}
	if add := a.List("tags"); len(add) > 0 {
		set := map[string]bool{}
		for _, t := range cur {
			set[t] = true
		}
		for _, t := range add {
			set[t] = true
		}
		body["tags"] = sortedSet(set)
	}
}

func sortedSet(set map[string]bool) []any {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = k
	}
	return out
}

func projectShow(c *app.Ctx) (any, error) {
	a := c.Args
	name := tokenResource(c, "project", a.Str("project"), a.Str("domain"))
	did := ""
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		did = app.Str(d["id"])
	}
	p, err := oscFind(c, fProject, name, did)
	if err != nil {
		return nil, err
	}
	if a.Bool("parents") || a.Bool("children") {
		q := url.Values{}
		if a.Bool("parents") {
			q.Set("parents_as_ids", "")
		}
		if a.Bool("children") {
			q.Set("subtree_as_ids", "")
		}
		p, err = c.GetKey(svc, "/projects/"+app.Str(p["id"]), "project", q)
		if err != nil {
			return nil, err
		}
	}
	return showKS(p), nil
}

// ---------------- user ----------------

func formatUser(u M) any {
	if u["options"] == nil {
		u["options"] = M{}
	}
	names := []string{"default_project_id", "domain_id", "email", "enabled", "id", "name", "description", "password_expires_at", "options"}
	return cols(u, names, names)
}

func userOptions(c *app.Ctx) M {
	a := c.Args
	o := M{}
	pairs := []struct{ on, off, key string }{
		{"ignore_lockout_failure_attempts", "no_ignore_lockout_failure_attempts", "ignore_lockout_failure_attempts"},
		{"ignore_password_expiry", "no_ignore_password_expiry", "ignore_password_expiry"},
		{"ignore_change_password_upon_first_use", "no_ignore_change_password_upon_first_use", "ignore_change_password_upon_first_use"},
		{"enable_lock_password", "disable_lock_password", "lock_password"},
		{"enable_multi_factor_auth", "disable_multi_factor_auth", "multi_factor_auth_enabled"},
	}
	for _, p := range pairs {
		if a.Bool(p.on) {
			o[p.key] = true
		}
		if a.Bool(p.off) {
			o[p.key] = false
		}
	}
	if rules := a.List("multi_factor_auth_rule"); len(rules) > 0 {
		var rs []any
		for _, r := range rules {
			var parts []any
			for _, x := range strings.Split(r, ",") {
				parts = append(parts, x)
			}
			rs = append(rs, parts)
		}
		o["multi_factor_auth_rules"] = rs
	}
	return o
}

func getPassword(prompt string, confirm bool) (string, error) {
	p1, err := cloud.PromptPassword(prompt)
	if err != nil {
		return "", app.Errorf("Error reading password")
	}
	if confirm {
		p2, err := cloud.PromptPassword("Repeat " + prompt)
		if err != nil {
			return "", app.Errorf("Error reading password")
		}
		if p1 != p2 {
			return "", app.Errorf("The passwords entered were not the same")
		}
	}
	return p1, nil
}

func userCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	domainID := ""
	if a.Truthy("domain") {
		d, err := sdkFind(c, fDomain, a.Str("domain"), "")
		if err != nil {
			return nil, err
		}
		domainID = app.Str(d["id"])
		body["domain_id"] = domainID
	}
	if a.Truthy("project") {
		pd := ""
		if a.Truthy("project_domain") {
			d, err := sdkFind(c, fDomain, a.Str("project_domain"), "")
			if err != nil {
				return nil, err
			}
			pd = app.Str(d["id"])
		}
		p, err := sdkFind(c, fProject, a.Str("project"), pd)
		if err != nil {
			return nil, err
		}
		body["default_project_id"] = p["id"]
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("email") {
		body["email"] = a.Str("email")
	}
	body["enabled"] = !a.Bool("disable")
	var password any
	if a.Truthy("password") {
		password = a.Str("password")
	} else if a.Bool("password_prompt") {
		pw, err := getPassword("User Password:", true)
		if err != nil {
			return nil, err
		}
		password = pw
	}
	if !app.Truthy(password) {
		c.Warn("No password was supplied, authentication will fail when a user does not have a password.")
	}
	body["password"] = password
	body["name"] = a.Str("name")
	if o := userOptions(c); len(o) > 0 {
		body["options"] = o
	}
	u, err := c.PostKey(svc, "/users", "user", M{"user": body})
	if err != nil {
		if isConflict(err) && a.Bool("or_show") {
			u, err = sdkFind(c, fUser, a.Str("name"), domainID)
			if err != nil {
				return nil, err
			}
			c.Info("Returning existing user %s", app.Str(u["name"]))
		} else {
			return nil, err
		}
	}
	return formatUser(u), nil
}

func userDelete(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		if d, err := sdkFind(c, fDomain, a.Str("domain"), ""); err == nil {
			did = app.Str(d["id"])
		}
	}
	return nil, multi(c, a.List("users"), "user", func(n string) error {
		u, err := sdkFind(c, fUser, n, did)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/users/"+app.Str(u["id"]))
	})
}

func userList(c *app.Ctx) (any, error) {
	a := c.Args
	domain := ""
	if a.Truthy("domain") {
		d, err := sdkFind(c, fDomain, a.Str("domain"), "")
		if err != nil {
			return nil, err
		}
		domain = app.Str(d["id"])
	}
	group := ""
	if a.Truthy("group") {
		g, err := sdkFind(c, fGroup, a.Str("group"), a.Str("domain"))
		if err != nil {
			return nil, err
		}
		group = app.Str(g["id"])
	}
	var data []M
	var err error
	switch {
	case a.Truthy("project"):
		p, err := sdkFind(c, fProject, a.Str("project"), domain)
		if err != nil {
			return nil, err
		}
		ras, err := c.List(svc, "/role_assignments", "role_assignments", url.Values{"scope.project.id": {app.Str(p["id"])}})
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, ra := range ras {
			if u, ok := ra["user"].(M); ok {
				id := app.Str(u["id"])
				if seen[id] {
					continue
				}
				seen[id] = true
				user, err := sdkFind(c, fUser, id, "")
				if err != nil {
					return nil, err
				}
				data = append(data, user)
			}
		}
	case a.Truthy("group"):
		data, err = c.List(svc, "/groups/"+group+"/users", "users", cloud.Q("domain_id", domain))
	case a.IsSet("is_enabled"):
		data, err = c.List(svc, "/users", "users", cloud.Q("domain_id", domain, "enabled", a.Bool("is_enabled")))
	default:
		data, err = c.List(svc, "/users", "users", cloud.Q("domain_id", domain))
	}
	if err != nil {
		return nil, err
	}
	columns := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}}
	if a.Bool("long") {
		columns = append(columns, app.Col{Header: "Project", Key: "default_project_id", Get: nilIfMissing("default_project_id")},
			app.Col{Header: "Domain", Key: "domain_id"}, app.Col{Header: "Description", Get: nilIfMissing("description")},
			app.Col{Header: "Email", Get: nilIfMissing("email")}, app.Col{Header: "Enabled", Key: "enabled"})
	}
	return app.MakeList(data, columns), nil
}

// nilIfMissing returns None for SDK attributes absent from the response.
func nilIfMissing(k string) func(M) any {
	return func(o M) any { return o[k] }
}

func userSet(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("password_prompt") {
		pw, err := getPassword("User Password:", true)
		if err != nil {
			return nil, err
		}
		a.Set("password", pw)
	}
	if a.IsSet("password") && a.Str("password") == "" {
		c.Warn("No password was supplied, authentication will fail when a user does not have a password.")
	}
	var u M
	var err error
	if a.Truthy("domain") {
		// _get_token_resource is a no-op with the SDK identity proxy
		name := a.Str("user")
		d, err := sdkFind(c, fDomain, a.Str("domain"), "")
		if err != nil {
			return nil, err
		}
		u, err = sdkFind(c, fUser, name, app.Str(d["id"]))
		if err != nil {
			return nil, err
		}
	} else {
		u, err = sdkFind(c, fUser, a.Str("user"), "")
		if err != nil {
			return nil, err
		}
	}
	body := M{}
	for _, k := range []string{"name", "email", "password", "description"} {
		if a.Truthy(k) {
			body[k] = a.Str(k)
		}
	}
	if a.Truthy("project") {
		pd := ""
		if a.Truthy("project_domain") {
			d, err := sdkFind(c, fDomain, a.Str("project_domain"), "")
			if err != nil {
				return nil, err
			}
			pd = app.Str(d["id"])
		}
		p, err := sdkFind(c, fProject, a.Str("project"), pd)
		if err != nil {
			return nil, err
		}
		body["default_project_id"] = p["id"]
	}
	body["enabled"] = u["enabled"]
	if a.Bool("enable") {
		body["enabled"] = true
	}
	if a.Bool("disable") {
		body["enabled"] = false
	}
	if o := userOptions(c); len(o) > 0 {
		body["options"] = o
	}
	_, err = c.Patch(svc, "/users/"+app.Str(u["id"]), M{"user": body})
	return nil, err
}

func userPasswordSet(c *app.Ctx) (any, error) {
	a := c.Args
	uid := c.S().UserID()
	cur := a.Str("original_password")
	if !a.IsSet("original_password") {
		var err error
		if cur, err = getPassword("Current Password:", false); err != nil {
			return nil, err
		}
	}
	pw := a.Str("password")
	if !a.IsSet("password") {
		var err error
		if pw, err = getPassword("New Password:", true); err != nil {
			return nil, err
		}
	}
	if pw == "" {
		c.Warn("No password was supplied, authentication will fail when a user does not have a password.")
	}
	_, err := c.Post(svc, "/users/"+uid+"/password", M{"user": M{"original_password": cur, "password": pw}})
	return nil, err
}

func userShow(c *app.Ctx) (any, error) {
	a := c.Args
	name := a.Str("user") // _get_token_resource is a no-op with the SDK proxy
	did := ""
	if a.Truthy("domain") {
		if d, err := sdkFind(c, fDomain, a.Str("domain"), ""); err == nil {
			did = app.Str(d["id"])
		}
	}
	u, err := sdkFind(c, fUser, name, did)
	if err != nil {
		return nil, err
	}
	return formatUser(u), nil
}

// ---------------- group ----------------

func formatGroup(g M) any {
	n := []string{"description", "domain_id", "id", "name"}
	return cols(g, n, n)
}

func groupMembership(c *app.Ctx, add bool) error {
	a := c.Args
	gid, err := groupIDSDK(c, a.Str("group"), a.Str("group_domain"), true)
	if err != nil {
		return err
	}
	failed := 0
	users := a.List("user")
	for _, u := range users {
		uid, err := userIDSDK(c, u, a.Str("user_domain"), true)
		if err == nil {
			if add {
				_, err = c.Request(svc, "PUT", "/groups/"+gid+"/users/"+uid, nil, nil, nil)
			} else {
				err = c.Delete(svc, "/groups/"+gid+"/users/"+uid)
			}
		}
		if err != nil {
			failed++
			if add {
				c.Error("%s not added to group %s: %s", u, a.Str("group"), err)
			} else {
				c.Error("%s not removed from group %s: %s", u, a.Str("group"), err)
			}
		}
	}
	if failed > 0 {
		if add {
			return app.Errorf("%d of %d users not added to group %s.", failed, len(users), a.Str("group"))
		}
		return app.Errorf("%d of %d users not removed from group %s.", failed, len(users), a.Str("group"))
	}
	return nil
}

func groupAddUser(c *app.Ctx) (any, error)    { return nil, groupMembership(c, true) }
func groupRemoveUser(c *app.Ctx) (any, error) { return nil, groupMembership(c, false) }

func groupContainsUser(c *app.Ctx) (any, error) {
	a := c.Args
	uid, err := userIDSDK(c, a.Str("user"), a.Str("user_domain"), false)
	if err != nil {
		return nil, err
	}
	gid, err := groupIDSDK(c, a.Str("group"), a.Str("group_domain"), false)
	if err != nil {
		return nil, err
	}
	in := false
	r, err := c.Request(svc, "HEAD", "/groups/"+gid+"/users/"+uid, nil, nil, nil)
	if err == nil && r.Status == 204 {
		in = true
	} else if err != nil && !isForbidden(err) && !cloud.IsNotFound(err) {
		return nil, err
	}
	if in {
		fmt.Fprintf(c.Out, "%s in group %s\n", a.Str("user"), a.Str("group"))
	} else {
		fmt.Fprintf(c.App.Stderr, "%s not in group %s\n", a.Str("user"), a.Str("group"))
	}
	return nil, nil
}

func groupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("domain") {
		did, err := domainIDSDK(c, a.Str("domain"), true)
		if err != nil {
			return nil, err
		}
		body["domain_id"] = did
	}
	g, err := c.PostKey(svc, "/groups", "group", M{"group": body})
	if err != nil {
		if isConflict(err) && a.Bool("or_show") {
			g, err = sdkFind(c, fGroup, a.Str("name"), a.Str("domain"))
			if err != nil {
				return nil, err
			}
			c.Info("Returning existing group %s", app.Str(g["name"]))
		} else {
			return nil, err
		}
	}
	return formatGroup(g), nil
}

func groupDelete(c *app.Ctx) (any, error) {
	return nil, multi(c, c.Args.List("groups"), "group", func(n string) error {
		gid, err := groupIDSDK(c, n, c.Args.Str("domain"), true)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/groups/"+gid)
	})
}

func groupList(c *app.Ctx) (any, error) {
	a := c.Args
	domain := ""
	if a.Truthy("domain") {
		var err error
		if domain, err = domainIDSDK(c, a.Str("domain"), true); err != nil {
			return nil, err
		}
	}
	var data []M
	var err error
	if a.Truthy("user") {
		uid, err := userIDSDK(c, a.Str("user"), a.Str("user_domain"), true)
		if err != nil {
			return nil, err
		}
		data, err = c.List(svc, "/users/"+uid+"/groups", "groups", cloud.Q("domain_id", domain))
		if err != nil {
			return nil, err
		}
	} else {
		data, err = c.List(svc, "/groups", "groups", cloud.Q("domain_id", domain))
		if err != nil {
			return nil, err
		}
	}
	columns := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}}
	if a.Bool("long") {
		columns = append(columns, app.Col{Header: "Domain ID", Key: "domain_id"}, app.Col{Header: "Description", Get: nilIfMissing("description")})
	}
	return app.MakeList(data, columns), nil
}

func groupSet(c *app.Ctx) (any, error) {
	a := c.Args
	gid, err := groupIDSDK(c, a.Str("group"), a.Str("domain"), true)
	if err != nil {
		return nil, err
	}
	body := M{}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	_, err = c.Patch(svc, "/groups/"+gid, M{"group": body})
	return nil, err
}

func groupShow(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		var err error
		if did, err = domainIDSDK(c, a.Str("domain"), true); err != nil {
			return nil, err
		}
	}
	g, err := sdkFind(c, fGroup, a.Str("group"), did)
	if err != nil {
		return nil, err
	}
	return formatGroup(g), nil
}

// ---------------- role ----------------

func formatRole(r M) any {
	n := []string{"id", "name", "domain_id", "description"}
	return cols(r, n, n)
}

func roleAddRemove(c *app.Ctx, add bool) error {
	a := c.Args
	if !a.Truthy("user") && !a.Truthy("domain") && !a.Truthy("group") && !a.Truthy("project") {
		if add {
			return app.Errorf("Role not added, incorrect set of arguments provided. See openstack --help for more details")
		}
		return app.Errorf("Incorrect set of arguments provided. See openstack --help for more details")
	}
	validate := add
	roleDomain := ""
	if a.Truthy("role_domain") {
		var err error
		if roleDomain, err = sdkID(c, fDomain, a.Str("role_domain"), "", true); err != nil {
			return err
		}
	}
	role, err := sdkID(c, fRole, a.Str("role"), roleDomain, true)
	if err != nil {
		return err
	}
	var actorPath, actorID, targetPath, targetID string
	user := func() (string, error) {
		return userIDSDK(c, a.Str("user"), a.Str("user_domain"), validate)
	}
	group := func() (string, error) {
		return groupIDSDK(c, a.Str("group"), a.Str("group_domain"), validate)
	}
	switch {
	case a.Truthy("user"):
		actorPath = "users"
		actorID, err = user()
	case a.Truthy("group"):
		actorPath = "groups"
		actorID, err = group()
	}
	if err != nil {
		return err
	}
	switch {
	case a.Truthy("system") && actorPath != "":
		targetPath, targetID = "system", a.Str("system")
	case a.Truthy("domain") && actorPath != "":
		targetPath = "domains"
		targetID, err = sdkID(c, fDomain, a.Str("domain"), "", validate)
	case a.Truthy("project") && actorPath != "":
		targetPath = "projects"
		targetID, err = projectIDSDK(c, a.Str("project"), a.Str("project_domain"), validate)
	default:
		return app.Errorf("Role not added, incorrect set of arguments provided. See openstack --help for more details")
	}
	if err != nil {
		return err
	}
	inherited := a.Bool("inherited")
	var path string
	if targetPath == "system" {
		if inherited && add {
			c.Warn("'--inherited' was given, which is not supported when adding a system role. This will be an error in a future release.")
		}
		path = fmt.Sprintf("/system/%s/%s/roles/%s", actorPath, actorID, role)
	} else if inherited {
		path = fmt.Sprintf("/OS-INHERIT/%s/%s/%s/%s/roles/%s/inherited_to_projects", targetPath, targetID, actorPath, actorID, role)
	} else {
		path = fmt.Sprintf("/%s/%s/%s/%s/roles/%s", targetPath, targetID, actorPath, actorID, role)
	}
	if add {
		_, err = c.Request(svc, "PUT", path, nil, nil, nil)
	} else {
		err = c.Delete(svc, path)
	}
	return err
}

func roleCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("domain") {
		did, err := sdkID(c, fDomain, a.Str("domain"), "", true)
		if err != nil {
			return nil, err
		}
		body["domain_id"] = did
	}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.IsSet("immutable") {
		body["options"] = M{"immutable": a.Bool("immutable")}
	}
	r, err := c.PostKey(svc, "/roles", "role", M{"role": body})
	if err != nil {
		if isConflict(err) && a.Bool("or_show") {
			r, err = sdkFind(c, fRole, a.Str("name"), a.Str("domain"))
			if err != nil {
				return nil, err
			}
			c.Info("Returning existing role %s", app.Str(r["name"]))
		} else {
			return nil, err
		}
	}
	return formatRole(r), nil
}

func roleDelete(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		var err error
		if did, err = sdkID(c, fDomain, a.Str("domain"), "", true); err != nil {
			return nil, err
		}
	}
	return nil, multi(c, a.List("roles"), "role", func(n string) error {
		rid, err := sdkID(c, fRole, n, did, true)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/roles/"+rid)
	})
}

func roleList(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("domain") {
		d, err := sdkFind(c, fDomain, a.Str("domain"), "")
		if err != nil {
			return nil, err
		}
		data, err := c.List(svc, "/roles", "roles", url.Values{"domain_id": {app.Str(d["id"])}})
		if err != nil {
			return nil, err
		}
		return app.MakeList(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Domain", Get: func(M) any { return d["name"] }}}), nil
	}
	data, err := c.List(svc, "/roles", "roles", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}}), nil
}

func roleSet(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	did := ""
	if a.Truthy("domain") {
		var err error
		if did, err = sdkID(c, fDomain, a.Str("domain"), "", true); err != nil {
			return nil, err
		}
		body["domain_id"] = did
	}
	if a.IsSet("immutable") {
		body["options"] = M{"immutable": a.Bool("immutable")}
	}
	rid, err := sdkID(c, fRole, a.Str("role"), did, true)
	if err != nil {
		return nil, err
	}
	_, err = c.Patch(svc, "/roles/"+rid, M{"role": body})
	return nil, err
}

func roleShow(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		var err error
		if did, err = sdkID(c, fDomain, a.Str("domain"), "", true); err != nil {
			return nil, err
		}
	}
	r, err := sdkFind(c, fRole, a.Str("role"), did)
	if err != nil {
		return nil, err
	}
	return formatRole(r), nil
}

func roleAssignmentList(c *app.Ctx) (any, error) {
	a := c.Args
	find := func(f app.Finder, name, domain string) (string, error) {
		m, err := sdkFind(c, f, name, domain)
		if err != nil {
			if isForbidden(err) {
				return name, nil
			}
			return "", err
		}
		return app.Str(m["id"]), nil
	}
	q := url.Values{}
	var err error
	get := func(dest string, f app.Finder, domainDest string) string {
		if err != nil || !a.Truthy(dest) {
			return ""
		}
		dom := ""
		if domainDest != "" && a.Truthy(domainDest) {
			if dom, err = find(fDomain, a.Str(domainDest), ""); err != nil {
				return ""
			}
		}
		name := a.Str(dest)
		var id string
		id, err = find(f, name, dom)
		return id
	}
	if id := get("role", fRole, "role_domain"); id != "" {
		q.Set("role.id", id)
	}
	if a.Truthy("user") {
		if id := get("user", fUser, "user_domain"); id != "" {
			q.Set("user.id", id)
		}
	} else if a.Bool("authuser") && err == nil {
		var id string
		if id, err = find(fUser, c.S().UserID(), ""); err == nil {
			q.Set("user.id", id)
		}
	}
	if a.Truthy("system") {
		q.Set("scope.system", a.Str("system"))
	}
	if id := get("domain", fDomain, ""); id != "" {
		q.Set("scope.domain.id", id)
	}
	if a.Truthy("project") {
		if id := get("project", fProject, "project_domain"); id != "" {
			q.Set("scope.project.id", id)
		}
	} else if a.Bool("authproject") && err == nil {
		var id string
		if id, err = find(fProject, c.S().ProjectID(), ""); err == nil {
			q.Set("scope.project.id", id)
		}
	}
	if id := get("group", fGroup, "group_domain"); id != "" {
		q.Set("group.id", id)
	}
	if err != nil {
		return nil, err
	}
	if a.Bool("effective") {
		q.Set("effective", "")
	}
	names := a.Bool("names")
	if names {
		q.Set("include_names", "True")
	}
	if a.Bool("inherited") {
		q.Set("scope.OS-INHERIT:inherited_to", "projects")
	}
	data, err := c.List(svc, "/role_assignments", "role_assignments", q)
	if err != nil {
		return nil, err
	}
	f := func(v any) string {
		m, ok := v.(M)
		if !ok || m == nil {
			return ""
		}
		if names {
			s := app.Str(m["name"])
			if d, ok := m["domain"].(M); ok && d != nil {
				s += "@" + app.Str(d["name"])
			}
			return s
		}
		return app.Str(m["id"])
	}
	l := app.MakeList(nil, []app.Col{{Header: "Role"}, {Header: "User"}, {Header: "Group"}, {Header: "Project"}, {Header: "Domain"}, {Header: "System"}, {Header: "Inherited"}})
	for _, ra := range data {
		scope, _ := ra["scope"].(M)
		sys := ""
		if scope["system"] != nil {
			sys = "all"
		}
		l.Rows = append(l.Rows, []any{f(ra["role"]), f(ra["user"]), f(ra["group"]), f(scope["project"]), f(scope["domain"]), sys, app.Str(scope["OS-INHERIT:inherited_to"]) == "projects"})
	}
	return l, nil
}

// ---------------- implied roles ----------------

func impliedRoleIDs(c *app.Ctx) (string, string, error) {
	roles, err := c.List(svc, "/roles", "roles", nil)
	if err != nil {
		return "", "", err
	}
	var rid, iid string
	for _, r := range roles {
		n, id := app.Str(r["name"]), app.Str(r["id"])
		if c.Args.Str("role") == n || c.Args.Str("role") == id {
			rid = id
		} else if c.Args.Str("implied_role") == n || c.Args.Str("implied_role") == id {
			iid = id
		}
	}
	return rid, iid, nil
}

func impliedRoleCreate(c *app.Ctx) (any, error) {
	rid, iid, err := impliedRoleIDs(c)
	if err != nil {
		return nil, err
	}
	r, err := c.PutKey(svc, "/roles/"+rid+"/implies/"+iid, "role_inference", nil)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, v := range r {
		if k == "links" {
			continue
		}
		if m, ok := v.(M); ok {
			out[k] = m["id"]
		}
	}
	return app.ShowMap(out), nil
}

func impliedRoleDelete(c *app.Ctx) (any, error) {
	rid, iid, err := impliedRoleIDs(c)
	if err != nil {
		return nil, err
	}
	return nil, c.Delete(svc, "/roles/"+rid+"/implies/"+iid)
}

func impliedRoleList(c *app.Ctx) (any, error) {
	m, err := c.Get(svc, "/role_inferences", nil)
	if err != nil {
		return nil, err
	}
	l := app.MakeList(nil, []app.Col{{Header: "Prior Role ID"}, {Header: "Prior Role Name"}, {Header: "Implied Role ID"}, {Header: "Implied Role Name"}})
	for _, rule := range app.ToMaps(m["role_inferences"]) {
		prior, _ := rule["prior_role"].(M)
		for _, imp := range app.ToMaps(rule["implies"]) {
			l.Rows = append(l.Rows, []any{prior["id"], prior["name"], imp["id"], imp["name"]})
		}
	}
	return l, nil
}
