package image

import (
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var schemas = []string{"image", "images", "member", "members", "task", "tasks"}

func init() {
	cli.Register("image",
		cli.Cmd{
			Name: "image usage show", Help: "Show the image quota usage of the current project", Out: cli.OutList,
			Run: usageShow,
		},
		cli.Cmd{
			Name: "image schema show", Help: "Show a JSON schema of the Image API", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("schema", strings.Join(schemas, ", "))},
			Run: func(c *cli.Ctx) error {
				name := c.Arg("schema")
				if !contains(schemas, name) {
					return cli.Errorf("unknown schema %q, use one of: %s", name, strings.Join(schemas, ", "))
				}
				m, err := c.Get(svc, "/schemas/"+name, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			},
		},
	)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func usageShow(c *cli.Ctx) error {
	m, err := c.Get(svc, "/info/usage", nil)
	if err != nil {
		return err
	}
	u := cli.Sub(m, "usage")
	keys := make([]string, 0, len(u))
	for k := range u {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	items := make([]cli.M, 0, len(keys))
	for _, k := range keys {
		v := cli.Sub(u, k)
		items = append(items, cli.M{"resource": k, "limit": v["limit"], "usage": v["usage"]})
	}
	return c.PrintList(items, cli.Cols("Resource", "resource", "Limit", "limit", "Usage", "usage"))
}
