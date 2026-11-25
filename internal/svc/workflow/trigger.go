package workflow

import (
	"net/url"
	"regexp"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	cronCols = cli.Cols("Name", "name", "Workflow", "workflow_name", "Params", "workflow_params", "Pattern", "pattern",
		"Next execution time", "next_execution_time", "Remaining executions", "remaining_executions",
		"Created at", "created_at", "Updated at", "updated_at")
	eventCols = cli.Cols("ID", "id", "Name", "name", "Workflow ID", "workflow_id", "Params", "workflow_params",
		"Exchange", "exchange", "Topic", "topic", "Event", "event", "Created at", "created_at", "Updated at", "updated_at")
	reUUID = regexp.MustCompile(`^(?i)[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$`)
)

const cronTime = "2006-01-02 15:04"

func init() {
	cli.Register("workflow",
		cli.Cmd{
			Name: "cron trigger list", Help: "List cron triggers", Out: cli.OutList,
			Flags: pageFlags(true),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/cron_triggers", key: "cron_triggers", cols: cronCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "cron trigger show", Help: "Show a cron trigger", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("cron_trigger", "Cron trigger (name or ID)")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/cron_triggers/"+esc(c.Arg("cron_trigger")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "cron trigger create", Help: "Create a cron trigger", Out: cli.OutShow,
			Args: []cli.Arg{
				cli.Pos("name", "Cron trigger name"),
				cli.Pos("workflow_identifier", "Workflow (name or ID)"),
				cli.PosOpt("workflow_input", "Workflow input as JSON, or a JSON/YAML file"),
			},
			Flags: []cli.Flag{
				cli.Str("params", "Workflow params as JSON, or a JSON/YAML file"),
				cli.Str("pattern", "Cron trigger pattern").Meta("<* * * * *>"),
				cli.Str("first-time", "Date and time of the first execution, local time unless --utc").Meta("<YYYY-MM-DD HH:MM>"),
				cli.Int("count", "Number of wanted executions"),
				cli.Bool("utc", "Times are UTC"),
			},
			Run: cronCreate,
		},
		cli.Cmd{
			Name: "cron trigger delete", Help: "Delete cron triggers",
			Args: []cli.Arg{cli.PosMany("cron_trigger", "Cron trigger (name or ID)")},
			Run: del("cron trigger", "cron_trigger", func(_ *cli.Ctx, ref string) (string, url.Values) {
				return "/cron_triggers/" + esc(ref), nil
			}),
		},

		cli.Cmd{
			Name: "event trigger list", Help: "List event triggers", Out: cli.OutList,
			Flags: pageFlags(true),
			Run: func(c *cli.Ctx) error {
				return listing{path: "/event_triggers", key: "event_triggers", cols: eventCols}.print(c)
			},
		},
		cli.Cmd{
			Name: "event trigger show", Help: "Show an event trigger", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("event_trigger", "Event trigger ID")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/event_triggers/"+esc(c.Arg("event_trigger")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "event trigger create", Help: "Create an event trigger", Out: cli.OutShow,
			Args: []cli.Arg{
				cli.Pos("name", "Event trigger name"),
				cli.Pos("workflow_id", "Workflow ID"),
				cli.Pos("exchange", "Event trigger exchange"),
				cli.Pos("topic", "Event trigger topic"),
				cli.Pos("event", "Event trigger event name"),
				cli.PosOpt("workflow_input", "Workflow input as JSON, or a JSON/YAML file"),
			},
			Flags: []cli.Flag{cli.Str("params", "Workflow params as JSON, or a JSON/YAML file")},
			Run: func(c *cli.Ctx) error {
				body := M{"name": c.Arg("name"), "workflow_id": c.Arg("workflow_id"),
					"exchange": c.Arg("exchange"), "topic": c.Arg("topic"), "event": c.Arg("event")}
				if err := triggerInput(c, body); err != nil {
					return err
				}
				o, err := c.Post(svc, "/event_triggers", body)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "event trigger update", Help: "Update an event trigger (exchange, topic and event cannot change)", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("event_trigger", "Event trigger ID")},
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("workflow-id", "Workflow ID"),
				cli.Str("input", "Workflow input as JSON, or a JSON/YAML file"),
				cli.Str("params", "Workflow params as JSON, or a JSON/YAML file"),
			},
			Run: func(c *cli.Ctx) error {
				body := M{}
				for flag, key := range map[string]string{"name": "name", "workflow-id": "workflow_id"} {
					if c.Has(flag) {
						body[key] = c.Str(flag)
					}
				}
				for flag, key := range map[string]string{"input": "workflow_input", "params": "workflow_params"} {
					if c.Has(flag) {
						v, err := jsonObj(c.Str(flag))
						if err != nil {
							return err
						}
						body[key] = v
					}
				}
				if len(body) == 0 {
					return cli.Errorf("nothing to update")
				}
				o, err := c.Put(svc, "/event_triggers/"+esc(c.Arg("event_trigger")), body)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{
			Name: "event trigger delete", Help: "Delete event triggers",
			Args: []cli.Arg{cli.PosMany("event_trigger_id", "Event trigger ID")},
			Run: del("event trigger", "event_trigger_id", func(_ *cli.Ctx, ref string) (string, url.Values) {
				return "/event_triggers/" + esc(ref), nil
			}),
		},
	)
}

func cronCreate(c *cli.Ctx) error {
	body := M{"name": c.Arg("name")}
	if wf := c.Arg("workflow_identifier"); reUUID.MatchString(wf) {
		body["workflow_id"] = wf
	} else {
		body["workflow_name"] = wf
	}
	if err := triggerInput(c, body); err != nil {
		return err
	}
	if p := c.Str("pattern"); p != "" {
		body["pattern"] = p
	}
	if ft := c.Str("first-time"); ft != "" {
		if !c.Bool("utc") {
			t, err := time.ParseInLocation(cronTime, ft, time.Local)
			if err != nil {
				return cli.Errorf("--first-time: expected YYYY-MM-DD HH:MM: %v", err)
			}
			ft = t.UTC().Format(cronTime)
		}
		body["first_execution_time"] = ft
	}
	if c.Has("count") {
		body["remaining_executions"] = c.Int("count")
	}
	o, err := c.Post(svc, "/cron_triggers", body)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func triggerInput(c *cli.Ctx, body M) error {
	for key, src := range map[string]string{"workflow_input": c.Arg("workflow_input"), "workflow_params": c.Str("params")} {
		if src == "" {
			continue
		}
		v, err := jsonObj(src)
		if err != nil {
			return err
		}
		body[key] = v
	}
	return nil
}
