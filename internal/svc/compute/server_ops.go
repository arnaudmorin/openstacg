package compute

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"golang.org/x/term"
)

func init() {
	cli.Register("compute",
		cli.Cmd{
			Name: "server reboot", Help: "Perform a hard or soft server reboot", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{cli.Bool("hard", "Perform a hard reboot"), cli.Bool("soft", "Perform a soft reboot (default)"), srvWaitFlag},
			Excl:  [][]string{{"hard", "soft"}},
			Run: func(c *cli.Ctx) error {
				t := "SOFT"
				if c.Bool("hard") {
					t = "HARD"
				}
				return srvActWait(c, "reboot", M{"type": t}, "ACTIVE")
			},
		},
		cli.Cmd{
			Name: "server rebuild", Help: "Rebuild server", Out: cli.OutShow, Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.Str("image", "Rebuild from this image (name or ID) (default: the current one)"),
				cli.Str("name", "New server name"),
				cli.Str("password", "Set the admin password"),
				cli.KV("property", "Set a property on the rebuilt server (repeatable)"),
				cli.Str("description", "New description (2.19)"),
				cli.Bool("preserve-ephemeral", "Preserve the default ephemeral partition"),
				cli.Bool("no-preserve-ephemeral", "Do not preserve the default ephemeral partition"),
				cli.Str("key-name", "Set the keypair (2.54)"),
				cli.Bool("no-key-name", "Unset the keypair (2.54)"),
				cli.Str("user-data", "New user data file (- for stdin) (2.57)").Meta("<file>"),
				cli.Bool("no-user-data", "Remove the user data (2.57)"),
				cli.List("trusted-image-cert", "Trusted image certificate ID (repeatable) (2.63)"),
				cli.Bool("no-trusted-image-certs", "Remove the trusted image certificates (2.63)"),
				cli.Str("hostname", "Hostname in the metadata service (2.90)"),
				cli.Bool("reimage-boot-volume", "Rebuild a volume-backed server, wiping its root volume (2.93)"),
				cli.Bool("no-reimage-boot-volume", "Do not rebuild a volume-backed server"),
				srvWaitFlag,
			},
			Excl: [][]string{{"preserve-ephemeral", "no-preserve-ephemeral"}, {"key-name", "no-key-name"}, {"user-data", "no-user-data"},
				{"trusted-image-cert", "no-trusted-image-certs"}, {"reimage-boot-volume", "no-reimage-boot-volume"}},
			Run: srvRebuild,
		},
		cli.Cmd{
			Name: "server evacuate", Help: "Evacuate a server to a different host", Out: cli.OutShow, Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.Str("host", "Preferred target host (2.29)"),
				cli.Str("password", "Set the admin password of the evacuated server"),
				cli.Bool("shared-storage", "The server is on shared storage (up to 2.13)"),
				srvWaitFlag,
			},
			Excl: [][]string{{"password", "shared-storage"}},
			Run:  srvEvacuate,
		},
		cli.Cmd{
			Name: "server migrate", Help: "Migrate server to a different host", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.Bool("live-migration", "Live migrate the server"),
				cli.Str("host", "Target host (2.30 with --live-migration, 2.56 otherwise)"),
				cli.Bool("shared-migration", "Perform a shared live migration"),
				cli.Bool("block-migration", "Perform a block live migration"),
				cli.Bool("disk-overcommit", "Allow disk over-commit on the destination host (up to 2.24)"),
				cli.Bool("no-disk-overcommit", "Do not over-commit disk on the destination host (up to 2.24)"),
				srvWaitFlag,
			},
			Excl: [][]string{{"shared-migration", "block-migration"}, {"disk-overcommit", "no-disk-overcommit"}},
			Run:  srvMigrate,
		},
		cli.Cmd{
			Name: "server resize", Help: "Scale server to a new flavor", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{cli.Str("flavor", "New flavor (name or ID)").Req(), srvWaitFlag},
			Run: func(c *cli.Ctx) error {
				f, err := c.FindID(resFlavor, c.Str("flavor"))
				if err != nil {
					return err
				}
				return srvActWait(c, "resize", M{"flavorRef": f}, "VERIFY_RESIZE", "ACTIVE")
			},
		},
		cli.Cmd{
			Name: "server rescue", Help: "Put server in rescue mode", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{cli.Str("image", "Rescue image (name or ID) (default: the current one)"), cli.Str("password", "Admin password of the rescued server")},
			Run: func(c *cli.Ctx) error {
				body := M{}
				if c.Has("image") {
					id, err := c.FindID(resImage, c.Str("image"))
					if err != nil {
						return err
					}
					body["rescue_image_ref"] = id
				}
				if c.Has("password") {
					body["adminPass"] = c.Str("password")
				}
				return srvActWait(c, "rescue", body)
			},
		},
		cli.Cmd{
			Name: "server shelve", Help: "Shelve and optionally offload server(s)", Args: []cli.Arg{srvArgs},
			Flags: []cli.Flag{cli.Bool("offload", "Remove the shelved server(s) from the host (admin only)"), srvWaitFlag},
			Run:   srvShelve,
		},
		cli.Cmd{
			Name: "server unshelve", Help: "Unshelve server(s)", Args: []cli.Arg{srvArgs},
			Flags: []cli.Flag{
				cli.Str("availability-zone", "Availability zone to unshelve a SHELVED_OFFLOADED server to (2.77)"),
				cli.Bool("no-availability-zone", "Unpin the availability zone of a SHELVED_OFFLOADED server (2.91)"),
				cli.Str("host", "Host to unshelve a SHELVED_OFFLOADED server to (2.91)"),
				srvWaitFlag,
			},
			Excl: [][]string{{"availability-zone", "no-availability-zone"}},
			Run:  srvUnshelve,
		},
		cli.Cmd{
			Name: "server set", Help: "Set server properties", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.Str("name", "New server name"),
				cli.Str("password", "Set the admin password"),
				cli.Bool("root-password", "Prompt for the new admin password"),
				cli.Bool("no-password", "Clear the admin password from the metadata service"),
				cli.KV("property", "Property to add or change (repeatable)"),
				cli.Str("state", "Reset the server state (admin only)").OneOf("active", "error"),
				cli.Bool("auto-approve", "Do not ask for confirmation with --state"),
				cli.Str("description", "New description (2.19)"),
				cli.List("tag", "Tag to add (repeatable) (2.26)"),
				cli.Str("hostname", "Hostname in the metadata service (2.90)"),
			},
			Excl: [][]string{{"password", "root-password", "no-password"}},
			Run:  srvSet,
		},
		cli.Cmd{
			Name: "server unset", Help: "Unset server properties and tags", Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{
				cli.List("property", "Property key to remove (repeatable)"),
				cli.Bool("all-properties", "Remove all properties"),
				cli.Bool("description", "Unset the description (2.19)"),
				cli.List("tag", "Tag to remove (repeatable) (2.26)"),
				cli.Bool("all-tags", "Remove all tags (2.26)"),
			},
			Excl: [][]string{{"property", "all-properties"}, {"tag", "all-tags"}},
			Run:  srvUnset,
		},
	)
}

