package loadbalancer

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "load-balancer"

var pollEvery = 3 * time.Second

func res(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name}
}

func netRes(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: "network", Path: path, Key: key, ListKey: plural, Name: name}
}

var (
	resLB            = res("/lbaas/loadbalancers", "loadbalancer", "loadbalancers", "load balancer")
	resListener      = res("/lbaas/listeners", "listener", "listeners", "listener")
	resPool          = res("/lbaas/pools", "pool", "pools", "pool")
	resHM            = res("/lbaas/healthmonitors", "healthmonitor", "healthmonitors", "health monitor")
	resL7Policy      = res("/lbaas/l7policies", "l7policy", "l7policies", "l7policy")
	resFlavor        = res("/lbaas/flavors", "flavor", "flavors", "flavor")
	resFlavorProfile = res("/lbaas/flavorprofiles", "flavorprofile", "flavorprofiles", "flavor profile")
	resAZ            = res("/lbaas/availabilityzones", "availability_zone", "availability_zones", "availability zone")
	resAZProfile     = res("/lbaas/availabilityzoneprofiles", "availability_zone_profile", "availability_zone_profiles", "availability zone profile")
	resAmphora       = res("/octavia/amphorae", "amphora", "amphorae", "amphora")

	resNetwork  = netRes("/networks", "network", "networks", "network")
	resSubnet   = netRes("/subnets", "subnet", "subnets", "subnet")
	resPort     = netRes("/ports", "port", "ports", "port")
	resQoS      = netRes("/qos/policies", "policy", "policies", "QoS policy")
	resSecGroup = netRes("/security-groups", "security_group", "security_groups", "security group")
)

func resMember(poolID string) cli.Res {
	return res("/lbaas/pools/"+url.PathEscape(poolID)+"/members", "member", "members", "member")
}

func resL7Rule(policyID string) cli.Res {
	return res("/lbaas/l7policies/"+url.PathEscape(policyID)+"/rules", "rule", "rules", "l7rule")
}

var waitFlag = cli.Bool("wait", "Wait for action to complete")

func enableFlags(what string) []cli.Flag {
	return []cli.Flag{cli.Bool("enable", "Enable "+what), cli.Bool("disable", "Disable "+what)}
}

var enableExcl = []string{"enable", "disable"}

func tagCreateFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.List("tag", "Tag to be added to the "+what+" (repeatable)"),
		cli.Bool("no-tag", "No tags associated with the "+what),
	}
}

func tagSetFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.List("tag", "Tag to be added to the "+what+" (repeatable)"),
		cli.Bool("no-tag", "Clear tags associated with the "+what+" (with --tag: overwrite them)"),
	}
}

func tagUnsetFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.List("tag", "Tag to be removed from the "+what+" (repeatable)"),
		cli.Bool("all-tag", "Clear all tags associated with the "+what),
	}
}

func tagFilterFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.Str("tags", "List "+what+"s which have all given tags (comma-separated)"),
		cli.Str("any-tags", "List "+what+"s which have any given tag (comma-separated)"),
		cli.Str("not-tags", "Exclude "+what+"s which have all given tags (comma-separated)"),
		cli.Str("not-any-tags", "Exclude "+what+"s which have any given tag (comma-separated)"),
	}
}

