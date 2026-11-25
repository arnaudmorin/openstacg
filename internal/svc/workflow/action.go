package workflow

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	actionCols = cli.Cols("ID", "id", "Name", "name", "Namespace", "namespace", "Is system", "is_system", "Input", "input",
		"Description", "description", "Tags", "tags", "Created at", "created_at", "Updated at", "updated_at")
	actionExCols = cli.Cols("ID", "id", "Name", "name", "Workflow name", "workflow_name", "Workflow namespace", "workflow_namespace",
		"Task name", "task_name", "Task ID", "task_execution_id", "State", "state", "Accepted", "accepted",
		"Created at", "created_at", "Updated at", "updated_at")
)

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "action definition list", Help: "List actions", Out: cli.OutList,
			Flags: append([]cli.Flag{nsFlag}, pageFlags(false)...),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/actions", key: "actions", cols: withFmt(actionCols, "description", firstLine), q: nsQuery(c)}.print(c)
			},
		},
		cli.Cmd{
			Name: "action definition show", Help: "Show an action", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("action", "Action (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/actions/"+esc(c.Arg("action")), nsQuery(c))
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "definition"))
			},
		},
		cli.Cmd{
			Name: "action definition definition show", Help: "Show the definition of an action",
			Args: []cli.Arg{cli.Pos("name", "Action (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/actions/"+esc(c.Arg("name")), nsQuery(c))
				if err != nil {
					return err
				}
				return printDefinition(c, o)
			},
		},
		cli.Cmd{
			Name: "action definition create", Help: "Create actions", Out: cli.OutList,
			Args:  []cli.Arg{cli.Pos("definition", "Action definition file")},
			Flags: []cli.Flag{cli.Bool("public", "Make the actions public"), nsFlag},
			Run:   func(c *cli.Ctx) error { return actionUpload(c, "POST") },
		},
		cli.Cmd{
			Name: "action definition update", Help: "Update actions", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("definition", "Action definition file")},
			Flags: []cli.Flag{cli.Str("id", "Action ID"),
				cli.Bool("public", "Make the actions public"), nsFlag},
			Run: func(c *cli.Ctx) error { return actionUpload(c, "PUT") },
		},
		cli.Cmd{
			Name: "action definition validate", Help: "Validate an action definition", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("definition", "Action definition file")},
			Run:  func(c *cli.Ctx) error { return validate(c, "/actions/validate") },
		},
		cli.Cmd{
			Name: "action definition delete", Help: "Delete actions",
			Args: []cli.Arg{cli.PosMany("action", "Action (name or ID)")}, Flags: []cli.Flag{nsFlag},
			Run: del("action", "action", func(c *cli.Ctx, ref string) (string, url.Values) {
				return "/actions/" + esc(ref), nsQuery(c)
			}),
		},

		cli.Cmd{
			Name: "action execution run", Help: "Run an action", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Action name"), cli.PosOpt("input", "Action input as JSON, or a JSON/YAML file")},
			Flags: []cli.Flag{
				cli.Bool("save-result", "Save the result into the database").Sh("s"),
				cli.Bool("run-sync", "Run the action synchronously"),
				cli.Str("target", "Run the action on this executor").Sh("t"),
				nsFlag,
			},
			Run: actionRun,
		},
		cli.Cmd{
			Name: "action execution list", Help: "List action executions", Out: cli.OutList,
			Args: []cli.Arg{cli.PosOpt("task_execution_id", "Task execution ID")},
			Flags: append([]cli.Flag{cli.Bool("include-output", "Include the output of each action execution")},
				execPageFlags(false)...),
			Run: func(c *cli.Ctx) error {
				l := listing{path: "/action_executions", key: "action_executions", cols: actionExCols, exec: true, noFields: true, q: url.Values{}}
				if t := c.Arg("task_execution_id"); t != "" {
					l.path = "/tasks/" + esc(t) + "/action_executions"
				}
				if c.Bool("include-output") {
					l.q.Set("include_output", "true")
					l.cols = append(append([]cli.Col{}, l.cols...), cli.Cols("Output", "output")...)
				}
				return l.print(c)
			},
		},
		cli.Cmd{
			Name: "action execution show", Help: "Show an action execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("action_execution", "Action execution ID")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/action_executions/"+esc(c.Arg("action_execution")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "input", "output", "params"))
			},
		},
		cli.Cmd{
			Name: "action execution update", Help: "Update an action execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("id", "Action execution ID")},
			Flags: []cli.Flag{
				cli.Str("state", "Action execution state").OneOf("PAUSED", "RUNNING", "SUCCESS", "ERROR", "CANCELLED"),
				cli.Str("output", "Action execution output as JSON, or a JSON/YAML file"),
			},
			Run: func(c *cli.Ctx) error {
				body := M{}
				if c.Has("state") {
					body["state"] = c.Str("state")
				}
				if c.Has("output") {
					v, err := jsonArg(c.Str("output"))
					if err != nil {
						return err
					}
					body["output"] = v
				}
				if len(body) == 0 {
					return cli.Errorf("nothing to update: use --state or --output")
				}
				o, err := c.Put(svc, "/action_executions/"+esc(c.Arg("id")), body)
				if err != nil {
					return err
				}
				return c.PrintObj(without(o, "input", "output", "params"))
			},
		},
		cli.Cmd{
			Name: "action execution input show", Help: "Show the input of an action execution",
			Args: []cli.Arg{cli.Pos("id", "Action execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/action_executions/", "input") },
		},
		cli.Cmd{
			Name: "action execution output show", Help: "Show the output of an action execution",
			Args: []cli.Arg{cli.Pos("id", "Action execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/action_executions/", "output") },
		},
		cli.Cmd{
			Name: "action execution delete", Help: "Delete action executions",
			Args: []cli.Arg{cli.PosMany("action_execution", "Action execution ID")},
			Run: del("action execution", "action_execution", func(_ *cli.Ctx, id string) (string, url.Values) {
				return "/action_executions/" + esc(id), nil
			}),
		},
	)
}

