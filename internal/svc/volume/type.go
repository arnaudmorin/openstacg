package volume

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	specFlags := func(verb string) []cli.Flag {
		return []cli.Flag{
			cli.KV("property", verb+" a property (repeatable)"),
			cli.Bool("multiattach", verb+" multiattach (alias for --property multiattach='<is> True')"),
			cli.Bool("cacheable", verb+" caching (alias for --property cacheable='<is> True')"),
			cli.Bool("replicated", verb+" replication (alias for --property replication_enabled='<is> True')"),
			cli.List("availability-zone", verb+" an availability zone (alias for --property RESKEY:availability_zones=<az>) (repeatable)"),
		}
	}
	encFlags := []cli.Flag{
		cli.Str("encryption-provider", "Encryption provider format (e.g. luks or plain)"),
		cli.Str("encryption-cipher", "Encryption algorithm or mode (e.g. aes-xts-plain64)"),
		cli.Int("encryption-key-size", "Encryption key size (e.g. 128 or 256)"),
		cli.Str("encryption-control-location", "Where encryption is performed (default: front-end)").OneOf("front-end", "back-end"),
	}
	typeProject := []cli.Flag{
		cli.Str("project", "Project allowed to access the private type (name or ID)"),
		cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
	}
	public := []cli.Flag{cli.Bool("public", "Type is accessible to all projects"), cli.Bool("private", "Type is not accessible to all projects")}

	cli.Register("volume",
		cli.Cmd{
			Name: "volume type create", Help: "Create a volume type", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Volume type name")},
			Flags: join([]cli.Flag{cli.Str("description", "Volume type description")}, public, specFlags("Set"), typeProject, encFlags),
			Excl:  [][]string{{"public", "private"}},
			Run:   typeCreate,
		},
		cli.Cmd{
			Name: "volume type delete", Help: "Delete volume types",
			Args: []cli.Arg{cli.PosMany("volume-type", "Volume type (name or ID)")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("volume-type"), "volume type", func(ref string) error {
					id, err := typeID(c, ref)
					if err != nil {
						return err
					}
					return c.Delete(svc, "/types/"+id)
				})
			},
		},
		cli.Cmd{
			Name: "volume type list", Help: "List volume types", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.Bool("default", "List the default volume type"),
				cli.Bool("public", "List only public types"),
				cli.Bool("private", "List only private types (admin only)"),
				cli.Bool("encryption-type", "Show the encryption of each type (admin only)"),
			}, specFlags("Filter by")),
			Excl: [][]string{{"default", "public", "private"}},
			Run:  typeList,
		},
		cli.Cmd{
			Name: "volume type set", Help: "Set volume type properties",
			Args: []cli.Arg{cli.Pos("volume-type", "Volume type (name or ID)")},
			Flags: join([]cli.Flag{cli.Str("name", "New name"), cli.Str("description", "New description")},
				specFlags("Set"), public, typeProject, encFlags),
			Excl: [][]string{{"public", "private"}},
			Run:  typeSet,
		},
		cli.Cmd{
			Name: "volume type show", Help: "Show volume type details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("volume-type", "Volume type (name or ID)")},
			Flags: []cli.Flag{cli.Bool("encryption-type", "Show the encryption of the type (admin only)")},
			Run:   typeShow,
		},
		cli.Cmd{
			Name: "volume type unset", Help: "Unset volume type properties",
			Args: []cli.Arg{cli.Pos("volume-type", "Volume type (name or ID)")},
			Flags: []cli.Flag{
				cli.List("property", "Property to remove (repeatable)"),
				cli.Str("project", "Remove the access of this project (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Bool("encryption-type", "Remove the encryption of the type"),
			},
			Run: typeUnset,
		},

		cli.Cmd{
			Name: "volume qos associate", Help: "Associate a QoS specification to a volume type",
			Args: []cli.Arg{cli.Pos("qos-spec", "QoS specification (name or ID)"), cli.Pos("volume-type", "Volume type (name or ID)")},
			Run: func(c *cli.Ctx) error {
				return qosTypeCall(c, c.Arg("volume-type"), "associate")
			},
		},
		cli.Cmd{
			Name: "volume qos create", Help: "Create a QoS specification", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "QoS specification name")},
			Flags: []cli.Flag{
				cli.Str("consumer", "Consumer of the QoS").OneOf("front-end", "back-end", "both").Def("both"),
				cli.KV("property", "QoS property (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				q := M{"name": c.Arg("name"), "consumer": c.Str("consumer")}
				for k, v := range c.KVAny("property") {
					q[k] = v
				}
				m, err := c.Post(svc, "/qos-specs", M{"qos_specs": q})
				if err != nil {
					return err
				}
				return printKey(c, m, "qos_specs")
			},
		},
		cli.Cmd{
			Name: "volume qos delete", Help: "Delete QoS specifications",
			Args:  []cli.Arg{cli.PosMany("qos-spec", "QoS specification (name or ID)")},
			Flags: []cli.Flag{cli.Bool("force", "Delete in-use QoS specifications")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("qos-spec"), "QoS specification", func(ref string) error {
					id, err := c.FindID(resQoS, ref)
					if err != nil {
						return err
					}
					q := url.Values{}
					if c.Bool("force") {
						q.Set("force", "true")
					}
					_, err = c.Do(svc, cloud.Req{Method: "DELETE", URL: "/qos-specs/" + id, Query: q})
					return err
				})
			},
		},
		cli.Cmd{
			Name: "volume qos disassociate", Help: "Disassociate a QoS specification from volume types",
			Args: []cli.Arg{cli.Pos("qos-spec", "QoS specification (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("volume-type", "Volume type to disassociate (name or ID)"),
				cli.Bool("all", "Disassociate from all volume types"),
			},
			Excl: [][]string{{"volume-type", "all"}},
			Run: func(c *cli.Ctx) error {
				if c.Bool("all") {
					return qosTypeCall(c, "", "disassociate_all")
				}
				if !c.Has("volume-type") {
					return cli.Errorf("one of --volume-type or --all is required")
				}
				return qosTypeCall(c, c.Str("volume-type"), "disassociate")
			},
		},
		cli.Cmd{
			Name: "volume qos list", Help: "List QoS specifications", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				items, err := c.GetAll(svc, "/qos-specs", "qos_specs", nil)
				if err != nil {
					return err
				}
				for _, q := range items {
					if q["associations"], err = qosAssociations(c, cli.S(q["id"])); err != nil {
						return err
					}
				}
				return c.PrintList(items, cli.Cols("ID", "id", "Name", "name", "Consumer", "consumer", "Associations", "associations", "Properties", "specs"))
			},
		},
		cli.Cmd{
			Name: "volume qos set", Help: "Set QoS specification properties",
			Args: []cli.Arg{cli.Pos("qos-spec", "QoS specification (name or ID)")},
			Flags: []cli.Flag{
				cli.Bool("no-property", "Remove all properties (with --property: replace them)"),
				cli.KV("property", "QoS property to add or modify (repeatable)"),
			},
			Run: func(c *cli.Ctx) error {
				var id string
				var err error
				s := &steps{c: c}
				if c.Bool("no-property") {
					q, err := c.Find(resQoS, c.Arg("qos-spec"))
					if err != nil {
						return err
					}
					id = cli.S(q["id"])
					if ks := keys(cli.Sub(q, "specs")); len(ks) > 0 {
						_, err = c.Put(svc, "/qos-specs/"+id+"/delete_keys", M{"keys": ks})
						s.do("remove properties", err)
					}
				} else if id, err = c.FindID(resQoS, c.Arg("qos-spec")); err != nil {
					return err
				}
				if p := c.KVAny("property"); p != nil {
					_, err := c.Put(svc, "/qos-specs/"+id, M{"qos_specs": p})
					s.do("set properties", err)
				}
				return s.err()
			},
		},
		cli.Cmd{
			Name: "volume qos show", Help: "Show QoS specification details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("qos-spec", "QoS specification (name or ID)")},
			Run: func(c *cli.Ctx) error {
				q, err := c.Find(resQoS, c.Arg("qos-spec"))
				if err != nil {
					return err
				}
				if q["associations"], err = qosAssociations(c, cli.S(q["id"])); err != nil {
					return err
				}
				return printObj(c, q)
			},
		},
		cli.Cmd{
			Name: "volume qos unset", Help: "Unset QoS specification properties",
			Args:  []cli.Arg{cli.Pos("qos-spec", "QoS specification (name or ID)")},
			Flags: []cli.Flag{cli.List("property", "Property to remove (repeatable)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resQoS, c.Arg("qos-spec"))
				if err != nil || len(c.List("property")) == 0 {
					return err
				}
				_, err = c.Put(svc, "/qos-specs/"+id+"/delete_keys", M{"keys": c.List("property")})
				return err
			},
		},
	)
}

