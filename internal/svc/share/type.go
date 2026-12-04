package share

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var typeCols = cols("id", "name", "visibility", "is_default", "required_extra_specs", "optional_extra_specs", "description")

// typed groups the commands shared by share types and share group types.
type typed struct {
	r                  cli.Res
	prefix, specs, arg string // specs: path and body key of the specs
	accessPath         string
	accessKey          string
}

func (t typed) id(c *cli.Ctx) (string, error) { return c.FindID(t.r, c.Arg(t.arg)) }

func (t typed) cmds() []cli.Cmd {
	what := t.r.Name
	one := arg(t.arg, "The "+what+" (name or ID)")
	return []cli.Cmd{
		{Name: t.prefix + " show", Help: "Show " + what + " details", Out: cli.OutShow, Args: one, Run: showCmd(t.r, t.arg)},
		{Name: t.prefix + " delete", Help: "Delete " + what + "s", Args: many(t.arg, what+"s to delete (name or ID)"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(t.r, c.Args(t.arg)) }},
		{Name: t.prefix + " unset", Help: "Unset " + what + " specs", Args: append(one, cli.PosMany("key", "Spec to unset")),
			Run: func(c *cli.Ctx) error {
				id, err := t.id(c)
				if err != nil {
					return err
				}
				return c.Each(c.Args("key"), "spec", func(k string) error {
					return c.Delete(svc, t.r.Path+"/"+esc(id)+"/"+t.specs+"/"+esc(k))
				})
			}},
		{Name: t.prefix + " access create", Help: "Allow projects to use a private " + what,
			Args: append(one, cli.PosMany("project", "Project to allow (name or ID)")),
			Run:  func(c *cli.Ctx) error { return t.access(c, "addProjectAccess") }},
		{Name: t.prefix + " access delete", Help: "Disallow projects to use a private " + what,
			Args: append(one, cli.PosMany("project", "Project to disallow (name or ID)")),
			Run:  func(c *cli.Ctx) error { return t.access(c, "removeProjectAccess") }},
		{Name: t.prefix + " access list", Help: "List the projects allowed to use a private " + what, Out: cli.OutList, Args: one,
			Run: func(c *cli.Ctx) error {
				id, err := t.id(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, t.r.Path+"/"+esc(id)+"/"+t.accessPath, nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m[t.accessKey]), cols("project_id"))
			}},
	}
}

func (t typed) access(c *cli.Ctx, op string) error {
	id, err := t.id(c)
	if err != nil {
		return err
	}
	return c.Each(c.Args("project"), "project", func(ref string) error {
		pid, err := c.ProjectID(ref, "")
		if err != nil {
			return err
		}
		_, err = action(c, t.r, id, op, M{"project": pid})
		return err
	})
}

func (t typed) setSpecs(c *cli.Ctx, id, flag string) error {
	if !c.Has(flag) {
		return nil
	}
	specs := M{}
	for k, v := range c.KV(flag) {
		specs[k] = specValue(v)
	}
	_, err := c.Post(svc, t.r.Path+"/"+esc(id)+"/"+t.specs, M{t.specs: specs})
	return err
}

// specValue sends true/false as booleans, the way manila stores them.
func specValue(v string) any {
	if b, err := cli.ParseBool(v); err == nil && (strings.EqualFold(v, "true") || strings.EqualFold(v, "false")) {
		return b
	}
	return v
}

var (
	shareTypes = typed{r: resType, prefix: "share type", specs: "extra_specs", arg: "share_type",
		accessPath: "share_type_access", accessKey: "share_type_access"}
	groupTypes = typed{r: resGroupType, prefix: "share group type", specs: "group-specs", arg: "share_group_type",
		accessPath: "access", accessKey: "share_group_type_access"}
)

var typeSpecFlags = []struct{ flag, key string }{
	{"snapshot-support", "snapshot_support"},
	{"create-share-from-snapshot-support", "create_share_from_snapshot_support"},
	{"revert-to-snapshot-support", "revert_to_snapshot_support"},
	{"mount-snapshot-support", "mount_snapshot_support"},
}

