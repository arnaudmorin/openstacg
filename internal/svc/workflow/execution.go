package workflow

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var execCols = append(cli.Cols("ID", "id", "Workflow ID", "workflow_id", "Workflow name", "workflow_name",
	"Workflow namespace", "workflow_namespace", "Description", "description",
	"Task Execution ID", "task_execution_id", "Root Execution ID", "root_execution_id",
	"State", "state", "State info", "state_info", "Created at", "created_at", "Updated at", "updated_at"),
	cli.Col{Title: "Duration", Key: "updated_at", Fmt: func(_ any, o M) any { return execDuration(o) }})

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "workflow execution list", Help: "List workflow executions", Out: cli.OutList,
			Flags: append([]cli.Flag{
				cli.Str("task", "Parent task execution ID"),
				cli.Bool("rootsonly", "Return only root executions"),
				cli.Bool("include-output", "Include the output of each execution"),
			}, execPageFlags(true)...),
			Run: func(c *cli.Ctx) error {
				l := listing{path: "/executions", key: "executions", cols: withFmt(execCols, "state_info", cut25), exec: true, q: url.Values{}}
				if t := c.Str("task"); t != "" {
					l.q.Set("task_execution_id", t)
				}
				if c.Bool("rootsonly") {
					l.q.Set("nulls", "root_execution_id")
				}
				if c.Bool("include-output") {
					l.q.Set("include_output", "true")
					l.cols = append(l.cols, cli.Cols("Output", "output")...)
				}
				return l.print(c)
			},
		},
		cli.Cmd{
			Name: "workflow execution show", Help: "Show a workflow execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("execution", "Execution ID")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/executions/"+esc(c.Arg("execution")), nil)
				if err != nil {
					return err
				}
				return printExec(c, o)
			},
		},
		cli.Cmd{
			Name: "workflow execution create", Help: "Create a workflow execution", Out: cli.OutShow,
			Args: []cli.Arg{
				cli.PosOpt("workflow_identifier", "Workflow ID or name"),
				cli.PosOpt("workflow_input", "Workflow input as JSON, or a JSON/YAML file"),
				cli.PosOpt("params", "Workflow additional parameters as JSON, or a JSON/YAML file"),
			},
			Flags: []cli.Flag{
				cli.Str("namespace", "Workflow namespace"),
				cli.Str("description", "Execution description").Sh("d"),
				cli.Str("source-execution-id", "Create the execution from this previous execution").Sh("s"),
			},
			Run: execCreate,
		},
		cli.Cmd{
			Name: "workflow execution update", Help: "Update a workflow execution", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Flags: []cli.Flag{
				cli.Str("state", "Execution state").Sh("s").OneOf("RUNNING", "PAUSED", "SUCCESS", "ERROR", "CANCELLED"),
				cli.Str("env", "Environment variables as JSON, or a JSON/YAML file").Sh("e"),
				cli.Str("description", "Execution description").Sh("d"),
			},
			Run: func(c *cli.Ctx) error {
				body := M{}
				if s := c.Str("state"); s != "" {
					body["state"] = s
				}
				if d := c.Str("description"); d != "" {
					body["description"] = d
				}
				if e := c.Str("env"); e != "" {
					env, err := jsonObj(e)
					if err != nil {
						return err
					}
					body["params"] = M{"env": env}
				}
				if len(body) == 0 {
					return cli.Errorf("nothing to update: use --state, --env or --description")
				}
				o, err := c.Put(svc, "/executions/"+esc(c.Arg("id")), body)
				if err != nil {
					return err
				}
				return printExec(c, o)
			},
		},
		cli.Cmd{
			Name: "workflow execution delete", Help: "Delete workflow executions",
			Args:  []cli.Arg{cli.PosMany("execution", "Execution ID")},
			Flags: []cli.Flag{cli.Bool("force", "Force the deletion, even of running executions")},
			Run: del("execution", "execution", func(c *cli.Ctx, id string) (string, url.Values) {
				if c.Bool("force") {
					return "/executions/" + esc(id), url.Values{"force": {"true"}}
				}
				return "/executions/" + esc(id), nil
			}),
		},
		cli.Cmd{
			Name: "workflow execution input show", Help: "Show the input of a workflow execution",
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/executions/", "input") },
		},
		cli.Cmd{
			Name: "workflow execution output show", Help: "Show the output of a workflow execution",
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/executions/", "output") },
		},
		cli.Cmd{
			Name: "workflow execution params show", Help: "Show the params of a workflow execution",
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/executions/", "params") },
		},
		cli.Cmd{
			Name: "workflow execution published show", Help: "Show the global published variables of a workflow execution",
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Run:  func(c *cli.Ctx) error { return showField(c, "/executions/", "published_global") },
		},
		cli.Cmd{
			Name: "workflow execution report show", Help: "Show the report of a workflow execution",
			Args: []cli.Arg{cli.Pos("id", "Execution ID")},
			Flags: []cli.Flag{
				cli.Bool("errors-only", "Only include error paths (default)"),
				cli.Bool("no-errors-only", "Include all paths, not only the errors"),
				cli.Bool("statistics-only", "Only include the statistics"),
				cli.Int("max-depth", "Maximum depth of the execution tree (0: root execution and its tasks only)"),
			},
			Excl: [][]string{{"errors-only", "no-errors-only"}},
			Run:  execReport,
		},
	)
}

