package compute

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var conTypes = [][3]string{
	{"novnc", "vnc", "novnc"}, {"xvpvnc", "vnc", "xvpvnc"}, {"spice", "spice", "spice-html5"},
	{"spice-direct", "spice", "spice-direct"}, {"rdp", "rdp", "rdp-html5"}, {"serial", "serial", "serial"}, {"mks", "mks", "webmks"},
}

func init() {
	var conFlags []cli.Flag
	var conExcl []string
	for _, t := range conTypes {
		conFlags = append(conFlags, cli.Bool(t[0], "Show the "+t[2]+" console URL"))
		conExcl = append(conExcl, t[0])
	}
	conFlags[0].Help += " (default)"
	cli.Register("compute",
		cli.Cmd{
			Name: "compute service delete", Help: "Delete compute services",
			Args: []cli.Arg{cli.PosMany("service", "Compute service ID (UUID since microversion 2.53)")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("service"), "compute service", func(id string) error {
					return c.Delete(svc, "/os-services/"+url.PathEscape(id))
				})
			},
		},
		cli.Cmd{
			Name: "compute service list", Help: "List compute services", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("host", "Only services on this host"),
				cli.Str("service", "Only this service binary, e.g. nova-compute"),
				cli.Bool("long", "List more fields"),
			},
			Run: csvcList,
		},
		cli.Cmd{
			Name: "compute service set", Help: "Set compute service properties (microversion 2.53)",
			Args: []cli.Arg{cli.Pos("host", "Host name"), cli.Pos("service", "Service binary, e.g. nova-compute")},
			Flags: []cli.Flag{
				cli.Bool("enable", "Enable the service"),
				cli.Bool("disable", "Disable the service"),
				cli.Str("disable-reason", "Reason for disabling the service (with --disable)"),
				cli.Bool("up", "Unset the forced down state"),
				cli.Bool("down", "Force the service down"),
			},
			Excl: [][]string{{"enable", "disable"}, {"up", "down"}},
			Run:  csvcSet,
		},

		cli.Cmd{
			Name: "console log show", Help: "Show the console output of a server",
			Args:  []cli.Arg{cli.Pos("server", "Server (name or ID)")},
			Flags: []cli.Flag{cli.Int("lines", "Only the last <lines> lines (default: all)")},
			Run:   conLog,
		},
		cli.Cmd{
			Name: "console url show", Help: "Show the remote console URL of a server", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("server", "Server (name or ID)")}, Flags: conFlags, Excl: [][]string{conExcl},
			Run: conURL,
		},
		cli.Cmd{
			Name: "console connection show", Help: "Show the connection info of a console token", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("token", "Console token")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/os-console-auth-tokens/"+url.PathEscape(c.Arg("token")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "console"))
			},
		},

		cli.Cmd{
			Name: "host list", Help: "List hosts (deprecated API, use 'compute service list')", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("zone", "Only hosts in this availability zone")},
			Run:   hostList,
		},
		cli.Cmd{
			Name: "host set", Help: "Set host properties (deprecated API, use 'compute service set')",
			Args: []cli.Arg{cli.Pos("host", "Host name")},
			Flags: []cli.Flag{
				cli.Bool("enable", "Enable the host"),
				cli.Bool("disable", "Disable the host"),
				cli.Bool("enable-maintenance", "Enable maintenance mode"),
				cli.Bool("disable-maintenance", "Disable maintenance mode"),
			},
			Excl: [][]string{{"enable", "disable"}, {"enable-maintenance", "disable-maintenance"}},
			Run:  hostSet,
		},
		cli.Cmd{
			Name: "host show", Help: "Show host resources (deprecated API, use 'hypervisor show')", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("host", "Host name")},
			Run:  hostShow,
		},

		cli.Cmd{
			Name: "hypervisor list", Help: "List hypervisors", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("matching", "Only hypervisors whose hostname contains this string"),
				cli.Int("limit", "Maximum number of hypervisors to return (microversion 2.33)"),
				cli.Str("marker", "Last hypervisor ID of the previous page (microversion 2.33)"),
				cli.Bool("long", "List more fields (before microversion 2.88)"),
			},
			Excl: [][]string{{"matching", "limit"}, {"matching", "marker"}},
			Run:  hvList,
		},
		cli.Cmd{Name: "hypervisor show", Help: "Show hypervisor details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("hypervisor", "Hypervisor (hostname or ID)")}, Run: hvShow},
		cli.Cmd{
			Name: "hypervisor stats show", Help: "Show hypervisor statistics (deprecated API)", Out: cli.OutShow,
			Run: func(c *cli.Ctx) error {
				c.UseMV(svc, "2.1")
				m, err := c.Get(svc, "/os-hypervisors/statistics", nil)
				if err != nil {
					return err
				}
				return c.PrintObj(cli.Sub(m, "hypervisor_statistics"))
			},
		},
	)
}

