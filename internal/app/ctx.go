package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopenstackclient/internal/argparse"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

// M is a decoded JSON object.
type M = map[string]any

// Ctx is passed to command handlers.
type Ctx struct {
	Name     string
	Args     *argparse.Result
	App      *App
	Out      io.Writer
	Kind     string
	ExitCode int
	legacy   map[string]bool
	mvOver   map[string]string
}

func (c *Ctx) Session() (*cloud.Session, error) { return c.App.Session() }

// S returns the session or panics with the error (recovered by the app).
func (c *Ctx) S() *cloud.Session {
	s, err := c.App.Session()
	if err != nil {
		panic(err.Error())
	}
	return s
}

// Legacy marks a service as using python-*client defaults (no microversion
// negotiation) for this command.
func (c *Ctx) Legacy(svc string) {
	if c.legacy == nil {
		c.legacy = map[string]bool{}
	}
	c.legacy[svc] = true
}

// SetMicroversion forces the microversion of a service for this command.
func (c *Ctx) SetMicroversion(svc, v string) {
	if c.mvOver == nil {
		c.mvOver = map[string]string{}
	}
	c.mvOver[svc] = v
}

// MV returns the microversion used for a service.
func (c *Ctx) MV(svc string) string {
	if v, ok := c.mvOver[svc]; ok {
		return v
	}
	return c.S().Microversion(svc, c.legacy[svc])
}

// SupportsMV mimics sdk_utils.supports_microversion / api_version checks.
func (c *Ctx) SupportsMV(svc, v string) bool { return cloud.VersionGE(c.serverMV(svc), v) }

// RequireMV returns the OSC error when a microversion is not supported.
func (c *Ctx) RequireMV(svc, v, what string) error {
	if c.SupportsMV(svc, v) {
		return nil
	}
	opt := map[string]string{"compute": "--os-compute-api-version", "volume": "--os-volume-api-version"}[svc]
	if what == "" {
		return Errorf("%s %s or greater is required", opt, v)
	}
	return Errorf("%s %s or greater is required to support the %s option", opt, v, what)
}

func (c *Ctx) Endpoint(svc string) string {
	u, err := c.S().Endpoint(svc)
	if err != nil {
		panic(err.Error())
	}
	return u
}

// Request performs a request against a service.
func (c *Ctx) Request(svc, method, path string, body any, q url.Values, hdr map[string]string) (*cloud.Resp, error) {
	s := c.S()
	h := map[string]string{}
	noMV := hdr["__nomv"] != ""
	if noMV {
		h2 := map[string]string{}
		for k, v := range hdr {
			if k != "__nomv" {
				h2[k] = v
			}
		}
		hdr = h2
	}
	if (svc == "compute" || svc == "volume") && !noMV {
		if mv := c.requestMV(svc, path); mv != "" {
			for k, v := range cloud.MicroversionHeaders(svc, mv) {
				h[k] = v
			}
		}
	}
	for k, v := range hdr {
		h[k] = v
	}
	u := cloud.JoinURL(c.Endpoint(svc), path)
	return s.Do(cloud.Req{Method: method, URL: u, Body: body, Query: q, Headers: h})
}

func (c *Ctx) doJSON(svc, method, path string, body any, q url.Values) (M, error) {
	r, err := c.Request(svc, method, path, body, q, nil)
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

func (c *Ctx) Get(svc, path string, q url.Values) (M, error) {
	return c.doJSON(svc, "GET", path, nil, q)
}
func (c *Ctx) Post(svc, path string, body any) (M, error) {
	return c.doJSON(svc, "POST", path, body, nil)
}
func (c *Ctx) Put(svc, path string, body any) (M, error) {
	return c.doJSON(svc, "PUT", path, body, nil)
}
func (c *Ctx) Patch(svc, path string, body any) (M, error) {
	return c.doJSON(svc, "PATCH", path, body, nil)
}
func (c *Ctx) Delete(svc, path string) error {
	_, err := c.Request(svc, "DELETE", path, nil, nil, nil)
	return err
}

// GetKey fetches path and returns obj[key].
func (c *Ctx) GetKey(svc, path, key string, q url.Values) (M, error) {
	m, err := c.Get(svc, path, q)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return m, nil
	}
	o, _ := m[key].(M)
	if o == nil {
		o = M{}
	}
	return o, nil
}

func (c *Ctx) PostKey(svc, path, key string, body any) (M, error) {
	m, err := c.Post(svc, path, body)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return m, nil
	}
	o, _ := m[key].(M)
	if o == nil {
		o = M{}
	}
	return o, nil
}

func (c *Ctx) PutKey(svc, path, key string, body any) (M, error) {
	m, err := c.Put(svc, path, body)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return m, nil
	}
	o, _ := m[key].(M)
	if o == nil {
		o = M{}
	}
	return o, nil
}

