package dns

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var recordTypes = []string{"A", "AAAA", "CAA", "CERT", "CNAME", "MX", "NAPTR", "NS", "PTR", "SOA", "SPF", "SRV", "SSHFP", "TXT"}

var rsShort = cols("id", "name", "type", "records", "status", "action")

var rsLong = cols("id", "name", "type", "records", "status", "action", "zone_id", "zone_name", "ttl", "description",
	"project_id", "created_at", "updated_at")

var rsNullable = []field{{flag: "description", key: "description"}, {flag: "ttl", key: "ttl"}}

// recordset resolves a zone and a recordset name (relative to the zone, or FQDN) or ID.
func recordset(c *cli.Ctx) (cli.Res, string, error) {
	r, o, err := findRecordset(c)
	if err != nil {
		return r, "", err
	}
	return r, cli.S(o["id"]), nil
}

func findRecordset(c *cli.Ctx) (cli.Res, M, error) {
	z, err := zoneFind(c, c.Arg("zone"))
	if err != nil {
		return cli.Res{}, nil, err
	}
	r := resRecordset(cli.S(z["id"]))
	ref := qualify(c.Arg("recordset"), cli.S(z["name"]))
	if cli.IsID(ref) {
		return r, M{"id": ref}, nil
	}
	o, err := c.Find(r, ref)
	return r, o, err
}

// qualify makes a recordset name absolute, as designateclient does.
func qualify(name, zone string) string {
	switch {
	case cli.IsID(name) || strings.HasSuffix(name, "."):
		return name
	case name == "@":
		return zone
	case strings.HasSuffix(name+".", "."+zone) || name+"." == zone:
		return name + "."
	}
	return name + "." + zone
}

var rsArgs = append(zoneArg(), cli.Pos("recordset", "The recordset (name or ID)"))