func required(fs []cli.Flag, names ...string) []cli.Flag {
	out := make([]cli.Flag, len(fs))
	for i, f := range fs {
		if slices.Contains(names, f.Name) {
			f = f.Req()
		}
		out[i] = f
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

// ---- request bodies ----

func setStr(c *cli.Ctx, attrs M, flag, key string) {
	if c.Has(flag) {
		attrs[key] = c.Str(flag)
	}
}

func setInt(c *cli.Ctx, attrs M, flag, key string) {
	if c.Has(flag) {
		attrs[key] = c.Int(flag)
	}
}

func setList(c *cli.Ctx, attrs M, flag, key string) {
	if c.Has(flag) {
		attrs[key] = c.List(flag)
	}
}

func setOnOff(c *cli.Ctx, attrs M, on, off, key string) {
	if c.Bool(on) {
		attrs[key] = true
	} else if c.Bool(off) {
		attrs[key] = false
	}
}

func setTrue(c *cli.Ctx, attrs M, flag, key string) {
	if c.Bool(flag) {
		attrs[key] = true
	}
}

func isNone(s string) bool {
	switch strings.ToLower(s) {
	case "none", "null", "void":
		return true
	}
	return false
}

// setNullable is setStr where "None" sends null.
func setNullable(c *cli.Ctx, attrs M, flag, key string) {
	if !c.Has(flag) {
		return
	}
	if v := c.Str(flag); !isNone(v) {
		attrs[key] = v
	} else {
		attrs[key] = nil
	}
}

func setRef(c *cli.Ctx, attrs M, flag, key string, r cli.Res) error {
	if !c.Has(flag) {
		return nil
	}
	id, err := c.FindID(r, c.Str(flag))
	attrs[key] = id
	return err
}

func setRefs(c *cli.Ctx, attrs M, flag, key string, r cli.Res) error {
	if !c.Has(flag) {
		return nil
	}
	ids := []string{}
	for _, ref := range c.List(flag) {
		id, err := c.FindID(r, ref)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	attrs[key] = ids
	return nil
}

func setProject(c *cli.Ctx, attrs M) error {
	if !c.Has("project") {
		return nil
	}
	id, err := c.ProjectID(c.Str("project"), "")
	attrs["project_id"] = id
	return err
}

// kvList parses "k1=v1,k2=v2".
func kvList(flag, s string) (M, error) {
	out := M{}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("--%s: expected key=value[,key=value...], got %q", flag, s)
		}
		out[k] = v
	}
	return out, nil
}

func setKVList(c *cli.Ctx, attrs M, flag, key string) error {
	if !c.Has(flag) {
		return nil
	}
	kv, err := kvList(flag, c.Str(flag))
	attrs[key] = kv
	return err
}

func createTags(c *cli.Ctx, attrs M) {
	if t := c.List("tag"); len(t) > 0 && !c.Bool("no-tag") {
		attrs["tags"] = t
	}
}

// updateTags computes the tags of a set/unset; tags live in the object body.
func updateTags(c *cli.Ctx, attrs M, unset bool, current func() (M, error)) error {
	tags := c.List("tag")
	clear := c.Bool("no-tag") || c.Bool("all-tag")
	if clear && (unset || len(tags) == 0) {
		attrs["tags"] = []string{}
		return nil
	}
	if len(tags) == 0 {
		return nil
	}
	if clear {
		attrs["tags"] = tags
		return nil
	}
	o, err := current()
	if err != nil {
		return err
	}
	drop := map[string]bool{}
	for _, t := range tags {
		drop[t] = true
	}
	cur, _ := o["tags"].([]any)
	out := []string{}
	for _, t := range cur {
		if s := cli.S(t); !drop[s] {
			out = append(out, s)
		}
	}
	if !unset {
		out = append(out, tags...)
	}
	attrs["tags"] = out
	return nil
}

// ---- object lookup ----

// target resolves the object a command works on to its collection and ID.
type target func(c *cli.Ctx) (cli.Res, string, error)

func top(r cli.Res, arg string) target {
	return func(c *cli.Ctx) (cli.Res, string, error) {
		id, err := c.FindID(r, c.Arg(arg))
		return r, id, err
	}
}

func memberTarget(c *cli.Ctx) (cli.Res, string, error) {
	pid, err := c.FindID(resPool, c.Arg("pool"))
	if err != nil {
		return cli.Res{}, "", err
	}
	r := resMember(pid)
	id, err := c.FindID(r, c.Arg("member"))
	return r, id, err
}

// l7rules have no name: the ID is used as is.
func ruleTarget(c *cli.Ctx) (cli.Res, string, error) {
	pid, err := c.FindID(resL7Policy, c.Arg("l7policy"))
	return resL7Rule(pid), c.Arg("l7rule"), err
}

// ---- generic commands ----

func showCmd(t target) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		r, id, err := t(c)
		if err != nil {
			return err
		}
		o, err := c.GetRes(r, id)
		if cloud.IsNotFound(err) {
			return &cli.NotFoundError{What: r.Name, Ref: id}
		}
		if err != nil {
			return err
		}
		return c.PrintObj(o)
	}
}

func findShow(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.Find(r, c.Arg(arg))
		if err != nil {
			return err
		}
		return c.PrintObj(o)
	}
}

// create posts attrs; with --wait it waits for the parent load balancer
// (given by lb) to be ACTIVE again and shows the refreshed object.
func create(c *cli.Ctx, r cli.Res, attrs M, lb func(o M) (string, error)) error {
	m, err := c.Post(svc, r.Path, M{r.Key: attrs})
	if err != nil {
		return err
	}
	o := cli.Sub(m, r.Key)
	if c.Bool("wait") {
		id := cli.S(o["id"])
		lbID, err := lb(o)
		if err != nil {
			return err
		}
		if _, err := waitActive(c, resLB, lbID); err != nil {
			return err
		}
		if o, err = c.GetRes(r, id); err != nil {
			return err
		}
	}
	return c.PrintObj(o)
}

func firstLB(o M) (string, error) {
	lbs := cli.Maps(o["loadbalancers"])
	if len(lbs) == 0 {
		return "", fmt.Errorf("%s has no load balancer", cli.S(o["id"]))
	}
	return cli.S(lbs[0]["id"]), nil
}

func lbOf(c *cli.Ctx, r cli.Res, id string) (string, error) {
	o, err := c.GetRes(r, id)
	if err != nil {
		return "", err
	}
	return firstLB(o)
}