// List returns all items of a collection following pagination links.
func (c *Ctx) List(svc, path, key string, q url.Values) ([]M, error) {
	return c.list(svc, path, key, q, true)
}

// ListPage returns one page only.
func (c *Ctx) ListPage(svc, path, key string, q url.Values) ([]M, error) {
	return c.list(svc, path, key, q, false)
}

func (c *Ctx) list(svc, path, key string, q url.Values, all bool) ([]M, error) {
	var out []M
	next := path
	for page := 0; next != "" && page < 10000; page++ {
		var m M
		var err error
		if page == 0 {
			m, err = c.Get(svc, next, q)
		} else {
			m, err = c.Get(svc, next, nil)
		}
		if err != nil {
			return nil, err
		}
		items := ToMaps(m[key])
		out = append(out, items...)
		next = ""
		if !all || len(items) == 0 {
			break
		}
		// nova/cinder/neutron: <key>_links
		for _, l := range Slice(m[key+"_links"]) {
			lm, _ := l.(M)
			if lm["rel"] == "next" {
				next = fmt.Sprint(lm["href"])
			}
		}
		// keystone: links.next
		if lm, ok := m["links"].(M); ok && next == "" {
			if n, ok := lm["next"].(string); ok && n != "" {
				next = n
			}
		}
		// glance: next
		if n, ok := m["next"].(string); ok && next == "" && n != "" {
			base := c.Endpoint(svc)
			base = regexp.MustCompile(`/v2(\.\d+)?/?$`).ReplaceAllString(base, "")
			next = strings.TrimRight(base, "/") + n
		}
	}
	return out, nil
}

// ---------- value helpers ----------

func Slice(v any) []any {
	s, _ := v.([]any)
	return s
}

func ToMaps(v any) []M {
	var out []M
	for _, x := range Slice(v) {
		if m, ok := x.(M); ok {
			out = append(out, m)
		}
	}
	return out
}

func Str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return output.PyStr(t)
	}
}

