package common

import (
	"net/url"
	"reflect"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

var computeQuotas = [][2]string{{"cores", "cores"}, {"injected_file_content_bytes", "injected-file-size"}, {"injected_file_path_bytes", "injected-path-size"},
	{"injected_files", "injected-files"}, {"instances", "instances"}, {"key_pairs", "key-pairs"}, {"metadata_items", "properties"}, {"ram", "ram"},
	{"server_group_members", "server-group-members"}, {"server_groups", "server-groups"}}
var volumeQuotas = [][2]string{{"backups", "backups"}, {"backup_gigabytes", "backup-gigabytes"}, {"gigabytes", "gigabytes"}, {"per_volume_gigabytes", "per-volume-gigabytes"},
	{"snapshots", "snapshots"}, {"volumes", "volumes"}}
var novaNetworkQuotas = [][2]string{{"fixed_ips", "fixed-ips"}, {"floating_ips", "floating-ips"}, {"security_group_rules", "secgroup-rules"}, {"security_groups", "secgroups"}}
var networkQuotas = [][2]string{{"floatingip", "floating-ips"}, {"security_group_rule", "secgroup-rules"}, {"security_group", "secgroups"}, {"network", "networks"},
	{"subnet", "subnets"}, {"port", "ports"}, {"router", "routers"}, {"rbac_policy", "rbac-policies"}, {"subnetpool", "subnetpools"}}
var networkKeys = []string{"floating_ips", "networks", "rbac_policies", "routers", "ports", "security_group_rules", "security_groups", "subnet_pools", "subnets"}

// odict is an insertion ordered dict (python dict semantics).
type odict struct {
	keys []string
	vals map[string]any
}

func newOdict() *odict { return &odict{vals: map[string]any{}} }

func (d *odict) set(k string, v any) {
	if _, ok := d.vals[k]; !ok {
		d.keys = append(d.keys, k)
	}
	d.vals[k] = v
}

func (d *odict) pop(k string) any {
	v, ok := d.vals[k]
	if !ok {
		return nil
	}
	delete(d.vals, k)
	for i, x := range d.keys {
		if x == k {
			d.keys = append(d.keys[:i], d.keys[i+1:]...)
			break
		}
	}
	return v
}

func (d *odict) update(m M) {
	for _, k := range output.KeysInOrder(m) {
		d.set(k, m[k])
	}
}

func init() {
	r := app.Register
	r("quota show", quotaShow)
	r("quota set", quotaSet)
	r("quota list", quotaList)
	r("quota delete", quotaDelete)
	r("project cleanup", projectCleanup)
}

func findProjectSDK(c *app.Ctx, name string) (M, error) {
	return c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "Project", NameFilter: "name"}, name)
}

func getProject(c *app.Ctx) (string, error) {
	if c.Args.IsSet("project") {
		p, err := findProjectSDK(c, c.Args.Str("project"))
		if err != nil {
			return "", err
		}
		return app.Str(p["id"]), nil
	}
	return c.S().ProjectID(), nil
}

// quotaSetDict converts a nova/cinder quota_set (optionally detailed) into
// the SDK QuotaSet.to_dict() form.
func quotaSetDict(res string, raw M, detail bool) M {
	limits := M{}
	usage := M{}
	reservation := M{}
	for k, v := range raw {
		if m, ok := v.(M); ok && detail {
			limits[k] = m["limit"]
			if u, ok := m["in_use"]; ok {
				usage[k] = u
			}
			if rv, ok := m["reserved"]; ok {
				reservation[k] = rv
			}
		} else {
			limits[k] = v
		}
	}
	output.RegisterOrder(limits, output.KeysInOrder(raw))
	d := app.SDK(res, limits)
	d["usage"] = usage
	d["reservation"] = reservation
	return d
}

func computeQuota(c *app.Ctx, pid string, detail, def bool) (M, error) {
	path := "/os-quota-sets/" + pid
	if def {
		path += "/defaults"
	} else if detail {
		path += "/detail"
	}
	o, err := c.GetKey("compute", path, "quota_set", nil)
	if err != nil {
		return nil, err
	}
	d := quotaSetDict("compute.QuotaSet", o, detail)
	if !detail {
		delete(d, "usage")
		delete(d, "reservation")
	}
	return d, nil
}