func init() {
	register(
		cli.Cmd{Name: "recordset create", Help: "Create a recordset", Out: cli.OutShow,
			Args: append(zoneArg(), cli.Pos("name", "Name of the recordset, relative to the zone or absolute (ending with a dot)")),
			Flags: []cli.Flag{
				cli.Str("type", "Type of the records").OneOf(recordTypes...).Upper().Req(),
				cli.List("record", "Record data (repeatable)").Req(),
				cli.Int("ttl", "TTL of the records"), cli.Str("description", "Description of the recordset"),
				waitFlag, editManagedFlag,
			},
			Run: func(c *cli.Ctx) error {
				z, err := zoneFind(c, c.Arg("zone"))
				if err != nil {
					return err
				}
				r := resRecordset(cli.S(z["id"]))
				body := fields(c, []field{{flag: "type", key: "type"}, {flag: "record", key: "records", kind: kList},
					{flag: "ttl", key: "ttl", kind: kInt}, {flag: "description", key: "description"}})
				body["name"] = qualify(c.Arg("name"), cli.S(z["name"]))
				o, err := c.Post(svc, r.Path, body)
				if err != nil {
					return err
				}
				if c.Bool("wait") {
					if o, err = waitActive(c, r, cli.S(o["id"]), false); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "recordset list", Help: "List the recordsets of a zone, or of all zones", Out: cli.OutList,
			Args: []cli.Arg{cli.PosOpt("zone", "The zone (name or ID); omit to list the recordsets of all zones")},
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("type", "Filter by type").OneOf(recordTypes...).Upper(),
				cli.Str("data", "Filter by record data"), cli.Int("ttl", "Filter by TTL"), cli.Str("description", "Filter by description"),
				cli.Str("status", "Filter by status").OneOf(zoneStatus...).Upper(), cli.Bool("long", "Show detailed information"),
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "type": "type", "data": "data", "ttl": "ttl", "description": "description", "status": "status"}.values(c)
				path := "/recordsets"
				if c.Arg("zone") != "" {
					id, err := zoneID(c)
					if err != nil {
						return err
					}
					path = resRecordset(id).Path
				}
				return list(c, path, "recordsets", q, rsShort, rsLong)
			}},
		cli.Cmd{Name: "recordset show", Help: "Show recordset details", Out: cli.OutShow, Args: rsArgs,
			Run: func(c *cli.Ctx) error {
				r, o, err := findRecordset(c)
				if err != nil {
					return err
				}
				if len(o) == 1 {
					if o, err = c.GetRes(r, cli.S(o["id"])); err != nil {
						return notFound(err, r, c.Arg("recordset"))
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "recordset set", Help: "Set recordset properties", Out: cli.OutShow, Args: rsArgs,
			Flags: join([]cli.Flag{
				cli.List("record", "New record data, replacing all the records (repeatable)"),
				cli.Int("ttl", "TTL of the records"), cli.Str("description", "Description of the recordset"),
				waitFlag, editManagedFlag,
			}, noFlags(rsNullable)),
			Excl: noExcl(rsNullable),
			Run: func(c *cli.Ctx) error {
				r, id, err := recordset(c)
				if err != nil {
					return err
				}
				body := fields(c, []field{{flag: "record", key: "records", kind: kList}, {flag: "ttl", key: "ttl", kind: kInt},
					{flag: "description", key: "description"}})
				nulls(c, body, rsNullable)
				if len(body) == 0 {
					return nil
				}
				o, err := c.Put(svc, r.Path+"/"+esc(id), body)
				if err != nil {
					return err
				}
				if c.Bool("wait") {
					if o, err = waitActive(c, r, id, false); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "recordset delete", Help: "Delete recordsets",
			Args:  append(zoneArg(), cli.PosMany("recordset", "Recordsets to delete (name or ID)")),
			Flags: []cli.Flag{waitFlag, editManagedFlag},
			Run: func(c *cli.Ctx) error {
				z, err := zoneFind(c, c.Arg("zone"))
				if err != nil {
					return err
				}
				r := resRecordset(cli.S(z["id"]))
				return c.Each(c.Args("recordset"), "recordset", func(ref string) error {
					id, err := c.FindID(r, qualify(ref, cli.S(z["name"])))
					if err != nil {
						return err
					}
					if err := notFound(c.Delete(svc, r.Path+"/"+esc(id)), r, ref); err != nil || !c.Bool("wait") {
						return err
					}
					_, err = waitActive(c, r, id, true)
					return err
				})
			}},

		cli.Cmd{Name: "ptr record set", Help: "Set the PTR record of a floating IP", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("floatingip", "Floating IP ID, or <region>:<ID> (default region: the cloud's)"),
				cli.Pos("ptrdname", "Name the floating IP resolves to")},
			Flags: []cli.Flag{cli.Int("ttl", "TTL of the record"), cli.Str("description", "Description of the record")},
			Run: func(c *cli.Ctx) error {
				p, err := ptrPath(c)
				if err != nil {
					return err
				}
				body := fields(c, []field{{flag: "ttl", key: "ttl", kind: kInt}, {flag: "description", key: "description"}})
				body["ptrdname"] = fqdn(c.Arg("ptrdname"))
				o, err := c.Patch(svc, p, body)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "ptr record unset", Help: "Unset the PTR record of a floating IP",
			Args: arg("floatingip", "Floating IP ID, or <region>:<ID>"),
			Run: func(c *cli.Ctx) error {
				p, err := ptrPath(c)
				if err != nil {
					return err
				}
				_, err = c.Patch(svc, p, M{"ptrdname": nil})
				return err
			}},
		cli.Cmd{Name: "ptr record show", Help: "Show the PTR record of a floating IP", Out: cli.OutShow,
			Args: arg("floatingip", "Floating IP ID, or <region>:<ID>"),
			Run: func(c *cli.Ctx) error {
				p, err := ptrPath(c)
				if err != nil {
					return err
				}
				o, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "ptr record list", Help: "List the PTR records of the floating IPs", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, "/reverse/floatingips", "floatingips", url.Values{}, cols("id", "ptrdname", "address", "ttl", "description", "status", "action"), nil)
			}},
	)
}

func ptrPath(c *cli.Ctx) (string, error) {
	ref := c.Arg("floatingip")
	if !strings.Contains(ref, ":") {
		cfg, err := c.Config()
		if err != nil {
			return "", err
		}
		if cfg.RegionName == "" {
			return "", cli.Errorf("no region set: give the floating IP as <region>:<ID>")
		}
		ref = cfg.RegionName + ":" + ref
	}
	return "/reverse/floatingips/" + ref, nil
}