// Dig returns nested values: Dig(m, "a", "b").
func Dig(m M, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(M)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func Num(n int) json.Number { return json.Number(fmt.Sprint(n)) }

// ---------- finding resources ----------

// NotFound / duplicate errors in openstacksdk wording.
func SDKNotFound(resource, id string) error {
	return Errorf("No %s found for %s", resource, id)
}

func SDKDuplicate(resource, id string) error {
	return Errorf("More than one %s exists with the name '%s'.", resource, id)
}

// Finder describes how to locate a resource by name or id.
type Finder struct {
	Svc      string
	Path     string // collection path, e.g. "/networks"
	Key      string // singular JSON key, e.g. "network" ("" if none)
	ListKey  string // plural key, e.g. "networks"
	Resource string // display name for errors, e.g. "Network"
	NameKey  string // attribute holding the name (default "name")
	Query    url.Values
	// OSC style errors (osc_lib.utils.find_resource) instead of SDK
	OSCStyle bool
	// NoGet skips the GET by id attempt
	NoGet bool
	// NameFilter is the query parameter used to filter by name
	NameFilter string
	// NoNameFilter lists without a name filter (match client side)
	NoNameFilter bool
	// GetQuery is sent with the GET by id
	GetQuery url.Values
	// ListPath overrides the path used for listing
	ListPath string
}

func (c *Ctx) Find(f Finder, nameOrID string) (M, error) {
	if f.NameKey == "" {
		f.NameKey = "name"
	}
	if !f.NoGet && nameOrID != "" {
		r, err := c.Request(f.Svc, "GET", f.Path+"/"+url.PathEscape(nameOrID), nil, f.GetQuery, nil)
		if err == nil {
			m, err := r.JSON()
			if err == nil {
				if f.Key == "" {
					return m, nil
				}
				if o, ok := m[f.Key].(M); ok {
					return o, nil
				}
			}
		} else if he, ok := err.(*cloud.HTTPError); !ok || (he.Status != 404 && he.Status != 400) {
			if ok && he.Status == 403 {
				// fall back to listing
			} else {
				return nil, err
			}
		}
	}
	q := url.Values{}
	for k, v := range f.Query {
		q[k] = v
	}
	nf := f.NameFilter
	if nf == "" {
		nf = f.NameKey
	}
	if !f.NoNameFilter {
		q.Set(nf, nameOrID)
	}
	lp := f.Path
	if f.ListPath != "" {
		lp = f.ListPath
	}
	items, err := c.List(f.Svc, lp, f.ListKey, q)
	if err != nil {
		return nil, err
	}
	var matches []M
	for _, it := range items {
		if Str(it["id"]) == nameOrID || Str(it[f.NameKey]) == nameOrID {
			matches = append(matches, it)
		}
	}
	if len(matches) == 0 && f.NameFilter == "" && !f.NoNameFilter {
		// some services ignore unknown filters; try unfiltered
		items, err = c.List(f.Svc, lp, f.ListKey, f.Query)
		if err == nil {
			for _, it := range items {
				if Str(it["id"]) == nameOrID || Str(it[f.NameKey]) == nameOrID {
					matches = append(matches, it)
				}
			}
		}
	}
	switch {
	case len(matches) == 1:
		return matches[0], nil
	case len(matches) == 0:
		if f.OSCStyle {
			return nil, Errorf("No %s with a name or ID of '%s' exists.", strings.ToLower(f.Resource), nameOrID)
		}
		return nil, SDKNotFound(f.Resource, nameOrID)
	default:
		if f.OSCStyle {
			return nil, Errorf("More than one %s exists with the name '%s'.", strings.ToLower(f.Resource), nameOrID)
		}
		return nil, SDKDuplicate(f.Resource, nameOrID)
	}
}

// FindID returns the id of a resource found by name or id.
func (c *Ctx) FindID(f Finder, nameOrID string) (string, error) {
	m, err := c.Find(f, nameOrID)
	if err != nil {
		return "", err
	}
	return Str(m["id"]), nil
}

// ---------- output helpers ----------

// Col describes a list column.
type Col struct {
	Header string
	Key    string          // dotted path into the object
	Fmt    func(v any) any // optional formatter
	Get    func(o M) any   // optional custom getter
}

func getPath(o M, key string) any {
	if v, ok := o[key]; ok {
		return v
	}
	if strings.Contains(key, ".") {
		parts := strings.Split(key, ".")
		return Dig(o, parts...)
	}
	return nil
}

func (col Col) value(o M) any {
	var v any
	if col.Get != nil {
		v = col.Get(o)
	} else {
		k := col.Key
		if k == "" {
			k = strings.ReplaceAll(strings.ToLower(col.Header), " ", "_")
		}
		var ok bool
		v, ok = o[k]
		if !ok {
			v = getPath(o, k)
			if v == nil && !strings.Contains(k, ".") {
				v = ""
			}
		}
	}
	if col.Fmt != nil {
		v = col.Fmt(v)
	}
	return v
}

// MakeList builds a Lister from objects and columns.
func MakeList(objs []M, cols []Col) *output.Lister {
	l := &output.Lister{}
	for _, col := range cols {
		l.Columns = append(l.Columns, col.Header)
	}
	l.Rows = [][]any{}
	for _, o := range objs {
		row := make([]any, len(cols))
		for i, col := range cols {
			row[i] = col.value(o)
		}
		l.Rows = append(l.Rows, row)
	}
	return l
}

// MakeListNone is MakeList where missing attributes render as None (SDK
// resources) instead of ” (dicts / python-*client resources).
func MakeListNone(objs []M, cols []Col) *output.Lister {
	for i := range cols {
		if cols[i].Get == nil {
			k := cols[i].Key
			if k == "" {
				k = strings.ReplaceAll(strings.ToLower(cols[i].Header), " ", "_")
			}
			cols[i].Get = func(o M) any {
				if v, ok := o[k]; ok {
					return v
				}
				if strings.Contains(k, ".") {
					return getPath(o, k)
				}
				return ""
			}
		}
	}
	return MakeList(objs, cols)
}

// Show describes how to render a resource with ShowOne.
type Show struct {
	Rename map[string]string        // api key -> display name
	Hide   []string                 // api keys to hide
	Fmt    map[string]func(any) any // display name -> formatter
	Add    map[string]any           // extra display fields
	Only   []string                 // restrict to these api keys (display order sorted)
	NoSort bool
	Order  []string // explicit display order (when NoSort)
}

// MakeShow renders an object: all keys (minus hidden), renamed, sorted.
func MakeShow(o M, sh Show) *output.ShowOne {
	vals := map[string]any{}
	hidden := map[string]bool{}
	for _, h := range sh.Hide {
		hidden[h] = true
	}
	if len(sh.Only) > 0 {
		for _, k := range sh.Only {
			name := k
			if r, ok := sh.Rename[k]; ok {
				name = r
			}
			v, ok := o[k]
			if !ok {
				v = nil
			}
			vals[name] = v
		}
	} else {
		for k, v := range o {
			if hidden[k] {
				continue
			}
			name := k
			if r, ok := sh.Rename[k]; ok {
				name = r
			}
			vals[name] = v
		}
	}
	for k, v := range sh.Add {
		vals[k] = v
	}
	var names []string
	if sh.NoSort && len(sh.Order) > 0 {
		names = sh.Order
	} else {
		names = output.SortedKeys(vals)
	}
	s := &output.ShowOne{}
	for _, n := range names {
		v := vals[n]
		if f, ok := sh.Fmt[n]; ok {
			v = f(v)
		}
		s.Columns = append(s.Columns, n)
		s.Values = append(s.Values, v)
	}
	return s
}

// ShowPairs builds a ShowOne from ordered name/value pairs.
func ShowPairs(kv ...any) *output.ShowOne {
	s := &output.ShowOne{}
	for i := 0; i+1 < len(kv); i += 2 {
		s.Columns = append(s.Columns, fmt.Sprint(kv[i]))
		s.Values = append(s.Values, kv[i+1])
	}
	return s
}

// ShowMap renders a map sorted by key.
func ShowMap(m map[string]any) *output.ShowOne {
	s := &output.ShowOne{}
	for _, k := range output.SortedKeys(m) {
		s.Columns = append(s.Columns, k)
		s.Values = append(s.Values, m[k])
	}
	return s
}

// formatter shortcuts
func FList(v any) any       { return output.ListColumn{V: v} }
func FDict(v any) any       { return output.DictColumn{V: v} }
func FListDict(v any) any   { return output.ListDictColumn{V: v} }
func FDictList(v any) any   { return output.DictListColumn{V: v} }
func FSize(v any) any       { return output.SizeColumn{V: v} }
func FYesNo(v any) any      { return output.YesNoColumn{V: v} }
func FAdminState(v any) any { return output.AdminStateColumn{V: v} }

// FHuman builds a formatter with a custom human readable rendering.
func FHuman(h func(any) string) func(any) any {
	return func(v any) any { return output.FuncColumn{V: v, H: h} }
}

// ---------- misc ----------

// Warn logs a warning to stderr (cliff default log level is WARNING).
func (c *Ctx) Warn(format string, a ...any) {
	if c.App.Verbose >= 1 {
		fmt.Fprintf(c.App.Stderr, format+"\n", a...)
	}
}

// Info logs at INFO level (shown with -v).
func (c *Ctx) Info(format string, a ...any) {
	if c.App.Verbose >= 2 {
		fmt.Fprintf(c.App.Stderr, format+"\n", a...)
	}
}

// Error logs an error message.
func (c *Ctx) Error(format string, a ...any) {
	fmt.Fprintf(c.App.Stderr, format+"\n", a...)
}

// MultiDelete runs fn on each item and returns the OSC style aggregate error.
func (c *Ctx) MultiDelete(items []string, what string, fn func(string) error) error {
	failed := 0
	for _, it := range items {
		if err := fn(it); err != nil {
			failed++
			c.Error("Failed to delete %s with name or ID '%s': %s", what, it, err)
		}
	}
	if failed > 0 {
		return Errorf("%d of %d %ss failed to delete.", failed, len(items), what)
	}
	return nil
}

// ReadFileOrStdin reads a file argument.
func ReadFile(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

// ProjectID of the current token.
func (c *Ctx) ProjectID() string { return c.S().ProjectID() }

// SortStrings sorts in place and returns.
func SortStrings(s []string) []string { sort.Strings(s); return s }

// Bool parses OSC-ish boolean strings.
func ParseBool(s string) bool {
	switch strings.ToLower(s) {
	case "1", "t", "true", "on", "y", "yes":
		return true
	}
	return false
}

// Prop converts a KeyValueAction dict to M.
func (c *Ctx) Prop(dest string) M {
	d := c.Args.Dict(dest)
	if d == nil {
		return nil
	}
	return d
}

// Truthy mimics Python truthiness.
func Truthy(v any) bool { return argparse.Truthy(v) }

// ToMapAny returns v as a map (nil if not a map).
func ToMapAny(v any) M {
	m, _ := v.(M)
	return m
}

// PyBool renders a bool like Python's str().
func PyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// NoMV is a header map asking Request not to send a microversion (SDK
// helper calls that use the raw session).
func NoMV() map[string]string { return map[string]string{"__nomv": "1"} }

// Action POSTs without microversion and returns the decoded body.
func (c *Ctx) Action(svc, path string, body any) (M, error) {
	r, err := c.Request(svc, "POST", path, body, nil, NoMV())
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

// GetNoMV GETs without microversion.
func (c *Ctx) GetNoMV(svc, path string) (M, error) {
	r, err := c.Request(svc, "GET", path, nil, nil, NoMV())
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

// SortedKeysOf returns sorted keys of a map.
func SortedKeysOf(m M) []string { return output.SortedKeys(m) }

// KeysInOrderOf returns keys in recorded (server) order.
func KeysInOrderOf(m M) []string { return output.KeysInOrder(m) }