func volumeQuota(c *app.Ctx, pid string, detail, def bool) (M, error) {
	path := "/os-quota-sets/" + pid
	var q url.Values
	if def {
		path += "/defaults"
	} else {
		q = url.Values{"usage": {app.PyBool(detail)}}
	}
	o, err := c.GetKey("volume", path, "quota_set", q)
	if err != nil {
		return nil, err
	}
	d := quotaSetDict("volume.QuotaSet", o, detail)
	if !detail {
		delete(d, "usage")
		delete(d, "reservation")
	}
	return d, nil
}

func networkQuota(c *app.Ctx, pid string, detail, def bool) (M, error) {
	path := "/quotas/" + pid
	res := "network.Quota"
	if def {
		path += "/default"
		res = "network.QuotaDefault"
	} else if detail {
		path += "/details"
		res = "network.QuotaDetails"
	}
	o, err := c.GetKey("network", path, "quota", nil)
	if err != nil {
		return nil, err
	}
	d := app.SDKClassOrder(res, o)
	delete(d, "location")
	if !detail || def {
		return d, nil
	}
	out := M{"usage": M{}, "reservation": M{}}
	order := []string{"usage", "reservation"}
	for _, k := range output.KeysInOrder(d) {
		v, ok := d[k].(M)
		if !ok {
			continue
		}
		out[k] = v["limit"]
		order = append(order, k)
		out["reservation"].(M)[k] = v["reserved"]
		out["usage"].(M)[k] = v["used"]
	}
	output.RegisterOrder(out, order)
	return out, nil
}

func quotaShow(c *app.Ctx) (any, error) {
	a := c.Args
	pid, err := getProject(c)
	if err != nil {
		return nil, err
	}
	svcName := a.Str("service")
	usage, def := a.Bool("usage"), a.Bool("default")
	var cq, vq, nq M
	if svcName == "compute" || (svcName == "all" && endpointEnabled(c, "compute")) {
		if cq, err = computeQuota(c, pid, usage, def); err != nil {
			return nil, err
		}
	}
	if svcName == "volume" || (svcName == "all" && endpointEnabled(c, "volume")) {
		if vq, err = volumeQuota(c, pid, usage, def); err != nil {
			return nil, err
		}
	}
	if svcName == "network" || (svcName == "all" && endpointEnabled(c, "network")) {
		if nq, err = networkQuota(c, pid, usage, def); err != nil {
			return nil, err
		}
	}
	info := newOdict()
	popM := func(m M, k string) M {
		v, _ := m[k].(M)
		delete(m, k)
		if v == nil {
			v = M{}
		}
		return v
	}
	if usage {
		res := M{}
		for _, m := range []M{cq, vq, nq} {
			if m != nil {
				for k, v := range popM(m, "reservation") {
					res[k] = v
				}
			}
		}
		info.set("reservation", res)
		use := M{}
		for _, m := range []M{cq, vq, nq} {
			if m != nil {
				for k, v := range popM(m, "usage") {
					use[k] = v
				}
			}
		}
		info.set("usage", use)
	}
	for _, m := range []M{cq, vq, nq} {
		if m != nil {
			info.update(m)
		}
	}
	for _, group := range [][][2]string{computeQuotas, novaNetworkQuotas, volumeQuotas, networkQuotas} {
		for _, kv := range group {
			if kv[0] != kv[1] && info.vals[kv[0]] != nil {
				v := info.pop(kv[0])
				info.set(kv[1], v)
			}
		}
	}
	for _, k := range []string{"id", "location", "name", "force"} {
		info.pop(k)
	}
	cols := []app.Col{{Header: "Resource", Key: "resource"}, {Header: "Limit", Key: "limit"}}
	var rows []M
	if !usage {
		for _, k := range info.keys {
			rows = append(rows, M{"resource": k, "limit": info.vals[k]})
		}
	} else {
		cols = append(cols, app.Col{Header: "In Use", Key: "in_use"}, app.Col{Header: "Reserved", Key: "reserved"})
		use, _ := info.vals["usage"].(M)
		res, _ := info.vals["reservation"].(M)
		for _, k := range info.keys {
			if k == "usage" || k == "reservation" {
				continue
			}
			lim := info.vals[k]
			if !app.Truthy(lim) {
				lim = 0
			}
			iu, ok := use[k]
			if !ok {
				iu = 0
			}
			rv, ok := res[k]
			if !ok {
				rv = 0
			}
			rows = append(rows, M{"resource": k, "limit": lim, "in_use": iu, "reserved": rv})
		}
	}
	if rows == nil {
		rows = []M{}
	}
	l := app.MakeList(rows, cols)
	l.NoSort = false
	return l, nil
}

