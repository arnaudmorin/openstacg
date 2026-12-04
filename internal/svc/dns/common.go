// Package dns implements the DNS (designate) API commands.
package dns

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "dns"

var pollEvery = 2 * time.Second

func esc(s string) string { return url.PathEscape(s) }

func res(path, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, ListKey: plural, Name: name}
}

var (
	resZone     = res("/zones", "zones", "zone")
	resTLD      = res("/tlds", "tlds", "TLD")
	resTsigkey  = res("/tsigkeys", "tsigkeys", "TSIG key")
	resBlack    = cli.Res{Svc: svc, Path: "/blacklists", ListKey: "blacklists", Name: "blacklist", NameKey: "pattern"}
	resPool     = res("/pools", "pools", "pool")
	resRequest  = res("/zones/tasks/transfer_requests", "transfer_requests", "zone transfer request")
	resAccept   = res("/zones/tasks/transfer_accepts", "transfer_accepts", "zone transfer accept")
	resExport   = res("/zones/tasks/exports", "exports", "zone export")
	resImport   = res("/zones/tasks/imports", "imports", "zone import")
	resStatus   = res("/service_statuses", "service_statuses", "service status")
	resNoFilter = func(r cli.Res) cli.Res { r.NoFilter = true; return r }
)

func resRecordset(zoneID string) cli.Res {
	return res("/zones/"+esc(zoneID)+"/recordsets", "recordsets", "recordset")
}

func resShare(zoneID string) cli.Res {
	return resNoFilter(res("/zones/"+esc(zoneID)+"/shares", "shared_zones", "zone share"))
}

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

func clean(o M) M {
	delete(o, "links")
	return o
}

func arg(name, help string) []cli.Arg  { return []cli.Arg{cli.Pos(name, help)} }
func many(name, help string) []cli.Arg { return []cli.Arg{cli.PosMany(name, help)} }

// ---- headers ----

var projectFlags = []cli.Flag{
	cli.Bool("all-projects", "Show results from all projects (admin)"),
	cli.Str("sudo-project-id", "Act as this project (name or ID, admin)"),
}

var editManagedFlag = cli.Bool("edit-managed", "Allow changing the records managed by designate (admin)")

// withHeaders runs a command with the designate headers its flags ask for.
func withHeaders(run func(*cli.Ctx) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		h := map[string]string{}
		if c.Bool("all-projects") {
			h["X-Auth-All-Projects"] = "true"
		}
		if v := c.Str("sudo-project-id"); v != "" {
			id, err := c.ProjectID(v, "")
			if err != nil {
				return err
			}
			h["X-Auth-Sudo-Project-ID"] = id
		}
		if c.Bool("edit-managed") {
			h["X-Designate-Edit-Managed-Records"] = "true"
		}
		if c.Bool("hard-delete") {
			h["X-Designate-Hard-Delete"] = "true"
		}
		if c.Bool("delete-shares") {
			h["X-Designate-Delete-Shares"] = "true"
		}
		if len(h) > 0 {
			c.SetHeaders(svc, h)
		}
		return run(c)
	}
}

// cmd registers commands, adding the project flags and headers to each.
func register(cmds ...cli.Cmd) {
	for i := range cmds {
		cmds[i].Flags = append(cmds[i].Flags, projectFlags...)
		cmds[i].Run = withHeaders(cmds[i].Run)
	}
	cli.Register("dns", cmds...)
}

// ---- request bodies ----

type field struct {
	flag, key string
	kind      int
}

const (
	kStr  = iota
	kInt  // integer
	kKV   // key=value map
	kList // repeatable
)

func fields(c *cli.Ctx, fs []field) M {
	body := M{}
	for _, f := range fs {
		if !c.Has(f.flag) {
			continue
		}
		switch f.kind {
		case kInt:
			body[f.key] = c.Int(f.flag)
		case kKV:
			body[f.key] = c.KVAny(f.flag)
		case kList:
			body[f.key] = c.List(f.flag)
		default:
			body[f.key] = c.Str(f.flag)
		}
	}
	return body
}

// nulls sets to null the keys whose --no-<flag> was given.
func nulls(c *cli.Ctx, body M, fs []field) {
	for _, f := range fs {
		if c.Bool("no-" + f.flag) {
			body[f.key] = nil
		}
	}
}

