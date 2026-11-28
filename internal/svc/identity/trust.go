package identity

import (
	"net/url"
	"slices"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var (
	resTrust  = res("/OS-TRUST/trusts", "trust", "trusts", "trust")
	trustCols = cli.Cols("ID", "id", "Expires At", "expires_at", "Impersonation", "impersonation", "Project ID", "project_id",
		"Trustee User ID", "trustee_user_id", "Trustor User ID", "trustor_user_id")
)

func init() {
	trustArg := cli.Pos("trust", "Trust ID")
	cli.Register("identity",
		cli.Cmd{
			Name: "trust create", Help: "Create a trust", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("trustor-user", "User delegating its roles (name or ID)"), cli.Pos("trustee-user", "User receiving the roles (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("project", "Project the trust is scoped to (name or ID)").Req(),
				cli.List("role", "Role to delegate (name or ID, repeatable)"),
				cli.Bool("impersonate", "Tokens issued with the trust carry the trustor identity"),
				cli.Str("expiration", "Expiration date, YYYY-mm-ddTHH:MM:SS (default: never)"),
				cli.Int("remaining-uses", "Number of tokens that can be issued with the trust (default: unlimited)"),
				cli.Bool("allow-redelegation", "Allow the trustee to delegate the trust further"),
				cli.Int("redelegation-count", "Maximum depth of redelegation"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Str("trustor-domain", "Domain the trustor belongs to (name or ID)"),
				cli.Str("trustee-domain", "Domain the trustee belongs to (name or ID)"),
			},
			Excl: [][]string{{"remaining-uses", "allow-redelegation"}},
			Run:  trustCreate,
		},
		cli.Cmd{Name: "trust delete", Help: "Delete trusts", Args: []cli.Arg{cli.PosMany("trust", "Trust ID")}, Run: delIDs(resTrust, "trust")},
		cli.Cmd{
			Name: "trust list", Help: "List trusts", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("trustor", "Trustor user (name or ID)"),
				cli.Str("trustee", "Trustee user (name or ID)"),
				cli.Str("trustor-domain", "Domain the trustor belongs to (name or ID)"),
				cli.Str("trustee-domain", "Domain the trustee belongs to (name or ID)"),
				cli.Bool("auth-user", "Only the trusts of the authenticated user, as trustor or trustee"),
			},
			Excl: [][]string{{"auth-user", "trustor"}, {"auth-user", "trustee"}},
			Run:  trustList,
		},
		cli.Cmd{
			Name: "trust show", Help: "Show trust details", Out: cli.OutShow,
			Args: []cli.Arg{trustArg},
			Run: func(c *cli.Ctx) error {
				o, err := getTrust(c, c.Arg("trust"))
				if err != nil {
					return err
				}
				o["roles"] = roleNames(o["roles"])
				delete(o, "roles_links")
				return printObj(c, o)
			},
		},
		cli.Cmd{
			Name: "trust role list", Help: "List the roles delegated by a trust", Out: cli.OutList,
			Args: []cli.Arg{trustArg},
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, resTrust.Path+"/"+url.PathEscape(c.Arg("trust"))+"/roles", "roles", nil)
				if cloud.IsNotFound(err) {
					return &cli.NotFoundError{What: "trust", Ref: c.Arg("trust")}
				}
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Domain ID", "domain_id"))
			},
		},
		cli.Cmd{
			Name: "trust role show", Help: "Show a role delegated by a trust (fails if the trust does not delegate it)", Out: cli.OutShow,
			Args: []cli.Arg{trustArg, cli.Pos("role", "Role (name or ID)")},
			Run:  trustRoleShow,
		},
	)
}

func getTrust(c *cli.Ctx, id string) (M, error) {
	o, err := c.GetRes(resTrust, id)
	if cloud.IsNotFound(err) {
		return nil, &cli.NotFoundError{What: "trust", Ref: id}
	}
	return o, err
}

func roleNames(v any) []string {
	var out []string
	for _, r := range cli.Maps(v) {
		out = append(out, cli.S(r["name"]))
	}
	return out
}

func trustCreate(c *cli.Ctx) error {
	trustor, err := c.UserID(c.Arg("trustor-user"), c.Str("trustor-domain"))
	if err != nil {
		return err
	}
	trustee, err := c.UserID(c.Arg("trustee-user"), c.Str("trustee-domain"))
	if err != nil {
		return err
	}
	pid, err := c.ProjectID(c.Str("project"), c.Str("project-domain"))
	if err != nil {
		return err
	}
	attrs := M{"trustor_user_id": trustor, "trustee_user_id": trustee, "project_id": pid, "impersonation": c.Bool("impersonate")}
	var roles []M
	for _, r := range c.List("role") {
		if cli.IsID(r) {
			roles = append(roles, M{"id": r})
		} else {
			roles = append(roles, M{"name": r})
		}
	}
	if roles != nil {
		attrs["roles"] = roles
	}
	setStr(c, attrs, "expiration", "expires_at")
	if c.Has("remaining-uses") {
		attrs["remaining_uses"] = c.Int("remaining-uses")
	}
	if c.Bool("allow-redelegation") {
		attrs["allow_redelegation"] = true
	}
	if c.Has("redelegation-count") {
		attrs["redelegation_count"] = c.Int("redelegation-count")
	}
	o, err := create(c, resTrust, attrs)
	if err != nil {
		return err
	}
	o["roles"] = roleNames(o["roles"])
	delete(o, "roles_links")
	return printObj(c, o)
}

func trustList(c *cli.Ctx) error {
	list := func(q url.Values) ([]M, error) { return c.GetAll(svc, resTrust.Path, "trusts", q) }
	if c.Bool("auth-user") {
		s, err := c.Session()
		if err != nil {
			return err
		}
		uid := s.UserID()
		items, err := list(url.Values{"trustor_user_id": {uid}})
		if err != nil {
			return err
		}
		more, err := list(url.Values{"trustee_user_id": {uid}})
		if err != nil {
			return err
		}
		for _, t := range more {
			if !slices.ContainsFunc(items, func(o M) bool { return o["id"] == t["id"] }) {
				items = append(items, t)
			}
		}
		return c.PrintList(items, trustCols)
	}
	q := url.Values{}
	for _, f := range [][3]string{{"trustor", "trustor-domain", "trustor_user_id"}, {"trustee", "trustee-domain", "trustee_user_id"}} {
		if !c.Has(f[0]) {
			continue
		}
		uid, err := c.UserID(c.Str(f[0]), c.Str(f[1]))
		if err != nil {
			return err
		}
		q.Set(f[2], uid)
	}
	items, err := list(q)
	if err != nil {
		return err
	}
	return c.PrintList(items, trustCols)
}

// The role is matched against the trust's own roles: resolving a name through /roles needs admin.
func trustRoleShow(c *cli.Ctx) error {
	tid, ref := c.Arg("trust"), c.Arg("role")
	t, err := getTrust(c, tid)
	if err != nil {
		return err
	}
	rid := ref
	for _, r := range cli.Maps(t["roles"]) {
		if cli.S(r["name"]) == ref {
			rid = cli.S(r["id"])
		}
	}
	o, err := c.Get(svc, resTrust.Path+"/"+url.PathEscape(tid)+"/roles/"+url.PathEscape(rid), nil)
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: "role delegated by trust " + tid, Ref: ref}
	}
	if err != nil {
		return err
	}
	return printObj(c, cli.Sub(o, "role"))
}
