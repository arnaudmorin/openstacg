package compute

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var resShare = cli.Res{Svc: "shared-file-system", Path: "/shares", Key: "share", ListKey: "shares", Name: "share", ListPath: "/shares/detail"}

func init() {
	srvVol := []cli.Arg{srvArg, cli.Pos("volume", "Volume (name or ID)")}
	srvShare := []cli.Arg{srvArg, cli.Pos("share", "Share (name or ID)")}
	cli.Register("compute",
		cli.Cmd{
			Name: "server share list", Help: "List the shares attached to a server", Out: cli.OutList,
			Args: []cli.Arg{srvArg},
			Run: func(c *cli.Ctx) error {
				id, err := shrServer(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+id+"/shares", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["shares"]), cli.Cols("Share ID", "share_id", "Status", "status", "Tag", "tag"))
			},
		},
		cli.Cmd{
			Name: "server share show", Help: "Show a share attachment of a server", Out: cli.OutShow,
			Args: srvShare,
			Run: func(c *cli.Ctx) error {
				id, sh, err := shrIDs(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+id+"/shares/"+sh, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "share"))
			},
		},
		cli.Cmd{
			Name: "server add share", Help: "Attach a share to a stopped server", Out: cli.OutShow,
			Args:  srvShare,
			Flags: []cli.Flag{cli.Str("tag", "Tag used to mount the share in the server (default: the share ID)")},
			Run: func(c *cli.Ctx) error {
				id, sh, err := shrIDs(c)
				if err != nil {
					return err
				}
				body := M{"share_id": sh}
				if c.Has("tag") {
					body["tag"] = c.Str("tag")
				}
				m, err := c.Post(svc, "/servers/"+id+"/shares", M{"share": body})
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "share"))
			},
		},
		cli.Cmd{
			Name: "server remove share", Help: "Detach a share from a stopped server",
			Args: srvShare,
			Run: func(c *cli.Ctx) error {
				id, sh, err := shrIDs(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, "/servers/"+id+"/shares/"+sh)
			},
		},

		cli.Cmd{
			Name: "server interface list", Help: "List the network interfaces of a server", Out: cli.OutList,
			Args: []cli.Arg{srvArg},
			Run: func(c *cli.Ctx) error {
				id, err := srvID(c, c.Arg("server"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+id+"/os-interface", nil)
				if err != nil {
					return err
				}
				cols := cli.Cols("Port ID", "port_id", "Port State", "port_state", "Network ID", "net_id", "MAC Address", "mac_addr")
				cols = append(cols, cli.Col{Title: "IP Addresses", Key: "fixed_ips", Fmt: func(v any, _ M) any { return srvPluck(v, "ip_address") }})
				cols = append(cols, cli.Cols("Tag", "tag")...)
				return c.PrintList(cli.Maps(m["interfaceAttachments"]), cols)
			},
		},
		cli.Cmd{
			Name: "server interface show", Help: "Show a network interface of a server", Out: cli.OutShow,
			Args: []cli.Arg{srvArg, cli.Pos("port", "Port (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := srvID(c, c.Arg("server"))
				if err != nil {
					return err
				}
				pid, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+id+"/os-interface/"+pid, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "interfaceAttachment"))
			},
		},

		cli.Cmd{
			Name: "server security group list", Help: "List the security groups of a server", Out: cli.OutList,
			Args: []cli.Arg{srvArg},
			Run: func(c *cli.Ctx) error {
				id, err := srvID(c, c.Arg("server"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+id+"/os-security-groups", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["security_groups"]), cli.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "tenant_id"))
			},
		},

		cli.Cmd{
			Name: "server password show", Help: "Show the encrypted admin password of a server",
			Args:  []cli.Arg{srvArg},
			Flags: []cli.Flag{cli.Str("private-key", "Decrypt the password with this PEM RSA private key").Meta("<file>")},
			Run:   srvPasswordShow,
		},
		cli.Cmd{
			Name: "server inject network info", Help: "Inject network information into server(s) (admin only)",
			Args: []cli.Arg{srvArgs},
			Run: func(c *cli.Ctx) error {
				return srvEach(c, func(id string) error { return srvAction(c, id, "injectNetworkInfo", nil) })
			},
		},

		cli.Cmd{
			Name: "server volume show", Help: "Show a volume attachment of a server", Out: cli.OutShow, Args: srvVol,
			Run: func(c *cli.Ctx) error {
				sid, vid, err := volIDs(c, c.Arg("volume"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/servers/"+sid+"/os-volume_attachments/"+vid, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "volumeAttachment"))
			},
		},
		cli.Cmd{
			Name: "server volume swap", Help: "Swap an attached volume for another one (admin only)",
			Args: append(srvVol, cli.Pos("new-volume", "Volume to attach instead (name or ID)")),
			Run: func(c *cli.Ctx) error {
				sid, vid, err := volIDs(c, c.Arg("volume"))
				if err != nil {
					return err
				}
				nid, err := c.FindID(resVolume, c.Arg("new-volume"))
				if err != nil {
					return err
				}
				_, err = c.Put(svc, "/servers/"+sid+"/os-volume_attachments/"+vid, M{"volumeAttachment": M{"volumeId": nid}})
				return err
			},
		},

		cli.Cmd{
			Name: "usage audit log show", Help: "Show the server usage audit logs (admin only)", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Str("before", "Show the audit period ending before this time, e.g. '2026-01-20 10:00:00'").Meta("<time>")},
			Run: func(c *cli.Ctx) error {
				path, key := "/os-instance_usage_audit_log", "instance_usage_audit_logs"
				if c.Has("before") {
					path, key = path+"/"+url.PathEscape(c.Str("before")), "instance_usage_audit_log"
				}
				m, err := c.Get(svc, path, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, key))
			},
		},
	)
}

