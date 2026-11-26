package keymanager

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var containerCols = []cli.Col{
	{Title: "Container href", Key: "container_ref"}, {Title: "Name", Key: "name"}, {Title: "Created", Key: "created"},
	{Title: "Status", Key: "status"}, {Title: "Type", Key: "type"},
	{Title: "Secrets", Key: "secret_refs", Fmt: pairs("name", "secret_ref")},
	{Title: "Consumers", Key: "consumers", Fmt: pairs("name", "URL")},
}

// pairs renders a list of objects as "name=value" lines.
func pairs(k, v string) func(any, M) any {
	return func(x any, _ M) any {
		var out []string
		for _, o := range cli.Maps(x) {
			if n := cli.S(o[k]); n != "" {
				out = append(out, n+"="+cli.S(o[v]))
			} else {
				out = append(out, cli.S(o[v]))
			}
		}
		return strings.Join(out, "\n")
	}
}

func init() {
	uri := cli.Pos("URI", "Container href, UUID or name")
	cli.Register("key-manager",
		cli.Cmd{
			Name: "secret container list", Help: "List containers", Out: cli.OutList,
			Flags: join(pageFlags, []cli.Flag{
				cli.Str("name", "Filter by container name").Sh("n"),
				cli.Str("type", "Filter by container type").Sh("t").OneOf("generic", "rsa", "certificate"),
			}),
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQ(c, q, "name", "name")
				setQ(c, q, "type", "type")
				items, err := page(c, "/containers", "containers", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, containerCols)
			},
		},
		cli.Cmd{Name: "secret container get", Help: "Retrieve a container", Out: cli.OutShow, Args: []cli.Arg{uri}, Run: kContainer.show("URI")},
		cli.Cmd{Name: "secret container delete", Help: "Delete containers", Args: []cli.Arg{cli.PosMany("URI", "Container href, UUID or name")}, Run: kContainer.del("URI", nil)},
		cli.Cmd{
			Name: "secret container create", Help: "Store a container", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "A human-friendly name").Sh("n"),
				cli.Str("type", "Container type").OneOf("generic", "rsa", "certificate").Def("generic"),
				cli.List("secret", `Secret to store in the container (repeatable), e.g. --secret "private_key=<secret href>"`).Sh("s").Meta("<name>=<secret>").Req(),
			},
			Run: containerCreate,
		},
		cli.Cmd{
			Name: "secret container add secret", Help: "Add a secret to a generic container",
			Args:  []cli.Arg{uri, cli.Pos("secret", "Secret href, UUID or name")},
			Flags: []cli.Flag{cli.Str("name", "Name of the secret within the container").Sh("n")},
			Run:   func(c *cli.Ctx) error { return containerSecret(c, "POST") },
		},
		cli.Cmd{
			Name: "secret container remove secret", Help: "Remove a secret from a generic container",
			Args:  []cli.Arg{uri, cli.Pos("secret", "Secret href, UUID or name")},
			Flags: []cli.Flag{cli.Str("name", "Name of the secret within the container").Sh("n")},
			Run:   func(c *cli.Ctx) error { return containerSecret(c, "DELETE") },
		},
		cli.Cmd{
			Name: "secret container consumer create", Help: "Create a consumer for a container",
			Args: []cli.Arg{uri}, Flags: containerConsumerFlags,
			Run: func(c *cli.Ctx) error { return containerConsumer(c, "POST") },
		},
		cli.Cmd{
			Name: "secret container consumer delete", Help: "Delete a consumer from a container",
			Args: []cli.Arg{uri}, Flags: containerConsumerFlags,
			Run: func(c *cli.Ctx) error { return containerConsumer(c, "DELETE") },
		},
		cli.Cmd{
			Name: "secret container consumer list", Help: "List the consumers of a container", Out: cli.OutList,
			Args: []cli.Arg{uri}, Flags: pageFlags,
			Run: func(c *cli.Ctx) error {
				p, err := kContainer.path(c, c.Arg("URI"), "consumers")
				if err != nil {
					return err
				}
				items, err := page(c, p, "consumers", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Name", "name", "URL", "URL", "Status", "status", "Created", "created", "Updated", "updated"))
			},
		},
	)
}

var containerConsumerFlags = []cli.Flag{
	cli.Str("name", "Name of the consumer").Sh("n").Req(),
	cli.Str("url", "URL of the user or service using the container").Sh("u").Req(),
}

func containerCreate(c *cli.Ctx) error {
	var refs []M
	for _, s := range c.List("secret") {
		name, ref, ok := strings.Cut(s, "=")
		if !ok || name == "" || ref == "" {
			return fmt.Errorf("invalid --secret %q, expected <name>=<secret>", s)
		}
		href, err := kSecret.href(c, ref)
		if err != nil {
			return err
		}
		refs = append(refs, M{"name": name, "secret_ref": href})
	}
	body := M{"type": c.Str("type"), "secret_refs": refs}
	setStr(c, body, "name", "name")
	o, err := c.Post(svc, "/containers", body)
	if err != nil {
		return err
	}
	return kContainer.showRef(c, o)
}

func containerSecret(c *cli.Ctx, method string) error {
	p, err := kContainer.path(c, c.Arg("URI"), "secrets")
	if err != nil {
		return err
	}
	href, err := kSecret.href(c, c.Arg("secret"))
	if err != nil {
		return err
	}
	body := M{"secret_ref": href}
	setStr(c, body, "name", "name")
	_, err = c.Do(svc, cloud.Req{Method: method, URL: p, Body: body})
	return err
}

func containerConsumer(c *cli.Ctx, method string) error {
	p, err := kContainer.path(c, c.Arg("URI"), "consumers")
	if err != nil {
		return err
	}
	_, err = c.Do(svc, cloud.Req{Method: method, URL: p, Body: M{"name": c.Str("name"), "URL": c.Str("url")}})
	return notFound(err, kContainer, c.Arg("URI"))
}