func srvActWait(c *cli.Ctx, action string, arg any, want ...string) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	if err := srvAction(c, id, action, arg); err != nil {
		return err
	}
	if c.Bool("wait") {
		_, err = srvWait(c, id, want...)
	}
	return err
}

func srvRebuild(c *cli.Ctx) error {
	s, err := srvFind(c, c.Arg("server"))
	if err != nil {
		return err
	}
	id, bfv := cli.S(s["id"]), srvImageID(s) == srvBFV
	body := M{}
	if c.Has("image") {
		if body["imageRef"], err = c.FindID(resImage, c.Str("image")); err != nil {
			return err
		}
	} else if bfv {
		return cli.Errorf("--image is required to rebuild a volume-backed server")
	} else {
		body["imageRef"] = srvImageID(s)
	}
	if bfv && !c.Bool("reimage-boot-volume") {
		if c.MVAtLeast(svc, "2.93") {
			return cli.Errorf("--reimage-boot-volume is required to rebuild a volume-backed server")
		}
	}
	if c.Bool("reimage-boot-volume") {
		if err := c.RequireMV(svc, "2.93", "--reimage-boot-volume"); err != nil {
			return err
		}
	}
	for flag, key := range map[string]string{"name": "name", "password": "adminPass", "description": "description", "key-name": "key_name", "hostname": "hostname"} {
		if c.Has(flag) {
			body[key] = c.Str(flag)
		}
	}
	if p := c.KVAny("property"); p != nil {
		body["metadata"] = p
	}
	if c.Has("preserve-ephemeral") || c.Has("no-preserve-ephemeral") {
		body["preserve_ephemeral"] = c.Bool("preserve-ephemeral")
	}
	if c.Bool("no-key-name") {
		body["key_name"] = nil
	}
	if c.Has("user-data") {
		b, err := cli.ReadFile(c.Str("user-data"))
		if err != nil {
			return err
		}
		body["user_data"] = base64.StdEncoding.EncodeToString(b)
	}
	if c.Bool("no-user-data") {
		body["user_data"] = nil
	}
	if t := c.List("trusted-image-cert"); t != nil {
		body["trusted_image_certificates"] = t
	}
	if c.Bool("no-trusted-image-certs") {
		body["trusted_image_certificates"] = nil
	}
	for flag, mv := range map[string]string{"description": "2.19", "key-name": "2.54", "no-key-name": "2.54", "user-data": "2.57",
		"no-user-data": "2.57", "trusted-image-cert": "2.63", "no-trusted-image-certs": "2.63", "hostname": "2.90"} {
		if c.Has(flag) {
			if err := c.RequireMV(svc, mv, "--"+flag); err != nil {
				return err
			}
		}
	}
	want := "ACTIVE"
	if s["status"] == "SHUTOFF" {
		want = "SHUTOFF"
	}
	r, err := srvActionResp(c, id, "rebuild", body)
	if err != nil {
		return err
	}
	o := cli.Sub(r, "server")
	if c.Bool("wait") {
		w, err := srvWait(c, id, want)
		if err != nil {
			return err
		}
		if p, ok := o["adminPass"]; ok {
			w["adminPass"] = p
		}
		o = w
	}
	return srvPrint(c, o)
}