func noFlags(fs []field) []cli.Flag {
	out := make([]cli.Flag, len(fs))
	for i, f := range fs {
		out[i] = cli.Bool("no-"+f.flag, "Clear the "+f.key)
	}
	return out
}

func noExcl(fs []field) [][]string {
	out := make([][]string, len(fs))
	for i, f := range fs {
		out[i] = []string{f.flag, "no-" + f.flag}
	}
	return out
}

// ---- generic commands ----

func notFound(err error, r cli.Res, ref string) error {
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: r.Name, Ref: ref}
	}
	return err
}

func showCmd(r cli.Res, a string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.Find(r, c.Arg(a))
		if err != nil {
			return err
		}
		return c.PrintObj(clean(o))
	}
}

func showByID(r cli.Res, a string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.GetRes(r, c.Arg(a))
		if err != nil {
			return notFound(err, r, c.Arg(a))
		}
		return c.PrintObj(clean(o))
	}
}

func deleteCmd(r cli.Res, a string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error { return c.DeleteAll(r, c.Args(a)) }
}

func createCmd(r cli.Res, fs []field, extra func(c *cli.Ctx, body M) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		body := fields(c, fs)
		if extra != nil {
			if err := extra(c, body); err != nil {
				return err
			}
		}
		o, err := c.Post(svc, r.Path, body)
		if err != nil {
			return err
		}
		return c.PrintObj(clean(o))
	}
}

// setCmd PATCHes the given fields; --no-<flag> sends null.
func setCmd(r cli.Res, a string, fs, nullable []field) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		id, err := c.FindID(r, c.Arg(a))
		if err != nil {
			return err
		}
		body := fields(c, fs)
		nulls(c, body, nullable)
		if len(body) == 0 {
			return nil
		}
		o, err := c.Patch(svc, r.Path+"/"+esc(id), body)
		if err != nil {
			return notFound(err, r, id)
		}
		return c.PrintObj(clean(o))
	}
}

// ---- listing ----

var pageFlags = []cli.Flag{
	cli.Int("limit", "Maximum number of items to return (only one page is fetched)"),
	cli.Str("marker", "ID of the last item of the previous page"),
	cli.Str("sort-key", "Sort by this key"),
	cli.Str("sort-dir", "Sort direction").OneOf("asc", "desc"),
}

type query map[string]string

func (qm query) values(c *cli.Ctx) url.Values {
	q := url.Values{}
	for flag, key := range qm {
		if c.Has(flag) {
			q.Set(key, c.Str(flag))
		}
	}
	for flag, key := range map[string]string{"limit": "limit", "marker": "marker", "sort-key": "sort_key", "sort-dir": "sort_dir"} {
		if c.Has(flag) {
			q.Set(key, c.Str(flag))
		}
	}
	return q
}

func list(c *cli.Ctx, path, key string, q url.Values, short, long []cli.Col) error {
	shown := short
	if c.Bool("long") && long != nil {
		shown = long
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

// ---- waiting ----

var waitFlag = cli.Bool("wait", "Wait until the change is active on the DNS servers")

// waitActive polls an object until its status is ACTIVE (or gone when deleting).
func waitActive(c *cli.Ctx, r cli.Res, id string, deleting bool) (M, error) {
	defer func() {
		if c.StderrTTY() {
			fmt.Fprintln(c.Stderr())
		}
	}()
	for {
		o, err := c.GetRes(r, id)
		if deleting && cloud.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		st := cli.S(o["status"])
		if c.StderrTTY() {
			fmt.Fprintf(c.Stderr(), "\r\x1b[K%s %s: %s %s", r.Name, id, cli.S(o["action"]), st)
		}
		switch {
		case st == "ERROR":
			return o, fmt.Errorf("%s %s is in ERROR state", r.Name, id)
		case st == "ACTIVE" && !deleting:
			return o, nil
		case deleting && st == "DELETED":
			return nil, nil
		}
		time.Sleep(pollEvery)
	}
}

// fqdn adds the final dot designate expects on zone and record names.
func fqdn(s string) string {
	if strings.HasSuffix(s, ".") || cli.IsID(s) {
		return s
	}
	return s + "."
}
