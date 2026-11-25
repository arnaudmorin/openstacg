package identity

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	epPolicy := func(name, help, method string) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args: []cli.Arg{cli.Pos("policy", "Policy (ID)"), cli.Pos("endpoint", "Endpoint (ID)")},
			Run: func(c *cli.Ctx) error {
				path := policyAssoc(c) + "/endpoints/" + url.PathEscape(c.Arg("endpoint"))
				return assocRun(c, path, method, "endpoint "+c.Arg("endpoint"))
			},
		}
	}
	svcPolicy := func(name, help, method string) cli.Cmd {
		return cli.Cmd{
			Name: name, Help: help,
			Args:  []cli.Arg{cli.Pos("policy", "Policy (ID)"), cli.Pos("service", "Service (type, name or ID)")},
			Flags: []cli.Flag{cli.Str("region", "Restrict the association to the endpoints of this region (ID)")},
			Run: func(c *cli.Ctx) error {
				sid, err := serviceID(c, c.Arg("service"))
				if err != nil {
					return err
				}
				path := policyAssoc(c) + "/services/" + url.PathEscape(sid)
				what := "service " + c.Arg("service")
				if r := c.Str("region"); r != "" {
					path += "/regions/" + url.PathEscape(r)
					what += " in region " + r
				}
				return assocRun(c, path, method, what)
			},
		}
	}

	cli.Register("identity",
		epPolicy("policy add endpoint", "Associate a policy to an endpoint", "PUT"),
		epPolicy("policy remove endpoint", "Dissociate a policy from an endpoint", "DELETE"),
		epPolicy("policy contains endpoint", "Check that a policy is associated to an endpoint (exit 1 if not)", "GET"),
		svcPolicy("policy add service", "Associate a policy to the endpoints of a service", "PUT"),
		svcPolicy("policy remove service", "Dissociate a policy from the endpoints of a service", "DELETE"),
		svcPolicy("policy contains service", "Check that a policy is associated to a service (exit 1 if not)", "GET"),
		cli.Cmd{
			Name: "endpoint policy show", Help: "Show the policy effective for an endpoint", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("endpoint", "Endpoint (ID)")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/endpoints/"+url.PathEscape(c.Arg("endpoint"))+"/OS-ENDPOINT-POLICY/policy", nil)
				if err != nil {
					return err
				}
				return printObj(c, cli.Sub(m, "policy"))
			},
		},
	)
}

func policyAssoc(c *cli.Ctx) string {
	return "/policies/" + url.PathEscape(c.Arg("policy")) + "/OS-ENDPOINT-POLICY"
}

func assocRun(c *cli.Ctx, path, method, what string) error {
	if method == "GET" {
		return check(c, path, method, "policy "+c.Arg("policy")+" associated to "+what, "policy "+c.Arg("policy")+" not associated to "+what)
	}
	return putOrDelete(c, path, method == "PUT")
}