func qosTypeCall(c *cli.Ctx, typeRef, op string) error {
	id, err := c.FindID(resQoS, c.Arg("qos-spec"))
	if err != nil {
		return err
	}
	var q url.Values
	if typeRef != "" {
		tid, err := typeID(c, typeRef)
		if err != nil {
			return err
		}
		q = url.Values{"vol_type_id": {tid}}
	}
	_, err = c.Get(svc, "/qos-specs/"+id+"/"+op, q)
	return err
}

func qosAssociations(c *cli.Ctx, id string) ([]string, error) {
	m, err := c.Get(svc, "/qos-specs/"+id+"/associations", nil)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, a := range cli.Maps(m["qos_associations"]) {
		names = append(names, cli.S(a["name"]))
	}
	return names, nil
}

func typeSpecs(c *cli.Ctx) M {
	p := c.KVAny("property")
	if p == nil {
		p = M{}
	}
	for flag, key := range map[string]string{"multiattach": "multiattach", "cacheable": "cacheable", "replicated": "replication_enabled"} {
		if c.Bool(flag) {
			p[key] = "<is> True"
		}
	}
	if az := c.List("availability-zone"); len(az) > 0 {
		p["RESKEY:availability_zones"] = strings.Join(az, ",")
	}
	return p
}

func hasEncryption(c *cli.Ctx) bool {
	return c.Has("encryption-provider") || c.Has("encryption-cipher") || c.Has("encryption-key-size") || c.Has("encryption-control-location")
}

