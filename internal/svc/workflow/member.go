package workflow

import (
	"github.com/arnaudmorin/openstacg/internal/cli"
)

var memberCols = cli.Cols("Resource ID", "resource_id", "Resource Type", "resource_type", "Resource Owner", "project_id",
	"Member ID", "member_id", "Status", "status", "Created at", "created_at", "Updated at", "updated_at")

func init() {
	resArgs := []cli.Arg{cli.Pos("resource_id", "Resource ID"), cli.Pos("resource_type", "Resource type (e.g. workflow)")}
	memberFlag := cli.Str("member-id", "Project the resource is shared to (default: current project)").Sh("m")
	cli.Register("workflow",
		cli.Cmd{
			Name: "resource member list", Help: "List the members of a resource", Out: cli.OutList,
			Args: resArgs,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, membersPath(c), nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["members"]), memberCols)
			},
		},
		cli.Cmd{
			Name: "resource member show", Help: "Show a resource member", Out: cli.OutShow,
			Args: resArgs, Flags: []cli.Flag{memberFlag},
			Run: func(c *cli.Ctx) error {
				p, err := memberPath(c)
				if err != nil {
					return err
				}
				o, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "resource member create", Help: "Share a resource with another project", Out: cli.OutShow,
			Args: append(resArgs, cli.Pos("member_id", "Project the resource is shared to")),
			Run: func(c *cli.Ctx) error {
				o, err := c.Post(svc, membersPath(c), M{"member_id": c.Arg("member_id")})
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "resource member update", Help: "Update the status of a resource sharing", Out: cli.OutShow,
			Args: resArgs,
			Flags: []cli.Flag{memberFlag,
				cli.Str("status", "Sharing status").Sh("s").Def("accepted").OneOf("pending", "accepted", "rejected")},
			Run: func(c *cli.Ctx) error {
				p, err := memberPath(c)
				if err != nil {
					return err
				}
				o, err := c.Put(svc, p, M{"status": c.Str("status")})
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "resource member delete", Help: "Stop sharing a resource with a project",
			Args: append(resArgs, cli.Pos("member_id", "Project the resource is shared to")),
			Run: func(c *cli.Ctx) error {
				return c.Delete(svc, membersPath(c)+"/"+esc(c.Arg("member_id")))
			},
		},
	)
}

func membersPath(c *cli.Ctx) string {
	return "/" + esc(c.Arg("resource_type")) + "s/" + esc(c.Arg("resource_id")) + "/members"
}

func memberPath(c *cli.Ctx) (string, error) {
	m := c.Str("member-id")
	if m == "" {
		var err error
		if m, err = c.CurrentProjectID(); err != nil {
			return "", err
		}
	}
	return membersPath(c) + "/" + esc(m), nil
}
