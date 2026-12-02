package identity

import (
	"fmt"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	userFlags := []cli.Flag{
		cli.Str("user", "User (name or ID, default: the authenticated user)"),
		cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
	}

	cli.Register("identity",
		cli.Cmd{
			Name: "token issue", Help: "Show the token of the current session", Out: cli.OutShow,
			Run: tokenIssue,
		},
		cli.Cmd{
			Name: "token show", Help: "Validate a token and show its details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("token", "Token to validate")},
			Flags: []cli.Flag{
				cli.Bool("allow-expired", "Allow fetching a token that expired recently"),
				cli.Bool("catalog", "Include the service catalog"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if !c.Bool("catalog") {
					q.Set("nocatalog", "")
				}
				if c.Bool("allow-expired") {
					q.Set("allow_expired", "true")
				}
				r, err := c.Do(svc, cloud.Req{Method: "GET", URL: "/auth/tokens", Query: q, Headers: map[string]string{"X-Subject-Token": c.Arg("token")}})
				if err != nil {
					return err
				}
				m, err := r.JSON()
				if err != nil {
					return err
				}
				return printObj(c, cli.Sub(m, "token"))
			},
		},
		cli.Cmd{
			Name: "token check", Help: "Check that a token is valid (exit 1 if not)",
			Args:  []cli.Arg{cli.Pos("token", "Token to validate")},
			Flags: []cli.Flag{cli.Bool("allow-expired", "Accept a token that expired recently")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if c.Bool("allow-expired") {
					q.Set("allow_expired", "true")
				}
				r, err := c.Do(svc, cloud.Req{Method: "HEAD", URL: "/auth/tokens", Query: q, Headers: map[string]string{"X-Subject-Token": c.Arg("token")}, OK: []int{200, 404}})
				if err != nil {
					return err
				}
				if r.Status == 404 {
					return &cli.ExitError{Code: 1, Msg: "token is not valid"}
				}
				fmt.Fprintln(c.Out, "token is valid")
				return nil
			},
		},
		cli.Cmd{
			Name: "auth project list", Help: "List the projects the authenticated user can scope to", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/auth/projects", "projects", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Domain ID", "domain_id", "Enabled", "enabled"))
			},
		},
		cli.Cmd{
			Name: "auth domain list", Help: "List the domains the authenticated user can scope to", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/auth/domains", "domains", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Enabled", "enabled"))
			},
		},
		cli.Cmd{
			Name: "auth system list", Help: "List the system scopes the authenticated user can scope to", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/auth/system", nil)
				if err != nil {
					return err
				}
				var rows []M
				for _, s := range cli.Maps(m["system"]) {
					for k, v := range s {
						if cli.Truthy(v) {
							rows = append(rows, M{"system": k})
						}
					}
				}
				return c.PrintList(rows, cli.Cols("System", "system"))
			},
		},
		cli.Cmd{
			Name: "revoke event list", Help: "List the token revocation events", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("since", "List only the events issued after this date, YYYY-mm-ddTHH:MM:SSZ")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "since", "since")
				m, err := c.Get(svc, "/OS-REVOKE/events", q)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["events"]), cli.Cols("Issued Before", "issued_before", "Revoked At", "revoked_at", "User ID", "user_id",
					"Project ID", "project_id", "Domain ID", "domain_id", "Role ID", "role_id", "Audit ID", "audit_id", "Audit Chain ID", "audit_chain_id", "Trust ID", "OS-TRUST:trust_id", "Expires At", "expires_at"))
			},
		},
		cli.Cmd{
			Name: "lock", Help: "Forget the cached tokens of all the clouds", NoAuth: true,
			Run: func(*cli.Ctx) error { return cloud.ForgetAll() },
		},
		cli.Cmd{
			Name: "token revoke", Help: "Revoke a token",
			Args: []cli.Arg{cli.Pos("token", "Token to revoke")},
			Run: func(c *cli.Ctx) error {
				s, err := c.Session()
				if err != nil {
					return err
				}
				tok := c.Arg("token")
				if _, err := c.Do(svc, cloud.Req{Method: "DELETE", URL: "/auth/tokens", Headers: map[string]string{"X-Subject-Token": tok}}); err != nil {
					return err
				}
				if tok == s.Token() {
					s.Forget()
				}
				return nil
			},
		},

		cli.Cmd{
			Name: "access rule delete", Help: "Delete access rules of the authenticated user",
			Args: []cli.Arg{cli.PosMany("access-rule", "Access rule ID")},
			Run:  mineRun(accessRule, func(r cli.Res) func(*cli.Ctx) error { return delIDs(r, "access-rule") }),
		},
		cli.Cmd{
			Name: "access rule list", Help: "List access rules", Out: cli.OutList, Flags: userFlags,
			Run: func(c *cli.Ctx) error {
				uid, err := userFlag(c)
				if err != nil {
					return err
				}
				items, err := c.GetAll(svc, "/users/"+url.PathEscape(uid)+"/access_rules", "access_rules", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Service", "service", "Method", "method", "Path", "path"))
			},
		},
		cli.Cmd{
			Name: "access rule show", Help: "Show an access rule of the authenticated user", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("access-rule", "Access rule ID")},
			Run:  mineRun(accessRule, func(r cli.Res) func(*cli.Ctx) error { return get(r, "access-rule") }),
		},

		cli.Cmd{
			Name: "application credential create", Help: "Create an application credential for the authenticated user", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Application credential name")},
			Flags: []cli.Flag{
				cli.Str("secret", "Secret (generated if missing)"),
				cli.List("role", "Role to delegate (name or ID, repeatable; default: all the roles of the token)"),
				cli.Str("expiration", "Expiration date, YYYY-mm-ddTHH:MM:SS (default: never)"),
				cli.Str("description", "Description"),
				cli.Bool("unrestricted", "Allow the credential to create and delete other application credentials and trusts (dangerous)"),
				cli.Bool("restricted", "Do not allow the credential to manage application credentials and trusts (default)"),
				cli.Str("access-rules", "JSON list of access rules, or a file containing it, e.g. '[{\"method\": \"GET\", \"path\": \"/v2.1/servers\", \"service\": \"compute\"}]'"),
			},
			Excl: [][]string{{"unrestricted", "restricted"}},
			Run:  appCredCreate,
		},
		cli.Cmd{
			Name: "application credential delete", Help: "Delete application credentials of the authenticated user",
			Args: []cli.Arg{cli.PosMany("application-credential", "Application credential (name or ID)")},
			Run:  mineRun(appCred, func(r cli.Res) func(*cli.Ctx) error { return del(r, "application-credential") }),
		},
		cli.Cmd{
			Name: "application credential list", Help: "List application credentials", Out: cli.OutList, Flags: userFlags,
			Run: func(c *cli.Ctx) error {
				uid, err := userFlag(c)
				if err != nil {
					return err
				}
				items, err := c.GetAll(svc, "/users/"+url.PathEscape(uid)+"/application_credentials", "application_credentials", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, appCredCols())
			},
		},
		cli.Cmd{
			Name: "application credential show", Help: "Show an application credential of the authenticated user", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("application-credential", "Application credential (name or ID)")},
			Run:  mineRun(appCred, func(r cli.Res) func(*cli.Ctx) error { return show(r, "application-credential") }),
		},

		cli.Cmd{
			Name: "credential create", Help: "Create a credential", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("user", "Owner (name or ID)"), cli.Pos("data", "Credential data")},
			Flags: []cli.Flag{
				cli.Str("type", "Credential type: cert, ec2, totp...").Def("cert"),
				cli.Str("project", "Project limiting the scope of the credential (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				uid, err := c.UserID(c.Arg("user"), "")
				if err != nil {
					return err
				}
				attrs := M{"user_id": uid, "type": c.Str("type"), "blob": c.Arg("data")}
				if c.Has("project") {
					if attrs["project_id"], err = c.ProjectID(c.Str("project"), ""); err != nil {
						return err
					}
				}
				o, err := create(c, resCredential, attrs)
				if err != nil {
					return err
				}
				return printObj(c, o)
			},
		},
		cli.Cmd{Name: "credential delete", Help: "Delete credentials", Args: []cli.Arg{cli.PosMany("credential", "Credential ID")}, Run: delIDs(resCredential, "credential")},
		cli.Cmd{
			Name: "credential list", Help: "List credentials", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("user", "Filter by user (name or ID)"),
				cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
				cli.Str("type", "Filter by type: cert, ec2, totp..."),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if c.Has("user") {
					uid, err := c.UserID(c.Str("user"), c.Str("user-domain"))
					if err != nil {
						return err
					}
					q.Set("user_id", uid)
				}
				setQuery(c, q, "type", "type")
				items, err := c.GetAll(svc, "/credentials", "credentials", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Type", "type", "User ID", "user_id", "Data", "blob", "Project ID", "project_id"))
			},
		},
		cli.Cmd{
			Name: "credential set", Help: "Set credential properties",
			Args: []cli.Arg{cli.Pos("credential", "Credential ID")},
			Flags: []cli.Flag{
				cli.Str("user", "New owner (name or ID)"),
				cli.Str("type", "New type: cert, ec2, totp..."),
				cli.Str("data", "New data"),
				cli.Str("project", "New project (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "type", "type")
				setStr(c, attrs, "data", "blob")
				var err error
				if c.Has("user") {
					if attrs["user_id"], err = c.UserID(c.Str("user"), ""); err != nil {
						return err
					}
				}
				if c.Has("project") {
					if attrs["project_id"], err = c.ProjectID(c.Str("project"), ""); err != nil {
						return err
					}
				}
				_, err = patch(c, resCredential, c.Arg("credential"), attrs)
				return err
			},
		},
		cli.Cmd{Name: "credential show", Help: "Show credential details", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("credential", "Credential ID")}, Run: get(resCredential, "credential")},
	)
}

