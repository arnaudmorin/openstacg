package workflow

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var workbookCols = cli.Cols("Name", "name", "Namespace", "namespace", "Tags", "tags", "Scope", "scope",
	"Created at", "created_at", "Updated at", "updated_at")

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "workbook list", Help: "List workbooks", Out: cli.OutList,
			Flags: pageFlags(false),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/workbooks", key: "workbooks", cols: workbookCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "workbook show", Help: "Show a workbook", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("workbook", "Workbook name")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/workbooks/"+esc(c.Arg("workbook")), nsQuery(c))
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "definition"))
			},
		},
		cli.Cmd{
			Name: "workbook definition show", Help: "Show the definition of a workbook",
			Args: []cli.Arg{cli.Pos("name", "Workbook name")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/workbooks/"+esc(c.Arg("name")), nil)
				if err != nil {
					return err
				}
				return printDefinition(c, o)
			},
		},
		cli.Cmd{
			Name: "workbook create", Help: "Create a workbook", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("definition", "Workbook definition file")},
			Flags: []cli.Flag{cli.Bool("public", "Make the workbook public"), nsFlag},
			Run:   func(c *cli.Ctx) error { return workbookUpload(c, "POST") },
		},
		cli.Cmd{
			Name: "workbook update", Help: "Update a workbook", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("definition", "Workbook definition file")},
			Flags: []cli.Flag{nsFlag, cli.Bool("public", "Make the workbook public")},
			Run:   func(c *cli.Ctx) error { return workbookUpload(c, "PUT") },
		},
		cli.Cmd{
			Name: "workbook validate", Help: "Validate a workbook definition", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("definition", "Workbook definition file")},
			Run:  func(c *cli.Ctx) error { return validate(c, "/workbooks/validate") },
		},
		cli.Cmd{
			Name: "workbook delete", Help: "Delete workbooks",
			Args: []cli.Arg{cli.PosMany("workbook", "Workbook name")}, Flags: []cli.Flag{nsFlag},
			Run: del("workbook", "workbook", func(c *cli.Ctx, ref string) (string, url.Values) {
				return "/workbooks/" + esc(ref), nsQuery(c)
			}),
		},
	)
}

func workbookUpload(c *cli.Ctx, method string) error {
	o, err := sendText(c, method, "/workbooks", scopeQuery(c), c.Arg("definition"))
	if err != nil {
		return err
	}
	return c.PrintObj(without(o, "definition"))
}

func scopeQuery(c *cli.Ctx) url.Values {
	q := url.Values{"scope": {"private"}}
	if c.Bool("public") {
		q.Set("scope", "public")
	}
	if ns := c.Str("namespace"); ns != "" {
		q.Set("namespace", ns)
	}
	return q
}
