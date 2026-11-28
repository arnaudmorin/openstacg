package compute

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	tag := cli.Str("tag", "Tag for the attached interface")
	cli.Register("compute",
		cli.Cmd{
			Name: "server add fixed ip", Help: "Add a fixed IP address to server", Out: cli.OutShow,
			Args:  []cli.Arg{srvArg, cli.Pos("network", "Network to allocate the fixed IP address from (name or ID)")},
			Flags: []cli.Flag{cli.Str("fixed-ip-address", "Requested fixed IP address"), tag},
			Run:   func(c *cli.Ctx) error { return srvAddInterface(c, "network", true) },
		},
		cli.Cmd{
			Name: "server add network", Help: "Add network to server",
			Args:  []cli.Arg{srvArg, cli.Pos("network", "Network to add (name or ID)")},
			Flags: []cli.Flag{tag},
			Run:   func(c *cli.Ctx) error { return srvAddInterface(c, "network", false) },
		},
		cli.Cmd{
			Name: "server add port", Help: "Add port to server",
			Args:  []cli.Arg{srvArg, cli.Pos("port", "Port to add (name or ID)")},
			Flags: []cli.Flag{tag},
			Run:   func(c *cli.Ctx) error { return srvAddInterface(c, "port", false) },
		},
		cli.Cmd{
			Name: "server remove port", Help: "Remove port from server",
			Args: []cli.Arg{srvArg, cli.Pos("port", "Port to remove (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := srvID(c, c.Arg("server"))
				if err != nil {
					return err
				}
				pid, err := c.FindID(resPort, c.Arg("port"))
				if err != nil {
					return err
				}
				return c.Delete(svc, "/servers/"+id+"/os-interface/"+pid)
			},
		},
		cli.Cmd{
			Name: "server remove network", Help: "Remove all ports of a network from server",
			Args: []cli.Arg{srvArg, cli.Pos("network", "Network to remove (name or ID)")},
			Run:  srvRemoveNetwork,
		},
		cli.Cmd{
			Name: "server remove fixed ip", Help: "Remove a fixed IP address from server",
			Args: []cli.Arg{srvArg, cli.Pos("ip-address", "Fixed IP address to remove")},
			Run:  srvRemoveFixedIP,
		},
		cli.Cmd{
			Name: "server add floating ip", Help: "Add floating IP address to server",
			Args:  []cli.Arg{srvArg, cli.Pos("ip-address", "Floating IP address")},
			Flags: []cli.Flag{cli.Str("fixed-ip-address", "Fixed IP address to associate the floating IP with (default: first usable port)")},
			Run:   srvAddFloatingIP,
		},
		cli.Cmd{
			Name: "server remove floating ip", Help: "Remove floating IP address from server",
			Args: []cli.Arg{srvArg, cli.Pos("ip-address", "Floating IP address")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resFIP, c.Arg("ip-address"))
				if err != nil {
					return err
				}
				_, err = c.Put("network", "/floatingips/"+id, M{"floatingip": M{"port_id": nil}})
				return err
			},
		},
		cli.Cmd{
			Name: "server add security group", Help: "Add security group(s) to server",
			Args: []cli.Arg{srvArg, cli.PosMany("group", "Security group(s) (name or ID)")},
			Run:  func(c *cli.Ctx) error { return srvSecGroups(c, "addSecurityGroup") },
		},
		cli.Cmd{
			Name: "server remove security group", Help: "Remove security group(s) from server",
			Args: []cli.Arg{srvArg, cli.PosMany("group", "Security group(s) (name or ID)")},
			Run:  func(c *cli.Ctx) error { return srvSecGroups(c, "removeSecurityGroup") },
		},
		cli.Cmd{
			Name: "server add volume", Help: "Attach a volume to server", Out: cli.OutShow,
			Args: []cli.Arg{srvArg, cli.Pos("volume", "Volume (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("device", "Device name inside the server (e.g. /dev/vdb)"),
				cli.Str("tag", "Tag for the attached volume"),
				cli.Bool("enable-delete-on-termination", "Delete the volume with the server"),
				cli.Bool("disable-delete-on-termination", "Do not delete the volume with the server"),
			},
			Excl: [][]string{{"enable-delete-on-termination", "disable-delete-on-termination"}},
			Run:  srvAddVolume,
		},
		cli.Cmd{
			Name: "server remove volume", Help: "Detach a volume from server",
			Args: []cli.Arg{srvArg, cli.Pos("volume", "Volume (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := srvID(c, c.Arg("server"))
				if err != nil {
					return err
				}
				vid, err := c.FindID(resVolume, c.Arg("volume"))
				if err != nil {
					return err
				}
				return c.Delete(svc, "/servers/"+id+"/os-volume_attachments/"+vid)
			},
		},
		cli.Cmd{
			Name: "server ssh", Help: "SSH to server",
			Args: []cli.Arg{srvArg, cli.PosAny("ssh-args", "Extra ssh arguments (after --)")},
			Flags: []cli.Flag{
				cli.Bool("ipv4", "Use only IPv4 addresses"),
				cli.Bool("ipv6", "Use only IPv6 addresses"),
				cli.Bool("public", "Use the public (floating) IP address (default)"),
				cli.Bool("private", "Use the private (fixed) IP address"),
				cli.Str("address-type", "Use the address of this network or type (public, private, <network>)"),
			},
			Excl: [][]string{{"ipv4", "ipv6"}, {"public", "private", "address-type"}},
			Run:  srvSSH,
		},
	)
}

func srvAddInterface(c *cli.Ctx, kind string, show bool) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	body := M{}
	if kind == "port" {
		body["port_id"], err = c.FindID(resPort, c.Arg("port"))
	} else {
		body["net_id"], err = c.FindID(resNetwork, c.Arg("network"))
	}
	if err != nil {
		return err
	}
	if c.Has("fixed-ip-address") {
		body["fixed_ips"] = []any{M{"ip_address": c.Str("fixed-ip-address")}}
	}
	if c.Has("tag") {
		body["tag"] = c.Str("tag")
	}
	r, err := c.Post(svc, "/servers/"+id+"/os-interface", M{"interfaceAttachment": body})
	if err != nil || !show {
		return err
	}
	return c.PrintObj(cli.Sub(r, "interfaceAttachment"))
}

