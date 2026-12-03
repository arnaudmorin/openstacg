// Package baremetal implements the Bare Metal (ironic) API commands.
package baremetal

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"gopkg.in/yaml.v3"
)

type M = cli.M

const svc = "baremetal"

var pollEvery = 2 * time.Second

func esc(s string) string { return url.PathEscape(s) }

// res is a collection; ironic takes a UUID or a name in its paths.
type res struct {
	path, key, name string
}

func (r res) item(ref string) string { return r.path + "/" + esc(ref) }

var (
	resNode        = res{"/nodes", "nodes", "node"}
	resPort        = res{"/ports", "ports", "port"}
	resPortgroup   = res{"/portgroups", "portgroups", "port group"}
	resConnector   = res{"/volume/connectors", "connectors", "volume connector"}
	resTarget      = res{"/volume/targets", "targets", "volume target"}
	resAllocation  = res{"/allocations", "allocations", "allocation"}
	resTemplate    = res{"/deploy_templates", "deploy_templates", "deploy template"}
	resRunbook     = res{"/runbooks", "runbooks", "runbook"}
	resRule        = res{"/inspection_rules", "inspection_rules", "inspection rule"}
	resConductor   = res{"/conductors", "conductors", "conductor"}
	resDriver      = res{"/drivers", "drivers", "driver"}
	interfaceNames = []string{"bios", "boot", "console", "deploy", "firmware", "inspect", "management", "network", "power", "raid", "rescue", "storage", "vendor"}
)

func join(s ...[]cli.Flag) []cli.Flag {
	var out []cli.Flag
	for _, x := range s {
		out = append(out, x...)
	}
	return out
}

func cols(keys ...string) []cli.Col {
	out := make([]cli.Col, len(keys))
	for i, k := range keys {
		out[i] = cli.Col{Title: k, Key: k}
	}
	return out
}

// ---- values ----

// jsonArg reads a JSON value given inline or as a JSON/YAML file ("-" for stdin).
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