var (
	accessRule = res("access_rules", "access_rule", "access_rules", "access rule")
	appCred    = res("application_credentials", "application_credential", "application_credentials", "application credential")
)

func mine(c *cli.Ctx, r cli.Res) (cli.Res, error) {
	s, err := c.Session()
	if err != nil {
		return r, err
	}
	r.Path = "/users/" + url.PathEscape(s.UserID()) + "/" + r.Path
	return r, nil
}

func mineRun(r cli.Res, run func(cli.Res) func(*cli.Ctx) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		r, err := mine(c, r)
		if err != nil {
			return err
		}
		return run(r)(c)
	}
}

func userFlag(c *cli.Ctx) (string, error) {
	if !c.Has("user") {
		s, err := c.Session()
		if err != nil {
			return "", err
		}
		return s.UserID(), nil
	}
	return c.UserID(c.Str("user"), c.Str("user-domain"))
}

func tokenIssue(c *cli.Ctx) error {
	s, err := c.Session()
	if err != nil {
		return err
	}
	tb := s.TokenBody()
	kv := []any{"expires", tb["expires_at"], "id", s.Token()}
	if p := cli.Sub(tb, "project"); p["id"] != nil {
		kv = append(kv, "project_id", p["id"])
	}
	if d := cli.Sub(tb, "domain"); d["id"] != nil {
		kv = append(kv, "domain_id", d["id"])
	}
	if _, ok := tb["system"]; ok {
		kv = append(kv, "system", "all")
	}
	kv = append(kv, "user_id", cli.Sub(tb, "user")["id"])
	return c.PrintPairs(kv...)
}

