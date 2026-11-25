package volume

import (
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	vol := []cli.Arg{cli.Pos("volume", "Volume (name or ID)")}
	connCmd := func(op, help string, out int) cli.Cmd {
		return cli.Cmd{
			Name: "volume connection " + op, Help: help, Out: out, Args: vol,
			Flags: connFlags, Excl: [][]string{{"multipath", "no-multipath"}},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				m, err := c.Post(svc, "/volumes/"+url.PathEscape(id)+"/action", M{"os-" + op + "_connection": M{"connector": connector(c)}})
				if err != nil || out == cli.OutNone {
					return err
				}
				return printKey(c, m, "connection_info")
			},
		}
	}

	cli.Register("volume",
		cli.Cmd{
			Name: "volume attach", Help: "Mark a volume as attached to a server or host",
			Args: vol,
			Flags: []cli.Flag{
				cli.Str("server", "Server the volume is attached to (name or ID)"),
				cli.Str("host-name", "Host the volume is attached to"),
				cli.Str("mountpoint", "Device the volume is attached at").Req(),
				cli.Str("mode", "Attach mode (default: rw)").OneOf("rw", "ro"),
			},
			OneOf: [][]string{{"server", "host-name"}},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				a := M{"mountpoint": c.Str("mountpoint")}
				setStr(c, a, "host-name", "host_name")
				setStr(c, a, "mode", "mode")
				if c.Has("server") {
					if a["instance_uuid"], err = c.FindID(resServer, c.Str("server")); err != nil {
						return err
					}
				}
				return action(c, "/volumes", id, M{"os-attach": a})
			},
		},
		cli.Cmd{
			Name: "volume detach", Help: "Mark a volume as detached",
			Args: vol,
			Flags: join([]cli.Flag{
				cli.Str("attachment", "Attachment to detach (ID) (required if the volume has several attachments)"),
				cli.Bool("force", "Force the detach, terminating the connection (admin only)"),
			}, connFlags),
			Excl: [][]string{{"multipath", "no-multipath"}},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				d := M{}
				setStr(c, d, "attachment", "attachment_id")
				conn := false
				for _, f := range connFlags {
					conn = conn || c.Has(f.Name)
				}
				if !c.Bool("force") {
					if conn {
						return cli.Errorf("connector options require --force")
					}
					return action(c, "/volumes", id, M{"os-detach": d})
				}
				if conn {
					d["connector"] = connector(c)
				}
				return action(c, "/volumes", id, M{"os-force_detach": d})
			},
		},
		connCmd("initialize", "Initialize a volume connection and show its connection info", cli.OutShow),
		connCmd("terminate", "Terminate a volume connection", cli.OutNone),
		cli.Cmd{
			Name: "volume migration complete", Help: "Complete the migration of a volume to a new volume", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("volume", "Source volume (name or ID)"), cli.Pos("new-volume", "Destination volume (name or ID)")},
			Flags: []cli.Flag{cli.Bool("error", "The migration failed")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				nid, err := c.FindID(resVolume, c.Arg("new-volume"))
				if err != nil {
					return err
				}
				m, err := c.Post(svc, "/volumes/"+id+"/action", M{"os-migrate_volume_completion": M{"new_volume": nid, "error": c.Bool("error")}})
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			},
		},
		cli.Cmd{
			Name: "volume reimage", Help: "Re-image a volume",
			Args:  []cli.Arg{cli.Pos("volume", "Volume (name or ID)"), cli.Pos("image", "Image (name or ID)")},
			Flags: []cli.Flag{cli.Bool("reimage-reserved", "Re-image a reserved volume too")},
			Run: needMV("3.68", "volume reimage", func(c *cli.Ctx) error {
				id, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				img, err := c.FindID(resImage, c.Arg("image"))
				if err != nil {
					return err
				}
				return action(c, "/volumes", id, M{"os-reimage": M{"image_id": img, "reimage_reserved": c.Bool("reimage-reserved")}})
			}),
		},

		cli.Cmd{
			Name: "volume host list", Help: "List volume hosts", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("zone", "Filter by availability zone")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				setQuery(c, q, "zone", "zone")
				items, err := c.GetAll(svc, "/os-hosts", "hosts", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Host Name", "host_name", "Service", "service", "Zone", "zone",
					"Service Status", "service-status", "Service State", "service-state", "Last Update", "last-update"))
			},
		},
		cli.Cmd{
			Name: "volume host show", Help: "Show the volume and snapshot usage of a volume host", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("host", "Volume host name (host@backend)")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/os-hosts/"+url.PathEscape(c.Arg("host")), nil)
				if err != nil {
					return err
				}
				var rows []M
				for _, r := range cli.Maps(m["host"]) {
					rows = append(rows, cli.Sub(r, "resource"))
				}
				return c.PrintList(rows, cli.Cols("Host", "host", "Project", "project", "Volume Count", "volume_count",
					"Total Volume GB", "total_volume_gb", "Snapshot Count", "snapshot_count", "Total Snapshot GB", "total_snapshot_gb"))
			},
		},
		cli.Cmd{
			Name: "volume host failover", Help: "Fail over a replicating volume host",
			Args:  []cli.Arg{cli.Pos("host", "Volume host name")},
			Flags: []cli.Flag{cli.Str("volume-backend", "Backend ID to fail over to").Req()},
			Run: func(c *cli.Ctx) error {
				_, err := c.Put(svc, "/os-services/failover_host", M{"host": c.Arg("host"), "backend_id": c.Str("volume-backend")})
				return err
			},
		},

		cli.Cmd{
			Name: "volume default type list", Help: "List the default volume types of projects", Out: cli.OutList,
			Run: needMV("3.62", "volume default type list", func(c *cli.Ctx) error {
				u, err := defaultTypeURL(c, "")
				if err != nil {
					return err
				}
				items, err := c.GetAll(svc, u, "default_types", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, defaultTypeCols)
			}),
		},
		cli.Cmd{
			Name: "volume default type set", Help: "Set the default volume type of a project", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("project", "Project (name or ID)"), cli.Pos("volume-type", "Volume type (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: needMV("3.62", "volume default type set", func(c *cli.Ctx) error {
				u, err := defaultTypeURL(c, c.Arg("project"))
				if err != nil {
					return err
				}
				m, err := c.Put(svc, u, M{"default_type": M{"volume_type": c.Arg("volume-type")}})
				if err != nil {
					return err
				}
				return printKey(c, m, "default_type")
			}),
		},
		cli.Cmd{
			Name: "volume default type show", Help: "Show the default volume type of a project", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: needMV("3.62", "volume default type show", func(c *cli.Ctx) error {
				u, err := defaultTypeURL(c, c.Arg("project"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, u, nil)
				if err != nil {
					return err
				}
				return printKey(c, m, "default_type")
			}),
		},
		cli.Cmd{
			Name: "volume default type unset", Help: "Unset the default volume type of projects",
			Args:  []cli.Arg{cli.PosMany("project", "Project (name or ID)")},
			Flags: []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")},
			Run: needMV("3.62", "volume default type unset", func(c *cli.Ctx) error {
				return c.Each(c.Args("project"), "project", func(ref string) error {
					u, err := defaultTypeURL(c, ref)
					if err != nil {
						return err
					}
					return c.Delete(svc, u)
				})
			}),
		},
	)
}

var defaultTypeCols = cli.Cols("Project ID", "project_id", "Volume Type ID", "volume_type_id")

// defaultTypeURL is outside the project-scoped endpoint: /v3/default-types[/<project>].
func defaultTypeURL(c *cli.Ctx, project string) (string, error) {
	ep, err := c.Endpoint(svc)
	if err != nil {
		return "", err
	}
	u := ep[:strings.LastIndex(ep, "/v3")+3] + "/default-types"
	if project == "" {
		return u, nil
	}
	pid, err := c.ProjectID(project, c.Str("project-domain"))
	if err != nil {
		return "", err
	}
	return u + "/" + url.PathEscape(pid), nil
}