func shrServer(c *cli.Ctx) (string, error) {
	return srvID(c, c.Arg("server"))
}

func shrIDs(c *cli.Ctx) (string, string, error) {
	id, err := shrServer(c)
	if err != nil {
		return "", "", err
	}
	ref := c.Arg("share")
	if cli.IsID(ref) {
		return id, ref, nil
	}
	var last error
	for _, s := range []string{"shared-file-system", "sharev2"} {
		r := resShare
		r.Svc = s
		sh, err := c.FindID(r, ref)
		if err == nil {
			return id, sh, nil
		}
		last = err
		if _, ok := err.(*cli.NotFoundError); ok {
			break
		}
	}
	return "", "", last
}

func volIDs(c *cli.Ctx, vol string) (string, string, error) {
	sid, err := srvID(c, c.Arg("server"))
	if err != nil {
		return "", "", err
	}
	vid, err := c.FindID(resVolume, vol)
	return sid, vid, err
}

func srvPasswordShow(c *cli.Ctx) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	m, err := c.Get(svc, "/servers/"+id+"/os-server-password", nil)
	if err != nil {
		return err
	}
	pw := cli.S(m["password"])
	if pw == "" {
		return nil
	}
	if !c.Has("private-key") {
		fmt.Fprintln(c.Out, pw)
		return nil
	}
	key, err := srvRSAKey(c.Str("private-key"))
	if err != nil {
		return err
	}
	enc, err := base64.StdEncoding.DecodeString(pw)
	if err != nil {
		return cli.Errorf("cannot decode the password: %v", err)
	}
	plain, err := rsa.DecryptPKCS1v15(nil, key, enc)
	if err != nil {
		return cli.Errorf("cannot decrypt the password: %v", err)
	}
	fmt.Fprintln(c.Out, string(plain))
	return nil
}

func srvRSAKey(path string) (*rsa.PrivateKey, error) {
	data, err := cli.ReadFile(kpExpand(path))
	if err != nil {
		return nil, err
	}
	b, _ := pem.Decode(data)
	if b == nil {
		return nil, cli.Errorf("%s: no PEM data found", path)
	}
	if k, err := x509.ParsePKCS1PrivateKey(b.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, cli.Errorf("%s: not a PKCS#1 or PKCS#8 RSA private key (convert with ssh-keygen -p -m PEM)", path)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, cli.Errorf("%s: not an RSA private key", path)
	}
	return rk, nil
}