func srvRemoveNetwork(c *cli.Ctx) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	nid, err := c.FindID(resNetwork, c.Arg("network"))
	if err != nil {
		return err
	}
	ports, err := c.GetAll("network", "/ports", "ports", url.Values{"device_id": {id}, "network_id": {nid}, "fields": {"id"}})
	if err != nil {
		return err
	}
	for _, p := range ports {
		if err := c.Delete(svc, "/servers/"+id+"/os-interface/"+cli.S(p["id"])); err != nil && !cloud.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func srvServerPorts(c *cli.Ctx, id string, q url.Values) ([]M, error) {
	q.Set("device_id", id)
	return c.GetAll("network", "/ports", "ports", q)
}

func srvRemoveFixedIP(c *cli.Ctx) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	ip := c.Arg("ip-address")
	ports, err := srvServerPorts(c, id, url.Values{"fixed_ips": {"ip_address=" + ip}})
	if err != nil {
		return err
	}
	if len(ports) == 0 {
		return cli.Errorf("no port of server %s has the fixed IP %s", c.Arg("server"), ip)
	}
	p := ports[0]
	keep := []any{}
	for _, f := range cli.Maps(p["fixed_ips"]) {
		if cli.S(f["ip_address"]) != ip {
			keep = append(keep, f)
		}
	}
	_, err = c.Put("network", "/ports/"+cli.S(p["id"]), M{"port": M{"fixed_ips": keep}})
	return err
}

