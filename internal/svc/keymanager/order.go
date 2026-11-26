package keymanager

import (
	"fmt"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var orderCols = cli.Cols("Order href", "order_ref", "Type", "type", "Container href", "container_ref", "Secret href", "secret_ref",
	"Created", "created", "Status", "status", "Error code", "error_status_code", "Error message", "error_reason")

func init() {
	uri := cli.Pos("URI", "Order href or UUID")
	cli.Register("key-manager",
		cli.Cmd{
			Name: "secret order create", Help: "Create a new order", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("type", "Type of the order to create: key, asymmetric")},
			Flags: []cli.Flag{
				cli.Str("name", "A human-friendly name").Sh("n"),
				cli.Str("algorithm", "Algorithm of the requested key").Sh("a").Def("aes"),
				cli.Int("bit-length", "Bit length of the requested key").Sh("b").Def("256"),
				cli.Str("mode", "Algorithm mode of the requested key (key orders)").Sh("m").Def("cbc"),
				cli.Str("payload-content-type", "Type/format of the secret to be generated").Sh("t").Def("application/octet-stream"),
				cli.Str("expiration", "Expiration time of the secret in ISO 8601 format").Sh("x"),
				cli.Str("pass-phrase", "Passphrase protecting the private key (asymmetric orders)"),
			},
			Run: orderCreate,
		},
		cli.Cmd{Name: "secret order delete", Help: "Delete orders", Args: []cli.Arg{cli.PosMany("URI", "Order href or UUID")}, Run: kOrder.del("URI", nil)},
		cli.Cmd{Name: "secret order get", Help: "Retrieve an order", Out: cli.OutShow, Args: []cli.Arg{uri}, Run: kOrder.show("URI")},
		cli.Cmd{
			Name: "secret order list", Help: "List orders", Out: cli.OutList, Flags: pageFlags,
			Run: func(c *cli.Ctx) error {
				items, err := page(c, "/orders", "orders", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, orderCols)
			},
		},
	)
}

func orderCreate(c *cli.Ctx) error {
	t := c.Arg("type")
	if t != "key" && t != "asymmetric" {
		return &cli.ParseError{Msg: fmt.Sprintf("argument <type>: %q is not one of key, asymmetric", t)}
	}
	meta := M{"algorithm": c.Str("algorithm"), "bit_length": c.Int("bit-length"), "payload_content_type": c.Str("payload-content-type")}
	setStr(c, meta, "name", "name")
	setStr(c, meta, "expiration", "expiration")
	if t == "key" {
		meta["mode"] = c.Str("mode")
	} else {
		setStr(c, meta, "pass-phrase", "pass_phrase")
	}
	o, err := c.Post(svc, "/orders", M{"type": t, "meta": meta})
	if err != nil {
		return err
	}
	return kOrder.showRef(c, o)
}
