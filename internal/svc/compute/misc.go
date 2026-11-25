package compute

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
)

func init() {
	r := app.Register
	r("compute agent create", agentCreate)
	r("compute agent delete", agentDelete)
	r("compute agent list", agentList)
	r("compute agent set", agentSet)
	r("compute service delete", serviceDelete)
	r("compute service list", serviceList)
	r("compute service set", serviceSet)
	r("console log show", consoleLogShow)
	r("console url show", consoleURLShow)
	r("console connection show", consoleConnectionShow)
	r("host list", hostList)
	r("host set", hostSet)
	r("host show", hostShow)
	r("hypervisor list", hypervisorList)
	r("hypervisor show", hypervisorShow)
	r("hypervisor stats show", hypervisorStatsShow)
}

// raw requests pinned to microversion 2.1 (compute_client.get(..., microversion='2.1'))
func req21(c *app.Ctx, method, path string, body any) (M, error) {
	r, err := c.Request(svc, method, path, body, nil, cloud.MicroversionHeaders(svc, "2.1"))
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

// ---------------- agents ----------------

func agentCreate(c *app.Ctx) (any, error) {
	a := c.Args
	data := M{"agent": M{"hypervisor": a.Str("hypervisor"), "os": a.Str("os"), "architecture": a.Str("architecture"), "version": a.Str("version"), "url": a.Str("url"), "md5hash": a.Str("md5hash")}}
	r, err := req21(c, "POST", "/os-agents", data)
	if err != nil {
		return nil, err
	}
	ag, _ := r["agent"].(M)
	return app.ShowMap(ag), nil
}

func agentDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("id"), "Failed to delete agent with ID '%s': %s", "%d of %d agents failed to delete.", func(id string) error {
		_, err := req21(c, "DELETE", "/os-agents/"+id, nil)
		return err
	})
}

func agentList(c *app.Ctx) (any, error) {
	path := "/os-agents"
	if c.Args.Truthy("hypervisor") {
		path += "?hypervisor=" + c.Args.Str("hypervisor")
	}
	r, err := req21(c, "GET", path, nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(app.ToMaps(r["agents"]), []app.Col{{Header: "Agent ID"}, {Header: "Hypervisor"}, {Header: "OS"}, {Header: "Architecture"}, {Header: "Version"}, {Header: "Md5Hash"}, {Header: "URL"}}), nil
}

func agentSet(c *app.Ctx) (any, error) {
	a := c.Args
	r, err := req21(c, "GET", "/os-agents", nil)
	if err != nil {
		return nil, err
	}
	var data M
	for _, ag := range app.ToMaps(r["agents"]) {
		if app.Str(ag["agent_id"]) == a.Str("id") {
			data = M{"version": ag["version"], "url": ag["url"], "md5hash": ag["md5hash"]}
			break
		}
	}
	if data == nil {
		return nil, app.Errorf("No agent with a ID of '%s' exists.", a.Str("id"))
	}
	for _, k := range []string{"version", "url", "md5hash"} {
		if a.Truthy(k) {
			data[k] = a.Str(k)
		}
	}
	_, err = req21(c, "PUT", "/os-agents/"+a.Str("id"), M{"para": data})
	return nil, err
}

// ---------------- services ----------------

func serviceDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("service"), "Failed to delete compute service with ID '%s': %s", "%d of %d compute services failed to delete.", func(s string) error {
		return c.Delete(svc, "/os-services/"+s)
	})
}

func listServices(c *app.Ctx, host, binary string) ([]M, error) {
	data, err := c.List(svc, "/os-services", "services", cloud.Q("binary", binary, "host", host))
	if err != nil {
		return nil, err
	}
	return app.SDKList("compute.Service", data), nil
}

func serviceList(c *app.Ctx) (any, error) {
	a := c.Args
	data, err := listServices(c, a.Str("host"), a.Str("service"))
	if err != nil {
		return nil, err
	}
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Binary", Key: "binary"}, {Header: "Host", Key: "host"}, {Header: "Zone", Key: "availability_zone"},
		{Header: "Status", Key: "status"}, {Header: "State", Key: "state"}, {Header: "Updated At", Key: "updated_at"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Disabled Reason", Key: "disabled_reason"})
		if c.SupportsMV(svc, "2.11") {
			cols = append(cols, app.Col{Header: "Forced Down", Key: "is_forced_down"})
		}
	}
	return app.MakeListNone(data, cols), nil
}

