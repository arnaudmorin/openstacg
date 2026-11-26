package keymanager

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "key-manager"

// kind is a Barbican collection whose items are referenced by href.
type kind struct {
	coll, refKey, name string
	byName             bool // the list API filters on name
}

var (
	kSecret    = kind{"secrets", "secret_ref", "secret", true}
	kContainer = kind{"containers", "container_ref", "container", true}
	kOrder     = kind{"orders", "order_ref", "order", false}
	kCA        = kind{"cas", "ca_ref", "CA", false}
	kStore     = kind{"secret-stores", "secret_store_ref", "secret store", false}
)

// idOf returns the UUID of an href (…/<coll>/<uuid>[/…]) or ref itself.
func idOf(ref, coll string) string {
	if !strings.Contains(ref, "/") {
		return ref
	}
	if _, rest, ok := strings.Cut(ref, "/"+coll+"/"); ok {
		id, _, _ := strings.Cut(rest, "/")
		return id
	}
	ref = strings.TrimRight(ref, "/")
	return ref[strings.LastIndex(ref, "/")+1:]
}

// id resolves an href, a UUID or (for secrets and containers) a name.
func (k kind) id(c *cli.Ctx, ref string) (string, error) {
	switch {
	case ref == "":
		return "", fmt.Errorf("empty %s reference", k.name)
	case strings.Contains(ref, "/"):
		return idOf(ref, k.coll), nil
	case cli.IsID(ref) || !k.byName:
		return ref, nil
	}
	items, err := c.GetAll(svc, "/"+k.coll, k.coll, url.Values{"name": {ref}, "limit": {"100"}})
	if err != nil {
		return "", err
	}
	var ids []string
	for _, it := range items {
		if cli.S(it["name"]) == ref {
			ids = append(ids, idOf(cli.S(it[k.refKey]), k.coll))
		}
	}
	switch len(ids) {
	case 0:
		return "", &cli.NotFoundError{What: k.name, Ref: ref}
	case 1:
		return ids[0], nil
	}
	return "", fmt.Errorf("%d %ss are named %q, use an href or a UUID: %s", len(ids), k.name, ref, strings.Join(ids, ", "))
}

func (k kind) path(c *cli.Ctx, ref string, sub ...string) (string, error) {
	id, err := k.id(c, ref)
	if err != nil {
		return "", err
	}
	p := "/" + k.coll + "/" + url.PathEscape(id)
	for _, s := range sub {
		p += "/" + url.PathEscape(s)
	}
	return p, nil
}

// href returns the full reference that Barbican expects in request bodies.
func (k kind) href(c *cli.Ctx, ref string) (string, error) {
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref, nil
	}
	p, err := k.path(c, ref)
	if err != nil {
		return "", err
	}
	ep, err := c.Endpoint(svc)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(ep, "/") + p, nil
}

func (k kind) show(arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		p, err := k.path(c, c.Arg(arg))
		if err != nil {
			return err
		}
		o, err := c.Get(svc, p, nil)
		if err != nil {
			return notFound(err, k, c.Arg(arg))
		}
		return c.PrintObj(o)
	}
}

func (k kind) del(arg string, q func(*cli.Ctx) url.Values) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(arg), k.name, func(ref string) error {
			p, err := k.path(c, ref)
			if err != nil {
				return err
			}
			var qv url.Values
			if q != nil {
				qv = q(c)
			}
			return notFound(c.DeleteQ(svc, p, qv), k, ref)
		})
	}
}

// showRef fetches and prints the resource a create call returned the href of.
func (k kind) showRef(c *cli.Ctx, o M) error {
	ref := cli.S(o[k.refKey])
	if ref == "" {
		return c.PrintObj(o)
	}
	full, err := c.Get(svc, "/"+k.coll+"/"+url.PathEscape(idOf(ref, k.coll)), nil)
	if err != nil {
		return err
	}
	return c.PrintObj(full)
}

func notFound(err error, k kind, ref string) error {
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: k.name, Ref: ref}
	}
	return err
}

var pageFlags = []cli.Flag{
	cli.Int("limit", "Number of items to list per page (maximum: 100)").Sh("l").Def("10"),
	cli.Int("offset", "Page offset").Sh("o").Def("0"),
}

// page lists one page, like python-barbicanclient (--limit/--offset).
func page(c *cli.Ctx, path, key string, q url.Values) ([]M, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("limit", c.Str("limit"))
	q.Set("offset", c.Str("offset"))
	return c.GetPage(svc, path, key, q)
}

func setQ(c *cli.Ctx, q url.Values, flag, key string) {
	if v := c.Str(flag); v != "" {
		q.Set(key, v)
	}
}

func setStr(c *cli.Ctx, m M, flag, key string) {
	if v := c.Str(flag); v != "" {
		m[key] = v
	}
}

func join(s ...[]cli.Flag) []cli.Flag {
	var out []cli.Flag
	for _, x := range s {
		out = append(out, x...)
	}
	return out
}
