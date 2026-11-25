package identity

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	domainFlags := join([]cli.Flag{
		cli.Str("description", "Domain description"),
		cli.Bool("enable", "Enable domain"),
		cli.Bool("disable", "Disable domain"),
	}, immutableFlags())
	projectFlags := join([]cli.Flag{
		cli.Str("description", "Project description"),
		cli.Bool("enable", "Enable project"),
		cli.Bool("disable", "Disable project"),
		cli.KV("property", "Set an extra property on the project (repeatable)"),
	}, immutableFlags())
	userFlags := []cli.Flag{
		cli.Str("project", "Default project (name or ID)"),
		cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
		cli.Str("password", "User password"),
		cli.Bool("password-prompt", "Prompt interactively for the password"),
		cli.Str("email", "User email address"),
		cli.Str("description", "User description"),
		cli.Bool("enable", "Enable user"),
		cli.Bool("disable", "Disable user"),
		cli.Bool("ignore-lockout-failure-attempts", "Do not lock out the user after failed authentications"),
		cli.Bool("no-ignore-lockout-failure-attempts", "Lock out the user after failed authentications"),
		cli.Bool("ignore-password-expiry", "Allow the user to keep using an expired password"),
		cli.Bool("no-ignore-password-expiry", "Do not allow the user to use an expired password"),
		cli.Bool("ignore-change-password-upon-first-use", "Do not force a password change on first use"),
		cli.Bool("no-ignore-change-password-upon-first-use", "Force a password change on first use"),
		cli.Bool("enable-lock-password", "Prevent the user from changing its password"),
		cli.Bool("disable-lock-password", "Allow the user to change its password"),
		cli.Bool("enable-multi-factor-auth", "Enable multi-factor authentication"),
		cli.Bool("disable-multi-factor-auth", "Disable multi-factor authentication"),
		cli.List("multi-factor-auth-rule", "Multi-factor auth rule, e.g. password,totp (repeatable)").Meta("<rule>"),
	}
	userExcl := [][]string{{"enable", "disable"}, {"password", "password-prompt"},
		{"ignore-lockout-failure-attempts", "no-ignore-lockout-failure-attempts"},
		{"ignore-password-expiry", "no-ignore-password-expiry"},
		{"ignore-change-password-upon-first-use", "no-ignore-change-password-upon-first-use"},
		{"enable-lock-password", "disable-lock-password"}, {"enable-multi-factor-auth", "disable-multi-factor-auth"}}
	excl := [][]string{{"enable", "disable"}, {"immutable", "no-immutable"}}
	tagFilters := []cli.Flag{
		cli.Str("tags", "List projects having all these tags (comma-separated)"),
		cli.Str("tags-any", "List projects having any of these tags (comma-separated)"),
		cli.Str("not-tags", "Exclude projects having all these tags (comma-separated)"),
		cli.Str("not-tags-any", "Exclude projects having any of these tags (comma-separated)"),
	}
	groupMember := func(name, help string, add bool) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args: []cli.Arg{cli.Pos("group", "Group (name or ID)"), cli.PosMany("user", "User (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("group-domain", "Domain the group belongs to (name or ID)"),
				cli.Str("user-domain", "Domain the users belong to (name or ID)"),
			},
			Run: func(c *cli.Ctx) error { return groupMembers(c, add) },
		}
	}

	cli.Register("identity",
		cli.Cmd{
			Name: "domain create", Help: "Create a domain", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "New domain name")},
			Flags: append(domainFlags, cli.Bool("or-show", "Return the existing domain if it already exists")),
			Excl:  excl,
			Run:   domainCreate,
		},
		cli.Cmd{Name: "domain delete", Help: "Delete domains (they must be disabled first)", Args: []cli.Arg{cli.PosMany("domain", "Domain (name or ID)")}, Run: delIn(resDomain, "domain", "", func(c *cli.Ctx, ref, _ string) (string, error) { return c.DomainID(ref) })},
		cli.Cmd{
			Name: "domain list", Help: "List domains", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("name", "Filter by name"), cli.Bool("enabled", "List only enabled domains"), cli.Bool("disabled", "List only disabled domains")},
			Excl:  [][]string{{"enabled", "disabled"}},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "name", "name")
				enabledQuery(c, q)
				items, err := c.GetAll(svc, "/domains", "domains", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Enabled", "enabled", "Description", "description"))
			},
		},
		cli.Cmd{
			Name: "domain set", Help: "Set domain properties",
			Args:  []cli.Arg{cli.Pos("domain", "Domain (name or ID)")},
			Flags: append(domainFlags, cli.Str("name", "New name")),
			Excl:  excl,
			Run: func(c *cli.Ctx) error {
				id, err := c.DomainID(c.Arg("domain"))
				if err != nil {
					return err
				}
				_, err = patch(c, resDomain, id, domainAttrs(c))
				return err
			},
		},
		cli.Cmd{
			Name: "domain show", Help: "Show domain details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("domain", "Domain (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := findDomain(c, c.Arg("domain"))
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},

		cli.Cmd{
			Name: "project create", Help: "Create a project", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New project name")},
			Flags: join(projectFlags, []cli.Flag{
				cli.Str("domain", "Domain owning the project (name or ID)"),
				cli.Str("parent", "Parent project (name or ID)"),
				cli.List("tag", "Tag to add to the project (repeatable)"),
				cli.Bool("or-show", "Return the existing project if it already exists"),
			}),
			Excl: excl,
			Run:  projectCreate,
		},
		cli.Cmd{
			Name: "project delete", Help: "Delete projects",
			Args:  []cli.Arg{cli.PosMany("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the projects (name or ID)")},
			Run:   delIn(resProject, "project", "domain", (*cli.Ctx).ProjectID),
		},
		cli.Cmd{
			Name: "project list", Help: "List projects", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("domain", "Filter by domain (name or ID)"),
				cli.Str("parent", "Filter by parent project (name or ID)"),
				cli.Str("user", "List the projects of this user (name or ID)"),
				cli.Bool("my-projects", "List the projects of the authenticated user (other filters are ignored)"),
				cli.Bool("long", "List more fields"),
				cli.Bool("enabled", "List only enabled projects"),
				cli.Bool("disabled", "List only disabled projects"),
			}, tagFilters),
			Excl: [][]string{{"enabled", "disabled"}},
			Run:  projectList,
		},
		cli.Cmd{
			Name: "project set", Help: "Set project properties",
			Args: []cli.Arg{cli.Pos("project", "Project (name or ID)")},
			Flags: join(projectFlags, []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("domain", "Domain owning the project (name or ID)"),
				cli.List("tag", "Tag to add (repeatable)"),
				cli.Bool("clear-tags", "Remove all tags (with --tag: replace them)"),
				cli.List("remove-tag", "Tag to remove (repeatable)"),
			}),
			Excl: append(excl, []string{"clear-tags", "remove-tag"}),
			Run:  projectSet,
		},
		cli.Cmd{
			Name: "project unset", Help: "Unset project properties",
			Args: []cli.Arg{cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("domain", "Domain owning the project (name or ID)"),
				cli.List("property", "Extra property to unset (repeatable)").Meta("<key>").Req(),
			},
			Run: func(c *cli.Ctx) error {
				id, err := c.ProjectID(c.Arg("project"), c.Str("domain"))
				if err != nil {
					return err
				}
				attrs := M{}
				for _, k := range c.List("property") {
					attrs[k] = nil
				}
				_, err = patch(c, resProject, id, attrs)
				return err
			},
		},
		cli.Cmd{
			Name: "project contains tag", Help: "Check that a project has a tag (exit 1 if not)",
			Args:  []cli.Arg{cli.Pos("project", "Project (name or ID)"), cli.Pos("tag", "Tag")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the project (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.ProjectID(c.Arg("project"), c.Str("domain"))
				if err != nil {
					return err
				}
				return check(c, "/projects/"+url.PathEscape(id)+"/tags/"+url.PathEscape(c.Arg("tag")), "GET",
					c.Arg("project")+" has tag "+c.Arg("tag"), c.Arg("project")+" has no tag "+c.Arg("tag"))
			},
		},
		cli.Cmd{
			Name: "project tag list", Help: "List the tags of a project", Out: cli.OutList,
			Args:  []cli.Arg{cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the project (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.ProjectID(c.Arg("project"), c.Str("domain"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/projects/"+url.PathEscape(id)+"/tags", nil)
				if err != nil {
					return err
				}
				var rows []M
				if tags, ok := m["tags"].([]any); ok {
					for _, t := range tags {
						rows = append(rows, M{"tag": t})
					}
				}
				return c.PrintList(rows, cli.Cols("Tag", "tag"))
			},
		},
		cli.Cmd{
			Name: "project show", Help: "Show project details", Out: cli.OutShow,
			Args: []cli.Arg{cli.PosOpt("project", "Project (name or ID, default: the project of the token)")},
			Flags: []cli.Flag{
				cli.Str("domain", "Domain owning the project (name or ID)"),
				cli.Bool("parents", "Show the IDs of the project parents"),
				cli.Bool("children", "Show the IDs of the project subtree"),
			},
			Run: projectShow,
		},

		cli.Cmd{
			Name: "user create", Help: "Create a user", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New user name")},
			Flags: join(userFlags, []cli.Flag{
				cli.Str("domain", "Domain owning the user (name or ID)"),
				cli.Bool("or-show", "Return the existing user if it already exists"),
			}),
			Excl: userExcl,
			Run:  userCreate,
		},
		cli.Cmd{
			Name: "user delete", Help: "Delete users",
			Args:  []cli.Arg{cli.PosMany("user", "User (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the users (name or ID)")},
			Run:   delIn(resUser, "user", "domain", (*cli.Ctx).UserID),
		},
		cli.Cmd{
			Name: "user list", Help: "List users", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("domain", "Filter by domain (name or ID)"),
				cli.Str("group", "List the members of this group (name or ID)"),
				cli.Str("project", "List the users having a role on this project (name or ID)"),
				cli.Bool("long", "List more fields"),
				cli.Bool("enabled", "List only enabled users"),
				cli.Bool("disabled", "List only disabled users"),
			},
			Excl: [][]string{{"group", "project"}, {"enabled", "disabled"}},
			Run:  userList,
		},
		cli.Cmd{
			Name: "user set", Help: "Set user properties",
			Args: []cli.Arg{cli.Pos("user", "User (name or ID)")},
			Flags: join(userFlags, []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("domain", "Domain owning the user (name or ID)"),
			}),
			Excl: userExcl,
			Run:  userSet,
		},
		cli.Cmd{
			Name: "user password set", Help: "Change the password of the authenticated user",
			Flags: []cli.Flag{
				cli.Str("password", "New password (prompted if missing)"),
				cli.Str("original-password", "Current password (prompted if missing)"),
			},
			Run: userPasswordSet,
		},
		cli.Cmd{
			Name: "user show", Help: "Show user details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("user", "User (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the user (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := findUser(c, c.Arg("user"), c.Str("domain"))
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},

		groupMember("group add user", "Add users to a group", true),
		groupMember("group remove user", "Remove users from a group", false),
		cli.Cmd{
			Name: "group contains user", Help: "Check that a user is a member of a group (exit 1 if not)",
			Args: []cli.Arg{cli.Pos("group", "Group (name or ID)"), cli.Pos("user", "User (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("group-domain", "Domain the group belongs to (name or ID)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
			},
			Run: groupContainsUser,
		},
		cli.Cmd{
			Name: "group create", Help: "Create a group", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New group name")},
			Flags: []cli.Flag{
				cli.Str("domain", "Domain owning the group (name or ID)"),
				cli.Str("description", "Group description"),
				cli.Bool("or-show", "Return the existing group if it already exists"),
			},
			Run: groupCreate,
		},
		cli.Cmd{
			Name: "group delete", Help: "Delete groups",
			Args:  []cli.Arg{cli.PosMany("group", "Group (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the groups (name or ID)")},
			Run:   delIn(resGroup, "group", "domain", groupID),
		},
		cli.Cmd{
			Name: "group list", Help: "List groups", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("domain", "Filter by domain (name or ID)"),
				cli.Str("user", "List the groups of this user (name or ID)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
				cli.Bool("long", "List more fields"),
			},
			Run: groupList,
		},
		cli.Cmd{
			Name: "group set", Help: "Set group properties",
			Args: []cli.Arg{cli.Pos("group", "Group (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("domain", "Domain owning the group (name or ID)"),
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
			},
			Run: func(c *cli.Ctx) error {
				id, err := groupID(c, c.Arg("group"), c.Str("domain"))
				if err != nil {
					return err
				}
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				_, err = patch(c, resGroup, id, attrs)
				return err
			},
		},
		cli.Cmd{
			Name: "group show", Help: "Show group details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("group", "Group (name or ID)")},
			Flags: []cli.Flag{cli.Str("domain", "Domain owning the group (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := findIn(c, resGroup, c.Arg("group"), c.Str("domain"))
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
	)
}

func groupID(c *cli.Ctx, ref, domain string) (string, error) { return idIn(c, resGroup, ref, domain) }

func domainAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "enable", "disable", "enabled")
	setImmutable(c, attrs)
	return attrs
}

func domainCreate(c *cli.Ctx) error {
	attrs := domainAttrs(c)
	attrs["name"] = c.Arg("name")
	o, err := create(c, resDomain, attrs)
	if err != nil {
		if o, err = orShow(c, err, func() (M, error) { return c.Find(resDomain, c.Arg("name")) }); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func projectAttrs(c *cli.Ctx) M {
	attrs := M{}
	for k, v := range c.KV("property") {
		attrs[k] = v
	}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setBool(c, attrs, "enable", "disable", "enabled")
	setImmutable(c, attrs)
	return attrs
}

func projectCreate(c *cli.Ctx) error {
	attrs := projectAttrs(c)
	attrs["name"] = c.Arg("name")
	var err error
	if c.Has("domain") {
		if attrs["domain_id"], err = c.DomainID(c.Str("domain")); err != nil {
			return err
		}
	}
	if c.Has("parent") {
		if attrs["parent_id"], err = c.ProjectID(c.Str("parent"), c.Str("domain")); err != nil {
			return err
		}
	}
	if t := c.List("tag"); len(t) > 0 {
		attrs["tags"] = uniq(t)
	}
	o, err := create(c, resProject, attrs)
	if err != nil {
		if o, err = orShow(c, err, func() (M, error) { return findIn(c, resProject, c.Arg("name"), c.Str("domain")) }); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func uniq(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range l {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func projectList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name")
	if c.Bool("long") {
		cols = cli.Cols("ID", "id", "Name", "name", "Domain ID", "domain_id", "Description", "description", "Enabled", "enabled", "Tags", "tags")
	}
	s, err := c.Session()
	if err != nil {
		return err
	}
	mine := "/users/" + url.PathEscape(s.UserID()) + "/projects"
	q := url.Values{}
	path := "/projects"
	if c.Bool("my-projects") {
		path = mine
	} else {
		if c.Has("domain") {
			did, err := c.DomainID(c.Str("domain"))
			if err != nil {
				return err
			}
			q.Set("domain_id", did)
		}
		if c.Has("parent") {
			id, err := c.ProjectID(c.Str("parent"), "")
			if err != nil {
				return err
			}
			q.Set("parent_id", id)
		}
		if c.Has("user") {
			uid, err := c.UserID(c.Str("user"), c.Str("domain"))
			if err != nil {
				return err
			}
			path = "/users/" + url.PathEscape(uid) + "/projects"
		}
		enabledQuery(c, q)
		for _, f := range []string{"tags", "tags-any", "not-tags", "not-tags-any"} {
			setQuery(c, q, f, f)
		}
	}
	items, err := c.GetAll(svc, path, "projects", q)
	if cloud.IsStatus(err, 403) && path == "/projects" && len(q) == 0 {
		items, err = c.GetAll(svc, mine, "projects", nil)
	}
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func projectSet(c *cli.Ctx) error {
	id, err := c.ProjectID(c.Arg("project"), c.Str("domain"))
	if err != nil {
		return err
	}
	attrs := projectAttrs(c)
	add := uniq(c.List("tag"))
	if len(attrs) > 0 {
		if _, err := patch(c, resProject, id, attrs); err != nil {
			return err
		}
	}
	base := "/projects/" + url.PathEscape(id) + "/tags/"
	if c.Bool("clear-tags") {
		if len(add) > 0 {
			_, err = c.Put(svc, strings.TrimSuffix(base, "/"), M{"tags": add})
		} else {
			err = c.Delete(svc, strings.TrimSuffix(base, "/"))
		}
		return err
	}
	for _, t := range add {
		if _, err := c.Put(svc, base+url.PathEscape(t), nil); err != nil {
			return err
		}
	}
	for _, t := range c.List("remove-tag") {
		if err := c.Delete(svc, base+url.PathEscape(t)); err != nil && !cloud.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func projectShow(c *cli.Ctx) error {
	ref, domain := c.Arg("project"), c.Str("domain")
	if ref == "" {
		s, err := c.Session()
		if err != nil {
			return err
		}
		if ref = s.ProjectID(); ref == "" {
			return cli.Errorf("the token is not scoped to a project, give a project")
		}
	}
	if !c.Bool("parents") && !c.Bool("children") {
		o, err := findProject(c, ref, domain)
		if err != nil {
			return err
		}
		return printObj(c, o)
	}
	id, err := c.ProjectID(ref, domain)
	if err != nil {
		return err
	}
	q := url.Values{}
	if c.Bool("parents") {
		q.Set("parents_as_ids", "")
	}
	if c.Bool("children") {
		q.Set("subtree_as_ids", "")
	}
	m, err := c.Get(svc, "/projects/"+url.PathEscape(id), q)
	if err != nil {
		return err
	}
	return printObj(c, cli.Sub(m, "project"))
}

func userAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "email", "email")
	setStr(c, attrs, "description", "description")
	setStr(c, attrs, "password", "password")
	setBool(c, attrs, "enable", "disable", "enabled")
	if c.Bool("password-prompt") {
		pw, err := askPassword("User password: ", true)
		if err != nil {
			return nil, err
		}
		attrs["password"] = pw
	}
	if c.Has("project") {
		id, err := c.ProjectID(c.Str("project"), c.Str("project-domain"))
		if err != nil {
			return nil, err
		}
		attrs["default_project_id"] = id
	}
	o := M{}
	setBool(c, o, "ignore-lockout-failure-attempts", "no-ignore-lockout-failure-attempts", "ignore_lockout_failure_attempts")
	setBool(c, o, "ignore-password-expiry", "no-ignore-password-expiry", "ignore_password_expiry")
	setBool(c, o, "ignore-change-password-upon-first-use", "no-ignore-change-password-upon-first-use", "ignore_change_password_upon_first_use")
	setBool(c, o, "enable-lock-password", "disable-lock-password", "lock_password")
	setBool(c, o, "enable-multi-factor-auth", "disable-multi-factor-auth", "multi_factor_auth_enabled")
	if rules := c.List("multi-factor-auth-rule"); len(rules) > 0 {
		rs := make([][]string, len(rules))
		for i, r := range rules {
			rs[i] = strings.Split(r, ",")
		}
		o["multi_factor_auth_rules"] = rs
	}
	if len(o) > 0 {
		attrs["options"] = o
	}
	return attrs, nil
}

func askPassword(prompt string, confirm bool) (string, error) {
	pw, err := cloud.PromptPassword(prompt)
	if err != nil {
		return "", cli.Errorf("cannot read password: %v", err)
	}
	if confirm {
		again, err := cloud.PromptPassword("Repeat " + strings.ToLower(prompt[:1]) + prompt[1:])
		if err != nil {
			return "", cli.Errorf("cannot read password: %v", err)
		}
		if pw != again {
			return "", cli.Errorf("passwords do not match")
		}
	}
	return pw, nil
}

func userCreate(c *cli.Ctx) error {
	attrs, err := userAttrs(c)
	if err != nil {
		return err
	}
	attrs["name"] = c.Arg("name")
	if c.Has("domain") {
		if attrs["domain_id"], err = c.DomainID(c.Str("domain")); err != nil {
			return err
		}
	}
	if attrs["password"] == nil || attrs["password"] == "" {
		c.Warn("no password given, the user will not be able to authenticate with a password")
	}
	o, err := create(c, resUser, attrs)
	if err != nil {
		if o, err = orShow(c, err, func() (M, error) { return findIn(c, resUser, c.Arg("name"), c.Str("domain")) }); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func userList(c *cli.Ctx) error {
	long := c.Bool("long")
	cols := cli.Cols("ID", "id", "Name", "name")
	if long {
		cols = cli.Cols("ID", "id", "Name", "name", "Project", "default_project_id", "Domain", "domain_id",
			"Description", "description", "Email", "email", "Enabled", "enabled")
	}
	switch {
	case c.Has("group"):
		gid, err := groupID(c, c.Str("group"), c.Str("domain"))
		if err != nil {
			return err
		}
		items, err := c.GetAll(svc, "/groups/"+url.PathEscape(gid)+"/users", "users", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cols)
	case c.Has("project"):
		return projectUsers(c, cols, long)
	}
	q := url.Values{}
	if c.Has("domain") {
		did, err := c.DomainID(c.Str("domain"))
		if err != nil {
			return err
		}
		q.Set("domain_id", did)
	}
	enabledQuery(c, q)
	items, err := c.GetAll(svc, "/users", "users", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func projectUsers(c *cli.Ctx, cols []cli.Col, long bool) error {
	pid, err := c.ProjectID(c.Str("project"), c.Str("domain"))
	if err != nil {
		return err
	}
	rq := url.Values{"scope.project.id": {pid}}
	if !long {
		rq.Set("include_names", "true")
	}
	ras, err := c.GetAll(svc, "/role_assignments", "role_assignments", rq)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var users []M
	for _, ra := range ras {
		u := cli.Sub(ra, "user")
		if id := cli.S(u["id"]); id != "" && !seen[id] {
			seen[id] = true
			users = append(users, u)
		}
	}
	if long && len(users) > 0 {
		all, err := c.GetAll(svc, "/users", "users", nil)
		if err != nil {
			return err
		}
		users = users[:0]
		for _, u := range all {
			if seen[cli.S(u["id"])] {
				users = append(users, u)
			}
		}
	}
	return c.PrintList(users, cols)
}

func userSet(c *cli.Ctx) error {
	id, err := c.UserID(c.Arg("user"), c.Str("domain"))
	if err != nil {
		return err
	}
	attrs, err := userAttrs(c)
	if err != nil {
		return err
	}
	if p, ok := attrs["password"]; ok && p == "" {
		c.Warn("empty password, the user will not be able to authenticate with a password")
	}
	if len(attrs) == 0 {
		return nil
	}
	_, err = patch(c, resUser, id, attrs)
	return err
}

func userPasswordSet(c *cli.Ctx) error {
	s, err := c.Session()
	if err != nil {
		return err
	}
	cur, pw := c.Str("original-password"), c.Str("password")
	if !c.Has("original-password") {
		if cur, err = askPassword("Current password: ", false); err != nil {
			return err
		}
	}
	if !c.Has("password") {
		if pw, err = askPassword("New password: ", true); err != nil {
			return err
		}
	}
	if pw == "" {
		return cli.Errorf("the new password cannot be empty")
	}
	_, err = c.Post(svc, "/users/"+url.PathEscape(s.UserID())+"/password", M{"user": M{"original_password": cur, "password": pw}})
	if err == nil {
		s.Forget()
	}
	return err
}

func groupMembers(c *cli.Ctx, add bool) error {
	gid, err := groupID(c, c.Arg("group"), c.Str("group-domain"))
	if err != nil {
		return err
	}
	return c.Each(c.Args("user"), "user", func(ref string) error {
		uid, err := c.UserID(ref, c.Str("user-domain"))
		if err != nil {
			return err
		}
		path := "/groups/" + url.PathEscape(gid) + "/users/" + url.PathEscape(uid)
		if add {
			_, err = c.Put(svc, path, nil)
			return err
		}
		return c.Delete(svc, path)
	})
}

func groupContainsUser(c *cli.Ctx) error {
	gid, err := groupID(c, c.Arg("group"), c.Str("group-domain"))
	if err != nil {
		return err
	}
	uid, err := c.UserID(c.Arg("user"), c.Str("user-domain"))
	if err != nil {
		return err
	}
	return check(c, "/groups/"+url.PathEscape(gid)+"/users/"+url.PathEscape(uid), "HEAD",
		fmt.Sprintf("%s in group %s", c.Arg("user"), c.Arg("group")), fmt.Sprintf("%s not in group %s", c.Arg("user"), c.Arg("group")))
}

func groupCreate(c *cli.Ctx) error {
	attrs := M{"name": c.Arg("name")}
	setStr(c, attrs, "description", "description")
	var err error
	if c.Has("domain") {
		if attrs["domain_id"], err = c.DomainID(c.Str("domain")); err != nil {
			return err
		}
	}
	o, err := create(c, resGroup, attrs)
	if err != nil {
		if o, err = orShow(c, err, func() (M, error) { return findIn(c, resGroup, c.Arg("name"), c.Str("domain")) }); err != nil {
			return err
		}
	}
	return printObj(c, o)
}

func groupList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name")
	if c.Bool("long") {
		cols = cli.Cols("ID", "id", "Name", "name", "Domain ID", "domain_id", "Description", "description")
	}
	q := url.Values{}
	if c.Has("domain") {
		did, err := c.DomainID(c.Str("domain"))
		if err != nil {
			return err
		}
		q.Set("domain_id", did)
	}
	path := "/groups"
	if c.Has("user") {
		uid, err := c.UserID(c.Str("user"), c.Str("user-domain"))
		if err != nil {
			return err
		}
		path = "/users/" + url.PathEscape(uid) + "/groups"
	}
	items, err := c.GetAll(svc, path, "groups", q)
	if err != nil {
		return err
	}
	if path != "/groups" && q.Has("domain_id") {
		items = filterBy(items, "domain_id", q.Get("domain_id"))
	}
	return c.PrintList(items, cols)
}

func filterBy(items []M, key, val string) []M {
	var out []M
	for _, it := range items {
		if cli.S(it[key]) == val {
			out = append(out, it)
		}
	}
	return out
}