// scalar decodes a key=value value as JSON when it is valid JSON, like ironicclient.
func scalar(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

func kvMap(c *cli.Ctx, flag string) M {
	out := M{}
	for _, kv := range c.List(flag) {
		k, v, _ := strings.Cut(kv, "=")
		out[k] = scalar(v)
	}
	return out
}

func pointer(parts ...string) string {
	r := strings.NewReplacer("~", "~0", "/", "~1")
	for i, p := range parts {
		parts[i] = r.Replace(p)
	}
	return "/" + strings.Join(parts, "/")
}

// ---- attribute specs ----

const (
	aStr  = iota
	aInt  // integer
	aBool // true|false value
	aOn   // --x / --no-x (or Off)
	aKV   // repeatable key=value, set per key
	aJSON // inline JSON or JSON/YAML file
	aList // repeatable
	aNode // node UUID or name, sent as a UUID
)

type attr struct {
	flag, key, help string
	kind            int
	off             string // aOn: the flag that sends false (default "no-<flag>")
	noCreate        bool
	noSet           bool
	noUnset         bool
	req             bool // required on create
}

func (a attr) offFlag() string {
	if a.off != "" {
		return a.off
	}
	return "no-" + a.flag
}

func (a attr) flags(forSet bool) []cli.Flag {
	var f cli.Flag
	switch a.kind {
	case aInt:
		f = cli.Int(a.flag, a.help)
	case aBool:
		f = cli.Str(a.flag, a.help).OneOf("true", "false")
	case aOn:
		return []cli.Flag{cli.Bool(a.flag, a.help), cli.Bool(a.offFlag(), "Opposite of --"+a.flag)}
	case aKV:
		f = cli.KV(a.flag, a.help+" (repeatable)")
	case aList:
		f = cli.List(a.flag, a.help+" (repeatable)")
	case aJSON:
		f = cli.Str(a.flag, a.help+" (JSON, or a JSON/YAML file)")
	default:
		f = cli.Str(a.flag, a.help)
	}
	if a.req && !forSet {
		f = f.Req()
	}
	return []cli.Flag{f}
}

func createFlags(as []attr) []cli.Flag {
	var out []cli.Flag
	for _, a := range as {
		if !a.noCreate {
			out = append(out, a.flags(false)...)
		}
	}
	return out
}

func setFlags(as []attr) []cli.Flag {
	var out []cli.Flag
	for _, a := range as {
		if !a.noSet {
			out = append(out, a.flags(true)...)
		}
	}
	return out
}

func unsetFlags(as []attr) []cli.Flag {
	var out []cli.Flag
	for _, a := range as {
		if a.noUnset || a.noSet {
			continue
		}
		if a.kind == aKV {
			out = append(out, cli.List(a.flag, "Key to remove from "+a.key+" (repeatable)").Meta("<key>"))
		} else {
			out = append(out, cli.Bool(a.flag, "Unset "+a.key))
		}
	}
	return out
}

func onOffExcl(as []attr) [][]string {
	var out [][]string
	for _, a := range as {
		if a.kind == aOn {
			out = append(out, []string{a.flag, a.offFlag()})
		}
	}
	return out
}

// value returns the flag's value for a non-KV attribute; ok is false when unset.
func (a attr) value(c *cli.Ctx) (v any, ok bool, err error) {
	switch a.kind {
	case aOn:
		if c.Bool(a.flag) {
			return true, true, nil
		}
		if c.Bool(a.offFlag()) {
			return false, true, nil
		}
		return nil, false, nil
	}
	if !c.Has(a.flag) {
		return nil, false, nil
	}
	switch a.kind {
	case aInt:
		return c.Int(a.flag), true, nil
	case aBool:
		return c.Str(a.flag) == "true", true, nil
	case aList:
		return c.List(a.flag), true, nil
	case aJSON:
		v, err := jsonArg(c.Str(a.flag))
		return v, true, err
	case aNode:
		v, err := nodeUUID(c, c.Str(a.flag))
		return v, true, err
	}
	return c.Str(a.flag), true, nil
}

func createBody(c *cli.Ctx, as []attr) (M, error) {
	body := M{}
	for _, a := range as {
		if a.noCreate {
			continue
		}
		if a.kind == aKV {
			if c.Has(a.flag) {
				body[a.key] = kvMap(c, a.flag)
			}
			continue
		}
		v, ok, err := a.value(c)
		if err != nil {
			return nil, err
		}
		if ok {
			body[a.key] = v
		}
	}
	return body, nil
}

func setPatch(c *cli.Ctx, as []attr) ([]M, error) {
	ops := []M{}
	for _, a := range as {
		if a.noSet {
			continue
		}
		if a.kind == aKV {
			for _, kv := range c.List(a.flag) {
				k, v, _ := strings.Cut(kv, "=")
				ops = append(ops, M{"op": "add", "path": pointer(a.key, k), "value": scalar(v)})
			}
			continue
		}
		v, ok, err := a.value(c)
		if err != nil {
			return nil, err
		}
		if ok {
			ops = append(ops, M{"op": "add", "path": pointer(a.key), "value": v})
		}
	}
	return ops, nil
}

func unsetPatch(c *cli.Ctx, as []attr) []M {
	ops := []M{}
	for _, a := range as {
		if a.noUnset || a.noSet {
			continue
		}
		if a.kind == aKV {
			for _, k := range c.List(a.flag) {
				ops = append(ops, M{"op": "remove", "path": pointer(a.key, k)})
			}
		} else if c.Bool(a.flag) {
			ops = append(ops, M{"op": "remove", "path": pointer(a.key)})
		}
	}
	return ops
}

// ---- generic commands ----

func notFound(err error, r res, ref string) error {
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: r.name, Ref: ref}
	}
	return err
}

func get(c *cli.Ctx, r res, ref string, q url.Values) (M, error) {
	o, err := c.Get(svc, r.item(ref), q)
	return o, notFound(err, r, ref)
}

func fieldsQuery(c *cli.Ctx) url.Values {
	if f := c.List("fields"); len(f) > 0 {
		return url.Values{"fields": {strings.Join(f, ",")}}
	}
	return nil
}

var fieldsFlag = cli.List("fields", "Only fetch these fields (repeatable)").Meta("<field>")