func serviceSet(c *app.Ctx) (any, error) {
	a := c.Args
	host, binary := a.Str("host"), a.Str("service")
	if (a.Bool("enable") || !a.Bool("disable")) && a.Truthy("disable_reason") {
		return nil, app.Errorf("Cannot specify option --disable-reason without --disable specified.")
	}
	newAPI := c.SupportsMV(svc, "2.53")
	serviceID := ""
	if newAPI {
		ss, err := listServices(c, host, binary)
		if err != nil {
			return nil, err
		}
		if len(ss) == 0 {
			return nil, app.Errorf("Compute service for host \"%s\" and binary \"%s\" not found.", host, binary)
		}
		if len(ss) > 1 {
			return nil, app.Errorf("Multiple compute services found for host \"%s\" and binary \"%s\". Unable to proceed.", host, binary)
		}
		serviceID = app.Str(ss[0]["id"])
	}
	update := func(action string, body M) error {
		if newAPI {
			_, err := c.Put(svc, "/os-services/"+serviceID, body)
			return err
		}
		body["host"], body["binary"] = host, binary
		_, err := c.Put(svc, "/os-services/"+action, body)
		return err
	}
	result := 0
	if a.Bool("enable") || a.Bool("disable") {
		var err error
		enabled := !a.Bool("disable")
		if enabled {
			err = update("enable", M{"status": "enabled"})
		} else if a.Truthy("disable_reason") {
			err = update("disable-log-reason", M{"status": "disabled", "disabled_reason": a.Str("disable_reason")})
		} else {
			err = update("disable", M{"status": "disabled"})
		}
		if err != nil {
			st := "disabled"
			if enabled {
				st = "enabled"
			}
			c.Error("Failed to set service status to %s", st)
			result++
		}
	}
	if a.Bool("up") || a.Bool("down") {
		down := a.Bool("down")
		if !c.SupportsMV(svc, "2.11") {
			return nil, app.Errorf("--os-compute-api-version 2.11 or later is required")
		}
		if err := update("force-down", M{"forced_down": down}); err != nil {
			st := "up"
			if down {
				st = "down"
			}
			c.Error("Failed to set service state to %s", st)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("Compute service %s of host %s failed to set.", binary, host)
	}
	return nil, nil
}

// ---------------- console ----------------

func consoleLogShow(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	body := M{}
	if c.Args.IsSet("lines") {
		body["length"] = c.Args.Int("lines")
	}
	r, err := c.Action(svc, "/servers/"+app.Str(s["id"])+"/action", M{"os-getConsoleOutput": body})
	if err != nil {
		return nil, err
	}
	data := app.Str(r["output"])
	if data != "" && !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	if r["output"] == nil {
		data = "None"
	}
	fmt.Fprint(c.Out, data)
	return nil, nil
}

var consoleProtocols = map[string]string{"novnc": "vnc", "xvpvnc": "vnc", "spice-html5": "spice", "spice-direct": "spice", "rdp-html5": "rdp", "serial": "serial", "webmks": "mks"}

func consoleURLShow(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	t := c.Args.Str("url_type")
	var d M
	if c.SupportsMV(svc, "2.6") {
		o, err := c.PostKey(svc, "/servers/"+app.Str(s["id"])+"/remote-consoles", "remote_console", M{"remote_console": M{"protocol": consoleProtocols[t], "type": t}})
		if err != nil {
			return nil, err
		}
		d = app.SDK("compute.ServerRemoteConsole", o)
	} else {
		action := map[string]string{"novnc": "os-getVNCConsole", "xvpvnc": "os-getVNCConsole", "spice-html5": "os-getSPICEConsole", "rdp-html5": "os-getRDPConsole", "serial": "os-getSerialConsole"}[t]
		r, err := c.Action(svc, "/servers/"+app.Str(s["id"])+"/action", M{action: M{"type": t}})
		if err != nil {
			return nil, err
		}
		d, _ = r["console"].(M)
	}
	return app.SDKShow(d, nil, []string{"id", "links", "location", "name"}, nil), nil
}

func consoleConnectionShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/os-console-auth-tokens/"+c.Args.Str("token"), "console", nil)
	if err != nil {
		return nil, err
	}
	return app.SDKShow(app.SDK("compute.ConsoleAuthToken", o), nil, []string{"id", "location", "name"}, nil), nil
}

