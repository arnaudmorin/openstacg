package identity

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	grantFlags := []cli.Flag{
		cli.Str("system", "Target the system scope").OneOf("all"),
		cli.Str("domain", "Target domain (name or ID)"),
		cli.Str("project", "Target project (name or ID)"),
		cli.Str("user", "User (name or ID)"),
		cli.Str("group", "Group (name or ID)"),
		cli.Str("group-domain", "Domain the group belongs to (name or ID)"),
		cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
		cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
		cli.Bool("inherited", "Grant is inherited by the sub-projects"),
	}
	grantExcl := [][]string{{"system", "domain", "project"}, {"user", "group"}}
	grant := func(name, help, method string) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args:  []cli.Arg{cli.Pos("role", "Role (name or ID)")},
			Flags: join(grantFlags, []cli.Flag{cli.Str("role-domain", "Domain of a domain-specific role (name or ID)")}),
			Excl:  grantExcl,
			Run:   func(c *cli.Ctx) error { return roleGrant(c, method) },
		}
	}
	roleFlags := join([]cli.Flag{
		cli.Str("description", "Role description"),
		cli.Str("domain", "Domain owning the role (name or ID)"),
	}, immutableFlags())
	impliedArgs := []cli.Arg{cli.Pos("role", "Prior role (name or ID)")}
	impliedFlags := []cli.Flag{cli.Str("implied-role", "Role implied by <role> (name or ID)").Req()}

	cli.Register("identity",
		grant("role add", "Grant a role to a user or group on the system, a domain or a project", "PUT"),
		grant("role remove", "Revoke a role from a user or group on the system, a domain or a project", "DELETE"),
		grant("role check", "Check that a role is granted to a user or group (exit 1 if not)", "HEAD"),
		cli.Cmd{
			Name: "role create", Help: "Create a role", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "New role name")},
			Flags: append(roleFlags, cli.Bool("or-show", "Return the existing role if it already exists")),
			Excl:  [][]string{{"immutable", "no-immutable"}},
			Run:   roleCreate,
		},
		cli.Cmd{
			Name: "role delete", Help: "Delete roles",
			Args:  []cli.Arg{cli.PosMany("role", "Role (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the roles (name or ID)")},
			Run:   delIn(resRole, "role", "domain", roleID),
		},
		cli.Cmd{
			Name: "role list", Help: "List roles, or the roles granted to a user or group on a target", Out: cli.OutList,
			Flags: join([]cli.Flag{grantFlags[0], cli.Str("domain", "List the roles of this domain, or the roles granted on it with --user/--group (name or ID)")}, grantFlags[2:]),
			Excl:  [][]string{{"system", "project"}, {"user", "group"}},
			Run:   roleList,
		},
		cli.Cmd{
			Name: "role set", Help: "Set role properties",
			Args:  []cli.Arg{cli.Pos("role", "Role (name or ID)")},
			Flags: append(roleFlags, cli.Str("name", "New name")),
			Excl:  [][]string{{"immutable", "no-immutable"}},
			Run: func(c *cli.Ctx) error {
				id, err := roleID(c, c.Arg("role"), c.Str("domain"))
				if err != nil {
					return err
				}
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				setImmutable(c, attrs)
				_, err = patch(c, resRole, id, attrs)
				return err
			},
		},
		cli.Cmd{
			Name: "role show", Help: "Show role details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("role", "Role (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the role (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := findIn(c, resRole, c.Arg("role"), c.Str("domain"))
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{
			Name: "role assignment list", Help: "List role assignments", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("effective", "Show effective assignments (group memberships and inheritance expanded)"),
				cli.Str("role", "Filter by role (name or ID)"),
				cli.Str("role-domain", "Domain of a domain-specific role (name or ID)"),
				cli.Bool("names", "Show names instead of IDs"),
				cli.Str("user", "Filter by user (name or ID)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
				cli.Str("group", "Filter by group (name or ID)"),
				cli.Str("group-domain", "Domain the group belongs to (name or ID)"),
				cli.Str("domain", "Filter by domain (name or ID)"),
				cli.Str("project", "Filter by project (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("system", "Filter by system scope").OneOf("all"),
				cli.Bool("inherited", "List only inherited assignments"),
				cli.Bool("auth-user", "List the assignments of the authenticated user"),
				cli.Bool("auth-project", "List the assignments on the project of the token"),
				cli.Bool("include-subtree", "With --project, also list the assignments on its sub-projects"),
			},
			Excl: [][]string{{"user", "group", "auth-user"}, {"domain", "project", "system", "auth-project"}},
			Run:  roleAssignmentList,
		},
		cli.Cmd{
			Name: "implied role create", Help: "Make a role imply another one", Out: cli.OutShow,
			Args: impliedArgs, Flags: impliedFlags,
			Run: func(c *cli.Ctx) error {
				path, err := impliedPath(c)
				if err != nil {
					return err
				}
				m, err := c.Put(svc, path, nil)
				if err != nil {
					return err
				}
				ri := cli.Sub(m, "role_inference")
				return c.PrintPairs("prior_role", cli.Sub(ri, "prior_role")["id"], "implies", cli.Sub(ri, "implies")["id"])
			},
		},
		cli.Cmd{
			Name: "implied role delete", Help: "Remove a role implication",
			Args: impliedArgs, Flags: impliedFlags,
			Run: func(c *cli.Ctx) error {
				path, err := impliedPath(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, path)
			},
		},
		cli.Cmd{
			Name: "implied role check", Help: "Check that a role implies another one (exit 1 if not)",
			Args: impliedArgs, Flags: impliedFlags,
			Run: func(c *cli.Ctx) error {
				path, err := impliedPath(c)
				if err != nil {
					return err
				}
				return check(c, path, "GET", c.Arg("role")+" implies "+c.Str("implied-role"), c.Arg("role")+" does not imply "+c.Str("implied-role"))
			},
		},
		cli.Cmd{
			Name: "implied role list", Help: "List role implications", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("role", "List only the implications of this prior role (name or ID)")},
			Run: func(c *cli.Ctx) error {
				var ris []M
				if c.Has("role") {
					id, err := roleID(c, c.Str("role"), "")
					if err != nil {
						return err
					}
					m, err := c.Get(svc, "/roles/"+url.PathEscape(id)+"/implies", nil)
					if err != nil {
						return err
					}
					ris = []M{cli.Sub(m, "role_inference")}
				} else {
					m, err := c.Get(svc, "/role_inferences", nil)
					if err != nil {
						return err
					}
					ris = cli.Maps(m["role_inferences"])
				}
				var rows []M
				for _, ri := range ris {
					prior := cli.Sub(ri, "prior_role")
					for _, imp := range cli.Maps(ri["implies"]) {
						rows = append(rows, M{"prior_id": prior["id"], "prior_name": prior["name"], "id": imp["id"], "name": imp["name"]})
					}
				}
				return c.PrintList(rows, cli.Cols("Prior Role ID", "prior_id", "Prior Role Name", "prior_name", "Implied Role ID", "id", "Implied Role Name", "name"))
			},
		},
	)
}

func roleID(c *cli.Ctx, ref, domain string) (string, error) { return idIn(c, resRole, ref, domain) }

func roleCreate(c *cli.Ctx) error {
	attrs := M{"name": c.Arg("name")}
	setStr(c, attrs, "description", "description")
	setImmutable(c, attrs)
	var err error
	if c.Has("domain") {
		if attrs["domain_id"], err = c.DomainID(c.Str("domain")); err != nil {
			return err
		}
	}
	o, err := create(c, resRole, attrs)
	if err != nil {
		if o, err = orShow(c, err, func() (M, error) { return findIn(c, resRole, c.Arg("name"), c.Str("domain")) }); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func roleGrant(c *cli.Ctx, method string) error {
	prefix, suffix, err := grantPath(c)
	if err != nil {
		return err
	}
	rid, err := roleID(c, c.Arg("role"), c.Str("role-domain"))
	if err != nil {
		return err
	}
	path := prefix + "/" + url.PathEscape(rid) + suffix
	switch method {
	case "PUT":
		_, err = c.Put(svc, path, nil)
		return err
	case "DELETE":
		return c.Delete(svc, path)
	}
	return check(c, path, method, "role "+c.Arg("role")+" is granted", "role "+c.Arg("role")+" is not granted")
}

// grantPath returns the role collection of a grant target, split around the
// role ID for OS-INHERIT paths.
func grantPath(c *cli.Ctx) (string, string, error) {
	actor := ""
	switch {
	case c.Has("user"):
		actor = "users"
	case c.Has("group"):
		actor = "groups"
	default:
		return "", "", cli.Errorf("--user or --group is required")
	}
	if !c.Has("system") && !c.Has("domain") && !c.Has("project") {
		return "", "", cli.Errorf("--system, --domain or --project is required")
	}
	var aid string
	var err error
	if actor == "users" {
		aid, err = c.UserID(c.Str("user"), c.Str("user-domain"))
	} else {
		aid, err = groupID(c, c.Str("group"), c.Str("group-domain"))
	}
	if err != nil {
		return "", "", err
	}
	if c.Has("system") {
		if c.Bool("inherited") {
			return "", "", cli.Errorf("--inherited is not supported with --system")
		}
		return "/system/" + actor + "/" + url.PathEscape(aid) + "/roles", "", nil
	}
	target, tid := "projects", ""
	if c.Has("domain") {
		target = "domains"
		tid, err = c.DomainID(c.Str("domain"))
	} else {
		tid, err = c.ProjectFlag("project")
	}
	if err != nil {
		return "", "", err
	}
	path := "/" + target + "/" + url.PathEscape(tid) + "/" + actor + "/" + url.PathEscape(aid) + "/roles"
	if c.Bool("inherited") {
		return "/OS-INHERIT" + path, "/inherited_to_projects", nil
	}
	return path, "", nil
}

func roleList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name")
	path, q := "/roles", url.Values{}
	if c.Has("user") || c.Has("group") {
		prefix, suffix, err := grantPath(c)
		if err != nil {
			return err
		}
		path = prefix + suffix
	} else if c.Has("system") || c.Has("project") || c.Bool("inherited") {
		return cli.Errorf("--user or --group is required")
	} else if c.Has("domain") {
		did, err := c.DomainID(c.Str("domain"))
		if err != nil {
			return err
		}
		q.Set("domain_id", did)
		cols = cli.Cols("ID", "id", "Name", "name", "Domain", "domain_id")
	}
	items, err := c.GetAll(svc, path, "roles", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func roleAssignmentList(c *cli.Ctx) error {
	q := url.Values{}
	s, err := c.Session()
	if err != nil {
		return err
	}
	set := func(key string, id string, err error) error {
		if err == nil && id != "" {
			q.Set(key, id)
		}
		return err
	}
	if c.Has("role") {
		id, err := roleID(c, c.Str("role"), c.Str("role-domain"))
		if err := set("role.id", id, err); err != nil {
			return err
		}
	}
	switch {
	case c.Has("user"):
		id, err := c.UserID(c.Str("user"), c.Str("user-domain"))
		if err := set("user.id", id, err); err != nil {
			return err
		}
	case c.Bool("auth-user"):
		q.Set("user.id", s.UserID())
	case c.Has("group"):
		id, err := groupID(c, c.Str("group"), c.Str("group-domain"))
		if err := set("group.id", id, err); err != nil {
			return err
		}
	}
	switch {
	case c.Has("domain"):
		id, err := c.DomainID(c.Str("domain"))
		if err := set("scope.domain.id", id, err); err != nil {
			return err
		}
	case c.Has("project"):
		id, err := c.ProjectFlag("project")
		if err := set("scope.project.id", id, err); err != nil {
			return err
		}
	case c.Bool("auth-project"):
		q.Set("scope.project.id", s.ProjectID())
	case c.Has("system"):
		q.Set("scope.system", c.Str("system"))
	}
	if c.Bool("effective") {
		q.Set("effective", "")
	}
	if c.Bool("include-subtree") {
		q.Set("include_subtree", "true")
	}
	if c.Bool("inherited") {
		q.Set("scope.OS-INHERIT:inherited_to", "projects")
	}
	names := c.Bool("names")
	if names {
		q.Set("include_names", "true")
	}
	items, err := c.GetAll(svc, "/role_assignments", "role_assignments", q)
	if err != nil {
		return err
	}
	ref := func(v any, _ M) any {
		m, ok := v.(M)
		if !ok {
			return ""
		}
		if !names {
			return cli.S(m["id"])
		}
		s := cli.S(m["name"])
		if d, ok := m["domain"].(M); ok {
			s += "@" + cli.S(d["name"])
		}
		return s
	}
	cols := cli.Cols("Role", "role", "User", "user", "Group", "group", "Project", "scope.project", "Domain", "scope.domain", "System", "scope.system", "Inherited", "scope.OS-INHERIT:inherited_to")
	for i := 0; i < 5; i++ {
		cols[i].Fmt = ref
	}
	cols[4].Fmt = func(v any, _ M) any {
		m, _ := v.(M)
		if names {
			return cli.S(m["name"])
		}
		return cli.S(m["id"])
	}
	cols[5].Fmt = func(v any, _ M) any {
		if v == nil {
			return ""
		}
		return "all"
	}
	cols[6].Fmt = func(v any, _ M) any { return cli.S(v) == "projects" }
	return c.PrintList(items, cols)
}

func impliedPath(c *cli.Ctx) (string, error) {
	prior, err := roleID(c, c.Arg("role"), "")
	if err != nil {
		return "", err
	}
	implied, err := roleID(c, c.Str("implied-role"), "")
	if err != nil {
		return "", err
	}
	return "/roles/" + url.PathEscape(prior) + "/implies/" + url.PathEscape(implied), nil
}
