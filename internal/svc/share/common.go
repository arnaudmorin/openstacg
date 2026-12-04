// Package share implements the Shared File Systems (manila) API commands.
package share

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "shared-file-system"

var pollEvery = 2 * time.Second

func esc(s string) string { return url.PathEscape(s) }

func res(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name, ListPath: path + "/detail"}
}

// plain is a collection without /detail nor name filter.
func plain(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name, NoFilter: true}
}

var (
	resShare         = res("/shares", "share", "shares", "share")
	resSnapshot      = res("/snapshots", "snapshot", "snapshots", "share snapshot")
	resNetwork       = res("/share-networks", "share_network", "share_networks", "share network")
	resSecService    = res("/security-services", "security_service", "security_services", "security service")
	resGroup         = res("/share-groups", "share_group", "share_groups", "share group")
	resGroupSnapshot = res("/share-group-snapshots", "share_group_snapshot", "share_group_snapshots", "share group snapshot")
	resBackup        = res("/share-backups", "share_backup", "share_backups", "share backup")
	resTransfer      = res("/share-transfers", "transfer", "transfers", "share transfer")
	resType          = cli.Res{Svc: svc, Path: "/types", Key: "share_type", ListKey: "share_types", Name: "share type", Query: url.Values{"is_public": {"all"}}, NoFilter: true, AnyID: true}
	resGroupType     = cli.Res{Svc: svc, Path: "/share-group-types", Key: "share_group_type", ListKey: "share_group_types", Name: "share group type", Query: url.Values{"is_public": {"all"}}, NoFilter: true, AnyID: true}
	resQoSType       = cli.Res{Svc: svc, Path: "/qos-types", Key: "qos_type", ListKey: "qos_types", Name: "QoS type", NoFilter: true, AnyID: true}
	resServer        = plain("/share-servers", "share_server", "share_servers", "share server")
	resInstance      = plain("/share_instances", "share_instance", "share_instances", "share instance")
	resSnapInstance  = plain("/snapshot-instances", "snapshot_instance", "snapshot_instances", "share snapshot instance")
	resReplica       = plain("/share-replicas", "share_replica", "share_replicas", "share replica")
	resAccess        = plain("/share-access-rules", "access", "access_list", "share access rule")
	resMessage       = plain("/messages", "message", "messages", "message")
	resLock          = plain("/resource-locks", "resource_lock", "resource_locks", "resource lock")

	resNeutronNet    = cli.Res{Svc: "network", Path: "/networks", Key: "network", ListKey: "networks", Name: "network"}
	resNeutronSubnet = cli.Res{Svc: "network", Path: "/subnets", Key: "subnet", ListKey: "subnets", Name: "subnet"}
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

func clean(o M) M {
	delete(o, "links")
	return o
}

func arg(name, help string) []cli.Arg { return []cli.Arg{cli.Pos(name, help)} }

func many(name, help string) []cli.Arg { return []cli.Arg{cli.PosMany(name, help)} }

// ---- request bodies ----

// field maps a flag to a body key.
type field struct {
	flag, key string
	kind      int
	r         *cli.Res // kRef: resolved to an ID
}

const (
	kStr  = iota
	kInt  // integer
	kBool // true|false value
	kKV   // key=value map
	kRef  // name or ID of r
	kList // repeatable
)

func fields(c *cli.Ctx, fs []field) (M, error) {
	body := M{}
	for _, f := range fs {
		if !c.Has(f.flag) {
			continue
		}
		switch f.kind {
		case kInt:
			body[f.key] = c.Int(f.flag)
		case kBool:
			b, err := cli.ParseBool(c.Str(f.flag))
			if err != nil {
				return nil, fmt.Errorf("--%s: %v", f.flag, err)
			}
			body[f.key] = b
		case kKV:
			body[f.key] = c.KVAny(f.flag)
		case kList:
			body[f.key] = c.List(f.flag)
		case kRef:
			id, err := c.FindID(*f.r, c.Str(f.flag))
			if err != nil {
				return nil, err
			}
			body[f.key] = id
		default:
			body[f.key] = c.Str(f.flag)
		}
	}
	return body, nil
}

var boolFlag = func(name, help string) cli.Flag { return cli.Str(name, help).OneOf("true", "false") }

func wrap(key string, body M) M { return M{key: body} }

// ---- calls ----

func notFound(err error, r cli.Res, ref string) error {
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: r.Name, Ref: ref}
	}
	return err
}

