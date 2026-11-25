// Package volume implements the Block Storage API v3 commands
// (https://docs.openstack.org/api-ref/block-storage/v3/).
package volume

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "volume"

func res(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name}
}

func detailed(r cli.Res) cli.Res { r.ListPath = r.Path + "/detail"; return r }

func noFilter(r cli.Res) cli.Res { r.NoFilter = true; return r }

var (
	resVolume     = detailed(res("/volumes", "volume", "volumes", "volume"))
	resSnapshot   = detailed(res("/snapshots", "snapshot", "snapshots", "snapshot"))
	resBackup     = detailed(res("/backups", "backup", "backups", "backup"))
	resType       = cli.Res{Svc: svc, Path: "/types", Key: "volume_type", ListKey: "volume_types", Name: "volume type", NoFilter: true, Query: url.Values{"is_public": {"None"}}}
	resQoS        = noFilter(res("/qos-specs", "qos_specs", "qos_specs", "QoS specification"))
	resGroup      = noFilter(res("/groups", "group", "groups", "volume group"))
	resGroupType  = noFilter(res("/group_types", "group_type", "group_types", "volume group type"))
	resGroupSnap  = noFilter(res("/group_snapshots", "group_snapshot", "group_snapshots", "volume group snapshot"))
	resCG         = noFilter(res("/consistencygroups", "consistencygroup", "consistencygroups", "consistency group"))
	resCGSnapshot = noFilter(res("/cgsnapshots", "cgsnapshot", "cgsnapshots", "consistency group snapshot"))
	resServer     = cli.Res{Svc: "compute", Path: "/servers", Key: "server", ListKey: "servers", Name: "server"}
	resImage      = cli.Res{Svc: "image", Path: "/images", ListKey: "images", Name: "image"}
)

// typeID resolves a volume type; cinder's GET /types/{ref} accepts a name.
func typeID(c *cli.Ctx, ref string) (string, error) {
	if cli.IsID(ref) {
		return ref, nil
	}
	t, err := findType(c, ref)
	if err != nil {
		return "", err
	}
	return cli.S(t["id"]), nil
}

func findType(c *cli.Ctx, ref string) (M, error) {
	o, err := c.GetRes(resType, ref)
	if cloud.IsNotFound(err) {
		return c.Find(resType, ref)
	}
	return o, err
}

func transferRes(c *cli.Ctx) cli.Res {
	if c.MVAtLeast(svc, "3.55") {
		return noFilter(res("/volume-transfers", "transfer", "transfers", "volume transfer request"))
	}
	return noFilter(res("/os-volume-transfer", "transfer", "transfers", "volume transfer request"))
}

var projectFlags = []cli.Flag{
	cli.Str("project", "Filter by project (name or ID) (admin only)"),
	cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
}

var pageFlags = []cli.Flag{
	cli.Int("limit", "Maximum number of entries to return"),
	cli.Str("marker", "Start listing after this entry (ID)"),
}

func action(c *cli.Ctx, path, id string, body M) error {
	_, err := c.Post(svc, path+"/"+url.PathEscape(id)+"/action", body)
	return err
}

func setStr(c *cli.Ctx, attrs M, flag, key string) {
	if c.Has(flag) {
		attrs[key] = c.Str(flag)
	}
}

func setBool(c *cli.Ctx, attrs M, on, off, key string) {
	if c.Bool(on) {
		attrs[key] = true
	} else if c.Bool(off) {
		attrs[key] = false
	}
}

func setQuery(c *cli.Ctx, q url.Values, flag, key string) {
	if c.Has(flag) {
		q.Set(key, c.Str(flag))
	}
}

func boolQuery(c *cli.Ctx, q url.Values, on, off, key string) {
	if c.Bool(on) {
		q.Set(key, "true")
	} else if c.Bool(off) {
		q.Set(key, "false")
	}
}

func allProjects(c *cli.Ctx, q url.Values) {
	if c.Bool("all-projects") {
		q.Set("all_tenants", "true")
	}
}

// projectQuery sets project_id (and all_tenants, needed to see other projects).
func projectQuery(c *cli.Ctx, q url.Values) error {
	if !c.Has("project") {
		return nil
	}
	id, err := c.ProjectFlag("project")
	if err != nil {
		return err
	}
	q.Set("project_id", id)
	q.Set("all_tenants", "true")
	return nil
}

func dictQuery(q url.Values, key string, m M) {
	if len(m) > 0 {
		var b strings.Builder
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.Encode(m)
		q.Set(key, strings.TrimSpace(b.String()))
	}
}

func list(c *cli.Ctx, path, key string, q url.Values) ([]M, error) {
	if c.Has("limit") {
		q.Set("limit", c.Str("limit"))
		setQuery(c, q, "marker", "marker")
		return c.GetPage(svc, path, key, q)
	}
	setQuery(c, q, "marker", "marker")
	return c.GetAll(svc, path, key, q)
}

func printObj(c *cli.Ctx, o M) error {
	delete(o, "links")
	return c.PrintObj(o)
}

func printKey(c *cli.Ctx, m M, key string) error { return printObj(c, cli.Sub(m, key)) }

func show(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.Find(r, c.Arg(arg))
		if err != nil {
			return err
		}
		return printObj(c, o)
	}
}

func del(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error { return c.DeleteAll(r, c.Args(arg)) }
}

func needMV(v, what string, run func(*cli.Ctx) error) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		if err := c.RequireMV(svc, v, what); err != nil {
			return err
		}
		return run(c)
	}
}

type steps struct {
	c      *cli.Ctx
	failed int
}

func (s *steps) do(what string, err error) {
	if err != nil {
		s.c.Errorf("%s: %v", what, err)
		s.failed++
	}
}

func (s *steps) err() error {
	if s.failed > 0 {
		return &cli.ExitError{Code: 1, Msg: "one or more operations failed"}
	}
	return nil
}

func waitAvailable(c *cli.Ctx, id string) error {
	for {
		v, err := c.GetRes(resVolume, id)
		if err != nil {
			return err
		}
		switch cli.S(v["status"]) {
		case "available":
			return nil
		case "error":
			return cli.Errorf("volume is in error state")
		}
		time.Sleep(time.Second)
	}
}

func keys(m M) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func join(s ...[]cli.Flag) []cli.Flag {
	var out []cli.Flag
	for _, x := range s {
		out = append(out, x...)
	}
	return out
}