func encryptionBody(c *cli.Ctx, create bool) M {
	e := M{}
	setStr(c, e, "encryption-provider", "provider")
	setStr(c, e, "encryption-cipher", "cipher")
	setStr(c, e, "encryption-control-location", "control_location")
	if c.Has("encryption-key-size") {
		e["key_size"] = c.Int("encryption-key-size")
	}
	if create && e["control_location"] == nil {
		e["control_location"] = "front-end"
	}
	return e
}

func createEncryption(c *cli.Ctx, id string) (M, error) {
	if !c.Has("encryption-provider") {
		return nil, cli.Errorf("--encryption-provider is required to create an encryption type")
	}
	m, err := c.Post(svc, "/types/"+id+"/encryption", M{"encryption": encryptionBody(c, true)})
	return cli.Sub(m, "encryption"), err
}

func typeAccess(c *cli.Ctx, id, op string) error {
	pid, err := c.ProjectFlag("project")
	if err != nil {
		return err
	}
	_, err = c.Post(svc, "/types/"+id+"/action", M{op: M{"project": pid}})
	return err
}

func typeCreate(c *cli.Ctx) error {
	if c.Has("project") && !c.Bool("private") {
		return cli.Errorf("--project is only allowed with --private")
	}
	if hasEncryption(c) && !c.Has("encryption-provider") {
		return cli.Errorf("--encryption-provider is required to create an encryption type")
	}
	t := M{"name": c.Arg("name"), "os-volume-type-access:is_public": !c.Bool("private")}
	setStr(c, t, "description", "description")
	if p := typeSpecs(c); len(p) > 0 {
		t["extra_specs"] = p
	}
	m, err := c.Post(svc, "/types", M{"volume_type": t})
	if err != nil {
		return err
	}
	o := cli.Sub(m, "volume_type")
	id := cli.S(o["id"])
	s := &steps{c: c}
	if c.Has("project") {
		s.do("add project access", typeAccess(c, id, "addProjectAccess"))
	}
	if hasEncryption(c) {
		e, err := createEncryption(c, id)
		s.do("set encryption", err)
		if err == nil {
			delete(e, "volume_type_id")
			o["encryption"] = e
		}
	}
	if err := printObj(c, o); err != nil {
		return err
	}
	return s.err()
}

