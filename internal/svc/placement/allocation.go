package placement

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var allocCols = cli.Cols("resource_provider", "resource_provider", "generation", "generation", "resources", "resources",
	"project_id", "project_id", "user_id", "user_id", "consumer_type", "consumer_type")

func consumerPath(c *cli.Ctx) string { return "/allocations/" + esc(c.Arg("uuid")) }

func showAllocations(c *cli.Ctx) error {
	m, err := c.Get(svc, consumerPath(c), nil)
	if err != nil {
		return err
	}
	allocs := cli.Sub(m, "allocations")
	rows := []M{}
	for _, rp := range sortedKeys(allocs) {
		a := cli.Sub(allocs, rp)
		rows = append(rows, M{"resource_provider": rp, "generation": a["generation"], "resources": a["resources"],
			"project_id": m["project_id"], "user_id": m["user_id"], "consumer_type": m["consumer_type"]})
	}
	return c.PrintList(rows, allocCols)
}

// parseAllocations parses rp=<provider>,<class>=<amount>,... strings into {rp: {class: amount}}.
func parseAllocations(c *cli.Ctx, specs []string) (M, error) {
	out := M{}
	for _, s := range specs {
		var rp string
		res := map[string]int{}
		for _, kv := range strings.Split(s, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || k == "" || v == "" {
				return nil, fmt.Errorf("invalid allocation %q, expected rp=<provider>,<class>=<amount>,...", s)
			}
			if k == "rp" {
				rp = v
				continue
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("invalid amount %q for %s", v, k)
			}
			res[k] = n
		}
		if rp == "" {
			return nil, fmt.Errorf("allocation %q has no rp=<provider>", s)
		}
		id, err := rpUUID(c, rp)
		if err != nil {
			return nil, err
		}
		prev, _ := out[id].(map[string]int)
		if prev == nil {
			prev = map[string]int{}
			out[id] = prev
		}
		for k, n := range res {
			if p, ok := prev[k]; ok && p != n {
				return nil, fmt.Errorf("conflicting amounts for resource provider %s class %s", id, k)
			}
			prev[k] = n
		}
	}
	for id, r := range out {
		out[id] = M{"resources": r}
	}
	return out, nil
}

func init() {
	consumerArg := []cli.Arg{cli.Pos("uuid", "UUID of the consumer")}
	cli.Register("placement",
		cli.Cmd{
			Name: "resource provider allocation show", Help: "Show the allocations of a consumer", Out: cli.OutList,
			Args: consumerArg, Run: showAllocations,
		},
		cli.Cmd{
			Name: "resource provider allocation set", Help: "Replace the allocations of a consumer", Out: cli.OutList,
			Args: consumerArg,
			Flags: []cli.Flag{
				cli.List("allocation", "Allocation as rp=<provider>,<class>=<amount>,... (repeatable)").
					Meta("<rp=resource-provider-id,resource-class-name=amount-of-resource-used>"),
				cli.Str("project-id", "Consuming project (name or ID)").Req(),
				cli.Str("user-id", "Consuming user (name or ID)").Req(),
				cli.Str("consumer-type", "Consumer type, e.g. INSTANCE or MIGRATION").Req(),
			},
			Run: func(c *cli.Ctx) error {
				allocs, err := parseAllocations(c, c.List("allocation"))
				if err != nil {
					return err
				}
				if len(allocs) == 0 {
					return cli.Errorf("at least one --allocation is required")
				}
				pid, err := c.ProjectID(c.Str("project-id"), "")
				if err != nil {
					return err
				}
				uid, err := c.UserID(c.Str("user-id"), "")
				if err != nil {
					return err
				}
				cur, err := c.Get(svc, consumerPath(c), nil)
				if err != nil {
					return err
				}
				body := M{"allocations": allocs, "project_id": pid, "user_id": uid,
					"consumer_type": c.Str("consumer-type"), "consumer_generation": cur["consumer_generation"]}
				if _, err := c.Put(svc, consumerPath(c), body); err != nil {
					return err
				}
				return showAllocations(c)
			},
		},
		cli.Cmd{
			Name: "resource provider allocation unset", Help: "Remove some allocations of a consumer (all if no filter)", Out: cli.OutList,
			Args: consumerArg,
			Flags: []cli.Flag{
				cli.List("provider", "Only remove the allocations on this provider (name or UUID, repeatable)"),
				cli.List("resource-class", "Only remove the allocations of this class (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				var rps []string
				for _, p := range c.List("provider") {
					id, err := rpUUID(c, p)
					if err != nil {
						return err
					}
					rps = append(rps, id)
				}
				body, err := c.Get(svc, consumerPath(c), nil)
				if err != nil {
					return err
				}
				allocs := cli.Sub(body, "allocations")
				classes := c.List("resource-class")
				for rp := range allocs {
					if len(rps) > 0 && !contains(rps, rp) {
						continue
					}
					if len(classes) == 0 {
						delete(allocs, rp)
						continue
					}
					res := cli.Sub(cli.Sub(allocs, rp), "resources")
					for _, rc := range classes {
						delete(res, rc)
					}
					if len(res) == 0 {
						delete(allocs, rp)
					}
				}
				for rp := range allocs {
					delete(cli.Sub(allocs, rp), "generation")
				}
				body["allocations"] = allocs
				if _, err := c.Put(svc, consumerPath(c), body); err != nil {
					return err
				}
				return showAllocations(c)
			},
		},
		cli.Cmd{
			Name: "resource provider allocation delete", Help: "Delete all the allocations of a consumer",
			Args: consumerArg,
			Run:  func(c *cli.Ctx) error { return c.Delete(svc, consumerPath(c)) },
		},
		cli.Cmd{
			Name: "allocation manage", Help: "Set the allocations of several consumers atomically (POST /allocations)",
			Args: []cli.Arg{cli.Pos("file", "JSON body {<consumer_uuid>: {allocations, project_id, user_id, consumer_generation, consumer_type}} ('-' for stdin)")},
			Run: func(c *cli.Ctx) error {
				body, err := jsonFile(c.Arg("file"))
				if err != nil {
					return err
				}
				_, err = c.Post(svc, "/allocations", body)
				return err
			},
		},
		cli.Cmd{
			Name: "allocation candidate list", Help: "List allocation candidates", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.List("resource", "Resource the candidates must serve, e.g. VCPU=4 (repeatable)").Meta("<resource_class>=<value>"),
				cli.Int("limit", "Maximum number of allocation candidates"),
				cli.List("required", "Required trait (repeatable); a comma-separated list means any of them"),
				cli.List("forbidden", "Forbidden trait (repeatable)"),
				cli.List("member-of", "Comma-separated aggregate UUIDs; candidates must be in one of them (repeatable, ANDed)"),
				cli.Str("in-tree", "Only providers in the tree of this provider (name or UUID)"),
				cli.List("group", "Start a request group: the following --resource, --required, --forbidden, --member-of, --in-tree "+
					"must be satisfied by a single provider (repeatable)"),
				cli.Str("group-policy", "How groups interact: none (may share a provider) or isolate").Def("none").OneOf("none", "isolate"),
				cli.List("root-required", "Trait the tree root must have, '!' prefix for forbidden (repeatable)"),
				cli.List("same-subtree", "Comma-separated group suffixes whose providers must be in the same subtree (repeatable)"),
			},
			Run: candidateList,
		},
	)
}