func srvAddFloatingIP(c *cli.Ctx) error {
	fip, err := c.FindID(resFIP, c.Arg("ip-address"))
	if err != nil {
		return err
	}
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	q := url.Values{"fields": {"id", "fixed_ips"}}
	fixed := c.Str("fixed-ip-address")
	if fixed != "" {
		q.Set("fixed_ips", "ip_address="+fixed)
	}
	ports, err := srvServerPorts(c, id, q)
	if err != nil {
		return err
	}
	if len(ports) == 0 {
		if fixed != "" {
			return cli.Errorf("no port of server %s has the fixed IP %s", c.Arg("server"), fixed)
		}
		return cli.Errorf("no port attached to server %s", c.Arg("server"))
	}
	path := "/floatingips/" + fip
	if fixed != "" {
		_, err = c.Put("network", path, M{"floatingip": M{"port_id": ports[0]["id"], "fixed_ip_address": fixed}})
		return err
	}
	for _, p := range ports {
		_, err = c.Put("network", path, M{"floatingip": M{"port_id": p["id"]}})
		if !cloud.IsNotFound(err) {
			return err
		}
		c.Info("skipped port %s: not reachable from the floating IP network", cli.S(p["id"]))
	}
	return err
}

func srvSecGroups(c *cli.Ctx, action string) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	return c.Each(c.Args("group"), "security group", func(g string) error {
		return srvAction(c, id, action, M{"name": g})
	})
}

func srvAddVolume(c *cli.Ctx) error {
	id, err := srvID(c, c.Arg("server"))
	if err != nil {
		return err
	}
	vid, err := c.FindID(resVolume, c.Arg("volume"))
	if err != nil {
		return err
	}
	body := M{"volumeId": vid}
	if c.Has("device") {
		body["device"] = c.Str("device")
	}
	if c.Has("tag") {
		body["tag"] = c.Str("tag")
	}
	if c.Bool("enable-delete-on-termination") || c.Bool("disable-delete-on-termination") {
		body["delete_on_termination"] = c.Bool("enable-delete-on-termination")
	}
	r, err := c.Post(svc, "/servers/"+id+"/os-volume_attachments", M{"volumeAttachment": body})
	if err != nil {
		return err
	}
	if _, ok := r["volumeAttachment"]; !ok {
		// 2.101+ attaches asynchronously and returns 202 without a body
		if r, err = waitAttachment(c, id, vid); err != nil {
			return err
		}
	}
	return c.PrintObj(cli.Sub(r, "volumeAttachment"))
}

func waitAttachment(c *cli.Ctx, sid, vid string) (M, error) {
	deadline := time.Now().Add(attachTimeout)
	for {
		r, err := c.Get(svc, "/servers/"+sid+"/os-volume_attachments/"+vid, nil)
		if !cloud.IsNotFound(err) {
			return r, err
		}
		if time.Now().After(deadline) {
			return nil, cli.Errorf("volume %s is still not attached to server %s after %s, see 'server event list %s'", vid, sid, attachTimeout, sid)
		}
		time.Sleep(time.Second)
	}
}

func srvSSH(c *cli.Ctx) error {
	s, err := srvFind(c, c.Arg("server"))
	if err != nil {
		return err
	}
	args := c.Args("ssh-args")
	fam := []string{"4", "6"}
	if c.Bool("ipv4") || slices.Contains(args, "-4") {
		fam = []string{"4"}
	} else if c.Bool("ipv6") || slices.Contains(args, "-6") {
		fam = []string{"6"}
	}
	typ := "public"
	if c.Bool("private") {
		typ = "private"
	} else if c.Has("address-type") {
		typ = c.Str("address-type")
	}
	ip := srvPickAddr(cli.Sub(s, "addresses"), typ, fam)
	if ip == "" {
		return cli.Errorf("no %s IPv%s address found", typ, strings.Join(fam, "/"))
	}
	cmd := exec.Command("ssh", append([]string{ip}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return &cli.ExitError{Code: ee.ExitCode()}
	}
	return err
}

func srvPickAddr(addrs M, typ string, fam []string) string {
	for _, a := range cli.Maps(addrs[typ]) {
		if slices.Contains(fam, cli.S(a["version"])) {
			return cli.S(a["addr"])
		}
	}
	ipType := map[string]string{"public": "floating", "private": "fixed"}[typ]
	nets := make([]string, 0, len(addrs))
	for n := range addrs {
		nets = append(nets, n)
	}
	sort.Strings(nets)
	for _, n := range nets {
		for _, a := range cli.Maps(addrs[n]) {
			if ipType != "" && cli.S(a["OS-EXT-IPS:type"]) == ipType && slices.Contains(fam, cli.S(a["version"])) {
				return cli.S(a["addr"])
			}
		}
	}
	return ""
}