func encryption(c *cli.Ctx, id string) (M, error) {
	e, err := c.Get(svc, "/types/"+id+"/encryption", nil)
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"volume_type_id", "deleted", "deleted_at", "created_at", "updated_at"} {
		delete(e, k)
	}
	return e, nil
}

func typeList(c *cli.Ctx) error {
	var items []M
	if c.Bool("default") {
		m, err := c.Get(svc, "/types/default", nil)
		if err != nil {
			return err
		}
		items = []M{cli.Sub(m, "volume_type")}
	} else {
		q := url.Values{"is_public": {"None"}}
		boolQuery(c, q, "public", "private", "is_public")
		if p := typeSpecs(c); len(p) > 0 {
			if err := c.RequireMV(svc, "3.52", "filtering by property"); err != nil {
				return err
			}
			dictQuery(q, "extra_specs", p)
		}
		var err error
		if items, err = c.GetAll(svc, "/types", "volume_types", q); err != nil {
			return err
		}
	}
	cols := cli.Cols("ID", "id", "Name", "name", "Is Public", "is_public")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Description", "description", "Properties", "extra_specs")...)
	}
	if c.Bool("encryption-type") {
		for _, t := range items {
			e, err := encryption(c, cli.S(t["id"]))
			if err != nil {
				return err
			}
			if len(e) > 0 {
				t["encryption"] = e
			}
		}
		cols = append(cols, cli.Col{Title: "Encryption", Key: "encryption", Fmt: func(v any, _ M) any {
			if v == nil {
				return "-"
			}
			return v
		}})
	}
	return c.PrintList(items, cols)
}

func typeSet(c *cli.Ctx) error {
	id, err := typeID(c, c.Arg("volume-type"))
	if err != nil {
		return err
	}
	s := &steps{c: c}
	upd := M{}
	setStr(c, upd, "name", "name")
	setStr(c, upd, "description", "description")
	setBool(c, upd, "public", "private", "is_public")
	if len(upd) > 0 {
		_, err := c.Put(svc, "/types/"+id, M{"volume_type": upd})
		s.do("update volume type", err)
	}
	if p := typeSpecs(c); len(p) > 0 {
		_, err := c.Post(svc, "/types/"+id+"/extra_specs", M{"extra_specs": p})
		s.do("set properties", err)
	}
	if c.Has("project") {
		s.do("add project access", typeAccess(c, id, "addProjectAccess"))
	}
	if hasEncryption(c) {
		_, err := c.Put(svc, "/types/"+id+"/encryption/provider", M{"encryption": encryptionBody(c, false)})
		if cloud.IsNotFound(err) {
			_, err = createEncryption(c, id)
		}
		s.do("set encryption", err)
	}
	return s.err()
}

func typeShow(c *cli.Ctx) error {
	t, err := findType(c, c.Arg("volume-type"))
	if err != nil {
		return err
	}
	id := cli.S(t["id"])
	if !cli.Truthy(t["is_public"]) {
		m, err := c.Get(svc, "/types/"+id+"/os-volume-type-access", nil)
		if err != nil {
			c.Warn("cannot list the projects allowed to access the type: %v", err)
		} else {
			ids := []string{}
			for _, a := range cli.Maps(m["volume_type_access"]) {
				ids = append(ids, cli.S(a["project_id"]))
			}
			t["access_project_ids"] = ids
		}
	}
	if c.Bool("encryption-type") {
		if t["encryption"], err = encryption(c, id); err != nil {
			return err
		}
	}
	return printObj(c, t)
}

func typeUnset(c *cli.Ctx) error {
	id, err := typeID(c, c.Arg("volume-type"))
	if err != nil {
		return err
	}
	s := &steps{c: c}
	for _, k := range c.List("property") {
		s.do("unset property "+k, c.Delete(svc, "/types/"+id+"/extra_specs/"+url.PathEscape(k)))
	}
	if c.Has("project") {
		s.do("remove project access", typeAccess(c, id, "removeProjectAccess"))
	}
	if c.Bool("encryption-type") {
		s.do("remove encryption", c.Delete(svc, "/types/"+id+"/encryption/provider"))
	}
	return s.err()
}