// ---------------- hosts ----------------

func hostList(c *app.Ctx) (any, error) {
	c.Warn("API has been deprecated; consider using 'hypervisor list' instead.")
	r, err := req21(c, "GET", "/os-hosts", nil)
	if err != nil {
		return nil, err
	}
	var hosts []M
	for _, h := range app.ToMaps(r["hosts"]) {
		if c.Args.IsSet("zone") && app.Str(h["zone"]) != c.Args.Str("zone") {
			continue
		}
		hosts = append(hosts, h)
	}
	return app.MakeList(hosts, []app.Col{{Header: "Host Name"}, {Header: "Service"}, {Header: "Zone"}}), nil
}

func hostSet(c *app.Ctx) (any, error) {
	a := c.Args
	c.Warn("API has been deprecated; consider using 'compute service set' instead.")
	data := M{}
	if a.Bool("enable") {
		data["status"] = "enable"
	}
	if a.Bool("disable") {
		data["status"] = "disable"
	}
	if a.Bool("enable_maintenance") {
		data["maintenance_mode"] = "enable"
	}
	if a.Bool("disable_maintenance") {
		data["maintenance_mode"] = "disable"
	}
	if len(data) == 0 {
		return nil, nil
	}
	_, err := req21(c, "PUT", "/os-hosts/"+a.Str("host"), data)
	return nil, err
}

func hostShow(c *app.Ctx) (any, error) {
	c.Warn("API has been deprecated; consider using 'hypervisor show' instead.")
	r, err := req21(c, "GET", "/os-hosts/"+c.Args.Str("host"), nil)
	if err != nil {
		return nil, err
	}
	var data []M
	for _, res := range app.ToMaps(r["host"]) {
		if m, ok := res["resource"].(M); ok {
			data = append(data, m)
		}
	}
	return app.MakeList(data, []app.Col{{Header: "Host"}, {Header: "Project"}, {Header: "CPU"}, {Header: "Memory MB"}, {Header: "Disk GB"}}), nil
}

// ---------------- hypervisors ----------------

func hypervisorList(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("matching") && (a.Truthy("marker") || a.Truthy("limit")) {
		return nil, app.Errorf("--matching is not compatible with --marker or --limit")
	}
	q := url.Values{}
	for _, k := range []string{"marker", "limit"} {
		if a.Truthy(k) {
			if !c.SupportsMV(svc, "2.33") {
				return nil, app.Errorf("--os-compute-api-version 2.33 or greater is required to support the --%s option", k)
			}
			q.Set(k, a.Str(k))
		}
	}
	if a.Truthy("matching") {
		q.Set("hypervisor_hostname_pattern", a.Str("matching"))
	}
	data, err := c.List(svc, "/os-hypervisors/detail", "hypervisors", q)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.Hypervisor", data)
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Hypervisor Hostname", Key: "name"}, {Header: "Hypervisor Type", Key: "hypervisor_type"}, {Header: "Host IP", Key: "host_ip"}, {Header: "State", Key: "state"}}
	if a.Bool("long") && !c.SupportsMV(svc, "2.88") {
		cols = append(cols, app.Col{Header: "vCPUs Used", Key: "vcpus_used"}, app.Col{Header: "vCPUs", Key: "vcpus"}, app.Col{Header: "Memory MB Used", Key: "memory_used"}, app.Col{Header: "Memory MB", Key: "memory_size"})
	}
	return app.MakeListNone(data, cols), nil
}

var uptimeRe = regexp.MustCompile(`\s*(.+)\sup\s+(.+),\s+(.+)\susers?,\s+load average:\s(.+)`)

