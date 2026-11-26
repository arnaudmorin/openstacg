package placement

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

type M = cli.M

const svc = "placement"

var resRP = cli.Res{Svc: svc, Path: "/resource_providers", ListKey: "resource_providers", Name: "resource provider"}

var rpCols = cli.Cols("uuid", "uuid", "name", "name", "generation", "generation",
	"root_provider_uuid", "root_provider_uuid", "parent_provider_uuid", "parent_provider_uuid")

func esc(s string) string { return url.PathEscape(s) }

var rpArg = cli.Pos("uuid", "Resource provider (name or UUID)")

// rpUUID resolves a provider name or UUID; a UUID needs no call.
func rpUUID(c *cli.Ctx, ref string) (string, error) {
	if cli.IsID(ref) {
		return ref, nil
	}
	o, err := c.Find(resRP, ref)
	if err != nil {
		return "", err
	}
	return cli.S(o["uuid"]), nil
}

// rpPath resolves the provider argument and returns its URL path plus suffix.
func rpPath(c *cli.Ctx, suffix string) (string, error) {
	id, err := rpUUID(c, c.Arg("uuid"))
	if err != nil {
		return "", err
	}
	return "/resource_providers/" + esc(id) + suffix, nil
}

func printRP(c *cli.Ctx, o M, extra ...any) error {
	kv := []any{}
	for _, col := range rpCols {
		kv = append(kv, col.Key, o[col.Key])
	}
	return c.PrintPairs(append(kv, extra...)...)
}

func names(items []any) []M {
	out := make([]M, len(items))
	for i, s := range items {
		out[i] = M{"name": s}
	}
	return out
}

// required builds the required= params like osc-placement: comma lists are OR groups.
func required(req, forbidden []string) []string {
	var out, and []string
	for _, r := range req {
		if strings.Contains(r, ",") {
			out = append(out, "in:"+r)
		} else {
			and = append(and, r)
		}
	}
	for _, f := range forbidden {
		and = append(and, "!"+f)
	}
	if len(and) > 0 {
		out = append(out, strings.Join(and, ","))
	}
	return out
}

func memberOf(v string) string {
	if strings.HasPrefix(v, "in:") || strings.HasPrefix(v, "!") {
		return v
	}
	return "in:" + v
}

func resources(rs []string) string {
	return strings.ReplaceAll(strings.Join(rs, ","), "=", ":")
}

