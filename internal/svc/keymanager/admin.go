package keymanager

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

// caMeta reads a field of a CA "meta" list ([{"name": …}, {"description": …}]).
func caMeta(key string) func(any, M) any {
	return func(_ any, o M) any {
		for _, m := range cli.Maps(o["meta"]) {
			if v, ok := m[key]; ok {
				return v
			}
		}
		return nil
	}
}

var caCols = []cli.Col{
	{Title: "CA href", Key: "ca_ref"}, {Title: "Name", Key: "meta", Fmt: caMeta("name")},
	{Title: "Description", Key: "meta", Fmt: caMeta("description")}, {Title: "Created", Key: "created"},
	{Title: "Updated", Key: "updated"}, {Title: "Status", Key: "status"}, {Title: "Plugin Name", Key: "plugin_name"},
	{Title: "Plugin CA ID", Key: "plugin_ca_id"}, {Title: "Expiration", Key: "expiration"},
}

var storeCols = cli.Cols("Secret store href", "secret_store_ref", "Secret store id", "secret_store_id", "Name", "name",
	"Global default", "global_default", "Status", "status", "Secret store plugin", "secret_store_plugin",
	"Crypto plugin", "crypto_plugin", "Created", "created", "Updated", "updated")

type quota struct{ flag, key, title string }

var quotas = []quota{
	{"secrets", "secrets", "Secrets"}, {"orders", "orders", "Orders"}, {"containers", "containers", "Containers"},
	{"consumers", "consumers", "Consumers"}, {"cas", "cas", "CAs"},
}

func init() {
	quotaSet := []cli.Flag{}
	for _, q := range quotas {
		quotaSet = append(quotaSet, cli.Int(q.flag, "New "+q.key+" quota (-1: unlimited, 0: disabled)"))
	}
	showStore := func(path string) func(*cli.Ctx) error {
		return func(c *cli.Ctx) error {
			o, err := c.Get(svc, path, nil)
			if err != nil {
				return err
			}
			return c.PrintObj(o)
		}
	}
	cli.Register("key-manager",
		cli.Cmd{
			Name: "ca list", Help: "List CAs", Out: cli.OutList,
			Flags: join(pageFlags, []cli.Flag{cli.Str("name", "Filter by CA name").Sh("n")}),
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQ(c, q, "name", "name")
				items, err := page(c, "/cas", "cas", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, caCols)
			},
		},
		cli.Cmd{Name: "ca get", Help: "Retrieve a CA", Out: cli.OutShow, Args: []cli.Arg{cli.Pos("URI", "CA href or UUID")}, Run: kCA.show("URI")},

		cli.Cmd{
			Name: "secret quota show", Help: "Show the effective key-manager quotas of the current project, or the configured quotas of a project",
			Out: cli.OutShow, Flags: []cli.Flag{cli.Str("project", "Show the configured quotas of this project (name or ID)")},
			Run: func(c *cli.Ctx) error {
				path, key := "/quotas", "quotas"
				if c.Has("project") {
					pid, err := c.ProjectID(c.Str("project"), "")
					if err != nil {
						return err
					}
					path, key = "/project-quotas/"+url.PathEscape(pid), "project_quotas"
				}
				o, err := c.Get(svc, path, nil)
				if err != nil {
					return err
				}
				q := cli.Sub(o, key)
				var kv []any
				for _, x := range quotas {
					kv = append(kv, x.title, q[x.key])
				}
				return c.PrintPairs(kv...)
			},
		},
		cli.Cmd{
			Name: "secret quota list", Help: "List the projects having configured key-manager quotas", Out: cli.OutList,
			Flags: pageFlags,
			Run: func(c *cli.Ctx) error {
				items, err := page(c, "/project-quotas", "project_quotas", nil)
				if err != nil {
					return err
				}
				cols := cli.Cols("Project ID", "project_id")
				for _, q := range quotas {
					cols = append(cols, cli.Col{Title: q.title, Key: "project_quotas." + q.key})
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "secret quota set", Help: "Configure the key-manager quotas of a project (quotas not given use the defaults)",
			Args: []cli.Arg{cli.Pos("project", "Project (name or ID)")}, Flags: quotaSet,
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project"), "")
				if err != nil {
					return err
				}
				q := M{}
				for _, x := range quotas {
					if c.Has(x.flag) {
						q[x.key] = c.Int(x.flag)
					}
				}
				_, err = c.Put(svc, "/project-quotas/"+url.PathEscape(pid), M{"project_quotas": q})
				return err
			},
		},
		cli.Cmd{
			Name: "secret quota delete", Help: "Delete the configured key-manager quotas of projects (back to the defaults)",
			Args: []cli.Arg{cli.PosMany("project", "Project (name or ID)")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("project"), "project quota", func(ref string) error {
					pid, err := c.ProjectID(ref, "")
					if err != nil {
						return err
					}
					return c.Delete(svc, "/project-quotas/"+url.PathEscape(pid))
				})
			},
		},

		cli.Cmd{
			Name: "secret store list", Help: "List the secret store backends", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/secret-stores", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(o["secret_stores"]), storeCols)
			},
		},
		cli.Cmd{
			Name: "secret store get", Help: "Retrieve a secret store backend", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("URI", "Secret store href or UUID")},
			Run: func(c *cli.Ctx) error {
				p, err := kStore.path(c, c.Arg("URI"))
				if err != nil {
					return err
				}
				return showStore(p)(c)
			},
		},
		cli.Cmd{Name: "secret store global-default get", Help: "Retrieve the global default secret store", Out: cli.OutShow, Run: showStore("/secret-stores/global-default")},
		cli.Cmd{Name: "secret store preferred get", Help: "Retrieve the preferred secret store of the current project", Out: cli.OutShow, Run: showStore("/secret-stores/preferred")},
		cli.Cmd{
			Name: "secret store preferred set", Help: "Set the preferred secret store of the current project",
			Args: []cli.Arg{cli.Pos("URI", "Secret store href or UUID")},
			Run:  func(c *cli.Ctx) error { return preferred(c, "POST") },
		},
		cli.Cmd{
			Name: "secret store preferred unset", Help: "Unset the preferred secret store of the current project",
			Args: []cli.Arg{cli.Pos("URI", "Secret store href or UUID")},
			Run:  func(c *cli.Ctx) error { return preferred(c, "DELETE") },
		},
	)
}

func preferred(c *cli.Ctx, method string) error {
	p, err := kStore.path(c, c.Arg("URI"), "preferred")
	if err != nil {
		return err
	}
	if method == "POST" {
		_, err = c.Post(svc, p, nil)
	} else {
		err = c.Delete(svc, p)
	}
	return err
}
