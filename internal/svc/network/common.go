// Package network implements the Network v2 (Neutron) commands.
package network

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

type M = app.M

const svc = "network"

// Res describes a Neutron resource handled through openstacksdk in OSC.
type Res struct {
	SDK       string // e.g. "network.Network"
	Path      string // e.g. "/networks"
	Key       string // singular key
	ListKey   string
	Resource  string // SDK class name for errors
	ColumnMap map[string]string
	Hidden    []string
	Fmt       map[string]func(any) any
	NoName    bool // resource has no name filter
}

func (r Res) finder() app.Finder {
	f := app.Finder{Svc: svc, Path: r.Path, Key: r.Key, ListKey: r.ListKey, Resource: r.Resource, NameFilter: "name"}
	if r.NoName {
		f.NameFilter = ""
		f.NoNameFilter = true
	}
	return f
}

// Find returns the raw API object.
func (r Res) Find(c *app.Ctx, name string) (M, error) { return c.Find(r.finder(), name) }

// FindQ finds with extra list query parameters.
func (r Res) FindQ(c *app.Ctx, name string, q url.Values) (M, error) {
	f := r.finder()
	f.Query = q
	return c.Find(f, name)
}

func (r Res) ID(c *app.Ctx, name string) (string, error) {
	o, err := r.Find(c, name)
	if err != nil {
		return "", err
	}
	return app.Str(o["id"]), nil
}

// Show renders an object (raw API) like get_osc_show_columns_for_sdk_resource.
func (r Res) Show(raw M) any {
	return app.SDKShow(app.SDK(r.SDK, raw), r.ColumnMap, r.Hidden, r.Fmt)
}

func (r Res) Create(c *app.Ctx, attrs M) (M, error) {
	return c.PostKey(svc, r.Path, r.Key, M{r.Key: attrs})
}

func (r Res) Update(c *app.Ctx, id string, attrs M) (M, error) {
	return c.PutKey(svc, r.Path+"/"+id, r.Key, M{r.Key: attrs})
}

func (r Res) Delete(c *app.Ctx, id string) error {
	return c.Delete(svc, r.Path+"/"+id)
}

// ListObjs lists objects converted to SDK attribute dicts.
func (r Res) ListObjs(c *app.Ctx, q url.Values) ([]M, error) {
	data, err := c.List(svc, r.Path, r.ListKey, q)
	if err != nil {
		return nil, err
	}
	return app.SDKList(r.SDK, data), nil
}

// Cols builds list columns from header/attr pairs with the resource formatters.
func (r Res) Cols(pairs ...string) []app.Col {
	var cols []app.Col
	for i := 0; i+1 < len(pairs); i += 2 {
		k := pairs[i+1]
		cols = append(cols, app.Col{Header: pairs[i], Key: k, Fmt: r.Fmt[k]})
	}
	return cols
}

// List renders a list of SDK dicts.
func List(data []M, cols []app.Col) any {
	if data == nil {
		data = []M{}
	}
	return app.MakeListNone(data, cols)
}

// DeleteLoop mimics the common delete loop.
func DeleteLoop(c *app.Ctx, items []string, what, plural string, fn func(string) error) error {
	failed := 0
	for _, i := range items {
		if err := fn(i); err != nil {
			failed++
			c.Error("Failed to delete %s with name or ID '%s': %s", what, i, err)
		}
	}
	if failed > 0 {
		return app.Errorf("%d of %d %s failed to delete.", failed, len(items), plural)
	}
	return nil
}

// SimpleDelete finds then deletes each item.
func (r Res) SimpleDelete(c *app.Ctx, dest, what, plural string) (any, error) {
	return nil, DeleteLoop(c, c.Args.List(dest), what, plural, func(n string) error {
		id, err := r.ID(c, n)
		if err != nil {
			return err
		}
		return r.Delete(c, id)
	})
}

// ---------------- common option helpers ----------------

var (
	fmtAdmin = func(v any) any {
		return output.FuncColumn{V: v, H: func(v any) string {
			if app.Truthy(v) {
				return "UP"
			}
			return "DOWN"
		}}
	}
)

// projectID mimics identity_common.find_project(...).id.
func projectID(c *app.Ctx) (string, error) {
	return findProjectID(c, c.Args.Str("project"), c.Args.Str("project_domain"))
}

func findProjectID(c *app.Ctx, name, domain string) (string, error) {
	q := url.Values{}
	if domain != "" {
		d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, domain)
		if err != nil {
			return "", err
		}
		q.Set("domain_id", app.Str(d["id"]))
	}
	p, err := c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "project", OSCStyle: true, NameFilter: "name", Query: q}, name)
	if err != nil {
		if he, ok := err.(*cloud.HTTPError); ok && he.Status == 403 {
			return name, nil
		}
		return "", err
	}
	return app.Str(p["id"]), nil
}

