// Package workflow implements the Mistral v2 commands
// (https://docs.openstack.org/mistral/latest/user/rest_api_v2.html).
package workflow

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"gopkg.in/yaml.v3"
)

type M = cli.M

const svc = "workflow"

var nsFlag = cli.Str("namespace", "Namespace")

func pageFlags(allProjects bool) []cli.Flag {
	f := []cli.Flag{
		cli.Str("marker", "Last ID of the previous page"),
		cli.Int("limit", "Maximum number of entries (-1 for all)"),
		cli.Str("sort_keys", "Comma-separated sort keys").Def("created_at"),
		cli.Str("sort_dirs", "Comma-separated sort directions (asc, desc)").Def("asc"),
		cli.KV("filter", "Filter (repeatable), e.g. state=eq:ERROR"),
	}
	if allProjects {
		f = append(f, cli.Bool("all-projects", "List resources of all projects (admin only)"))
	}
	return f
}

func execPageFlags(allProjects bool) []cli.Flag {
	return append(pageFlags(allProjects), cli.Bool("oldest", "Start with the oldest executions instead of the newest"))
}

// listing fetches a collection the way python-mistralclient does: only the
// shown fields, filters as query parameters, and for executions the newest
// page displayed oldest first.
type listing struct {
	path, key string
	cols      []cli.Col
	exec      bool
	noFields  bool // fields= breaks some Mistral lists (action executions)
	q         url.Values
}

func (l listing) run(c *cli.Ctx) ([]M, error) {
	q := l.q
	if q == nil {
		q = url.Values{}
	}
	keys, dirs := c.Str("sort_keys"), c.Str("sort_dirs")
	if keys == "" {
		keys = "created_at"
	}
	if dirs == "" {
		dirs = "asc"
	}
	reverse := l.exec && !c.Has("marker") && keys == "created_at" && dirs == "asc" && !c.Bool("oldest")
	if reverse {
		dirs = "desc"
	}
	q.Set("sort_keys", keys)
	q.Set("sort_dirs", dirs)
	if m := c.Str("marker"); m != "" {
		q.Set("marker", m)
	}
	limit := 0
	if l.exec {
		limit = 100
	}
	if c.Has("limit") {
		limit = c.Int("limit")
	}
	if c.Bool("all-projects") {
		q.Set("all_projects", "true")
	}
	for k, v := range c.KV("filter") {
		q.Set(k, v)
	}
	if l.cols != nil && !l.noFields && !q.Has("fields") {
		q.Set("fields", fieldsOf(l.cols))
	}
	var items []M
	var err error
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
		items, err = c.GetPage(svc, l.path, l.key, q)
	} else {
		items, err = c.GetAll(svc, l.path, l.key, q)
	}
	if reverse {
		slices.Reverse(items)
	}
	return items, err
}

func (l listing) print(c *cli.Ctx) error {
	items, err := l.run(c)
	if err != nil {
		return err
	}
	return c.PrintList(items, l.cols)
}

func fieldsOf(cols []cli.Col) string {
	var f []string
	for _, col := range cols {
		if !slices.Contains(f, col.Key) {
			f = append(f, col.Key)
		}
	}
	return strings.Join(f, ",")
}

func firstLine(v any, _ M) any { return strings.SplitN(cli.S(v), "\n", 2)[0] }

func withFmt(cols []cli.Col, key string, f func(any, M) any) []cli.Col {
	cols = slices.Clone(cols)
	for i := range cols {
		if cols[i].Key == key {
			cols[i].Fmt = f
		}
	}
	return cols
}

func without(o M, keys ...string) M {
	for _, k := range keys {
		delete(o, k)
	}
	return o
}

func nsQuery(c *cli.Ctx) url.Values {
	if ns := c.Str("namespace"); ns != "" {
		return url.Values{"namespace": {ns}}
	}
	return nil
}

func esc(s string) string { return url.PathEscape(s) }

// sendText posts a YAML definition; Mistral answers 406 to a text/plain body
// sent with "Accept: application/json".
func sendText(c *cli.Ctx, method, path string, q url.Values, file string) (M, error) {
	def, err := cli.ReadFile(file)
	if err != nil {
		return nil, err
	}
	r, err := c.Do(svc, cloud.Req{Method: method, URL: path, Query: q, Body: def, CT: "text/plain",
		Headers: map[string]string{"Accept": "*/*"}})
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

func validate(c *cli.Ctx, path string) error {
	o, err := sendText(c, "POST", path, nil, c.Arg("definition"))
	if err != nil {
		return err
	}
	return c.PrintPairs("valid", o["valid"], "error", o["error"])
}

// printRaw prints a JSON-encoded string field indented, or as is when it is not JSON.
func printRaw(c *cli.Ctx, v any) error {
	s, isStr := v.(string)
	if isStr {
		d, err := cloud.Decode([]byte(s))
		if err != nil {
			fmt.Fprintln(c.Out, s)
			return nil
		}
		v = d
	}
	if v == nil {
		fmt.Fprintln(c.Out)
		return nil
	}
	b, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		return err
	}
	fmt.Fprintln(c.Out, string(b))
	return nil
}

// jsonArg reads a JSON value given inline or as a JSON/YAML file.
func jsonArg(s string) (any, error) {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v, nil
	}
	b, err := cli.ReadFile(s)
	if err != nil {
		return nil, fmt.Errorf("%q is neither valid JSON nor a readable file: %v", s, err)
	}
	if json.Unmarshal(b, &v) == nil {
		return v, nil
	}
	if err := yaml.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON/YAML: %v", s, err)
	}
	return v, nil
}

// jsonObj is jsonArg for values that must be objects.
func jsonObj(s string) (M, error) {
	v, err := jsonArg(s)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: a JSON object is expected", s)
	}
	return m, nil
}

func del(what, arg string, path func(c *cli.Ctx, ref string) (string, url.Values)) func(c *cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(arg), what, func(ref string) error {
			p, q := path(c, ref)
			return c.DeleteQ(svc, p, q)
		})
	}
}