func init() {
	cli.Register("placement",
		cli.Cmd{
			Name: "resource provider create", Help: "Create a resource provider", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Name of the resource provider")},
			Flags: []cli.Flag{
				cli.Str("parent-provider", "Parent provider (name or UUID); omit for no parent"),
				cli.Str("uuid", "UUID of the resource provider"),
			},
			Run: func(c *cli.Ctx) error {
				body := M{"name": c.Arg("name")}
				if v := c.Str("uuid"); v != "" {
					body["uuid"] = v
				}
				if v := c.Str("parent-provider"); v != "" {
					id, err := rpUUID(c, v)
					if err != nil {
						return err
					}
					body["parent_provider_uuid"] = id
				}
				o, err := c.Post(svc, "/resource_providers", body)
				if err != nil {
					return err
				}
				return printRP(c, o)
			},
		},
		cli.Cmd{
			Name: "resource provider list", Help: "List resource providers", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("uuid", "UUID of the resource provider"),
				cli.Str("name", "Name of the resource provider"),
				cli.List("resource", "Resource the provider must have capacity for, e.g. VCPU=4 (repeatable)").Meta("<resource_class>=<value>"),
				cli.Str("in-tree", "Restrict to the provider tree of this provider (name or UUID)"),
				cli.List("required", "Required trait (repeatable); a comma-separated list means any of them"),
				cli.List("forbidden", "Forbidden trait (repeatable)"),
				cli.List("member-of", "Comma-separated aggregate UUIDs; the provider must be in one of them (repeatable, ANDed)"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				for _, f := range []string{"uuid", "name"} {
					if v := c.Str(f); v != "" {
						q.Set(f, v)
					}
				}
				if r := c.List("resource"); len(r) > 0 {
					q.Set("resources", resources(r))
				}
				if v := c.Str("in-tree"); v != "" {
					id, err := rpUUID(c, v)
					if err != nil {
						return err
					}
					q.Set("in_tree", id)
				}
				q["required"] = required(c.List("required"), c.List("forbidden"))
				for _, m := range c.List("member-of") {
					q.Add("member_of", memberOf(m))
				}
				items, err := c.GetAll(svc, "/resource_providers", "resource_providers", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, rpCols)
			},
		},
		cli.Cmd{
			Name: "resource provider show", Help: "Show resource provider details", Out: cli.OutShow,
			Args:  []cli.Arg{rpArg},
			Flags: []cli.Flag{cli.Bool("allocations", "Include the allocations of the provider resources")},
			Run: func(c *cli.Ctx) error {
				o, err := c.Find(resRP, c.Arg("uuid"))
				if err != nil {
					return err
				}
				if !c.Bool("allocations") {
					return printRP(c, o)
				}
				m, err := c.Get(svc, "/resource_providers/"+esc(cli.S(o["uuid"]))+"/allocations", nil)
				if err != nil {
					return err
				}
				return printRP(c, o, "allocations", m["allocations"])
			},
		},
		cli.Cmd{
			Name: "resource provider set", Help: "Update a resource provider", Out: cli.OutShow,
			Args: []cli.Arg{rpArg},
			Flags: []cli.Flag{
				cli.Str("name", "New name of the resource provider").Req(),
				cli.Str("parent-provider", "Parent provider (name or UUID); only if it has no parent yet"),
			},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "")
				if err != nil {
					return err
				}
				body := M{"name": c.Str("name")}
				if v := c.Str("parent-provider"); v != "" {
					if body["parent_provider_uuid"], err = rpUUID(c, v); err != nil {
						return err
					}
				}
				o, err := c.Put(svc, p, body)
				if err != nil {
					return err
				}
				return printRP(c, o)
			},
		},
		cli.Cmd{
			Name: "resource provider delete", Help: "Delete resource providers",
			Args: []cli.Arg{cli.PosMany("uuid", "Resource provider (name or UUID)")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("uuid"), "resource provider", func(ref string) error {
					id, err := rpUUID(c, ref)
					if err != nil {
						return err
					}
					return c.Delete(svc, "/resource_providers/"+esc(id))
				})
			},
		},
		cli.Cmd{
			Name: "resource provider aggregate list", Help: "List resource provider aggregates", Out: cli.OutList,
			Args: []cli.Arg{rpArg},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "/aggregates")
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return printAggregates(c, m)
			},
		},
		cli.Cmd{
			Name: "resource provider aggregate set", Help: "Replace the aggregates of a resource provider (none given removes all)", Out: cli.OutList,
			Args: []cli.Arg{rpArg},
			Flags: []cli.Flag{
				cli.List("aggregate", "Aggregate UUID (repeatable)").Meta("<aggregate_uuid>"),
				cli.Int("generation", "Resource provider generation (default: the current one)"),
			},
			Run: func(c *cli.Ctx) error {
				o, err := providerGen(c, "generation")
				if err != nil {
					return err
				}
				aggs := c.List("aggregate")
				if aggs == nil {
					aggs = []string{}
				}
				m, err := c.Put(svc, "/resource_providers/"+esc(cli.S(o["uuid"]))+"/aggregates",
					M{"aggregates": aggs, "resource_provider_generation": o["generation"]})
				if err != nil {
					return err
				}
				return printAggregates(c, m)
			},
		},
		cli.Cmd{
			Name: "resource provider trait list", Help: "List the traits of a resource provider", Out: cli.OutList,
			Args: []cli.Arg{rpArg},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "/traits")
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				t, _ := m["traits"].([]any)
				return c.PrintList(names(t), cli.Cols("name", "name"))
			},
		},
		cli.Cmd{
			Name: "resource provider trait set", Help: "Replace the traits of a resource provider", Out: cli.OutList,
			Args:  []cli.Arg{rpArg},
			Flags: []cli.Flag{cli.List("trait", "Trait name (repeatable)")},
			Run: func(c *cli.Ctx) error {
				o, err := providerGen(c, "")
				if err != nil {
					return err
				}
				traits := c.List("trait")
				if traits == nil {
					traits = []string{}
				}
				m, err := c.Put(svc, "/resource_providers/"+esc(cli.S(o["uuid"]))+"/traits",
					M{"traits": traits, "resource_provider_generation": o["generation"]})
				if err != nil {
					return err
				}
				t, _ := m["traits"].([]any)
				return c.PrintList(names(t), cli.Cols("name", "name"))
			},
		},
		cli.Cmd{
			Name: "resource provider trait delete", Help: "Remove all the traits of a resource provider",
			Args: []cli.Arg{rpArg},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "/traits")
				if err != nil {
					return err
				}
				return c.Delete(svc, p)
			},
		},
		cli.Cmd{
			Name: "resource provider usage show", Help: "Show the resource usages of a resource provider", Out: cli.OutList,
			Args: []cli.Arg{rpArg},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "/usages")
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintList(classValues(cli.Sub(m, "usages"), "usage"), cli.Cols("resource_class", "resource_class", "usage", "usage"))
			},
		},
		cli.Cmd{
			Name: "resource usage show", Help: "Show the resource usages of a project (and user) per consumer type and class", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("project_id", "Project (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("user-id", "User (name or ID)"),
				cli.Str("consumer-type", "Only this consumer type; 'all' groups everything, 'unknown' the untyped consumers"),
			},
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project_id"), "")
				if err != nil {
					return err
				}
				q := url.Values{"project_id": {pid}}
				if v := c.Str("user-id"); v != "" {
					uid, err := c.UserID(v, "")
					if err != nil {
						return err
					}
					q.Set("user_id", uid)
				}
				if v := c.Str("consumer-type"); v != "" {
					q.Set("consumer_type", v)
				}
				m, err := c.Get(svc, "/usages", q)
				if err != nil {
					return err
				}
				var rows []M
				usages := cli.Sub(m, "usages")
				for _, ct := range sortedKeys(usages) {
					u, _ := usages[ct].(M)
					for _, r := range classValues(u, "usage") {
						if r["resource_class"] != "consumer_count" {
							r["consumer_type"], r["consumer_count"] = ct, u["consumer_count"]
							rows = append(rows, r)
						}
					}
				}
				return c.PrintList(rows, cli.Cols("consumer_type", "consumer_type", "consumer_count", "consumer_count",
					"resource_class", "resource_class", "usage", "usage"))
			},
		},
		cli.Cmd{
			Name: "resource provider reshape", Help: "Atomically migrate inventories and allocations between providers (POST /reshaper)",
			Args: []cli.Arg{cli.Pos("file", "JSON body with 'inventories' and 'allocations' ('-' for stdin)")},
			Run: func(c *cli.Ctx) error {
				body, err := jsonFile(c.Arg("file"))
				if err != nil {
					return err
				}
				_, err = c.Post(svc, "/reshaper", body)
				return err
			},
		},
		cli.Cmd{
			Name: "placement version show", Help: "Show the Placement API versions and microversion range", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["versions"]), cli.Cols("id", "id", "status", "status",
					"min_version", "min_version", "max_version", "max_version"))
			},
		},
	)
}

// providerGen fetches the provider (one call, by UUID or name) for its
// generation, unless genFlag gives it.
func providerGen(c *cli.Ctx, genFlag string) (M, error) {
	ref := c.Arg("uuid")
	if genFlag != "" && c.Has(genFlag) && cli.IsID(ref) {
		return M{"uuid": ref, "generation": c.Int(genFlag)}, nil
	}
	o, err := c.Find(resRP, ref)
	if err != nil {
		return nil, err
	}
	if genFlag != "" && c.Has(genFlag) {
		o["generation"] = c.Int(genFlag)
	}
	return o, nil
}

func printAggregates(c *cli.Ctx, m M) error {
	a, _ := m["aggregates"].([]any)
	rows := make([]M, len(a))
	for i, u := range a {
		rows[i] = M{"uuid": u}
	}
	return c.PrintList(rows, cli.Cols("uuid", "uuid"))
}

func classValues(m M, key string) []M {
	out := []M{}
	for _, k := range sortedKeys(m) {
		out = append(out, M{"resource_class": k, key: m[k]})
	}
	return out
}
