package keymanager

import (
	"sort"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	uri := cli.Pos("URI", "Secret href, UUID or name")
	kvArgs := []cli.Arg{uri, cli.Pos("key", "Metadata key (lowercase)"), cli.Pos("value", "Metadata value")}
	cli.Register("key-manager",
		cli.Cmd{
			Name: "secret metadata get", Help: "Show the user metadata of a secret, or one key", Out: cli.OutList,
			Args: []cli.Arg{uri, cli.PosOpt("key", "Only show this key")},
			Run: func(c *cli.Ctx) error {
				sub := []string{"metadata"}
				if k := c.Arg("key"); k != "" {
					sub = append(sub, k)
				}
				p, err := kSecret.path(c, c.Arg("URI"), sub...)
				if err != nil {
					return err
				}
				o, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				if c.Arg("key") != "" {
					return c.PrintList([]M{o}, metaCols)
				}
				return c.PrintList(metaRows(cli.Sub(o, "metadata")), metaCols)
			},
		},
		cli.Cmd{
			Name: "secret metadata set", Help: "Replace all the user metadata of a secret", Out: cli.OutList,
			Args:  []cli.Arg{uri},
			Flags: []cli.Flag{cli.KV("property", "Metadata to set (repeatable); keys not given are removed")},
			Run: func(c *cli.Ctx) error {
				p, err := kSecret.path(c, c.Arg("URI"), "metadata")
				if err != nil {
					return err
				}
				md := c.KVAny("property")
				if md == nil {
					md = M{}
				}
				if _, err := c.Put(svc, p, M{"metadata": md}); err != nil {
					return err
				}
				return c.PrintList(metaRows(md), metaCols)
			},
		},
		cli.Cmd{
			Name: "secret metadata create", Help: "Add a new key to the user metadata of a secret", Out: cli.OutShow,
			Args: kvArgs,
			Run:  func(c *cli.Ctx) error { return metaKV(c, "POST") },
		},
		cli.Cmd{
			Name: "secret metadata update", Help: "Update an existing key of the user metadata of a secret", Out: cli.OutShow,
			Args: kvArgs,
			Run:  func(c *cli.Ctx) error { return metaKV(c, "PUT") },
		},
		cli.Cmd{
			Name: "secret metadata delete", Help: "Delete keys from the user metadata of a secret",
			Args: []cli.Arg{uri, cli.PosMany("key", "Metadata key")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("key"), "metadata key", func(k string) error {
					p, err := kSecret.path(c, c.Arg("URI"), "metadata", k)
					if err != nil {
						return err
					}
					return c.Delete(svc, p)
				})
			},
		},
	)
}

var metaCols = cli.Cols("Key", "key", "Value", "value")

func metaRows(md M) []M {
	rows := make([]M, 0, len(md))
	for k, v := range md {
		rows = append(rows, M{"key": k, "value": v})
	}
	sort.Slice(rows, func(i, j int) bool { return cli.S(rows[i]["key"]) < cli.S(rows[j]["key"]) })
	return rows
}

func metaKV(c *cli.Ctx, method string) error {
	sub := []string{"metadata"}
	if method == "PUT" {
		sub = append(sub, c.Arg("key"))
	}
	p, err := kSecret.path(c, c.Arg("URI"), sub...)
	if err != nil {
		return err
	}
	if method == "POST" {
		p += "/"
	}
	body := M{"key": c.Arg("key"), "value": c.Arg("value")}
	var o M
	if method == "POST" {
		o, err = c.Post(svc, p, body)
	} else {
		o, err = c.Put(svc, p, body)
	}
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}
