package workflow

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var taskCols = append(cli.Cols("ID", "id", "Name", "name", "Workflow name", "workflow_name",
	"Workflow namespace", "workflow_namespace", "Workflow Execution ID", "workflow_execution_id",
	"State", "state", "State info", "state_info", "Created at", "created_at",
	"Started at", "started_at", "Finished at", "finished_at"),
	cli.Col{Title: "Duration", Key: "finished_at", Fmt: func(_ any, o M) any { return taskDuration(o) }})

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "task execution list", Help: "List task executions", Out: cli.OutList,
			Args:  []cli.Arg{cli.PosOpt("workflow_execution", "Workflow execution ID")},
			Flags: execPageFlags(false),
			Run: func(c *cli.Ctx) error {
				l := listing{path: "/tasks", key: "tasks", cols: withFmt(taskCols, "state_info", cut25), exec: true, q: url.Values{}}
				if wf := c.Arg("workflow_execution"); wf != "" {
					l.q.Set("workflow_execution_id", wf)
				}
				return l.print(c)
			},
		},
		cli.Cmd{
			Name: "task execution show", Help: "Show a task execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("task", "Task execution ID")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/tasks/"+esc(c.Arg("task")), nil)
				if err != nil {
					return err
				}
				return printTask(c, o)
			},
		},
		cli.Cmd{
			Name: "task execution result show", Help: "Show the result of a task execution",
			Args: []cli.Arg{cli.Pos("id", "Task execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/tasks/", "result") },
		},
		cli.Cmd{
			Name: "task execution published show", Help: "Show the published variables of a task execution",
			Args: []cli.Arg{cli.Pos("id", "Task execution ID")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/tasks/"+esc(c.Arg("id")), nil)
				if err != nil {
					return err
				}
				if err := printRaw(c, o["published"]); err != nil {
					return err
				}
				if g := o["published_global"]; cli.Truthy(g) && cli.S(g) != "{}" {
					return printRaw(c, g)
				}
				return nil
			},
		},
		cli.Cmd{
			Name: "task execution rerun", Help: "Rerun a task execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("id", "Task execution ID")},
			Flags: []cli.Flag{
				cli.Bool("resume", "Rerun only the failed or unstarted action executions of a with-items task"),
				cli.Str("env", "Environment variables as JSON, or a JSON/YAML file").Sh("e"),
			},
			Run: func(c *cli.Ctx) error {
				id := c.Arg("id")
				body := M{"id": id, "state": "RUNNING", "reset": !c.Bool("resume")}
				if e := c.Str("env"); e != "" {
					env, err := jsonObj(e)
					if err != nil {
						return err
					}
					body["env"] = env
				}
				o, err := c.Put(svc, "/tasks/"+esc(id), body)
				if err != nil {
					return err
				}
				return printTask(c, o)
			},
		},
	)
}

func printTask(c *cli.Ctx, o M) error {
	o["duration"] = taskDuration(o)
	return c.PrintObj(without(o, "result", "published", "published_global"))
}

func taskDuration(o M) string { return duration(cli.S(o["started_at"]), cli.S(o["finished_at"])) }
