package identity

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	access := cli.Pos("access-key", "Access key")
	userFlags := []cli.Flag{
		cli.Str("user", "User (name or ID, default: the authenticated user)"),
		cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
	}
	cols := cli.Cols("Access", "access", "Secret", "secret", "Project ID", "tenant_id", "User ID", "user_id")
	cli.Register("identity",
		cli.Cmd{
			Name: "ec2 credentials create", Help: "Create EC2 credentials, also used for S3", Out: cli.OutShow,
			Flags: append([]cli.Flag{
				cli.Str("project", "Project the credentials give access to (name or ID, default: the current one)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
			}, userFlags...),
			Run: func(c *cli.Ctx) error {
				p, err := ec2Path(c, "")
				if err != nil {
					return err
				}
				pid, err := c.ProjectFlag("project")
				if err == nil && pid == "" {
					pid, err = c.CurrentProjectID()
				}
				if err != nil {
					return err
				}
				m, err := c.Post(svc, p, M{"tenant_id": pid})
				if err != nil {
					return err
				}
				return printEC2(c, m)
			},
		},
		cli.Cmd{
			Name: "ec2 credentials list", Help: "List EC2 credentials", Out: cli.OutList, Flags: userFlags,
			Run: func(c *cli.Ctx) error {
				p, err := ec2Path(c, "")
				if err != nil {
					return err
				}
				items, err := c.GetAll(svc, p, "credentials", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "ec2 credentials show", Help: "Show EC2 credentials", Out: cli.OutShow, Args: []cli.Arg{access}, Flags: userFlags,
			Run: func(c *cli.Ctx) error {
				p, err := ec2Path(c, c.Arg("access-key"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return printEC2(c, m)
			},
		},
		cli.Cmd{
			Name: "ec2 credentials delete", Help: "Delete EC2 credentials", Flags: userFlags,
			Args: []cli.Arg{cli.PosMany("access-key", "Access key")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("access-key"), "credentials", func(ref string) error {
					p, err := ec2Path(c, ref)
					if err != nil {
						return err
					}
					if err = c.Delete(svc, p); cloud.IsNotFound(err) {
						return &cli.NotFoundError{What: "credentials", Ref: ref}
					}
					return err
				})
			},
		},
	)
}

func ec2Path(c *cli.Ctx, access string) (string, error) {
	uid, err := userFlag(c)
	if err != nil {
		return "", err
	}
	p := "/users/" + url.PathEscape(uid) + "/credentials/OS-EC2"
	if access != "" {
		p += "/" + url.PathEscape(access)
	}
	return p, nil
}

func printEC2(c *cli.Ctx, m M) error {
	o := cli.Sub(m, "credential")
	return c.PrintPairs("access", o["access"], "secret", o["secret"], "project_id", o["tenant_id"], "user_id", o["user_id"], "trust_id", o["trust_id"])
}