func init() {
	createFlags := []cli.Flag{cli.Str("description", "Description of the share type"),
		cli.KV("extra-specs", "Extra spec (repeatable)"), boolFlag("public", "Make the share type visible to all projects (default true)")}
	for _, s := range typeSpecFlags {
		createFlags = append(createFlags, boolFlag(s.flag, "Set the "+s.key+" extra spec"))
	}
	cmds := []cli.Cmd{
		{Name: "share type create", Help: "Create a share type", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Name of the share type"), cli.Pos("driver_handles_share_servers", "true or false")},
			Flags: createFlags,
			Run:   typeCreate},
		{Name: "share type list", Help: "List share types", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("all", "Include private share types (admin)"), cli.Bool("default", "Show the default share type only"),
				cli.KV("extra-specs", "Filter by extra spec (repeatable)")},
			Excl: [][]string{{"all", "default"}},
			Run: func(c *cli.Ctx) error {
				if c.Bool("default") {
					m, err := c.Get(svc, "/types/default", nil)
					if err != nil {
						return err
					}
					return c.PrintList([]M{cli.Sub(m, "share_type")}, typeCols)
				}
				q := url.Values{}
				if c.Bool("all") {
					q.Set("is_public", "all")
				}
				dictQuery(c, q, "extra-specs", "extra_specs")
				return list(c, "/types", "share_types", q, typeCols, nil)
			}},
		{Name: "share type set", Help: "Set share type properties", Args: arg("share_type", "The share type (name or ID)"),
			Flags: []cli.Flag{cli.Str("name", "New name of the share type"), cli.Str("description", "New description of the share type"),
				boolFlag("public", "Make the share type visible to all projects"), cli.KV("extra-specs", "Extra spec to set (repeatable)")},
			Run: func(c *cli.Ctx) error {
				id, err := shareTypes.id(c)
				if err != nil {
					return err
				}
				body, err := fields(c, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"},
					{flag: "public", key: "share_type_access:is_public", kind: kBool}})
				if err != nil {
					return err
				}
				if err := update(c, resType, id, body); err != nil {
					return err
				}
				return shareTypes.setSpecs(c, id, "extra-specs")
			}},

		{Name: "share group type create", Help: "Create a share group type", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "Name of the share group type"), cli.PosMany("share_type", "Share types of the group type (name or ID)")},
			Flags: []cli.Flag{cli.KV("group-specs", "Group spec (repeatable)"),
				boolFlag("public", "Make the share group type visible to all projects (default true)")},
			Run: func(c *cli.Ctx) error {
				body := M{"name": c.Arg("name")}
				var ids []string
				for _, ref := range c.Args("share_type") {
					id, err := c.FindID(resType, ref)
					if err != nil {
						return err
					}
					ids = append(ids, id)
				}
				body["share_types"] = ids
				if c.Has("group-specs") {
					specs := M{}
					for k, v := range c.KV("group-specs") {
						specs[k] = specValue(v)
					}
					body["group_specs"] = specs
				}
				if c.Has("public") {
					b, err := cli.ParseBool(c.Str("public"))
					if err != nil {
						return err
					}
					body["is_public"] = b
				}
				o, err := create(c, resGroupType, body)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		{Name: "share group type list", Help: "List share group types", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("all", "Include private share group types (admin)"), cli.Bool("default", "Show the default share group type only")},
			Excl:  [][]string{{"all", "default"}},
			Run: func(c *cli.Ctx) error {
				gcols := cols("id", "name", "share_types", "is_public", "is_default", "group_specs")
				if c.Bool("default") {
					m, err := c.Get(svc, "/share-group-types/default", nil)
					if err != nil {
						return err
					}
					return c.PrintList([]M{cli.Sub(m, "share_group_type")}, gcols)
				}
				q := url.Values{}
				if c.Bool("all") {
					q.Set("is_public", "all")
				}
				return list(c, "/share-group-types", "share_group_types", q, gcols, nil)
			}},
		{Name: "share group type set", Help: "Set share group type specs", Args: arg("share_group_type", "The share group type (name or ID)"),
			Flags: []cli.Flag{cli.KV("group-specs", "Group spec to set (repeatable)").Req()},
			Run: func(c *cli.Ctx) error {
				id, err := groupTypes.id(c)
				if err != nil {
					return err
				}
				specs := M{}
				for k, v := range c.KV("group-specs") {
					specs[k] = specValue(v)
				}
				_, err = c.Post(svc, resGroupType.Path+"/"+esc(id)+"/group-specs", M{"group_specs": specs})
				return err
			}},

		{Name: "share qos type create", Help: "Create a QoS type", Out: cli.OutShow, Args: arg("name", "Name of the QoS type"),
			Flags: []cli.Flag{cli.Str("description", "Description of the QoS type"), cli.KV("spec", "QoS spec (repeatable)")},
			Run: createCmd(resQoSType, []field{{flag: "description", key: "description"}, {flag: "spec", key: "specs", kind: kKV}},
				func(c *cli.Ctx, body M) error { body["name"] = c.Arg("name"); return nil })},
		{Name: "share qos type list", Help: "List QoS types", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, "/qos-types", "qos_types", url.Values{}, cols("id", "name", "description", "specs"), nil)
			}},
		{Name: "share qos type show", Help: "Show QoS type details", Out: cli.OutShow, Args: arg("qos_type", "The QoS type (name or ID)"),
			Run: showCmd(resQoSType, "qos_type")},
		{Name: "share qos type set", Help: "Set QoS type properties", Args: arg("qos_type", "The QoS type (name or ID)"),
			Flags: []cli.Flag{cli.Str("description", "New description of the QoS type"), cli.KV("spec", "QoS spec to set (repeatable)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resQoSType, c.Arg("qos_type"))
				if err != nil {
					return err
				}
				if err := setCmd(resQoSType, "qos_type", []field{{flag: "description", key: "description"}}, false)(c); err != nil {
					return err
				}
				if !c.Has("spec") {
					return nil
				}
				_, err = c.Post(svc, resQoSType.Path+"/"+esc(id)+"/specs", M{"specs": c.KVAny("spec")})
				return err
			}},
		{Name: "share qos type unset", Help: "Unset QoS type specs", Args: []cli.Arg{cli.Pos("qos_type", "The QoS type (name or ID)"), cli.PosMany("key", "Spec to unset")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resQoSType, c.Arg("qos_type"))
				if err != nil {
					return err
				}
				return c.Each(c.Args("key"), "spec", func(k string) error {
					return c.Delete(svc, resQoSType.Path+"/"+esc(id)+"/specs/"+esc(k))
				})
			}},
		{Name: "share qos type delete", Help: "Delete QoS types", Args: many("qos_type", "QoS types to delete (name or ID)"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resQoSType, c.Args("qos_type")) }},
	}
	cmds = append(cmds, shareTypes.cmds()...)
	cmds = append(cmds, groupTypes.cmds()...)
	cli.Register("share", cmds...)
}

func typeCreate(c *cli.Ctx) error {
	dhss, err := cli.ParseBool(c.Arg("driver_handles_share_servers"))
	if err != nil {
		return err
	}
	specs := M{"driver_handles_share_servers": dhss}
	for k, v := range c.KV("extra-specs") {
		specs[k] = specValue(v)
	}
	for _, s := range typeSpecFlags {
		if c.Has(s.flag) {
			specs[s.key] = c.Str(s.flag) == "true"
		}
	}
	body := M{"name": c.Arg("name"), "extra_specs": specs}
	if v := c.Str("description"); v != "" {
		body["description"] = v
	}
	if c.Has("public") {
		body["share_type_access:is_public"] = c.Str("public") == "true"
	}
	o, err := create(c, resType, body)
	if err != nil {
		return err
	}
	return c.PrintObj(clean(o))
}