func hypervisorShow(c *app.Ctx) (any, error) {
	f := app.Finder{Svc: svc, Path: "/os-hypervisors", Key: "hypervisor", ListKey: "hypervisors", Resource: "Hypervisor", NameKey: "hypervisor_hostname", NoNameFilter: true}
	hv, err := c.Find(f, c.Args.Str("hypervisor"))
	if err != nil {
		return nil, err
	}
	o, err := c.GetKey(svc, "/os-hypervisors/"+app.Str(hv["id"]), "hypervisor", nil)
	if err != nil {
		return nil, err
	}
	h := app.SDK("compute.Hypervisor", o)
	aggs, err := c.List(svc, "/os-aggregates", "aggregates", nil)
	if err != nil {
		return nil, err
	}
	sd, _ := h["service_details"].(M)
	members := []any{}
	if len(aggs) > 0 {
		host := app.Str(sd["host"])
		cell := ""
		if strings.Contains(host, "@") {
			cell, host, _ = strings.Cut(host, "@")
		}
		for _, ag := range aggs {
			name := app.Str(ag["name"])
			in := false
			for _, x := range app.Slice(ag["hosts"]) {
				if app.Str(x) == host {
					in = true
				}
			}
			if in && (cell == "" || strings.Contains(name, cell)) {
				members = append(members, ag["name"])
			}
		}
	}
	h["aggregates"] = members
	var uptime string
	if c.SupportsMV(svc, "2.88") {
		uptime = app.Str(h["uptime"])
		delete(h, "uptime")
	} else {
		delete(h, "uptime")
		r, err := c.Get(svc, "/os-hypervisors/"+app.Str(h["id"])+"/uptime", nil)
		if err != nil {
			if he, ok := err.(*cloud.HTTPError); !ok || he.Status != 501 {
				return nil, err
			}
		} else {
			hu, _ := r["hypervisor"].(M)
			uptime = app.Str(hu["uptime"])
		}
	}
	if m := uptimeRe.FindStringSubmatch(uptime); m != nil {
		h["host_time"], h["uptime"], h["users"], h["load_average"] = m[1], m[2], m[3], m[4]
	}
	h["service_id"] = sd["id"]
	h["service_host"] = sd["host"]
	delete(h, "service_details")
	if !c.SupportsMV(svc, "2.28") {
		var ci any = M{}
		if s := app.Str(h["cpu_info"]); s != "" {
			json.Unmarshal([]byte(s), &ci)
		}
		h["cpu_info"] = ci
	}
	cm := map[string]string{"name": "hypervisor_hostname"}
	hidden := []string{"location", "servers"}
	if c.SupportsMV(svc, "2.88") {
		hidden = append(hidden, "current_workload", "disk_available", "local_disk_free", "local_disk_size", "local_disk_used", "memory_free", "memory_size", "memory_used", "running_vms", "vcpus_used", "vcpus")
	} else {
		for k, v := range map[string]string{"disk_available": "disk_available_least", "local_disk_free": "free_disk_gb", "local_disk_size": "local_gb", "local_disk_used": "local_gb_used", "memory_free": "free_ram_mb", "memory_used": "memory_mb_used", "memory_size": "memory_mb"} {
			cm[k] = v
		}
	}
	return app.SDKShow(h, cm, hidden, map[string]func(any) any{"cpu_info": app.FDict}), nil
}

func hypervisorStatsShow(c *app.Ctx) (any, error) {
	c.Warn("This command is deprecated.")
	r, err := req21(c, "GET", "/os-hypervisors/statistics", nil)
	if err != nil {
		return nil, err
	}
	st, _ := r["hypervisor_statistics"].(M)
	cm := map[string]string{"disk_available": "disk_available_least", "local_disk_free": "free_disk_gb", "local_disk_size": "local_gb", "local_disk_used": "local_gb_used", "memory_free": "free_ram_mb", "memory_size": "memory_mb", "memory_used": "memory_mb_used"}
	return app.SDKShow(st, cm, []string{"id", "links", "location", "name"}, nil), nil
}