func quotaSet(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("quota_class") {
		c.Warn("The '--class' option has been deprecated. Quota classes were never fully implemented and the compute and volume services only support a single 'default' quota class while the network service does not support quota classes at all. Please use 'openstack quota set --default' instead.")
	}
	if (a.Bool("quota_class") || a.Bool("default")) && a.Bool("force") {
		return nil, app.Errorf("--force cannot be used with --class or --default")
	}
	ck, vk, nk := M{}, M{}, M{}
	computeOn, volumeOn, networkOn := endpointEnabled(c, "compute"), endpointEnabled(c, "volume"), endpointEnabled(c, "network")
	if computeOn {
		for _, kv := range computeQuotas {
			if a.IsSet(kv[0]) {
				ck[kv[0]] = a.Raw(kv[0])
			}
		}
		if len(ck) > 0 && a.Bool("force") {
			ck["force"] = true
		}
	}
	if volumeOn {
		for _, kv := range volumeQuotas {
			if a.IsSet(kv[0]) {
				k := kv[0]
				if a.Truthy("volume_type") && (k == "gigabytes" || k == "snapshots" || k == "volumes") {
					k += "_" + a.Str("volume_type")
				}
				vk[k] = a.Raw(kv[0])
			}
		}
	}
	if networkOn {
		for _, kv := range networkQuotas {
			if a.IsSet(kv[0]) {
				nk[kv[0]] = a.Raw(kv[0])
			}
		}
	}
	if len(nk) > 0 {
		if a.Bool("force") {
			nk["force"] = true
		} else {
			nk["check_limit"] = true
		}
	}
	if a.Bool("quota_class") || a.Bool("default") {
		cls := a.Str("project")
		if cls == "" {
			cls = "default"
		}
		if len(ck) > 0 {
			if _, err := c.Put("compute", "/os-quota-class-sets/"+cls, M{"quota_class_set": ck}); err != nil {
				return nil, err
			}
		}
		if len(vk) > 0 {
			if _, err := c.Put("volume", "/os-quota-class-sets/"+cls, M{"quota_class_set": vk}); err != nil {
				return nil, err
			}
		}
		if len(nk) > 0 {
			c.App.Stderr.Write([]byte("Network quotas are ignored since quota classes are not supported."))
		}
		return nil, nil
	}
	pid, err := getProject(c)
	if err != nil {
		return nil, err
	}
	if len(ck) > 0 {
		if _, err := c.Put("compute", "/os-quota-sets/"+pid, M{"quota_set": ck}); err != nil {
			return nil, err
		}
	}
	if len(vk) > 0 {
		if _, err := c.Put("volume", "/os-quota-sets/"+pid, M{"quota_set": vk}); err != nil {
			return nil, err
		}
	}
	if len(nk) > 0 {
		if _, err := c.Put("network", "/quotas/"+pid, M{"quota": nk}); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func quotaList(c *app.Ctx) (any, error) {
	a := c.Args
	projects, err := c.List("identity", "/projects", "projects", nil)
	if err != nil {
		return nil, err
	}
	xform := func(d M, id string, keys []string) M {
		m := M{"id": id}
		for _, k := range keys {
			v, ok := d[k]
			if !ok {
				v = ""
			}
			m[k] = v
		}
		return m
	}
	notFound := func(err error) bool {
		he, ok := err.(*cloud.HTTPError)
		return ok && (he.Status == 400 || he.Status == 403 || he.Status == 404)
	}
	var rows []M
	var cols []app.Col
	run := func(get func(pid string, def bool) (M, error), keys []string) error {
		for _, p := range projects {
			pid := app.Str(p["id"])
			d, err := get(pid, false)
			if err != nil {
				if notFound(err) {
					c.Warn("Project %s not found: %s", pid, err)
					continue
				}
				return err
			}
			def, err := get(pid, true)
			if err != nil {
				return err
			}
			pr, dr := xform(d, pid, keys), xform(def, pid, keys)
			if !reflect.DeepEqual(output.MarshalPyJSON(pr, -1), output.MarshalPyJSON(dr, -1)) {
				rows = append(rows, pr)
			}
		}
		return nil
	}
	switch {
	case a.Bool("compute"):
		var keys []string
		for _, kv := range computeQuotas {
			keys = append(keys, kv[0])
		}
		if err := run(func(pid string, def bool) (M, error) { return computeQuota(c, pid, false, def) }, keys); err != nil {
			return nil, err
		}
		for _, x := range [][2]string{{"Project ID", "id"}, {"Cores", "cores"}, {"Injected Files", "injected_files"}, {"Injected File Content Bytes", "injected_file_content_bytes"},
			{"Injected File Path Bytes", "injected_file_path_bytes"}, {"Instances", "instances"}, {"Key Pairs", "key_pairs"}, {"Metadata Items", "metadata_items"},
			{"Ram", "ram"}, {"Server Groups", "server_groups"}, {"Server Group Members", "server_group_members"}} {
			cols = append(cols, app.Col{Header: x[0], Key: x[1]})
		}
	case a.Bool("volume"):
		var keys []string
		for _, kv := range volumeQuotas {
			keys = append(keys, kv[0])
		}
		if err := run(func(pid string, def bool) (M, error) { return volumeQuota(c, pid, false, def) }, keys); err != nil {
			return nil, err
		}
		for _, x := range [][2]string{{"Project ID", "id"}, {"Backups", "backups"}, {"Backup Gigabytes", "backup_gigabytes"}, {"Gigabytes", "gigabytes"},
			{"Per Volume Gigabytes", "per_volume_gigabytes"}, {"Snapshots", "snapshots"}, {"Volumes", "volumes"}} {
			cols = append(cols, app.Col{Header: x[0], Key: x[1]})
		}
	case a.Bool("network"):
		if err := run(func(pid string, def bool) (M, error) { return networkQuota(c, pid, false, def) }, networkKeys); err != nil {
			return nil, err
		}
		for _, x := range [][2]string{{"Project ID", "id"}, {"Floating IPs", "floating_ips"}, {"Networks", "networks"}, {"Ports", "ports"}, {"RBAC Policies", "rbac_policies"},
			{"Routers", "routers"}, {"Security Groups", "security_groups"}, {"Security Group Rules", "security_group_rules"}, {"Subnets", "subnets"}, {"Subnet Pools", "subnet_pools"}} {
			cols = append(cols, app.Col{Header: x[0], Key: x[1]})
		}
	default:
		return app.MakeList(nil, nil), nil
	}
	if rows == nil {
		rows = []M{}
	}
	return app.MakeList(rows, cols), nil
}

func quotaDelete(c *app.Ctx) (any, error) {
	p, err := findProjectSDK(c, c.Args.Str("project"))
	if err != nil {
		return nil, err
	}
	pid := app.Str(p["id"])
	s := c.Args.Str("service")
	if s == "compute" || (s == "all" && endpointEnabled(c, "compute")) {
		if err := c.Delete("compute", "/os-quota-sets/"+pid); err != nil {
			return nil, err
		}
	}
	if s == "volume" || (s == "all" && endpointEnabled(c, "volume")) {
		if err := c.Delete("volume", "/os-quota-sets/"+pid); err != nil {
			return nil, err
		}
	}
	if (s == "all" || s == "network") && endpointEnabled(c, "network") {
		if err := c.Delete("network", "/quotas/"+pid); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
