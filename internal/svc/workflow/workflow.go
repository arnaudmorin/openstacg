package workflow

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var workflowCols = cli.Cols("ID", "id", "Name", "name", "Namespace", "namespace", "Project ID", "project_id",
	"Tags", "tags", "Input", "input", "Scope", "scope", "Created at", "created_at", "Updated at", "updated_at")

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "workflow list", Help: "List workflows", Out: cli.OutList,
			Flags: pageFlags(true),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/workflows", key: "workflows", cols: workflowCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "workflow show", Help: "Show a workflow", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("workflow", "Workflow (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/workflows/"+esc(c.Arg("workflow")), nsQuery(c))
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "definition"))
			},
		},
		cli.Cmd{
			Name: "workflow definition show", Help: "Show the definition of a workflow",
			Args: []cli.Arg{cli.Pos("identifier", "Workflow (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/workflows/"+esc(c.Arg("identifier")), nsQuery(c))
				if err != nil {
					return err
				}
				return printDefinition(c, o)
			},
		},
		cli.Cmd{
			Name: "workflow create", Help: "Create workflows", Out: cli.OutList,
			Args:  []cli.Arg{cli.Pos("definition", "Workflow definition file")},
			Flags: []cli.Flag{nsFlag, cli.Bool("public", "Make the workflows public")},
			Run: func(c *cli.Ctx) error {
				m, err := sendText(c, "POST", "/workflows", scopeQuery(c), c.Arg("definition"))
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["workflows"]), workflowCols)
			},
		},
		cli.Cmd{
			Name: "workflow update", Help: "Update workflows", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("definition", "Workflow definition file")},
			Flags: []cli.Flag{cli.Str("id", "Workflow ID"), nsFlag,
				cli.Bool("public", "Make the workflows public")},
			Run: func(c *cli.Ctx) error {
				path := "/workflows"
				if id := c.Str("id"); id != "" {
					path += "/" + esc(id)
				}
				m, err := sendText(c, "PUT", path, scopeQuery(c), c.Arg("definition"))
				if err != nil {
					return err
				}
				items := cli.Maps(m["workflows"])
				if c.Has("id") {
					items = []M{m}
				}
				return c.PrintList(items, workflowCols)
			},
		},
		cli.Cmd{
			Name: "workflow validate", Help: "Validate a workflow definition", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("definition", "Workflow definition file")},
			Run:  func(c *cli.Ctx) error { return validate(c, "/workflows/validate") },
		},
		cli.Cmd{
			Name: "workflow delete", Help: "Delete workflows",
			Args: []cli.Arg{cli.PosMany("workflow", "Workflow (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: del("workflow", "workflow", func(c *cli.Ctx, ref string) (string, url.Values) {
				return "/workflows/" + esc(ref), nsQuery(c)
			}),
		},
	)
}
