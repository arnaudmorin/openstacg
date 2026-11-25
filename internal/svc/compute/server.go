package compute

import (
	"fmt"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"golang.org/x/term"
)

const srvBFV = "N/A (booted from volume)"

var (
	srvPoll     = 2 * time.Second
	srvArg      = cli.Pos("server", "Server (name or ID)")
	srvArgs     = cli.PosMany("server", "Server(s) (name or ID)")
	srvWaitFlag = cli.Bool("wait", "Wait for the operation to complete")
	srvAllFlag  = cli.Bool("all-projects", "Find servers by name in all projects (admin only, env: ALL_PROJECTS)")
	resSnapshot = cli.Res{Svc: "volume", Path: "/snapshots", Key: "snapshot", ListKey: "snapshots", Name: "snapshot", ListPath: "/snapshots/detail"}
	resFIP      = cli.Res{Svc: "network", Path: "/floatingips", Key: "floatingip", ListKey: "floatingips", Name: "floating IP", NameKey: "floating_ip_address"}
)

func init() {
	cli.Register("compute",
		srvSimple("server pause", "Pause server(s)", "pause", true),
		srvSimple("server unpause", "Unpause server(s)", "unpause", true),
		srvSimple("server suspend", "Suspend server(s)", "suspend", true),
		srvSimple("server resume", "Resume server(s)", "resume", true),
		srvSimple("server restore", "Restore soft-deleted server(s)", "restore", true),
		srvSimple("server unlock", "Unlock server(s)", "unlock", true),
		srvSimple("server start", "Start server(s)", "os-start", true, srvAllFlag),
		srvSimple("server stop", "Stop server(s)", "os-stop", true, srvAllFlag),
		srvSimple("server dump create", "Trigger a crash dump in server(s)", "trigger_crash_dump", true),
		srvSimple("server unrescue", "Restore server from rescue mode", "unrescue", false),
		srvSimple("server resize confirm", "Confirm server resize", "confirmResize", false),
		srvSimple("server resize revert", "Revert server resize", "revertResize", false),
		srvSimple("server migration confirm", "Confirm server migration", "confirmResize", false),
		srvSimple("server migration revert", "Revert server migration", "revertResize", false),
		cli.Cmd{
			Name: "server delete", Help: "Delete server(s)", Args: []cli.Arg{srvArgs},
			Flags: []cli.Flag{cli.Bool("force", "Force delete server(s)"), srvAllFlag, srvWaitFlag},
			Run:   srvDelete,
		},
		cli.Cmd{
			Name: "server show", Help: "Show server details", Out: cli.OutShow, Args: []cli.Arg{srvArg},
			Flags: []cli.Flag{cli.Bool("diagnostics", "Show server diagnostics"), cli.Bool("topology", "Include the NUMA topology (2.78)")},
			Excl:  [][]string{{"diagnostics", "topology"}},
			Run:   srvShow,
		},
		cli.Cmd{
			Name: "server lock", Help: "Lock server(s)", Args: []cli.Arg{srvArgs},
			Flags: []cli.Flag{cli.Str("reason", "Reason for locking the server(s) (2.73)")},
			Run: func(c *cli.Ctx) error {
				var arg any
				if c.Has("reason") {
					if err := c.RequireMV(svc, "2.73", "--reason"); err != nil {
						return err
					}
					arg = M{"locked_reason": c.Str("reason")}
				}
				return srvEach(c, func(id string) error { return srvAction(c, id, "lock", arg) })
			},
		},
	)
}

func srvSimple(name, help, action string, many bool, flags ...cli.Flag) cli.Cmd {
	arg := srvArg
	if many {
		arg = srvArgs
	}
	return cli.Cmd{Name: name, Help: help, Args: []cli.Arg{arg}, Flags: flags, Run: func(c *cli.Ctx) error {
		return srvEach(c, func(id string) error { return srvAction(c, id, action, nil) })
	}}
}

func srvAllProjects(c *cli.Ctx) bool {
	if c.Bool("all-projects") {
		return true
	}
	for _, f := range c.Cmd.Flags {
		if f.Name == "all-projects" {
			b, _ := cli.ParseBool(os.Getenv("ALL_PROJECTS"))
			return b
		}
	}
	return false
}

func srvRes(all bool) cli.Res {
	r := resServer
	r.ListPath = "/servers"
	if all {
		r.Query = url.Values{"all_tenants": {"true"}}
	}
	return r
}

func srvID(c *cli.Ctx, ref string) (string, error) {
	return c.FindID(srvRes(srvAllProjects(c)), ref)
}

func srvFind(c *cli.Ctx, ref string) (M, error) {
	r := resServer
	if srvAllProjects(c) {
		r.Query = url.Values{"all_tenants": {"true"}}
	}
	return c.Find(r, ref)
}

func srvEach(c *cli.Ctx, fn func(id string) error) error {
	refs := c.Args("server")
	return c.Each(refs, "server", func(ref string) error {
		id, err := srvID(c, ref)
		if err != nil {
			return err
		}
		return fn(id)
	})
}

