package workflow

import (
	"encoding/json"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var envCols = cli.Cols("Name", "name", "Description", "description", "Scope", "scope",
	"Created at", "created_at", "Updated at", "updated_at")

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "workflow env list", Help: "List environments", Out: cli.OutList,
			Flags: pageFlags(false),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/environments", key: "environments", cols: envCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "workflow env show", Help: "Show an environment", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("environment", "Environment name")},
			Flags: []cli.Flag{cli.Bool("export", "Export the environment suitable for import")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/environments/"+esc(c.Arg("environment")), nil)
				if err != nil {
					return err
				}
				o = envVars(o)
				if c.Bool("export") {
					b, err := json.Marshal(o["variables"])
					if err != nil {
						return err
					}
					return c.PrintPairs("name", o["name"], "description", o["description"], "scope", o["scope"],
						"variables", string(b))
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "workflow env create", Help: "Create an environment", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("file", "Environment configuration file in JSON or YAML")},
			Run:  func(c *cli.Ctx) error { return envUpload(c, c.Post) },
		},
		cli.Cmd{
			Name: "workflow env update", Help: "Update an environment", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("file", "Environment configuration file in JSON or YAML")},
			Run:  func(c *cli.Ctx) error { return envUpload(c, c.Put) },
		},
		cli.Cmd{
			Name: "workflow env delete", Help: "Delete environments",
			Args: []cli.Arg{cli.PosMany("environment", "Environment name")},
			Run: del("environment", "environment", func(_ *cli.Ctx, ref string) (string, url.Values) {
				return "/environments/" + esc(ref), nil
			}),
		},
	)
}

func envUpload(c *cli.Ctx, send func(svc, path string, body any) (M, error)) error {
	body, err := jsonObj(c.Arg("file"))
	if err != nil {
		return err
	}
	o, err := send(svc, "/environments", body)
	if err != nil {
		return err
	}
	return c.PrintObj(envVars(o))
}

// Mistral returns "variables" as a JSON-encoded string.
func envVars(o M) M {
	if s, ok := o["variables"].(string); ok {
		if v, err := cloud.Decode([]byte(s)); err == nil {
			o["variables"] = v
		}
	}
	return o
}