func csvcList(c *cli.Ctx) error {
	items, err := c.GetAll(svc, "/os-services", "services", cloud.Q("host", c.Str("host"), "binary", c.Str("service")))
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Binary", "binary", "Host", "host", "Zone", "zone", "Status", "status", "State", "state", "Updated At", "updated_at")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Disabled Reason", "disabled_reason")...)
		if c.MVAtLeast(svc, "2.11") {
			cols = append(cols, cli.Cols("Forced Down", "forced_down")...)
		}
	}
	return c.PrintList(items, cols)
}

func csvcSet(c *cli.Ctx) error {
	if c.Has("disable-reason") && !c.Bool("disable") {
		return cli.Errorf("--disable-reason requires --disable")
	}
	body := M{}
	switch {
	case c.Bool("enable"):
		body["status"] = "enabled"
	case c.Bool("disable"):
		body["status"] = "disabled"
		if c.Has("disable-reason") {
			body["disabled_reason"] = c.Str("disable-reason")
		}
	}
	if c.Bool("up") || c.Bool("down") {
		body["forced_down"] = c.Bool("down")
	}
	if len(body) == 0 {
		return nil
	}
	if err := c.RequireMV(svc, "2.53", c.Cmd.Name); err != nil {
		return err
	}
	host, bin := c.Arg("host"), c.Arg("service")
	items, err := c.GetAll(svc, "/os-services", "services", url.Values{"host": {host}, "binary": {bin}})
	if err != nil {
		return err
	}
	if len(items) != 1 {
		return cli.Errorf("found %d compute services for host %q and binary %q", len(items), host, bin)
	}
	_, err = c.Put(svc, "/os-services/"+cli.S(items[0]["id"]), body)
	return err
}

func conLog(c *cli.Ctx) error {
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	body := M{}
	if c.Has("lines") {
		body["length"] = c.Int("lines")
	}
	m, err := c.Post(svc, "/servers/"+sid+"/action", M{"os-getConsoleOutput": body})
	if err != nil {
		return err
	}
	out := cli.S(m["output"])
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	fmt.Fprint(c.Out, out)
	return nil
}

func conURL(c *cli.Ctx) error {
	t := conTypes[0]
	for _, x := range conTypes {
		if c.Bool(x[0]) {
			t = x
		}
	}
	if err := c.RequireMV(svc, "2.6", c.Cmd.Name); err != nil {
		return err
	}
	sid, err := c.FindID(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	m, err := c.Post(svc, "/servers/"+sid+"/remote-consoles", M{"remote_console": M{"protocol": t[1], "type": t[2]}})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, "remote_console"))
}

func hostList(c *cli.Ctx) error {
	c.UseMV(svc, "2.1")
	m, err := c.Get(svc, "/os-hosts", cloud.Q("zone", c.Str("zone")))
	if err != nil {
		return err
	}
	return c.PrintList(cli.Maps(m["hosts"]), cli.Cols("Host Name", "host_name", "Service", "service", "Zone", "zone"))
}

func hostSet(c *cli.Ctx) error {
	body := M{}
	for flag, kv := range map[string][2]string{"enable": {"status", "enable"}, "disable": {"status", "disable"},
		"enable-maintenance": {"maintenance_mode", "enable"}, "disable-maintenance": {"maintenance_mode", "disable"}} {
		if c.Bool(flag) {
			body[kv[0]] = kv[1]
		}
	}
	if len(body) == 0 {
		return nil
	}
	c.UseMV(svc, "2.1")
	_, err := c.Put(svc, "/os-hosts/"+url.PathEscape(c.Arg("host")), body)
	return err
}