// action posts a manila action ({"<name>": <args>}) on an object.
func action(c *cli.Ctx, r cli.Res, id string, name string, args any) (M, error) {
	m, err := c.Post(svc, r.Path+"/"+esc(id)+"/action", M{name: args})
	return m, notFound(err, r, id)
}

func create(c *cli.Ctx, r cli.Res, body M) (M, error) {
	m, err := c.Post(svc, r.Path, wrap(r.Key, body))
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, r.Key), nil
}

func update(c *cli.Ctx, r cli.Res, id string, body M) error {
	if len(body) == 0 {
		return nil
	}
	_, err := c.Put(svc, r.Path+"/"+esc(id), wrap(r.Key, body))
	return notFound(err, r, id)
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

// deleteCmd deletes objects; --force uses the force_delete action, --wait waits until they are gone.
func deleteCmd(r cli.Res, a string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(a), r.Name, func(ref string) error {
			id, err := c.FindID(r, ref)
			if err != nil {
				return err
			}
			if c.Bool("force") {
				_, err = action(c, r, id, "force_delete", nil)
			} else {
				err = notFound(c.Delete(svc, r.Path+"/"+esc(id)), r, id)
			}
			if err != nil || !c.Bool("wait") {
				return err
			}
			return waitGone(c, r, id)
		})
	}
}

var (
	waitFlag  = cli.Bool("wait", "Wait for the operation to complete")
	forceFlag = cli.Bool("force", "Force the deletion, whatever the state (admin)")
)

// resetCmd sets the status of an object (admin).
func resetStatus(c *cli.Ctx, r cli.Res, id string) error {
	if !c.Has("status") {
		return nil
	}
	_, err := action(c, r, id, "reset_status", M{"status": c.Str("status")})
	return err
}

// ---- metadata ----

var (
	propSetFlag   = cli.KV("property", "Metadata to set (repeatable)")
	propUnsetFlag = cli.List("property", "Metadata key to remove (repeatable)").Meta("<key>")
)

func setMetadata(c *cli.Ctx, path string) error {
	if !c.Has("property") {
		return nil
	}
	_, err := c.Post(svc, path+"/metadata", M{"metadata": c.KVAny("property")})
	return err
}

func unsetMetadata(c *cli.Ctx, path string) error {
	for _, k := range c.List("property") {
		if err := c.Delete(svc, path+"/metadata/"+esc(k)); err != nil {
			return fmt.Errorf("metadata %s: %w", k, err)
		}
	}
	return nil
}

// ---- listing ----

var pageFlags = []cli.Flag{
	cli.Int("limit", "Maximum number of items to return"),
	cli.Int("offset", "Number of items to skip"),
	cli.Str("sort-key", "Sort by this key"),
	cli.Str("sort-dir", "Sort direction").OneOf("asc", "desc"),
}

var (
	longFlag = cli.Bool("long", "Show detailed information")
	allFlag  = cli.Bool("all-projects", "Include all projects (admin)")
)

// query maps flags to query parameters.
type query map[string]string

func (qm query) values(c *cli.Ctx) url.Values {
	q := url.Values{}
	for flag, key := range qm {
		if v := c.Str(flag); v != "" && c.Has(flag) {
			q.Set(key, v)
		}
	}
	for flag, key := range map[string]string{"limit": "limit", "offset": "offset", "sort-key": "sort_key", "sort-dir": "sort_dir"} {
		if c.Has(flag) {
			q.Set(key, c.Str(flag))
		}
	}
	if c.Bool("all-projects") {
		q.Set("all_tenants", "1")
	}
	return q
}

// dictQuery encodes a key=value flag the way manila parses it (a Python dict literal).
func dictQuery(c *cli.Ctx, q url.Values, flag, key string) {
	kv := c.KV(flag)
	if len(kv) == 0 {
		return
	}
	b, _ := json.Marshal(kv)
	q.Set(key, string(b))
}

func refQuery(c *cli.Ctx, q url.Values, flag, key string, r cli.Res) error {
	if !c.Has(flag) {
		return nil
	}
	id, err := c.FindID(r, c.Str(flag))
	q.Set(key, id)
	return err
}

func projectQuery(c *cli.Ctx, q url.Values) error {
	if !c.Has("project") {
		return nil
	}
	id, err := c.ProjectID(c.Str("project"), "")
	q.Set("project_id", id)
	q.Set("all_tenants", "1")
	return err
}

// list fetches a collection; with --limit only one page.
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

