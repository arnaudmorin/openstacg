package common

import (
	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type quota struct{ flag, svc, key, title string }

var quotas = []quota{
	{"cores", "compute", "cores", "Cores"},
	{"injected-files", "compute", "injected_files", "Injected Files"},
	{"injected-file-size", "compute", "injected_file_content_bytes", "Injected File Content Bytes"},
	{"injected-path-size", "compute", "injected_file_path_bytes", "Injected File Path Bytes"},
	{"instances", "compute", "instances", "Instances"},
	{"key-pairs", "compute", "key_pairs", "Key Pairs"},
	{"properties", "compute", "metadata_items", "Metadata Items"},
	{"ram", "compute", "ram", "Ram"},
	{"server-groups", "compute", "server_groups", "Server Groups"},
	{"server-group-members", "compute", "server_group_members", "Server Group Members"},
	{"backups", "volume", "backups", "Backups"},
	{"backup-gigabytes", "volume", "backup_gigabytes", "Backup Gigabytes"},
	{"gigabytes", "volume", "gigabytes", "Gigabytes"},
	{"per-volume-gigabytes", "volume", "per_volume_gigabytes", "Per Volume Gigabytes"},
	{"snapshots", "volume", "snapshots", "Snapshots"},
	{"volumes", "volume", "volumes", "Volumes"},
	{"floating-ips", "network", "floatingip", "Floating IPs"},
	{"networks", "network", "network", "Networks"},
	{"ports", "network", "port", "Ports"},
	{"rbac-policies", "network", "rbac_policy", "RBAC Policies"},
	{"routers", "network", "router", "Routers"},
	{"secgroups", "network", "security_group", "Security Groups"},
	{"secgroup-rules", "network", "security_group_rule", "Security Group Rules"},
	{"subnets", "network", "subnet", "Subnets"},
	{"subnetpools", "network", "subnetpool", "Subnet Pools"},
}

var svcFlags = []cli.Flag{
	cli.Bool("all", "All services (default)"),
	cli.Bool("compute", "Compute quotas"),
	cli.Bool("volume", "Volume quotas"),
	cli.Bool("network", "Network quotas"),
}

func registerQuota() {
	setFlags := []cli.Flag{
		cli.Bool("default", "Set the default quotas (compute and volume only)"),
		cli.Str("volume-type", "Set the volume quotas of this volume type"),
		cli.Bool("force", "Force the update even if usage exceeds it (compute and network)"),
		cli.Bool("no-force", "Check the new limit against the usage (network)"),
	}
	for _, q := range quotas {
		setFlags = append(setFlags, cli.Int(q.flag, "New "+q.svc+" "+q.key+" quota"))
	}
	svcExcl := [][]string{{"all", "compute", "volume", "network"}}
	cli.Register("common",
		cli.Cmd{
			Name: "quota show", Help: "Show the quotas of a project", Out: cli.OutList,
			Args:  []cli.Arg{cli.PosOpt("project", "Project (name or ID, default: current project)")},
			Flags: append([]cli.Flag{cli.Bool("default", "Show the default quotas"), cli.Bool("usage", "Show the usage")}, svcFlags...),
			Excl:  append(svcExcl, []string{"default", "usage"}),
			Run:   quotaShow,
		},
		cli.Cmd{
			Name: "quota set", Help: "Set the quotas of a project",
			Args:  []cli.Arg{cli.PosOpt("project", "Project (name or ID, default: current project)")},
			Flags: setFlags,
			Excl:  [][]string{{"force", "no-force"}, {"default", "force"}},
			Run:   quotaSet,
		},
		cli.Cmd{
			Name: "quota list", Help: "List the projects having non-default quotas", Out: cli.OutList,
			Flags: svcFlags[1:],
			Excl:  [][]string{{"compute", "volume", "network"}},
			Run:   quotaList,
		},
		cli.Cmd{
			Name: "quota delete", Help: "Reset the quotas of a project to the defaults",
			Args:  []cli.Arg{cli.Pos("project", "Project (name or ID)")},
			Flags: svcFlags,
			Excl:  svcExcl,
			Run: func(c *cli.Ctx) error {
				pid, err := projectArg(c)
				if err != nil {
					return err
				}
				for _, s := range services(c, "compute", "volume", "network") {
					if err := c.Delete(s, quotaPath(s, pid)); err != nil {
						return err
					}
				}
				return nil
			},
		},
	)
}

func projectArg(c *cli.Ctx) (string, error) {
	if c.Arg("project") != "" {
		return c.ProjectID(c.Arg("project"), "")
	}
	s, err := c.Session()
	if err != nil {
		return "", err
	}
	return s.ProjectID(), nil
}

func quotaPath(svc, pid string) string {
	if svc == "network" {
		return "/quotas/" + pid
	}
	return "/os-quota-sets/" + pid
}

func quotaKey(svc string) string {
	if svc == "network" {
		return "quota"
	}
	return "quota_set"
}

func getQuota(c *cli.Ctx, svc, pid string, def, usage bool) (M, error) {
	path := quotaPath(svc, pid)
	var q map[string][]string
	switch {
	case def && svc == "network":
		path += "/default"
	case def:
		path += "/defaults"
	case usage && svc == "network":
		path += "/details"
	case usage && svc == "compute":
		path += "/detail"
	case usage:
		q = map[string][]string{"usage": {"true"}}
	}
	m, err := c.Get(svc, path, q)
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, quotaKey(svc)), nil
}