func hostShow(c *cli.Ctx) error {
	c.UseMV(svc, "2.1")
	m, err := c.Get(svc, "/os-hosts/"+url.PathEscape(c.Arg("host")), nil)
	if err != nil {
		return err
	}
	var items []M
	for _, r := range cli.Maps(m["host"]) {
		items = append(items, cli.Sub(r, "resource"))
	}
	return c.PrintList(items, cli.Cols("Host", "host", "Project", "project", "CPU", "cpu", "Memory MB", "memory_mb", "Disk GB", "disk_gb"))
}

func hvList(c *cli.Ctx) error {
	if err := xtraMV(c, "2.33", "limit", "marker"); err != nil {
		return err
	}
	q := url.Values{}
	xtraQuery(c, q, "limit", "marker")
	pattern := c.Str("matching")
	newAPI := c.MVAtLeast(svc, "2.53")
	if pattern != "" && newAPI {
		q.Set("hypervisor_hostname_pattern", pattern)
	}
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	items, err := get(svc, "/os-hypervisors/detail", "hypervisors", q)
	if cloud.IsNotFound(err) && pattern != "" {
		items, err = nil, nil
	}
	if err != nil {
		return err
	}
	if pattern != "" && !newAPI {
		var keep []M
		for _, h := range items {
			if strings.Contains(cli.S(h["hypervisor_hostname"]), pattern) {
				keep = append(keep, h)
			}
		}
		items = keep
	}
	cols := cli.Cols("ID", "id", "Hypervisor Hostname", "hypervisor_hostname", "Hypervisor Type", "hypervisor_type", "Host IP", "host_ip", "State", "state")
	if c.Bool("long") && !c.MVAtLeast(svc, "2.88") {
		cols = append(cols, cli.Cols("vCPUs Used", "vcpus_used", "vCPUs", "vcpus", "Memory MB Used", "memory_mb_used", "Memory MB", "memory_mb")...)
	}
	return c.PrintList(items, cols)
}

func hvFind(c *cli.Ctx, ref string) (M, error) {
	if _, err := strconv.ParseUint(ref, 10, 64); err == nil || cli.IsID(ref) {
		o, err := c.GetRes(resHypervisor, ref)
		if cloud.IsNotFound(err) {
			return nil, &cli.NotFoundError{What: "hypervisor", Ref: ref}
		}
		return o, err
	}
	q := url.Values{}
	if c.MVAtLeast(svc, "2.53") {
		q.Set("hypervisor_hostname_pattern", ref)
	}
	items, err := c.GetAll(svc, "/os-hypervisors/detail", "hypervisors", q)
	if err != nil && !cloud.IsNotFound(err) {
		return nil, err
	}
	var found []M
	for _, h := range items {
		if cli.S(h["hypervisor_hostname"]) == ref {
			found = append(found, h)
		}
	}
	switch len(found) {
	case 0:
		return nil, &cli.NotFoundError{What: "hypervisor", Ref: ref}
	case 1:
		return found[0], nil
	}
	return nil, cli.Errorf("%d hypervisors are named %q, use an ID", len(found), ref)
}

func hvShow(c *cli.Ctx) error {
	h, err := hvFind(c, c.Arg("hypervisor"))
	if err != nil {
		return err
	}
	if !c.MVAtLeast(svc, "2.88") {
		m, err := c.Get(svc, "/os-hypervisors/"+cli.S(h["id"])+"/uptime", nil)
		if err != nil && !cloud.IsStatus(err, 501) {
			return err
		}
		h["uptime"] = cli.Dig(m, "hypervisor", "uptime")
	}
	if s, ok := h["uptime"].(string); ok {
		h["uptime"] = strings.TrimSpace(s)
	}
	if s, ok := h["cpu_info"].(string); ok {
		var ci any
		if json.Unmarshal([]byte(s), &ci) == nil {
			h["cpu_info"] = ci
		}
	}
	aggs, err := c.GetAll(svc, "/os-aggregates", "aggregates", nil)
	if err != nil {
		return err
	}
	host := cli.S(cli.Dig(h, "service", "host"))
	names := []any{}
	for _, a := range aggs {
		hosts, _ := a["hosts"].([]any)
		for _, x := range hosts {
			if cli.S(x) == host {
				names = append(names, a["name"])
				break
			}
		}
	}
	h["aggregates"] = names
	return c.PrintObj(h)
}