func srvEvacuate(c *cli.Ctx) error {
	body := M{}
	if c.Has("host") {
		if err := c.RequireMV(svc, "2.29", "--host"); err != nil {
			return err
		}
		body["host"] = c.Str("host")
	}
	if c.Has("password") {
		body["adminPass"] = c.Str("password")
	}
	if c.MVAtLeast(svc, "2.14") {
		if c.Bool("shared-storage") {
			return cli.Errorf("--shared-storage requires compute API microversion 2.13 or earlier")
		}
	} else {
		body["onSharedStorage"] = c.Bool("shared-storage")
	}
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	r, err := srvActionResp(c, id, "evacuate", body)
	if err != nil {
		return err
	}
	var o M
	if c.Bool("wait") {
		o, err = srvWait(c, id, "ACTIVE", "SHUTOFF")
	} else {
		o, err = c.GetRes(resServer, id)
	}
	if err != nil {
		return err
	}
	if p, ok := r["adminPass"]; ok {
		o["adminPass"] = p
	}
	return srvPrint(c, o)
}

func srvMigrate(c *cli.Ctx) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	if !c.Bool("live-migration") {
		if c.Bool("block-migration") || c.Bool("shared-migration") || c.Bool("disk-overcommit") {
			return cli.Errorf("--block-migration, --shared-migration and --disk-overcommit require --live-migration")
		}
		var arg any
		if c.Has("host") {
			if err := c.RequireMV(svc, "2.56", "--host without --live-migration"); err != nil {
				return err
			}
			arg = M{"host": c.Str("host")}
		}
		return srvActIDWait(c, id, "migrate", arg, "VERIFY_RESIZE", "ACTIVE", "SHUTOFF")
	}
	body := M{"host": nil}
	if c.Has("host") {
		if err := c.RequireMV(svc, "2.30", "--host with --live-migration"); err != nil {
			return err
		}
		body["host"] = c.Str("host")
	}
	switch {
	case c.Bool("block-migration"):
		body["block_migration"] = true
	case c.Bool("shared-migration") || !c.MVAtLeast(svc, "2.25"):
		body["block_migration"] = false
	default:
		body["block_migration"] = "auto"
	}
	if c.MVAtLeast(svc, "2.25") {
		if c.Has("disk-overcommit") || c.Has("no-disk-overcommit") {
			c.Warn("--disk-overcommit/--no-disk-overcommit are ignored with compute API microversion 2.25 or later")
		}
	} else {
		body["disk_over_commit"] = c.Bool("disk-overcommit")
	}
	return srvActIDWait(c, id, "os-migrateLive", body, "ACTIVE", "PAUSED", "SHUTOFF")
}

func srvActIDWait(c *cli.Ctx, id, action string, arg any, want ...string) error {
	if err := srvAction(c, id, action, arg); err != nil {
		return err
	}
	if c.Bool("wait") {
		_, err := srvWait(c, id, want...)
		return err
	}
	return nil
}

func srvShelve(c *cli.Ctx) error {
	return srvEach(c, func(id string) error {
		if err := srvAction(c, id, "shelve", nil); err != nil {
			return err
		}
		if !c.Bool("wait") && !c.Bool("offload") {
			return nil
		}
		o, err := srvWait(c, id, "SHELVED", "SHELVED_OFFLOADED")
		if err != nil || !c.Bool("offload") || o["status"] == "SHELVED_OFFLOADED" {
			return err
		}
		return srvActIDWait(c, id, "shelveOffload", nil, "SHELVED_OFFLOADED")
	})
}