// update sends attrs (plus tag changes) and waits with --wait.
func update(c *cli.Ctx, t target, attrs M, unset bool) error {
	r, id, err := t(c)
	if err != nil {
		return err
	}
	if err := updateTags(c, attrs, unset, func() (M, error) { return c.GetRes(r, id) }); err != nil {
		return err
	}
	if len(attrs) == 0 {
		return nil
	}
	if _, err := c.Put(svc, r.Path+"/"+url.PathEscape(id), M{r.Key: attrs}); err != nil {
		return err
	}
	if c.Bool("wait") {
		_, err = waitActive(c, r, id)
	}
	return err
}

func setCmd(t target, attrs func(*cli.Ctx) (M, error)) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		a, err := attrs(c)
		if err != nil {
			return err
		}
		return update(c, t, a, false)
	}
}

// unsetField maps an unset flag to the attribute it resets.
type unsetField struct{ flag, key, help string }

func unsetFlags(fs []unsetField) []cli.Flag {
	out := make([]cli.Flag, len(fs))
	for i, f := range fs {
		out[i] = cli.Bool(f.flag, f.help)
	}
	return out
}

func unsetCmd(t target, fs []unsetField) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		attrs := M{}
		for _, f := range fs {
			if c.Bool(f.flag) {
				attrs[f.key] = nil
			}
		}
		return update(c, t, attrs, true)
	}
}

func deleteCmd(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(arg), r.Name, func(ref string) error {
			id, err := c.FindID(r, ref)
			if err != nil {
				return err
			}
			return del(c, r, id, nil)
		})
	}
}

func del(c *cli.Ctx, r cli.Res, id string, q url.Values) error {
	err := c.DeleteQ(svc, r.Path+"/"+url.PathEscape(id), q)
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: r.Name, Ref: id}
	}
	if err != nil || !c.Bool("wait") {
		return err
	}
	return waitGone(c, r, id)
}

// list sends filters server-side and asks only for the shown fields.
func list(c *cli.Ctx, path, key string, q url.Values, cols []cli.Col) error {
	if q == nil {
		q = url.Values{}
	}
	for flag, param := range map[string]string{"tags": "tags", "any-tags": "tags-any", "not-tags": "not-tags", "not-any-tags": "not-tags-any"} {
		if v := c.Str(flag); v != "" {
			q.Set(param, v)
		}
	}
	for _, col := range cols {
		q.Add("fields", col.Key)
	}
	items, err := c.GetAll(svc, path, key, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func queryStr(c *cli.Ctx, q url.Values, flag, key string) {
	if v := c.Str(flag); v != "" {
		q.Set(key, v)
	}
}

func queryOnOff(c *cli.Ctx, q url.Values, on, off, key string) {
	if c.Bool(on) {
		q.Set(key, "true")
	} else if c.Bool(off) {
		q.Set(key, "false")
	}
}

func queryRef(c *cli.Ctx, q url.Values, flag, key string, r cli.Res) error {
	if !c.Has(flag) {
		return nil
	}
	id, err := c.FindID(r, c.Str(flag))
	q.Set(key, id)
	return err
}

func queryProject(c *cli.Ctx, q url.Values) error {
	if !c.Has("project") {
		return nil
	}
	id, err := c.ProjectID(c.Str("project"), "")
	q.Set("project_id", id)
	return err
}

// ---- waiting ----

func progress(c *cli.Ctx, r cli.Res, id, st string) {
	if c.StderrTTY() {
		fmt.Fprintf(c.Stderr(), "\r\x1b[K%s %s: %s", r.Name, id, st)
	}
}

func endProgress(c *cli.Ctx) {
	if c.StderrTTY() {
		fmt.Fprintln(c.Stderr())
	}
}

// waitActive polls the object until its provisioning status is ACTIVE.
func waitActive(c *cli.Ctx, r cli.Res, id string) (M, error) {
	defer endProgress(c)
	for {
		o, err := c.GetRes(r, id)
		if err != nil {
			return nil, err
		}
		st := cli.S(o["provisioning_status"])
		progress(c, r, id, st)
		switch st {
		case "ACTIVE":
			return o, nil
		case "ERROR":
			return o, fmt.Errorf("%s %s is in ERROR state", r.Name, id)
		}
		time.Sleep(pollEvery)
	}
}

// waitGone polls the object until it is gone (DELETED for amphorae).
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
		st := cli.S(o["provisioning_status"])
		if st == "" {
			st = cli.S(o["status"])
		}
		progress(c, r, id, st)
		switch st {
		case "DELETED":
			return nil
		case "ERROR":
			return fmt.Errorf("%s %s is in ERROR state", r.Name, id)
		}
		time.Sleep(pollEvery)
	}
}

func cols(keys ...string) []cli.Col {
	out := make([]cli.Col, len(keys))
	for i, k := range keys {
		out[i] = cli.Col{Title: k, Key: k}
	}
	return out
}

var statsRows = []string{"active_connections", "bytes_in", "bytes_out", "request_errors", "total_connections"}

func printStats(c *cli.Ctx, st M) error {
	kv := make([]any, 0, 2*len(statsRows))
	for _, k := range statsRows {
		kv = append(kv, k, st[k])
	}
	return c.PrintPairs(kv...)
}