func appCredCols() []cli.Col {
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description", "Project ID", "project_id", "Roles", "roles",
		"Unrestricted", "unrestricted", "Access Rules", "access_rules", "Expires At", "expires_at")
	cols[4].Fmt = func(v any, _ M) any {
		var names []string
		for _, r := range cli.Maps(v) {
			names = append(names, cli.S(r["name"]))
		}
		return names
	}
	return cols
}

func appCredCreate(c *cli.Ctx) error {
	attrs := M{"name": c.Arg("name")}
	setStr(c, attrs, "secret", "secret")
	setStr(c, attrs, "description", "description")
	setStr(c, attrs, "expiration", "expires_at")
	setBool(c, attrs, "unrestricted", "restricted", "unrestricted")
	if rs := c.List("role"); len(rs) > 0 {
		roles := make([]M, len(rs))
		for i, r := range rs {
			if cli.IsID(r) {
				roles[i] = M{"id": r}
			} else {
				roles[i] = M{"name": r}
			}
		}
		attrs["roles"] = roles
	}
	if c.Has("access-rules") {
		v, err := readJSON(c.Str("access-rules"))
		if err != nil {
			return err
		}
		attrs["access_rules"] = v
	}
	r, err := mine(c, appCred)
	if err != nil {
		return err
	}
	o, err := create(c, r, attrs)
	if err != nil {
		return err
	}
	return printObj(c, o)
}