func showCmd(r res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := get(c, r, c.Arg(arg), fieldsQuery(c))
		if err != nil {
			return err
		}
		return c.PrintObj(clean(o))
	}
}

// clean drops the links that ironic adds to every object.
func clean(o M) M {
	for k := range o {
		if k == "links" || strings.HasSuffix(k, "_links") {
			delete(o, k)
		}
	}
	return o
}

func createCmd(r res, as []attr, extra func(c *cli.Ctx, body M) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		body, err := createBody(c, as)
		if err != nil {
			return err
		}
		if extra != nil {
			if err := extra(c, body); err != nil {
				return err
			}
		}
		o, err := c.Post(svc, r.path, body)
		if err != nil {
			return err
		}
		return c.PrintObj(clean(o))
	}
}

func patch(c *cli.Ctx, r res, ref string, ops []M) error {
	if len(ops) == 0 {
		return nil
	}
	_, err := c.Patch(svc, r.item(ref), ops)
	return notFound(err, r, ref)
}

func setCmd(r res, arg string, as []attr) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		ops, err := setPatch(c, as)
		if err != nil {
			return err
		}
		return patch(c, r, c.Arg(arg), ops)
	}
}

func unsetCmd(r res, arg string, as []attr) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return patch(c, r, c.Arg(arg), unsetPatch(c, as))
	}
}

func deleteCmd(r res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(arg), r.name, func(ref string) error {
			return notFound(c.Delete(svc, r.item(ref)), r, ref)
		})
	}
}

// crud returns the create/list/show/set/unset/delete commands of a resource.
type crud struct {
	r        res
	prefix   string // command prefix, e.g. "baremetal port"
	arg      string
	attrs    []attr
	create   func(c *cli.Ctx, body M) error
	cArgs    []cli.Arg
	list     cli.Cmd
	noUnset  bool
	uuidOnly bool
}

func (x crud) cmds() []cli.Cmd {
	what, ref := x.r.name, "UUID or name"
	if x.uuidOnly {
		ref = "UUID"
	}
	one := []cli.Arg{cli.Pos(x.arg, "The "+what+" ("+ref+")")}
	out := []cli.Cmd{
		{Name: x.prefix + " create", Help: "Create a new " + what, Out: cli.OutShow, Args: x.cArgs,
			Flags: createFlags(x.attrs), Excl: onOffExcl(x.attrs), Run: createCmd(x.r, x.attrs, x.create)},
		{Name: x.prefix + " delete", Help: "Delete " + what + "s",
			Args: []cli.Arg{cli.PosMany(x.arg, what+"s to delete ("+ref+")")}, Run: deleteCmd(x.r, x.arg)},
		{Name: x.prefix + " show", Help: "Show " + what + " details", Out: cli.OutShow, Args: one,
			Flags: []cli.Flag{fieldsFlag}, Run: showCmd(x.r, x.arg)},
		{Name: x.prefix + " set", Help: "Set " + what + " properties", Args: one,
			Flags: setFlags(x.attrs), Excl: onOffExcl(x.attrs), Run: setCmd(x.r, x.arg, x.attrs)},
	}
	if !x.noUnset {
		out = append(out, cli.Cmd{Name: x.prefix + " unset", Help: "Unset " + what + " properties", Args: one,
			Flags: unsetFlags(x.attrs), Run: unsetCmd(x.r, x.arg, x.attrs)})
	}
	x.list.Name = x.prefix + " list"
	x.list.Help = "List " + what + "s"
	x.list.Out = cli.OutList
	return append(out, x.list)
}

// ---- listing ----

var pageFlags = []cli.Flag{
	cli.Int("limit", "Maximum number of items to return (only one page is fetched)"),
	cli.Str("marker", "UUID of the last item of the previous page"),
	cli.Str("sort", "Sort by this key, optionally followed by :asc or :desc").Meta("<key>[:<direction>]"),
}

var longFlag = cli.Bool("long", "Show detailed information")

// nodeUUID resolves a node name; a UUID needs no call.
func nodeUUID(c *cli.Ctx, ref string) (string, error) {
	if cli.IsID(ref) {
		return ref, nil
	}
	o, err := get(c, resNode, ref, url.Values{"fields": {"uuid"}})
	if err != nil {
		return "", err
	}
	return cli.S(o["uuid"]), nil
}

