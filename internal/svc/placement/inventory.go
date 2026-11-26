package placement

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var invFields = []string{"allocation_ratio", "min_unit", "max_unit", "reserved", "step_size", "total"}

var invHelp = map[string]string{
	"allocation_ratio": "Overcommit ratio: capacity is (total - reserved) * allocation_ratio",
	"min_unit":         "Minimum amount any single allocation can have",
	"max_unit":         "Maximum amount any single allocation can have",
	"reserved":         "Amount reserved by the provider for its own use",
	"step_size":        "Allocations must be a multiple of this amount",
	"total":            "Actual amount of the resource the provider can accommodate",
}

func invCols(extra ...string) []cli.Col {
	cols := cli.Cols("resource_class", "resource_class")
	for _, f := range append(invFields, extra...) {
		cols = append(cols, cli.Col{Title: f, Key: f})
	}
	return cols
}

func invValue(field, v string) (any, error) {
	if field == "allocation_ratio" {
		return strconv.ParseFloat(v, 64)
	}
	return strconv.Atoi(v)
}

// parseResource parses <class>[:<field>]=<value>, the field defaulting to total.
func parseResource(s string) (class, field string, v any, err error) {
	k, val, ok := strings.Cut(s, "=")
	class, field, hasField := strings.Cut(k, ":")
	if !hasField {
		field = "total"
	}
	if !ok || class == "" || field == "" || val == "" || strings.Contains(val, "=") || strings.Contains(field, ":") {
		return "", "", nil, fmt.Errorf("invalid resource %q, expected <resource_class>[:<field>]=<value>", s)
	}
	if invHelp[field] == "" {
		return "", "", nil, fmt.Errorf("unknown inventory field %s", field)
	}
	if v, err = invValue(field, val); err != nil {
		return "", "", nil, fmt.Errorf("invalid value for %s:%s: %q", class, field, val)
	}
	return class, field, v, nil
}

func invRows(inv M, usages M) []M {
	rows := []M{}
	for _, k := range sortedKeys(inv) {
		r := M{"resource_class": k}
		for f, v := range cli.Sub(inv, k) {
			r[f] = v
		}
		if usages != nil {
			r["used"] = usages[k]
		}
		rows = append(rows, r)
	}
	return rows
}

func sortedKeys(m M) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func jsonFile(path string) (any, error) {
	b, err := cli.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	return v, nil
}

func init() {
	classFlags := []cli.Flag{}
	for _, f := range invFields {
		fl := cli.Str(f, invHelp[f])
		if f == "total" {
			fl = fl.Req()
		}
		classFlags = append(classFlags, fl)
	}
	cli.Register("placement",
		cli.Cmd{
			Name: "resource provider inventory list", Help: "List the inventories of a resource provider", Out: cli.OutList,
			Args: []cli.Arg{rpArg},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "")
				if err != nil {
					return err
				}
				inv, err := c.Get(svc, p+"/inventories", nil)
				if err != nil {
					return err
				}
				u, err := c.Get(svc, p+"/usages", nil)
				if err != nil {
					return err
				}
				return c.PrintList(invRows(cli.Sub(inv, "inventories"), cli.Sub(u, "usages")), invCols("used"))
			},
		},
		cli.Cmd{
			Name: "resource provider inventory show", Help: "Show the inventory of a resource provider for a class", Out: cli.OutShow,
			Args: []cli.Arg{rpArg, cli.Pos("resource_class", "Resource class, e.g. VCPU")},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "")
				if err != nil {
					return err
				}
				o, err := c.Get(svc, p+"/inventories/"+esc(c.Arg("resource_class")), nil)
				if err != nil {
					return err
				}
				u, err := c.Get(svc, p+"/usages", nil)
				if err != nil {
					return err
				}
				kv := []any{}
				for _, f := range invFields {
					kv = append(kv, f, o[f])
				}
				return c.PrintPairs(append(kv, "used", cli.Sub(u, "usages")[c.Arg("resource_class")])...)
			},
		},
		cli.Cmd{
			Name: "resource provider inventory set", Help: "Replace (or with --amend, update) the inventories of a resource provider", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("uuid", "Resource provider (name or UUID), or aggregate UUID with --aggregate")},
			Flags: []cli.Flag{
				cli.List("resource", "Inventory as <class>[:<field>]=<value> (repeatable); the field defaults to total and can be "+
					strings.Join(invFields, ", ")).Meta("<resource_class>:<inventory_field>=<value>"),
				cli.Bool("aggregate", "Set the inventories of all the providers of this aggregate"),
				cli.Bool("amend", "Update the existing inventories instead of replacing them"),
				cli.Bool("dry-run", "Show the inventories that would be set without setting them"),
			},
			Run: inventorySet,
		},
		cli.Cmd{
			Name: "resource provider inventory class set", Help: "Replace the inventory of a resource provider for a class", Out: cli.OutShow,
			Args:  []cli.Arg{rpArg, cli.Pos("resource_class", "Resource class, e.g. VCPU")},
			Flags: classFlags,
			Run: func(c *cli.Ctx) error {
				body := M{}
				for _, f := range invFields {
					if c.Has(f) {
						v, err := invValue(f, c.Str(f))
						if err != nil {
							return cli.Errorf("--%s: invalid value %q", f, c.Str(f))
						}
						body[f] = v
					}
				}
				o, err := providerGen(c, "")
				if err != nil {
					return err
				}
				body["resource_provider_generation"] = o["generation"]
				r, err := c.Put(svc, "/resource_providers/"+esc(cli.S(o["uuid"]))+"/inventories/"+esc(c.Arg("resource_class")), body)
				if err != nil {
					return err
				}
				kv := []any{}
				for _, f := range invFields {
					kv = append(kv, f, r[f])
				}
				return c.PrintPairs(kv...)
			},
		},
		cli.Cmd{
			Name: "resource provider inventory delete", Help: "Delete all the inventories of a resource provider, or one class",
			Args:  []cli.Arg{rpArg},
			Flags: []cli.Flag{cli.Str("resource-class", "Only delete the inventory of this class")},
			Run: func(c *cli.Ctx) error {
				p, err := rpPath(c, "/inventories")
				if err != nil {
					return err
				}
				if rc := c.Str("resource-class"); rc != "" {
					p += "/" + esc(rc)
				}
				return c.Delete(svc, p)
			},
		},
	)
}