// extraProps mimics NeutronCommandWithExtraArgs._parse_extra_properties.
func extraProps(c *app.Ctx, unset bool) (M, error) {
	out := M{}
	for _, p := range c.Args.DictList("extra_properties") {
		name := app.Str(p["name"])
		if unset {
			out[name] = nil
			continue
		}
		val := app.Str(p["value"])
		switch t := app.Str(p["type"]); t {
		case "", "str":
			out[name] = val
		case "bool":
			out[name] = strings.ToLower(val) == "true"
		case "int":
			n, err := strconv.Atoi(val)
			if err != nil {
				return nil, app.Errorf("invalid literal for int() with base 10: '%s'", val)
			}
			out[name] = n
		case "list":
			l := []any{}
			if val != "" {
				for _, x := range strings.Split(val, ";") {
					l = append(l, x)
				}
			}
			out[name] = l
		case "dict":
			d := M{}
			if val != "" {
				var kvs []string
				for _, kv := range strings.Split(val, ";") {
					if strings.Contains(kv, ":") {
						kvs = append(kvs, kv)
					} else if len(kvs) == 0 {
						return nil, app.Errorf("missing value for key '%s'", kv)
					} else {
						kvs[len(kvs)-1] += ";" + kv
					}
				}
				for _, kv := range kvs {
					k, v, _ := strings.Cut(kv, ":")
					d[k] = v
				}
			}
			out[name] = d
		default:
			return nil, app.Errorf("Type %s of property %s is not supported", t, name)
		}
	}
	return out, nil
}

func tagsOf(o M) []string {
	var t []string
	for _, x := range app.Slice(o["tags"]) {
		t = append(t, app.Str(x))
	}
	return t
}

func setTags(c *app.Ctx, path string, tags []string, obj M) error {
	sort.Strings(tags)
	l := make([]any, len(tags))
	for i, t := range tags {
		l[i] = t
	}
	_, err := c.Request(svc, "PUT", path+"/tags", M{"tags": l}, nil, nil)
	if err == nil && obj != nil {
		obj["tags"] = l
	}
	return err
}

func sameSet(a, b []string) bool {
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	n := map[string]bool{}
	for _, x := range b {
		n[x] = true
	}
	if len(m) != len(n) {
		return false
	}
	for k := range m {
		if !n[k] {
			return false
		}
	}
	return true
}

// updateTagsForSet mimics osc_lib tags.update_tags_for_set.
func updateTagsForSet(c *app.Ctx, path string, obj M) error {
	cur := tagsOf(obj)
	set := map[string]bool{}
	if !c.Args.Bool("no_tag") {
		for _, t := range cur {
			set[t] = true
		}
	}
	for _, t := range c.Args.List("tags") {
		set[t] = true
	}
	var tags []string
	for t := range set {
		tags = append(tags, t)
	}
	if !sameSet(cur, tags) {
		if tags == nil {
			tags = []string{}
		}
		return setTags(c, path, tags, obj)
	}
	return nil
}

func updateTagsForUnset(c *app.Ctx, path string, obj M) error {
	cur := tagsOf(obj)
	set := map[string]bool{}
	if !c.Args.Bool("all_tag") {
		for _, t := range cur {
			set[t] = true
		}
	}
	for _, t := range c.Args.List("tags") {
		delete(set, t)
	}
	var tags []string
	for t := range set {
		tags = append(tags, t)
	}
	if !sameSet(cur, tags) {
		if tags == nil {
			tags = []string{}
		}
		return setTags(c, path, tags, obj)
	}
	return nil
}

// tagFilters mimics osc_lib tags.get_tag_filtering_args (SDK query names).
func tagFilters(c *app.Ctx, q url.Values) {
	for _, x := range [][2]string{{"tags", "tags"}, {"any_tags", "tags-any"}, {"not_tags", "not-tags"}, {"not_any_tags", "not-tags-any"}} {
		if l := c.Args.List(x[0]); len(l) > 0 {
			q.Set(x[1], strings.Join(l, ","))
		}
	}
}

func boolPair(c *app.Ctx, attrs M, on, off, key string) {
	if c.Args.Bool(on) {
		attrs[key] = true
	}
	if c.Args.Bool(off) {
		attrs[key] = false
	}
}

func setIfNotNone(c *app.Ctx, attrs M, dest, key string) {
	if c.Args.IsSet(dest) {
		attrs[key] = c.Args.Raw(dest)
	}
}

func setIfTruthy(c *app.Ctx, attrs M, dest, key string) {
	if c.Args.Truthy(dest) {
		attrs[key] = c.Args.Raw(dest)
	}
}

func merge(dst, src M) M {
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func init() {
	_ = sort.Strings
}