// list fetches a collection; short listings only ask for the shown fields.
func list(c *cli.Ctx, path, key string, q url.Values, short, long []cli.Col) error {
	return listing(c, path, key, q, short, long, true)
}

func listing(c *cli.Ctx, path, key string, q url.Values, short, long []cli.Col, fields bool) error {
	if q == nil {
		q = url.Values{}
	}
	shown := short
	if c.Bool("long") {
		shown = long
		q.Set("detail", "True")
	} else if fields {
		fs := make([]string, len(short))
		for i, col := range short {
			fs[i] = strings.SplitN(col.Key, ".", 2)[0]
		}
		q.Set("fields", strings.Join(fs, ","))
	}
	if c.Has("limit") {
		q.Set("limit", fmt.Sprint(c.Int("limit")))
	}
	if v := c.Str("marker"); v != "" {
		q.Set("marker", v)
	}
	if v := c.Str("sort"); v != "" {
		k, dir, _ := strings.Cut(v, ":")
		q.Set("sort_key", k)
		if dir != "" {
			q.Set("sort_dir", dir)
		}
	}
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	items, err := get(svc, path, key, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, shown)
}

func queryStr(c *cli.Ctx, q url.Values, flag, key string) {
	if v := c.Str(flag); v != "" {
		q.Set(key, v)
	}
}

func queryOnOff(c *cli.Ctx, q url.Values, on, off, key string) {
	if c.Bool(on) {
		q.Set(key, "True")
	} else if c.Bool(off) {
		q.Set(key, "False")
	}
}

// ---- waiting ----

func progress(c *cli.Ctx, what, id, st string) {
	if c.StderrTTY() {
		fmt.Fprintf(c.Stderr(), "\r\x1b[K%s %s: %s", what, id, st)
	}
}

func endProgress(c *cli.Ctx) {
	if c.StderrTTY() {
		fmt.Fprintln(c.Stderr())
	}
}

// waitProvision polls a node until it reaches state with no target state.
func waitProvision(c *cli.Ctx, ref, state string) error {
	defer endProgress(c)
	q := url.Values{"fields": {"provision_state,target_provision_state,last_error"}}
	for {
		o, err := get(c, resNode, ref, q)
		if err != nil {
			return err
		}
		st := cli.S(o["provision_state"])
		progress(c, "node", ref, st)
		if st == state && o["target_provision_state"] == nil {
			return nil
		}
		if strings.HasSuffix(st, "failed") || st == "error" {
			return fmt.Errorf("node %s is in %q state: %s", ref, st, cli.S(o["last_error"]))
		}
		time.Sleep(pollEvery)
	}
}

// waitPower polls a node until its power transition is over.
func waitPower(c *cli.Ctx, ref string) error {
	defer endProgress(c)
	q := url.Values{"fields": {"power_state,target_power_state,last_error"}}
	for {
		o, err := get(c, resNode, ref, q)
		if err != nil {
			return err
		}
		progress(c, "node", ref, cli.S(o["power_state"]))
		if o["target_power_state"] == nil {
			if e := cli.S(o["last_error"]); e != "" && cli.S(o["power_state"]) == "error" {
				return fmt.Errorf("node %s: %s", ref, e)
			}
			return nil
		}
		time.Sleep(pollEvery)
	}
}

func waitAllocation(c *cli.Ctx, ref string) (M, error) {
	defer endProgress(c)
	for {
		o, err := get(c, resAllocation, ref, nil)
		if err != nil {
			return nil, err
		}
		st := cli.S(o["state"])
		progress(c, "allocation", ref, st)
		switch st {
		case "active":
			return o, nil
		case "error":
			return o, fmt.Errorf("allocation %s failed: %s", ref, cli.S(o["last_error"]))
		}
		time.Sleep(pollEvery)
	}
}

// printJSON prints a value as indented JSON.
func printJSON(c *cli.Ctx, v any) error {
	b, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		return err
	}
	fmt.Fprintln(c.Out, string(b))
	return nil
}