func printExec(c *cli.Ctx, o M) error {
	o["duration"] = execDuration(o)
	return c.PrintObj(without(o, "input", "output", "params", "published_global"))
}

func execCreate(c *cli.Ctx) error {
	wf, src := c.Arg("workflow_identifier"), c.Str("source-execution-id")
	if wf == "" && src == "" {
		return cli.Errorf("a workflow identifier or --source-execution-id is required")
	}
	body := M{}
	if wf != "" {
		if cli.IsID(wf) {
			body["workflow_id"] = wf
		} else {
			body["workflow_name"] = wf
		}
	}
	if src != "" {
		body["source_execution_id"] = src
	}
	if ns := c.Str("namespace"); ns != "" {
		body["workflow_namespace"] = ns
	}
	if d := c.Str("description"); d != "" {
		body["description"] = d
	}
	for arg, key := range map[string]string{"workflow_input": "input", "params": "params"} {
		if s := c.Arg(arg); s != "" {
			v, err := jsonObj(s)
			if err != nil {
				return err
			}
			body[key] = v
		}
	}
	o, err := c.Post(svc, "/executions", body)
	if err != nil {
		return err
	}
	return printExec(c, o)
}

func execReport(c *cli.Ctx) error {
	q := url.Values{}
	if !c.Bool("no-errors-only") {
		q.Set("errors_only", "true")
	}
	if c.Bool("statistics-only") {
		q.Set("statistics_only", "true")
	}
	if c.Has("max-depth") {
		q.Set("max_depth", strconv.Itoa(c.Int("max-depth")))
	}
	r, err := c.Get(svc, "/executions/"+esc(c.Arg("id"))+"/report", q)
	if err != nil {
		return err
	}
	w := c.Out
	st := cli.Sub(r, "statistics")
	for _, s := range []string{"SUCCESS", "ERROR", "RUNNING", "IDLE", "PAUSED"} {
		fmt.Fprintf(w, "Tasks in %s state: %s\n", s, cli.S(st[strings.ToLower(s)+"_tasks_count"]))
	}
	if t, ok := st["estimated_time"]; ok {
		fmt.Fprintf(w, "Estimated time to finish (seconds): %s\n", cli.S(t))
	}
	if root, ok := r["root_workflow_execution"].(M); ok {
		fmt.Fprintln(w)
		reportEntry(c, "workflow", root, 0)
	}
	return nil
}

func reportEntry(c *cli.Ctx, kind string, e M, level int) {
	ind := strings.Repeat("    ", level)
	fmt.Fprintf(c.Out, "%s%s '%s' [%s] %s\n", ind, kind, cli.S(e["name"]), cli.S(e["state"]), cli.S(e["id"]))
	if n, ok := e["retry_count"]; ok {
		fmt.Fprintf(c.Out, "%s(retry count: %s)\n", ind, cli.S(n))
	}
	if cli.S(e["state"]) == "ERROR" && cli.S(e["state_info"]) != "" {
		fmt.Fprintf(c.Out, "%s(error info: %s)\n", ind, cut(strings.ReplaceAll(cli.S(e["state_info"]), "\n", " "), 100))
	}
	for _, sub := range []struct{ key, kind string }{
		{"task_executions", "task"}, {"action_executions", "action"}, {"workflow_executions", "workflow"},
	} {
		for _, x := range cli.Maps(e[sub.key]) {
			reportEntry(c, sub.kind, x, level+1)
		}
	}
}

func cut25(v any, _ M) any { return cut(cli.S(v), 25) }

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

const mistralTime = "2006-01-02 15:04:05"

func execDuration(o M) string {
	end := ""
	if slices.Contains([]string{"SUCCESS", "ERROR", "CANCELLED"}, cli.S(o["state"])) {
		end = cli.S(o["updated_at"])
	}
	return duration(cli.S(o["created_at"]), end)
}

// duration mirrors python-mistralclient: "..." suffix while still running.
func duration(start, end string) string {
	s, err := time.Parse(mistralTime, start)
	if err != nil {
		return ""
	}
	if e, err := time.Parse(mistralTime, end); err == nil {
		return hms(e.Sub(s))
	}
	d := time.Since(s)
	if d < 2*time.Second {
		return "..."
	}
	return hms(d) + "..."
}

func hms(d time.Duration) string {
	d = d.Truncate(time.Second)
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}
