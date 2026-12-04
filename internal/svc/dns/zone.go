package dns

import (
	"fmt"
	"net/url"
	"os"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var zoneStatus = []string{"ACTIVE", "PENDING", "ERROR", "DELETED", "SUCCESS", "NO_OP"}

var zoneShort = cols("id", "name", "type", "serial", "status", "action")

var zoneLong = cols("id", "name", "type", "serial", "status", "action", "email", "ttl", "pool_id", "project_id",
	"masters", "attributes", "shared", "description", "created_at", "updated_at")

var zoneNullable = []field{{flag: "description", key: "description"}, {flag: "ttl", key: "ttl"}}

func zoneArg() []cli.Arg { return arg("zone", "The zone (name or ID)") }

func zoneFind(c *cli.Ctx, ref string) (M, error) { return c.Find(resZone, fqdn(ref)) }

func zoneID(c *cli.Ctx) (string, error) { return c.FindID(resZone, fqdn(c.Arg("zone"))) }

func zonePath(c *cli.Ctx) (string, error) {
	id, err := zoneID(c)
	return resZone.Path + "/" + esc(id), err
}

func init() {
	register(
		cli.Cmd{Name: "zone create", Help: "Create a zone", Out: cli.OutShow, Args: arg("name", "Name of the zone"),
			Flags: []cli.Flag{
				cli.Str("email", "Email of the zone administrator (PRIMARY zones)"),
				cli.Str("type", "Type of the zone").OneOf("PRIMARY", "SECONDARY", "CATALOG").Upper(),
				cli.Int("ttl", "Default TTL of the zone"),
				cli.Str("description", "Description of the zone"),
				cli.List("masters", "Primary server of a SECONDARY zone (repeatable)").Meta("<ip>"),
				cli.KV("attribute", "Attribute used by the scheduler to pick a pool (repeatable)"),
				waitFlag,
			},
			Run: func(c *cli.Ctx) error {
				body := fields(c, []field{{flag: "email", key: "email"}, {flag: "type", key: "type"}, {flag: "ttl", key: "ttl", kind: kInt},
					{flag: "description", key: "description"}, {flag: "masters", key: "masters", kind: kList},
					{flag: "attribute", key: "attributes", kind: kKV}})
				body["name"] = fqdn(c.Arg("name"))
				if body["type"] != "SECONDARY" && body["type"] != "CATALOG" && !c.Has("email") {
					return cli.Errorf("--email is required for a PRIMARY zone")
				}
				o, err := c.Post(svc, resZone.Path, body)
				if err != nil {
					return err
				}
				if c.Bool("wait") {
					if o, err = waitActive(c, resZone, cli.S(o["id"]), false); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone list", Help: "List zones", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("email", "Filter by email"),
				cli.Str("type", "Filter by type").OneOf("PRIMARY", "SECONDARY", "CATALOG").Upper(),
				cli.Int("ttl", "Filter by TTL"), cli.Str("description", "Filter by description"),
				cli.Str("status", "Filter by status").OneOf(zoneStatus...).Upper(),
				cli.Str("pool", "Filter by pool ID (admin)"), cli.Bool("long", "Show detailed information"),
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"email": "email", "type": "type", "ttl": "ttl", "description": "description", "status": "status", "pool": "pool_id"}.values(c)
				if v := c.Str("name"); v != "" {
					q.Set("name", fqdn(v))
				}
				return list(c, resZone.Path, "zones", q, zoneShort, zoneLong)
			}},
		cli.Cmd{Name: "zone show", Help: "Show zone details", Out: cli.OutShow, Args: zoneArg(),
			Run: func(c *cli.Ctx) error {
				o, err := zoneFind(c, c.Arg("zone"))
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone set", Help: "Set zone properties", Out: cli.OutShow, Args: zoneArg(),
			Flags: join([]cli.Flag{
				cli.Str("email", "Email of the zone administrator"), cli.Int("ttl", "Default TTL of the zone"),
				cli.Str("description", "Description of the zone"),
				cli.List("masters", "Primary server of a SECONDARY zone (repeatable)").Meta("<ip>"), waitFlag,
			}, noFlags(zoneNullable)),
			Excl: noExcl(zoneNullable),
			Run: func(c *cli.Ctx) error {
				id, err := zoneID(c)
				if err != nil {
					return err
				}
				body := fields(c, []field{{flag: "email", key: "email"}, {flag: "ttl", key: "ttl", kind: kInt},
					{flag: "description", key: "description"}, {flag: "masters", key: "masters", kind: kList}})
				nulls(c, body, zoneNullable)
				if len(body) == 0 {
					return nil
				}
				o, err := c.Patch(svc, resZone.Path+"/"+esc(id), body)
				if err != nil {
					return err
				}
				if c.Bool("wait") {
					if o, err = waitActive(c, resZone, id, false); err != nil {
						return err
					}
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone delete", Help: "Delete zones", Args: many("zone", "Zones to delete (name or ID)"),
			Flags: []cli.Flag{
				cli.Bool("hard-delete", "Delete the zone files on the back end too (admin)"),
				cli.Bool("delete-shares", "Delete the shares of the zone too"), waitFlag,
			},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("zone"), "zone", func(ref string) error {
					id, err := c.FindID(resZone, fqdn(ref))
					if err != nil {
						return err
					}
					if err := notFound(c.Delete(svc, resZone.Path+"/"+esc(id)), resZone, ref); err != nil || !c.Bool("wait") {
						return err
					}
					_, err = waitActive(c, resZone, id, true)
					return err
				})
			}},
		cli.Cmd{Name: "zone abandon", Help: "Remove a zone from designate without deleting it from the DNS servers (admin)", Args: zoneArg(),
			Run: func(c *cli.Ctx) error { return zoneTask(c, "abandon", nil) }},
		cli.Cmd{Name: "zone axfr", Help: "Ask a SECONDARY zone to transfer the zone from its primary servers now", Args: zoneArg(),
			Run: func(c *cli.Ctx) error { return zoneTask(c, "xfr", nil) }},
		cli.Cmd{Name: "zone pool move", Help: "Move a zone to another pool (admin)", Args: zoneArg(),
			Flags: []cli.Flag{cli.Str("pool", "Destination pool ID (default: picked by the scheduler)")},
			Run: func(c *cli.Ctx) error {
				body := M{}
				if v := c.Str("pool"); v != "" {
					body["pool_id"] = v
				}
				return zoneTask(c, "pool_move", body)
			}},
		cli.Cmd{Name: "zone nameserver list", Help: "List the name servers of a zone", Out: cli.OutList, Args: zoneArg(),
			Run: func(c *cli.Ctx) error {
				p, err := zonePath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p+"/nameservers", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["nameservers"]), cols("hostname", "priority"))
			}},

		cli.Cmd{Name: "zone share create", Help: "Share a zone with another project", Out: cli.OutShow,
			Args: append(zoneArg(), cli.Pos("target_project", "Project to share with (name or ID)")),
			Run: func(c *cli.Ctx) error {
				p, err := zonePath(c)
				if err != nil {
					return err
				}
				pid, err := c.ProjectID(c.Arg("target_project"), "")
				if err != nil {
					return err
				}
				o, err := c.Post(svc, p+"/shares", M{"target_project_id": pid})
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone share list", Help: "List the shares of a zone", Out: cli.OutList, Args: zoneArg(),
			Flags: []cli.Flag{cli.Str("target-project", "Filter by target project (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := zoneID(c)
				if err != nil {
					return err
				}
				q := url.Values{}
				if c.Has("target-project") {
					pid, err := c.ProjectID(c.Str("target-project"), "")
					if err != nil {
						return err
					}
					q.Set("target_project_id", pid)
				}
				return list(c, resShare(id).Path, "shared_zones", q, cols("id", "zone_id", "project_id", "target_project_id"), nil)
			}},
		cli.Cmd{Name: "zone share show", Help: "Show a zone share", Out: cli.OutShow,
			Args: append(zoneArg(), cli.Pos("share", "ID of the share")),
			Run: func(c *cli.Ctx) error {
				id, err := zoneID(c)
				if err != nil {
					return err
				}
				return showByID(resShare(id), "share")(c)
			}},
		cli.Cmd{Name: "zone share delete", Help: "Stop sharing a zone", Args: append(zoneArg(), cli.PosMany("share", "IDs of the shares")),
			Run: func(c *cli.Ctx) error {
				id, err := zoneID(c)
				if err != nil {
					return err
				}
				return c.DeleteAll(resShare(id), c.Args("share"))
			}},

		cli.Cmd{Name: "zone transfer request create", Help: "Offer a zone to another project", Out: cli.OutShow, Args: zoneArg(),
			Flags: []cli.Flag{cli.Str("target-project-id", "Only this project can accept the transfer (name or ID)"),
				cli.Str("description", "Description of the transfer request")},
			Run: func(c *cli.Ctx) error {
				p, err := zonePath(c)
				if err != nil {
					return err
				}
				body, err := transferBody(c)
				if err != nil {
					return err
				}
				o, err := c.Post(svc, p+"/tasks/transfer_requests", body)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone transfer request list", Help: "List zone transfer requests", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("status", "Filter by status").OneOf("ACTIVE", "PENDING", "DELETED", "ERROR", "COMPLETE").Upper()},
			Run: func(c *cli.Ctx) error {
				return list(c, resRequest.Path, "transfer_requests", query{"status": "status"}.values(c),
					cols("id", "zone_id", "zone_name", "project_id", "target_project_id", "status", "key"), nil)
			}},
		cli.Cmd{Name: "zone transfer request show", Help: "Show a zone transfer request", Out: cli.OutShow,
			Args: arg("request", "ID of the transfer request"), Run: showByID(resRequest, "request")},
		cli.Cmd{Name: "zone transfer request set", Help: "Set zone transfer request properties", Out: cli.OutShow,
			Args: arg("request", "ID of the transfer request"),
			Flags: []cli.Flag{cli.Str("target-project-id", "Only this project can accept the transfer (name or ID)"),
				cli.Str("description", "Description of the transfer request"), cli.Bool("no-description", "Clear the description")},
			Excl: [][]string{{"description", "no-description"}},
			Run: func(c *cli.Ctx) error {
				body, err := transferBody(c)
				if err != nil {
					return err
				}
				if c.Bool("no-description") {
					body["description"] = nil
				}
				o, err := c.Patch(svc, resRequest.Path+"/"+esc(c.Arg("request")), body)
				if err != nil {
					return notFound(err, resRequest, c.Arg("request"))
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone transfer request delete", Help: "Cancel zone transfer requests", Args: many("request", "IDs of the transfer requests"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resRequest, c.Args("request")) }},
		cli.Cmd{Name: "zone transfer accept request", Help: "Accept a zone transfer request", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Str("transfer-id", "ID of the transfer request").Req(), cli.Str("key", "Key of the transfer request").Req()},
			Run: func(c *cli.Ctx) error {
				o, err := c.Post(svc, resAccept.Path, M{"zone_transfer_request_id": c.Str("transfer-id"), "key": c.Str("key")})
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone transfer accept list", Help: "List zone transfer accepts", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("status", "Filter by status").OneOf("ACTIVE", "PENDING", "DELETED", "ERROR", "COMPLETE").Upper()},
			Run: func(c *cli.Ctx) error {
				return list(c, resAccept.Path, "transfer_accepts", query{"status": "status"}.values(c),
					cols("id", "zone_id", "zone_transfer_request_id", "project_id", "status"), nil)
			}},
		cli.Cmd{Name: "zone transfer accept show", Help: "Show a zone transfer accept", Out: cli.OutShow,
			Args: arg("accept", "ID of the transfer accept"), Run: showByID(resAccept, "accept")},

		cli.Cmd{Name: "zone export create", Help: "Export a zone to a zone file", Out: cli.OutShow, Args: zoneArg(),
			Run: func(c *cli.Ctx) error {
				p, err := zonePath(c)
				if err != nil {
					return err
				}
				o, err := c.Post(svc, p+"/tasks/export", nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone export list", Help: "List zone exports", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, resExport.Path, "exports", url.Values{}, cols("id", "zone_id", "status", "message", "created_at"), nil)
			}},
		cli.Cmd{Name: "zone export show", Help: "Show a zone export", Out: cli.OutShow, Args: arg("export", "ID of the export"),
			Run: showByID(resExport, "export")},
		cli.Cmd{Name: "zone export delete", Help: "Delete zone exports", Args: many("export", "IDs of the exports"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resExport, c.Args("export")) }},
		cli.Cmd{Name: "zone export showfile", Help: "Print the zone file of an export, or save it", Args: arg("export", "ID of the export"),
			Flags: []cli.Flag{cli.Str("file", "Save the zone file to this file")},
			Run: func(c *cli.Ctx) error {
				r, err := c.Do(svc, cloud.Req{Method: "GET", URL: resExport.Path + "/" + esc(c.Arg("export")) + "/export",
					Headers: map[string]string{"Accept": "text/dns"}})
				if err != nil {
					return notFound(err, resExport, c.Arg("export"))
				}
				if f := c.Str("file"); f != "" {
					return os.WriteFile(f, r.Body, 0o644)
				}
				_, err = c.Out.Write(r.Body)
				return err
			}},
		cli.Cmd{Name: "zone import create", Help: "Create a zone from a zone file", Out: cli.OutShow,
			Args: arg("zone_file", "Zone file in RFC 1035 format ('-' for stdin)"),
			Run: func(c *cli.Ctx) error {
				b, err := cli.ReadFile(c.Arg("zone_file"))
				if err != nil {
					return err
				}
				r, err := c.Do(svc, cloud.Req{Method: "POST", URL: resImport.Path, Body: b, CT: "text/dns"})
				if err != nil {
					return err
				}
				o, err := r.JSON()
				if err != nil {
					return fmt.Errorf("zone import: %w", err)
				}
				return c.PrintObj(clean(o))
			}},
		cli.Cmd{Name: "zone import list", Help: "List zone imports", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, resImport.Path, "imports", url.Values{}, cols("id", "zone_id", "status", "message", "created_at"), nil)
			}},
		cli.Cmd{Name: "zone import show", Help: "Show a zone import", Out: cli.OutShow, Args: arg("import", "ID of the import"),
			Run: showByID(resImport, "import")},
		cli.Cmd{Name: "zone import delete", Help: "Delete zone imports", Args: many("import", "IDs of the imports"),
			Run: func(c *cli.Ctx) error { return c.DeleteAll(resImport, c.Args("import")) }},
	)
}

func zoneTask(c *cli.Ctx, task string, body any) error {
	p, err := zonePath(c)
	if err != nil {
		return err
	}
	_, err = c.Post(svc, p+"/tasks/"+task, body)
	return err
}

func transferBody(c *cli.Ctx) (M, error) {
	body := M{}
	if v := c.Str("description"); v != "" {
		body["description"] = v
	}
	if c.Has("target-project-id") {
		pid, err := c.ProjectID(c.Str("target-project-id"), "")
		if err != nil {
			return nil, err
		}
		body["target_project_id"] = pid
	}
	return body, nil
}
