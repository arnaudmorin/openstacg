package workflow

import (
	"fmt"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	codeCols = cli.Cols("ID", "id", "Name", "name", "Namespace", "namespace", "Project ID", "project_id",
		"Scope", "scope", "Created at", "created_at", "Updated at", "updated_at")
	dynActionCols = cli.Cols("ID", "id", "Name", "name", "Class", "class_name", "Code source ID", "code_source_id",
		"Code source name", "code_source_name", "Project ID", "project_id", "Scope", "scope",
		"Created at", "created_at", "Updated at", "updated_at")
	publicResFlag = cli.Bool("public", "Make the resource public")
)

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "code source list", Help: "List code sources", Out: cli.OutList,
			Flags: pageFlags(true),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/code_sources", key: "code_sources", cols: codeCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "code source show", Help: "Show a code source", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("identifier", "Code source (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/code_sources/"+esc(c.Arg("identifier")), nsQuery(c))
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "content"))
			},
		},
		cli.Cmd{
			Name: "code source content show", Help: "Show the content of a code source",
			Args: []cli.Arg{cli.Pos("identifier", "Code source (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/code_sources/"+esc(c.Arg("identifier")), nsQuery(c))
				if err != nil {
					return err
				}
				fmt.Fprint(c.Out, cli.S(o["content"]))
				return nil
			},
		},
		cli.Cmd{
			Name: "code source create", Help: "Create a code source", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Code source name"), cli.Pos("content", "Code source content file")},
			Flags: []cli.Flag{nsFlag, publicResFlag},
			Run: func(c *cli.Ctx) error {
				return codeUpload(c, "POST", url.Values{"name": {c.Arg("name")}})
			},
		},
		cli.Cmd{
			Name: "code source update", Help: "Update a code source", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("identifier", "Code source (name or ID)"), cli.Pos("content", "Code source content file")},
			Flags: []cli.Flag{cli.Str("id", "Code source ID (overrides the identifier)"), nsFlag, publicResFlag},
			Run: func(c *cli.Ctx) error {
				id := c.Arg("identifier")
				if c.Str("id") != "" {
					id = c.Str("id")
				}
				return codeUpload(c, "PUT", url.Values{"identifier": {id}})
			},
		},
		cli.Cmd{
			Name: "code source delete", Help: "Delete code sources",
			Args: []cli.Arg{cli.PosMany("identifier", "Code source (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: del("code source", "identifier", func(c *cli.Ctx, ref string) (string, url.Values) {
				return "/code_sources/" + esc(ref), nsQuery(c)
			}),
		},

		cli.Cmd{
			Name: "dynamic action list", Help: "List dynamic actions", Out: cli.OutList,
			Flags: append([]cli.Flag{nsFlag}, pageFlags(true)...),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/dynamic_actions", key: "dynamic_actions", cols: dynActionCols, q: nsQuery(c)}.print(c)
			},
		},
		cli.Cmd{
			Name: "dynamic action show", Help: "Show a dynamic action", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("identifier", "Dynamic action (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/dynamic_actions/"+esc(c.Arg("identifier")), nsQuery(c))
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "dynamic action create", Help: "Create a dynamic action", Out: cli.OutShow,
			Args: []cli.Arg{
				cli.Pos("name", "Dynamic action name"),
				cli.Pos("class_name", "Dynamic action class name"),
				cli.Pos("code_source", "Code source (name or ID)"),
			},
			Flags: []cli.Flag{publicResFlag, nsFlag},
			Run: func(c *cli.Ctx) error {
				body := dynActionBody(c, c.Arg("code_source"))
				body["name"], body["class_name"] = c.Arg("name"), c.Arg("class_name")
				o, err := c.Post(svc, "/dynamic_actions", body)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "dynamic action update", Help: "Update a dynamic action", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("identifier", "Dynamic action (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("class-name", "Dynamic action class name"),
				cli.Str("code-source", "Code source (name or ID)"),
				publicResFlag, nsFlag,
			},
			Run: func(c *cli.Ctx) error {
				body := dynActionBody(c, c.Str("code-source"))
				if id := c.Arg("identifier"); cli.IsID(id) {
					body["id"] = id
				} else {
					body["name"] = id
				}
				if cn := c.Str("class-name"); cn != "" {
					body["class_name"] = cn
				}
				o, err := c.Put(svc, "/dynamic_actions", body)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "dynamic action delete", Help: "Delete dynamic actions",
			Args: []cli.Arg{cli.PosMany("identifier", "Dynamic action (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: del("dynamic action", "identifier", func(c *cli.Ctx, ref string) (string, url.Values) {
				return "/dynamic_actions/" + esc(ref), nsQuery(c)
			}),
		},
	)
}

func visibility(c *cli.Ctx) string {
	if c.Bool("public") {
		return "public"
	}
	return "private"
}

func codeUpload(c *cli.Ctx, method string, q url.Values) error {
	q.Set("scope", visibility(c))
	if ns := c.Str("namespace"); ns != "" {
		q.Set("namespace", ns)
	}
	o, err := sendText(c, method, "/code_sources", q, c.Arg("content"))
	if err != nil {
		return err
	}
	return c.PrintObj(without(o, "content"))
}

func dynActionBody(c *cli.Ctx, codeSource string) M {
	body := M{"scope": visibility(c)}
	if ns := c.Str("namespace"); ns != "" {
		body["namespace"] = ns
	}
	if codeSource != "" {
		if cli.IsID(codeSource) {
			body["code_source_id"] = codeSource
		} else {
			body["code_source_name"] = codeSource
		}
	}
	return body
}