func inventorySet(c *cli.Ctx) error {
	type res struct {
		class, field string
		v            any
	}
	var rs []res
	for _, s := range c.List("resource") {
		class, field, v, err := parseResource(s)
		if err != nil {
			return err
		}
		rs = append(rs, res{class, field, v})
	}
	var rps []M
	if c.Bool("aggregate") {
		var err error
		rps, err = c.GetAll(svc, "/resource_providers", "resource_providers", url.Values{"member_of": {c.Arg("uuid")}})
		if err != nil {
			return err
		}
		if len(rps) == 0 {
			return cli.Errorf("no resource providers found in aggregate %s", c.Arg("uuid"))
		}
	} else if c.Bool("amend") {
		id, err := rpUUID(c, c.Arg("uuid"))
		if err != nil {
			return err
		}
		rps = []M{{"uuid": id}}
	} else {
		o, err := c.Find(resRP, c.Arg("uuid"))
		if err != nil {
			return err
		}
		rps = []M{o}
	}
	byID := map[string]M{}
	ids := make([]string, len(rps))
	for i, rp := range rps {
		ids[i] = cli.S(rp["uuid"])
		byID[ids[i]] = rp
	}
	var rows []M
	err := c.Each(ids, "resource provider", func(id string) error {
		rp := byID[id]
		p := "/resource_providers/" + esc(id) + "/inventories"
		body := M{"inventories": M{}, "resource_provider_generation": rp["generation"]}
		if c.Bool("amend") {
			var err error
			if body, err = c.Get(svc, p, nil); err != nil {
				return err
			}
		}
		inv := cli.Sub(body, "inventories")
		for _, r := range rs {
			ci, ok := inv[r.class].(M)
			if !ok {
				ci = M{}
				inv[r.class] = ci
			}
			ci[r.field] = r.v
		}
		body["inventories"] = inv
		out := body
		if !c.Bool("dry-run") {
			var err error
			if out, err = c.Put(svc, p, body); err != nil {
				return err
			}
		}
		for _, r := range invRows(cli.Sub(out, "inventories"), nil) {
			r["resource_provider"] = id
			rows = append(rows, r)
		}
		return nil
	})
	if err != nil {
		return err
	}
	cols := invCols()
	if c.Bool("aggregate") {
		cols = append(cli.Cols("resource_provider", "resource_provider"), cols...)
	}
	return c.PrintList(rows, cols)
}
