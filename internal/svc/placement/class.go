package placement

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	nameArg := []cli.Arg{cli.Pos("name", "Name of the resource class")}
	traitArg := []cli.Arg{cli.Pos("name", "Name of the trait")}
	nameCols := cli.Cols("name", "name")
	cli.Register("placement",
		cli.Cmd{
			Name: "resource class list", Help: "List resource classes", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/resource_classes", "resource_classes", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, nameCols)
			},
		},
		cli.Cmd{
			Name: "resource class create", Help: "Create a custom resource class (CUSTOM_*)",
			Args: nameArg,
			Run: func(c *cli.Ctx) error {
				_, err := c.Post(svc, "/resource_classes", M{"name": c.Arg("name")})
				return err
			},
		},
		cli.Cmd{
			Name: "resource class set", Help: "Create a custom resource class, or succeed if it already exists",
			Args: nameArg,
			Run: func(c *cli.Ctx) error {
				_, err := c.Put(svc, "/resource_classes/"+esc(c.Arg("name")), nil)
				return err
			},
		},
		cli.Cmd{
			Name: "resource class show", Help: "Show a resource class", Out: cli.OutShow,
			Args: nameArg,
			Run: func(c *cli.Ctx) error {
				o, err := c.Get(svc, "/resource_classes/"+esc(c.Arg("name")), nil)
				if err != nil {
					return err
				}
				return c.PrintPairs("name", o["name"])
			},
		},
		cli.Cmd{
			Name: "resource class delete", Help: "Delete custom resource classes",
			Args: []cli.Arg{cli.PosMany("name", "Name of the resource class")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("name"), "resource class", func(n string) error {
					return c.Delete(svc, "/resource_classes/"+esc(n))
				})
			},
		},
		cli.Cmd{
			Name: "trait list", Help: "List traits", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("name", "Filter: startswith:<prefix> or in:<trait>,<trait>,..."),
				cli.Bool("associated", "Only traits associated with at least one resource provider"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if v := c.Str("name"); v != "" {
					q.Set("name", v)
				}
				if c.Bool("associated") {
					q.Set("associated", "true")
				}
				m, err := c.Get(svc, "/traits", q)
				if err != nil {
					return err
				}
				t, _ := m["traits"].([]any)
				return c.PrintList(names(t), nameCols)
			},
		},
		cli.Cmd{
			Name: "trait show", Help: "Check that a trait exists", Out: cli.OutShow,
			Args: traitArg,
			Run: func(c *cli.Ctx) error {
				if _, err := c.Get(svc, "/traits/"+esc(c.Arg("name")), nil); err != nil {
					return err
				}
				return c.PrintPairs("name", c.Arg("name"))
			},
		},
		cli.Cmd{
			Name: "trait create", Help: "Create a custom trait (CUSTOM_*)",
			Args: traitArg,
			Run: func(c *cli.Ctx) error {
				_, err := c.Put(svc, "/traits/"+esc(c.Arg("name")), nil)
				return err
			},
		},
		cli.Cmd{
			Name: "trait delete", Help: "Delete custom traits",
			Args: []cli.Arg{cli.PosMany("name", "Name of the trait")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("name"), "trait", func(n string) error {
					return c.Delete(svc, "/traits/"+esc(n))
				})
			},
		},
	)
}
