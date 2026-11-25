package identity

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	optionFlag := cli.KV("option", "Option to set, as <group>.<option>=<value> (repeatable)").Meta("<group>.<option>=<value>")
	groupFlags := []cli.Flag{
		cli.Str("group", "Configuration group, e.g. identity or ldap"),
		cli.Str("option", "Option of --group"),
	}
	domainArg := []cli.Arg{cli.Pos("domain", "Domain (name or ID)")}

	cli.Register("identity",
		cli.Cmd{
			Name: "domain config create", Help: "Create (or replace) the configuration of a domain", Out: cli.OutShow,
			Args: domainArg, Flags: []cli.Flag{optionFlag.Req()},
			Run: func(c *cli.Ctx) error { return domainConfigWrite(c, true) },
		},
		cli.Cmd{
			Name: "domain config delete", Help: "Delete the configuration of a domain, a group or an option",
			Args: domainArg, Flags: groupFlags,
			Run: func(c *cli.Ctx) error {
				path, err := domainConfigPath(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, path)
			},
		},
		cli.Cmd{
			Name: "domain config set", Help: "Update options of the configuration of a domain", Out: cli.OutShow,
			Args: domainArg, Flags: []cli.Flag{optionFlag.Req()},
			Run: func(c *cli.Ctx) error { return domainConfigWrite(c, false) },
		},
		cli.Cmd{
			Name: "domain config show", Help: "Show the configuration of a domain, or the default one", Out: cli.OutShow,
			Args:  []cli.Arg{cli.PosOpt("domain", "Domain (name or ID)")},
			Flags: append(groupFlags, cli.Bool("default", "Show the default configuration instead of a domain one")),
			Run: func(c *cli.Ctx) error {
				path, err := domainConfigPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, path, nil)
				if err != nil {
					return err
				}
				return printConfig(c, cli.Sub(m, "config"))
			},
		},
	)
}

func domainConfigPath(c *cli.Ctx) (string, error) {
	g, o := c.Str("group"), c.Str("option")
	if o != "" && g == "" {
		return "", cli.Errorf("--option requires --group")
	}
	path := ""
	if g != "" {
		path = "/" + url.PathEscape(g)
		if o != "" {
			path += "/" + url.PathEscape(o)
		}
	}
	if c.Bool("default") {
		if c.Arg("domain") != "" {
			return "", cli.Errorf("--default takes no domain")
		}
		return "/domains/config" + path + "/default", nil
	}
	if c.Arg("domain") == "" {
		return "", cli.Errorf("a domain or --default is required")
	}
	did, err := c.DomainID(c.Arg("domain"))
	if err != nil {
		return "", err
	}
	return "/domains/" + url.PathEscape(did) + "/config" + path, nil
}

// domainConfigWrite PUTs the whole config, or PATCHes the narrowest path
// covering the given options.
func domainConfigWrite(c *cli.Ctx, replace bool) error {
	did, err := c.DomainID(c.Arg("domain"))
	if err != nil {
		return err
	}
	conf := M{}
	var groups []string
	for k, v := range c.KV("option") {
		g, o, ok := strings.Cut(k, ".")
		if !ok || g == "" || o == "" {
			return cli.Errorf("--option %s: expected <group>.<option>=<value>", k)
		}
		if _, ok := conf[g]; !ok {
			conf[g] = M{}
			groups = append(groups, g)
		}
		conf[g].(M)[o] = v
	}
	path := "/domains/" + url.PathEscape(did) + "/config"
	var m M
	switch {
	case replace:
		m, err = c.Put(svc, path, M{"config": conf})
	case len(groups) == 1 && len(conf[groups[0]].(M)) == 1:
		g := conf[groups[0]].(M)
		for o := range g {
			m, err = c.Patch(svc, path+"/"+url.PathEscape(groups[0])+"/"+url.PathEscape(o), M{"config": g})
		}
	case len(groups) == 1:
		m, err = c.Patch(svc, path+"/"+url.PathEscape(groups[0]), M{"config": conf})
	default:
		m, err = c.Patch(svc, path, M{"config": conf})
	}
	if err != nil {
		return err
	}
	return printConfig(c, cli.Sub(m, "config"))
}

// printConfig flattens {group: {option: value}} as group.option pairs; a
// single option or group answer has no group level.
func printConfig(c *cli.Ctx, conf M) error {
	flat := M{}
	for k, v := range conf {
		sub, ok := v.(M)
		if !ok {
			flat[strings.TrimPrefix(c.Str("group")+"."+k, ".")] = v
			continue
		}
		for o, ov := range sub {
			flat[k+"."+o] = ov
		}
	}
	return c.PrintObj(flat)
}