func contains(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

func candidateList(c *cli.Ctx) error {
	type group struct{ resources, required, forbidden, memberOf, inTree []string }
	groups := map[string]*group{}
	var order []string
	cur := ""
	get := func(s string) *group {
		if groups[s] == nil {
			groups[s] = &group{}
			order = append(order, s)
		}
		return groups[s]
	}
	for _, o := range c.Ordered("group", "resource", "required", "forbidden", "member-of", "in-tree") {
		if o[0] == "group" {
			cur = o[1]
			get(cur)
			continue
		}
		g := get(cur)
		switch o[0] {
		case "resource":
			g.resources = append(g.resources, o[1])
		case "required":
			g.required = append(g.required, o[1])
		case "forbidden":
			g.forbidden = append(g.forbidden, o[1])
		case "member-of":
			g.memberOf = append(g.memberOf, o[1])
		case "in-tree":
			g.inTree = append(g.inTree, o[1])
		}
	}
	q := url.Values{}
	named := false
	for _, s := range order {
		g := groups[s]
		named = named || s != ""
		if len(g.resources) > 0 {
			q.Set("resources"+s, resources(g.resources))
		}
		for _, r := range required(g.required, g.forbidden) {
			q.Add("required"+s, r)
		}
		for _, m := range g.memberOf {
			q.Add("member_of"+s, memberOf(m))
		}
		for _, t := range g.inTree {
			id, err := rpUUID(c, t)
			if err != nil {
				return err
			}
			q.Set("in_tree"+s, id)
		}
	}
	if named {
		q.Set("group_policy", c.Str("group-policy"))
	}
	if c.Has("limit") {
		q.Set("limit", c.Str("limit"))
	}
	if r := c.List("root-required"); len(r) > 0 {
		q.Set("root_required", strings.Join(r, ","))
	}
	for _, s := range c.List("same-subtree") {
		q.Add("same_subtree", s)
	}
	m, err := c.Get(svc, "/allocation_candidates", q)
	if err != nil {
		return err
	}
	summaries := cli.Sub(m, "provider_summaries")
	var rows []M
	for i, ar := range cli.Maps(m["allocation_requests"]) {
		allocs := cli.Sub(ar, "allocations")
		for _, rp := range sortedKeys(allocs) {
			sum := cli.Sub(summaries, rp)
			var used []string
			res := cli.Sub(sum, "resources")
			for _, rc := range sortedKeys(res) {
				r := cli.Sub(res, rc)
				used = append(used, fmt.Sprintf("%s=%s/%s", rc, cli.S(r["used"]), cli.S(r["capacity"])))
			}
			var alloc []string
			ares := cli.Sub(cli.Sub(allocs, rp), "resources")
			for _, rc := range sortedKeys(ares) {
				alloc = append(alloc, rc+"="+cli.S(ares[rc]))
			}
			var traits []string
			ts, _ := sum["traits"].([]any)
			for _, t := range ts {
				traits = append(traits, cli.S(t))
			}
			sort.Strings(traits)
			rows = append(rows, M{"#": i + 1, "allocation": strings.Join(alloc, ","), "resource provider": rp,
				"inventory used/capacity": strings.Join(used, ","), "traits": strings.Join(traits, ",")})
		}
	}
	return c.PrintList(rows, cli.Cols("#", "#", "allocation", "allocation", "resource provider", "resource provider",
		"inventory used/capacity", "inventory used/capacity", "traits", "traits"))
}
