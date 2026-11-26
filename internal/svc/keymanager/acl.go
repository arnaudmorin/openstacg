package keymanager

import (
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	uri := cli.Pos("URI", "Secret or container href, or UUID")
	aclFlags := []cli.Flag{
		cli.List("user", "Keystone user ID for the ACL (repeatable)").Sh("u"),
		cli.Bool("project-access", "Enable project access behavior"),
		cli.Bool("no-project-access", "Disable project access behavior"),
		cli.Str("operation-type", "Type of Barbican operation the ACL is set for").Sh("o").OneOf("read").Def("read"),
	}
	excl := [][]string{{"project-access", "no-project-access"}}
	cli.Register("key-manager",
		cli.Cmd{
			Name: "acl get", Help: "Retrieve the ACLs of a secret or container", Out: cli.OutList,
			Args: []cli.Arg{uri},
			Run: func(c *cli.Ctx) error {
				return withACL(c, func(p string) error { return printACL(c, p) })
			},
		},
		cli.Cmd{
			Name: "acl submit", Help: "Replace the ACL of a secret or container", Out: cli.OutList,
			Args: []cli.Arg{uri}, Flags: aclFlags, Excl: excl,
			Run: func(c *cli.Ctx) error {
				return withACL(c, func(p string) error {
					op := M{"users": nonNil(c.List("user"))}
					setProjectAccess(c, op)
					if _, err := c.Put(svc, p, M{c.Str("operation-type"): op}); err != nil {
						return err
					}
					return printACL(c, p)
				})
			},
		},
		cli.Cmd{
			Name: "acl delete", Help: "Delete the ACLs of a secret or container",
			Args: []cli.Arg{uri},
			Run: func(c *cli.Ctx) error {
				return withACL(c, func(p string) error { return c.Delete(svc, p) })
			},
		},
		cli.Cmd{
			Name: "acl user add", Help: "Add ACL users to a secret or container", Out: cli.OutList,
			Args: []cli.Arg{uri}, Flags: aclFlags, Excl: excl,
			Run: func(c *cli.Ctx) error {
				return aclUsers(c, func(cur []string) []string {
					for _, u := range c.List("user") {
						if !slices.Contains(cur, u) {
							cur = append(cur, u)
						}
					}
					return cur
				})
			},
		},
		cli.Cmd{
			Name: "acl user remove", Help: "Remove ACL users from a secret or container", Out: cli.OutList,
			Args: []cli.Arg{uri}, Flags: aclFlags, Excl: excl,
			Run: func(c *cli.Ctx) error {
				return aclUsers(c, func(cur []string) []string {
					return slices.DeleteFunc(cur, func(u string) bool { return slices.Contains(c.List("user"), u) })
				})
			},
		},
	)
}

// withACL runs fn on the ACL path of the ref; a bare UUID is tried as a
// secret, then as a container.
func withACL(c *cli.Ctx, fn func(path string) error) error {
	ref := c.Arg("URI")
	var paths []string
	switch {
	case strings.Contains(ref, "/containers/"):
		paths = []string{"/containers/" + url.PathEscape(idOf(ref, "containers")) + "/acl"}
	case strings.Contains(ref, "/secrets/"):
		paths = []string{"/secrets/" + url.PathEscape(idOf(ref, "secrets")) + "/acl"}
	case strings.Contains(ref, "/"):
		return cli.Errorf("%q is not a secret or container href", ref)
	default:
		id := url.PathEscape(ref)
		paths = []string{"/secrets/" + id + "/acl", "/containers/" + id + "/acl"}
	}
	var err error
	for _, p := range paths {
		if err = fn(p); !cloud.IsNotFound(err) {
			return err
		}
	}
	return &cli.NotFoundError{What: "secret or container", Ref: ref}
}

func printACL(c *cli.Ctx, p string) error {
	o, err := c.Get(svc, p, nil)
	if err != nil {
		return err
	}
	ops := make([]string, 0, len(o))
	for k := range o {
		ops = append(ops, k)
	}
	sort.Strings(ops)
	ep, err := c.Endpoint(svc)
	if err != nil {
		return err
	}
	title := "Secret ACL Ref"
	if strings.HasPrefix(p, "/containers/") {
		title = "Container ACL Ref"
	}
	rows := make([]M, 0, len(ops))
	for _, op := range ops {
		a := cli.Sub(o, op)
		users := a["users"]
		if users == nil {
			users = []any{}
		}
		rows = append(rows, M{"operation_type": op, "project-access": a["project-access"], "users": users,
			"created": a["created"], "updated": a["updated"], "acl_ref": strings.TrimRight(ep, "/") + p})
	}
	return c.PrintList(rows, cli.Cols("Operation Type", "operation_type", "Project Access", "project-access", "Users", "users",
		"Created", "created", "Updated", "updated", title, "acl_ref"))
}

func setProjectAccess(c *cli.Ctx, op M) {
	switch {
	case c.Bool("project-access"):
		op["project-access"] = true
	case c.Bool("no-project-access"):
		op["project-access"] = false
	}
}

// aclUsers patches the users (computed from the current ones) and the
// project access of one operation ACL.
func aclUsers(c *cli.Ctx, users func(cur []string) []string) error {
	return withACL(c, func(p string) error {
		opType := c.Str("operation-type")
		op := M{}
		if c.Has("user") {
			cur, err := c.Get(svc, p, nil)
			if err != nil {
				return err
			}
			var ids []string
			us, _ := cli.Sub(cur, opType)["users"].([]any)
			for _, u := range us {
				ids = append(ids, cli.S(u))
			}
			op["users"] = nonNil(users(ids))
		}
		setProjectAccess(c, op)
		if len(op) > 0 {
			if _, err := c.Patch(svc, p, M{opType: op}); err != nil {
				return err
			}
		}
		return printACL(c, p)
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