func actionUpload(c *cli.Ctx, method string) error {
	q := url.Values{"scope": {"private"}}
	if c.Bool("public") {
		q.Set("scope", "public")
	}
	if ns := c.Str("namespace"); ns != "" {
		q.Set("namespace", ns)
	}
	if id := c.Str("id"); id != "" {
		q.Set("identifier", id)
	}
	m, err := sendText(c, method, "/actions", q, c.Arg("definition"))
	if err != nil {
		return err
	}
	return c.PrintList(cli.Maps(m["actions"]), actionCols)
}

func actionRun(c *cli.Ctx) error {
	body := M{"name": c.Arg("name")}
	if in := c.Arg("input"); in != "" {
		v, err := jsonArg(in)
		if err != nil {
			return err
		}
		body["input"] = v
	}
	params := M{}
	if c.Bool("save-result") {
		params["save_result"] = true
	}
	if c.Bool("run-sync") {
		params["run_sync"] = true
	}
	if t := c.Str("target"); t != "" {
		params["target"] = t
	}
	if len(params) > 0 {
		body["params"] = params
	}
	if ns := c.Str("namespace"); ns != "" {
		body["workflow_namespace"] = ns
	}
	o, err := c.Post(svc, "/action_executions", body)
	if err != nil {
		return err
	}
	if c.Bool("save-result") && !c.Bool("run-sync") {
		return c.PrintObj(without(o, "input", "output", "params"))
	}
	return printRaw(c, o["output"])
}

func showField(c *cli.Ctx, path, field string) error {
	o, err := c.Get(svc, path+esc(c.Arg("id")), nil)
	if err != nil {
		return err
	}
	return printRaw(c, o[field])
}

func printDefinition(c *cli.Ctx, o M) error {
	fmt.Fprintln(c.Out, strings.TrimRight(cli.S(o["definition"]), "\n"))
	return nil
}
