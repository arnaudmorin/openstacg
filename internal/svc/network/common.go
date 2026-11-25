// Package network implements the Networking API v2.0 commands
// (https://docs.openstack.org/api-ref/network/v2/).
package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

type M = cli.M

const svc = "network"

func res(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name}
}

var (
	resNetwork    = res("/networks", "network", "networks", "network")
	resSubnet     = res("/subnets", "subnet", "subnets", "subnet")
	resPort       = res("/ports", "port", "ports", "port")
	resRouter     = res("/routers", "router", "routers", "router")
	resSecGroup   = res("/security-groups", "security_group", "security_groups", "security group")
	resSGRule     = res("/security-group-rules", "security_group_rule", "security_group_rules", "security group rule")
	resFloatingIP = cli.Res{Svc: svc, Path: "/floatingips", Key: "floatingip", ListKey: "floatingips", Name: "floating IP", NameKey: "floating_ip_address"}
	resSegment    = res("/segments", "segment", "segments", "network segment")
	resSubnetPool = res("/subnetpools", "subnetpool", "subnetpools", "subnet pool")
	resAddrScope  = res("/address-scopes", "address_scope", "address_scopes", "address scope")
	resAddrGroup  = res("/address-groups", "address_group", "address_groups", "address group")
	resQoSPolicy  = res("/qos/policies", "policy", "policies", "QoS policy")
)

var projectFlags = []cli.Flag{
	cli.Str("project", "Owner's project (name or ID)"),
	cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
}

func tagSetFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.List("tag", "Tag to add to the "+what),
		cli.Bool("no-tag", "Remove all tags (with --tag: replace them)"),
	}
}

func tagUnsetFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.List("tag", "Tag to remove from the "+what),
		cli.Bool("all-tag", "Remove all tags"),
	}
}

func tagFilterFlags(what string) []cli.Flag {
	return []cli.Flag{
		cli.Str("tags", "List "+what+"s having all these tags (comma-separated)"),
		cli.Str("any-tags", "List "+what+"s having any of these tags (comma-separated)"),
		cli.Str("not-tags", "Exclude "+what+"s having all these tags (comma-separated)"),
		cli.Str("not-any-tags", "Exclude "+what+"s having any of these tags (comma-separated)"),
	}
}

func tagFilters(c *cli.Ctx, q url.Values) {
	for flag, param := range map[string]string{"tags": "tags", "any-tags": "tags-any", "not-tags": "not-tags", "not-any-tags": "not-tags-any"} {
		if v := c.Str(flag); v != "" {
			q.Set(param, v)
		}
	}
}

func applyTags(c *cli.Ctx, path string, o M, unset bool) error {
	cur, _ := o["tags"].([]any)
	have := map[string]bool{}
	for _, t := range cur {
		have[cli.S(t)] = true
	}
	want := map[string]bool{}
	switch {
	case unset && c.Bool("all-tag"):
	case unset:
		for t := range have {
			want[t] = true
		}
		for _, t := range c.List("tag") {
			delete(want, t)
		}
	default:
		if !c.Bool("no-tag") {
			for t := range have {
				want[t] = true
			}
		}
		for _, t := range c.List("tag") {
			want[t] = true
		}
	}
	if len(want) == len(have) {
		same := true
		for t := range want {
			same = same && have[t]
		}
		if same {
			return nil
		}
	}
	tags := make([]string, 0, len(want))
	for t := range want {
		tags = append(tags, t)
	}
	_, err := c.Put(svc, path+"/tags", M{"tags": tags})
	return err
}

func setBool(c *cli.Ctx, attrs M, on, off, key string) {
	if c.Bool(on) {
		attrs[key] = true
	} else if c.Bool(off) {
		attrs[key] = false
	}
}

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

func boolQuery(c *cli.Ctx, q url.Values, on, off, key string) {
	if c.Bool(on) {
		q.Set(key, "true")
	} else if c.Bool(off) {
		q.Set(key, "false")
	}
}

func create(c *cli.Ctx, r cli.Res, attrs M) (M, error) {
	m, err := c.Post(svc, r.Path, M{r.Key: attrs})
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, r.Key), nil
}

func update(c *cli.Ctx, r cli.Res, id string, attrs M) (M, error) {
	m, err := c.Put(svc, r.Path+"/"+id, M{r.Key: attrs})
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, r.Key), nil
}

func show(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.Find(r, c.Arg(arg))
		if err != nil {
			return err
		}
		return c.PrintObj(o)
	}
}

func del(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error { return c.DeleteAll(r, c.Args(arg)) }
}

func join(s ...[]cli.Flag) []cli.Flag {
	var out []cli.Flag
	for _, x := range s {
		out = append(out, x...)
	}
	return out
}