func srvUnshelve(c *cli.Ctx) error {
	body := M{}
	if c.Has("availability-zone") {
		if err := c.RequireMV(svc, "2.77", "--availability-zone"); err != nil {
			return err
		}
		body["availability_zone"] = c.Str("availability-zone")
	}
	if c.Bool("no-availability-zone") {
		if err := c.RequireMV(svc, "2.91", "--no-availability-zone"); err != nil {
			return err
		}
		body["availability_zone"] = nil
	}
	if c.Has("host") {
		if err := c.RequireMV(svc, "2.91", "--host"); err != nil {
			return err
		}
		body["host"] = c.Str("host")
	}
	var arg any
	if len(body) > 0 {
		arg = body
	}
	return srvEach(c, func(id string) error { return srvActIDWait(c, id, "unshelve", arg, "ACTIVE", "SHUTOFF") })
}

func srvPrompt(msg string) (string, error) {
	fmt.Fprint(os.Stderr, msg)
	if term.IsTerminal(int(os.Stdin.Fd())) && strings.Contains(strings.ToLower(msg), "password") {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(line), err
}

func srvSet(c *cli.Ctx) error {
	for flag, mv := range map[string]string{"description": "2.19", "tag": "2.26", "hostname": "2.90"} {
		if c.Has(flag) {
			if err := c.RequireMV(svc, mv, "--"+flag); err != nil {
				return err
			}
		}
	}
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	path := "/servers/" + url.PathEscape(id)
	upd := M{}
	for _, k := range []string{"name", "description", "hostname"} {
		if c.Has(k) {
			upd[k] = c.Str(k)
		}
	}
	if len(upd) > 0 {
		if _, err := c.Put(svc, path, M{"server": upd}); err != nil {
			return err
		}
	}
	if p := c.KVAny("property"); p != nil {
		if _, err := c.Post(svc, path+"/metadata", M{"metadata": p}); err != nil {
			return err
		}
	}
	if st := c.Str("state"); st != "" {
		if !c.Bool("auto-approve") {
			ans, err := srvPrompt("Resetting the server state can make it much harder to recover a server from an error state. Continue? [y/N]: ")
			if err != nil || !strings.HasPrefix(strings.ToLower(ans), "y") {
				return cli.Errorf("server state not changed")
			}
		}
		if err := srvAction(c, id, "os-resetState", M{"state": st}); err != nil {
			return err
		}
	}
	pw, hasPw := c.Str("password"), c.Has("password")
	if c.Bool("root-password") {
		p1, err := srvPrompt("New password: ")
		if err != nil {
			return err
		}
		p2, err := srvPrompt("Retype new password: ")
		if err != nil {
			return err
		}
		if p1 != p2 {
			return cli.Errorf("passwords do not match, password unchanged")
		}
		pw, hasPw = p1, true
	}
	if hasPw {
		if err := srvAction(c, id, "changePassword", M{"adminPass": pw}); err != nil {
			return err
		}
	}
	if c.Bool("no-password") {
		if err := c.Delete(svc, path+"/os-server-password"); err != nil {
			return err
		}
	}
	for _, t := range c.List("tag") {
		if _, err := c.Put(svc, path+"/tags/"+url.PathEscape(t), nil); err != nil {
			return err
		}
	}
	return nil
}

func srvUnset(c *cli.Ctx) error {
	for flag, mv := range map[string]string{"description": "2.19", "tag": "2.26", "all-tags": "2.26"} {
		if c.Has(flag) {
			if err := c.RequireMV(svc, mv, "--"+flag); err != nil {
				return err
			}
		}
	}
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	path := "/servers/" + url.PathEscape(id)
	if c.Bool("all-properties") {
		if _, err := c.Put(svc, path+"/metadata", M{"metadata": M{}}); err != nil {
			return err
		}
	}
	for _, k := range c.List("property") {
		if err := c.Delete(svc, path+"/metadata/"+url.PathEscape(k)); err != nil {
			return err
		}
	}
	if c.Bool("description") {
		if _, err := c.Put(svc, path, M{"server": M{"description": nil}}); err != nil {
			return err
		}
	}
	if c.Bool("all-tags") {
		if err := c.Delete(svc, path+"/tags"); err != nil {
			return err
		}
	}
	for _, t := range c.List("tag") {
		if err := c.Delete(svc, path+"/tags/"+url.PathEscape(t)); err != nil {
			return err
		}
	}
	return nil
}