func quotaShow(c *cli.Ctx) error {
	pid, err := projectArg(c)
	if err != nil {
		return err
	}
	usage := c.Bool("usage")
	var rows []M
	for _, s := range services(c, "compute", "volume", "network") {
		m, err := getQuota(c, s, pid, c.Bool("default"), usage)
		if err != nil {
			return err
		}
		for _, k := range sortedKeys(m) {
			if k == "id" || k == "project_id" {
				continue
			}
			row := M{"resource": k, "limit": m[k]}
			if d, ok := m[k].(M); ok {
				row["limit"], row["in_use"], row["reserved"] = d["limit"], d["in_use"], d["reserved"]
				if d["used"] != nil {
					row["in_use"] = d["used"]
				}
			}
			rows = append(rows, row)
		}
	}
	cols := cli.Cols("Resource", "resource", "Limit", "limit")
	if usage {
		cols = append(cols, cli.Cols("In Use", "in_use", "Reserved", "reserved")...)
	}
	return c.PrintList(rows, cols)
}

func quotaSet(c *cli.Ctx) error {
	body := map[string]M{}
	for _, q := range quotas {
		if !c.Has(q.flag) {
			continue
		}
		k := q.key
		if t := c.Str("volume-type"); t != "" && (k == "gigabytes" || k == "snapshots" || k == "volumes") {
			k += "_" + t
		}
		if body[q.svc] == nil {
			body[q.svc] = M{}
		}
		body[q.svc][k] = c.Int(q.flag)
	}
	if len(body) == 0 {
		return nil
	}
	if c.Bool("default") {
		if body["network"] != nil {
			return cli.Errorf("network quotas have no default class")
		}
		for _, s := range []string{"compute", "volume"} {
			if body[s] != nil {
				if _, err := c.Put(s, "/os-quota-class-sets/default", M{"quota_class_set": body[s]}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	pid, err := projectArg(c)
	if err != nil {
		return err
	}
	if c.Bool("force") {
		for _, s := range []string{"compute", "network"} {
			if body[s] != nil {
				body[s]["force"] = true
			}
		}
	}
	if c.Bool("no-force") && body["network"] != nil {
		body["network"]["check_limit"] = true
	}
	for _, s := range []string{"compute", "volume", "network"} {
		if body[s] != nil {
			if _, err := c.Put(s, quotaPath(s, pid), M{quotaKey(s): body[s]}); err != nil {
				return err
			}
		}
	}
	return nil
}

func quotaList(c *cli.Ctx) error {
	var svc string
	for _, s := range []string{"compute", "volume", "network"} {
		if c.Bool(s) {
			svc = s
		}
	}
	if svc == "" {
		return cli.Errorf("one of --compute, --volume or --network is required")
	}
	cols := cli.Cols("Project ID", "project_id")
	for _, q := range quotas {
		if q.svc == svc {
			cols = append(cols, cli.Col{Title: q.title, Key: q.key})
		}
	}
	if svc == "network" {
		items, err := c.GetAll(svc, "/quotas", "quotas", nil)
		if err != nil {
			return err
		}
		return c.PrintList(items, cols)
	}
	s, err := c.Session()
	if err != nil {
		return err
	}
	def, err := getQuota(c, svc, s.ProjectID(), true, false)
	if err != nil {
		return err
	}
	projects, err := c.GetAll("identity", "/projects", "projects", nil)
	if err != nil {
		return err
	}
	var rows []M
	for _, p := range projects {
		pid := cli.S(p["id"])
		m, err := getQuota(c, svc, pid, false, false)
		if err != nil {
			if cloud.IsStatus(err, 400, 403, 404) {
				c.Warn("project %s: %v", pid, err)
				continue
			}
			return err
		}
		for _, col := range cols[1:] {
			if cli.S(m[col.Key]) != cli.S(def[col.Key]) {
				m["project_id"] = pid
				rows = append(rows, m)
				break
			}
		}
	}
	return c.PrintList(rows, cols)
}