func srvAction(c *cli.Ctx, id, action string, arg any) error {
	_, err := srvActionResp(c, id, action, arg)
	return err
}

func srvActionResp(c *cli.Ctx, id, action string, arg any) (M, error) {
	return c.Post(svc, "/servers/"+url.PathEscape(id)+"/action", M{action: arg})
}

func srvTTY() bool { return term.IsTerminal(int(os.Stderr.Fd())) }

func srvWait(c *cli.Ctx, id string, want ...string) (M, error) {
	tty := srvTTY()
	if tty {
		defer fmt.Fprintln(os.Stderr)
	}
	for {
		o, err := c.GetRes(resServer, id)
		if err != nil {
			return nil, err
		}
		st, task := cli.S(o["status"]), cli.S(o["OS-EXT-STS:task_state"])
		if tty {
			msg := st
			if task != "" {
				msg += " (" + task + ")"
			}
			if p := cli.S(o["progress"]); p != "" && p != "0" {
				msg += " " + p + "%"
			}
			fmt.Fprintf(os.Stderr, "\r\x1b[KServer %s: %s", id, msg)
		}
		if task == "" {
			if st == "ERROR" {
				return o, fmt.Errorf("server %s is in ERROR state: %s", id, cli.S(cli.Dig(o, "fault", "message")))
			}
			if len(want) == 0 || slices.Contains(want, st) {
				return o, nil
			}
		}
		time.Sleep(srvPoll)
	}
}

func srvWaitGone(c *cli.Ctx, id string) error {
	for {
		o, err := c.GetRes(resServer, id)
		if cloud.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if cli.S(o["status"]) == "ERROR" && cli.S(o["OS-EXT-STS:task_state"]) == "" {
			return fmt.Errorf("server %s is in ERROR state", id)
		}
		time.Sleep(srvPoll)
	}
}

func srvDelete(c *cli.Ctx) error {
	var ids []string
	err := srvEach(c, func(id string) error {
		var err error
		if c.Bool("force") {
			err = srvAction(c, id, "forceDelete", nil)
		} else {
			err = c.Delete(svc, "/servers/"+url.PathEscape(id))
		}
		if err == nil {
			ids = append(ids, id)
		}
		return err
	})
	if c.Bool("wait") {
		for _, id := range ids {
			if werr := srvWaitGone(c, id); werr != nil {
				return werr
			}
		}
	}
	return err
}

func srvShow(c *cli.Ctx) error {
	o, err := srvFind(c, c.Arg("server"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	if c.Bool("diagnostics") {
		d, err := c.Get(svc, "/servers/"+id+"/diagnostics", nil)
		if err != nil {
			return err
		}
		return c.PrintObj(d)
	}
	if c.Bool("topology") {
		if err := c.RequireMV(svc, "2.78", "--topology"); err != nil {
			return err
		}
		t, err := c.Get(svc, "/servers/"+id+"/topology", nil)
		if err != nil {
			return err
		}
		o["topology"] = t
	}
	return srvPrint(c, o)
}

func srvStructured(c *cli.Ctx) bool {
	f := c.Str("format")
	return f == "json" || f == "yaml"
}

func srvPrint(c *cli.Ctx, o M) error {
	if srvStructured(c) {
		return c.PrintObj(o)
	}
	v := M{}
	for k, x := range o {
		v[k] = x
	}
	delete(v, "links")
	if _, ok := o["addresses"]; ok {
		v["addresses"] = srvAddrLines(o["addresses"])
	}
	if _, ok := o["image"]; ok {
		v["image"] = srvImageID(o)
	}
	if fl, ok := o["flavor"].(M); ok {
		f := M{}
		for k, x := range fl {
			if k != "links" {
				f[k] = x
			}
		}
		if len(f) == 1 && f["id"] != nil {
			v["flavor"] = f["id"]
		} else {
			v["flavor"] = f
		}
	}
	if sg, ok := o["security_groups"]; ok {
		v["security_groups"] = srvPluck(sg, "name")
	}
	if va, ok := o["os-extended-volumes:volumes_attached"]; ok {
		v["os-extended-volumes:volumes_attached"] = srvPluck(va, "id")
	}
	return c.PrintObj(v)
}

func srvPluck(v any, key string) []string {
	out := []string{}
	for _, m := range cli.Maps(v) {
		out = append(out, cli.S(m[key]))
	}
	return out
}

func srvImageID(o M) string {
	if im, ok := o["image"].(M); ok && im["id"] != nil {
		return cli.S(im["id"])
	}
	return srvBFV
}

func srvAddrMap(v any) map[string][]string {
	out := map[string][]string{}
	m, _ := v.(M)
	for net, l := range m {
		out[net] = srvPluck(l, "addr")
	}
	return out
}

func srvAddrLines(v any) []string {
	m := srvAddrMap(v)
	nets := make([]string, 0, len(m))
	for n := range m {
		nets = append(nets, n)
	}
	sort.Strings(nets)
	out := make([]string, len(nets))
	for i, n := range nets {
		out[i] = n + "=" + strings.Join(m[n], ", ")
	}
	return out
}