// waitStatus polls an object until its key reaches one of ok; error states fail.
func waitStatus(c *cli.Ctx, r cli.Res, id, key string, ok ...string) (M, error) {
	defer endProgress(c)
	for {
		o, err := c.GetRes(r, id)
		if err != nil {
			return nil, notFound(err, r, id)
		}
		st := cli.S(o[key])
		progress(c, r.Name, id, st)
		for _, s := range ok {
			if st == s {
				return o, nil
			}
		}
		if strings.HasPrefix(st, "error") {
			return o, fmt.Errorf("%s %s is in %s state", r.Name, id, st)
		}
		time.Sleep(pollEvery)
	}
}

func waitGone(c *cli.Ctx, r cli.Res, id string) error {
	defer endProgress(c)
	for {
		o, err := c.GetRes(r, id)
		if cloud.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		st := cli.S(o["status"])
		progress(c, r.Name, id, st)
		if st == "error_deleting" || st == "error" {
			return fmt.Errorf("%s %s is in %s state", r.Name, id, st)
		}
		time.Sleep(pollEvery)
	}
}

// createCmd creates an object from fields, optionally waiting for status "available".
func createCmd(r cli.Res, fs []field, extra func(c *cli.Ctx, body M) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		body, err := fields(c, fs)
		if err != nil {
			return err
		}
		if extra != nil {
			if err := extra(c, body); err != nil {
				return err
			}
		}
		o, err := create(c, r, body)
		if err != nil {
			return err
		}
		if c.Bool("wait") {
			if o, err = waitStatus(c, r, cli.S(o["id"]), "status", "available", "active"); err != nil {
				return err
			}
		}
		return c.PrintObj(clean(o))
	}
}

// setCmd updates fields with PUT, then resets the status and metadata when asked.
func setCmd(r cli.Res, a string, fs []field, meta bool) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		id, err := c.FindID(r, c.Arg(a))
		if err != nil {
			return err
		}
		body, err := fields(c, fs)
		if err != nil {
			return err
		}
		if err := update(c, r, id, body); err != nil {
			return err
		}
		if err := resetStatus(c, r, id); err != nil {
			return err
		}
		if meta {
			return setMetadata(c, r.Path+"/"+esc(id))
		}
		return nil
	}
}

// unsetCmd clears fields (sent empty) and removes metadata keys.
func unsetCmd(r cli.Res, a string, fs []field, meta bool) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		id, err := c.FindID(r, c.Arg(a))
		if err != nil {
			return err
		}
		body := M{}
		for _, f := range fs {
			if c.Bool(f.flag) {
				body[f.key] = ""
			}
		}
		if err := update(c, r, id, body); err != nil {
			return err
		}
		if meta {
			return unsetMetadata(c, r.Path+"/"+esc(id))
		}
		return nil
	}
}

func unsetFlags(fs []field) []cli.Flag {
	out := make([]cli.Flag, len(fs))
	for i, f := range fs {
		out[i] = cli.Bool(f.flag, "Clear the "+strings.TrimPrefix(f.key, "display_"))
	}
	return out
}

var nameDesc = []field{{flag: "name", key: "display_name"}, {flag: "description", key: "display_description"}}

func nameDescFlags(what string) []cli.Flag {
	return []cli.Flag{cli.Str("name", "Name of the "+what), cli.Str("description", "Description of the "+what)}
}

func statusFlag(what string, states ...string) cli.Flag {
	f := cli.Str("status", "Reset the status of the "+what+" (admin)")
	if len(states) > 0 {
		f = f.OneOf(states...)
	}
	return f
}

// exportLocations lists or shows the export locations under path.
func exportLocationCmds(prefix, what string, args []cli.Arg, path func(c *cli.Ctx) (string, error)) []cli.Cmd {
	return []cli.Cmd{
		{Name: prefix + " export location list", Help: "List the export locations of a " + what, Out: cli.OutList, Args: args,
			Run: func(c *cli.Ctx) error {
				p, err := path(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["export_locations"]), cols("id", "path", "preferred", "is_admin_only"))
			}},
		{Name: prefix + " export location show", Help: "Show an export location of a " + what, Out: cli.OutShow,
			Args: append(append([]cli.Arg{}, args...), cli.Pos("export_location", "ID of the export location")),
			Run: func(c *cli.Ctx) error {
				p, err := path(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p+"/"+esc(c.Arg("export_location")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(cli.Sub(m, "export_location")))
			}},
	}
}

func printJSON(c *cli.Ctx, v any) error {
	b, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		return err
	}
	fmt.Fprintln(c.Out, string(b))
	return nil
}
