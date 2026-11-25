package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	routerArg := cli.Pos("router", "Router the conntrack helper belongs to (name or ID)")
	idArg := cli.Pos("conntrack_helper_id", "Conntrack helper (ID)")
	flags := []cli.Flag{
		cli.Str("helper", "Netfilter conntrack helper module"),
		cli.Str("protocol", "Network protocol of the netfilter conntrack target rule"),
		cli.Int("port", "Network port of the netfilter conntrack target rule"),
	}

	cli.Register("network",
		cli.Cmd{
			Name: "network l3 conntrack helper create", Help: "Create an L3 conntrack helper", Out: cli.OutShow,
			Args: []cli.Arg{routerArg}, Flags: m3Req(flags, "helper", "protocol", "port"),
			Run: func(c *cli.Ctx) error {
				path, rid, err := ctPath(c)
				if err != nil {
					return err
				}
				m, err := c.Post(svc, path, M{"conntrack_helper": ctAttrs(c)})
				if err != nil {
					return err
				}
				return c.PrintObj(ctObj(m, rid))
			},
		},
		cli.Cmd{
			Name: "network l3 conntrack helper delete", Help: "Delete L3 conntrack helpers",
			Args: []cli.Arg{routerArg, cli.PosMany("conntrack_helper_id", "Conntrack helper (ID)")},
			Run: func(c *cli.Ctx) error {
				path, _, err := ctPath(c)
				if err != nil {
					return err
				}
				return c.Each(c.Args("conntrack_helper_id"), "L3 conntrack helper", func(id string) error {
					return c.Delete(svc, path+"/"+url.PathEscape(id))
				})
			},
		},
		cli.Cmd{
			Name: "network l3 conntrack helper list", Help: "List L3 conntrack helpers", Out: cli.OutList,
			Args: []cli.Arg{routerArg}, Flags: flags,
			Run: func(c *cli.Ctx) error {
				path, rid, err := ctPath(c)
				if err != nil {
					return err
				}
				q := url.Values{}
				for _, f := range []string{"helper", "protocol", "port"} {
					if c.Has(f) {
						q.Set(f, c.Str(f))
					}
				}
				items, err := c.GetAll(svc, path, "conntrack_helpers", q)
				if err != nil {
					return err
				}
				for _, it := range items {
					it["router_id"] = rid
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Router ID", "router_id", "Helper", "helper", "Protocol", "protocol", "Port", "port"))
			},
		},
		cli.Cmd{
			Name: "network l3 conntrack helper set", Help: "Set L3 conntrack helper properties",
			Args: []cli.Arg{routerArg, idArg}, Flags: flags,
			Run: func(c *cli.Ctx) error {
				path, _, err := ctPath(c)
				attrs := ctAttrs(c)
				if err != nil || len(attrs) == 0 {
					return err
				}
				_, err = c.Put(svc, path+"/"+url.PathEscape(c.Arg("conntrack_helper_id")), M{"conntrack_helper": attrs})
				return err
			},
		},
		cli.Cmd{
			Name: "network l3 conntrack helper show", Help: "Show L3 conntrack helper details", Out: cli.OutShow,
			Args: []cli.Arg{routerArg, idArg},
			Run: func(c *cli.Ctx) error {
				path, rid, err := ctPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, path+"/"+url.PathEscape(c.Arg("conntrack_helper_id")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(ctObj(m, rid))
			},
		},
	)
}

func ctPath(c *cli.Ctx) (string, string, error) {
	rid, err := c.FindID(resRouter, c.Arg("router"))
	if err != nil {
		return "", "", err
	}
	return "/routers/" + rid + "/conntrack_helpers", rid, nil
}

func ctAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "helper", "helper")
	setStr(c, attrs, "protocol", "protocol")
	setInt(c, attrs, "port", "port")
	return attrs
}

func ctObj(m M, rid string) M {
	o := cli.Sub(m, "conntrack_helper")
	o["router_id"] = rid
	return o
}
