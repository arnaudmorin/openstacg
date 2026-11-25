package network

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/output"
)

var (
	resSegRange = Res{SDK: "network.NetworkSegmentRange", Path: "/network_segment_ranges", Key: "network_segment_range", ListKey: "network_segment_ranges",
		Resource: "NetworkSegmentRange", Hidden: []string{"location", "tenant_id"}}
	resTrunk = Res{SDK: "network.Trunk", Path: "/trunks", Key: "trunk", ListKey: "trunks", Resource: "Trunk", Hidden: []string{"location", "tenant_id"},
		Fmt: map[string]func(any) any{"admin_state_up": fmtAdmin, "sub_ports": app.FListDict}}
	resPF = Res{SDK: "network.PortForwarding", Resource: "PortForwarding", Hidden: []string{"location", "tenant_id"}, NoName: true}
)

func init() {
	resSegment.Hidden = []string{"location", "tenant_id"}
	resSubnetPool.ColumnMap = map[string]string{"default_prefix_length": "default_prefixlen", "is_shared": "shared", "maximum_prefix_length": "max_prefixlen", "minimum_prefix_length": "min_prefixlen"}
	resSubnetPool.Hidden = []string{"location", "tenant_id"}
	resSubnetPool.Fmt = map[string]func(any) any{"prefixes": app.FList, "tags": app.FList}
	r := app.Register
	r("floating ip port forwarding create", pfCreate)
	r("floating ip port forwarding delete", pfDelete)
	r("floating ip port forwarding list", pfList)
	r("floating ip port forwarding set", pfSet)
	r("floating ip port forwarding show", pfShow)
	r("network segment create", segmentCreate)
	r("network segment delete", func(c *app.Ctx) (any, error) {
		return resSegment.SimpleDelete(c, "network_segment", "network segment", "network segments")
	})
	r("network segment list", segmentList)
	r("network segment set", segmentSet)
	r("network segment show", func(c *app.Ctx) (any, error) { return showRes(c, resSegment, "network_segment") })
	r("network segment range create", segRangeCreate)
	r("network segment range delete", segRangeDelete)
	r("network segment range list", segRangeList)
	r("network segment range set", segRangeSet)
	r("network segment range show", segRangeShow)
	r("network service provider list", func(c *app.Ctx) (any, error) {
		data, err := c.List(svc, "/service-providers", "service_providers", nil)
		if err != nil {
			return nil, err
		}
		return List(app.SDKList("network.ServiceProvider", data), []app.Col{{Header: "Service Type", Key: "service_type"}, {Header: "Name", Key: "name"}, {Header: "Default", Key: "is_default"}}), nil
	})
	r("network trunk create", trunkCreate)
	r("network trunk delete", trunkDelete)
	r("network trunk list", trunkList)
	r("network trunk set", trunkSet)
	r("network trunk show", trunkShow)
	r("network trunk unset", trunkUnset)
	r("network subport list", subportList)
	r("subnet pool create", subnetPoolCreate)
	r("subnet pool delete", func(c *app.Ctx) (any, error) {
		return resSubnetPool.SimpleDelete(c, "subnet_pool", "subnet pool", "subnet pools")
	})
	r("subnet pool list", subnetPoolList)
	r("subnet pool set", subnetPoolSet)
	r("subnet pool show", func(c *app.Ctx) (any, error) { return showRes(c, resSubnetPool, "subnet_pool") })
	r("subnet pool unset", func(c *app.Ctx) (any, error) {
		o, err := resSubnetPool.Find(c, c.Args.Str("subnet_pool"))
		if err != nil {
			return nil, err
		}
		return nil, updateTagsForUnset(c, "/subnetpools/"+app.Str(o["id"]), o)
	})
}

// ---------------- port forwarding ----------------

func portRanges(c *app.Ctx, attrs M) error {
	parse := func(s string) ([]int, error) {
		var out []int
		if s == "" {
			return out, nil
		}
		for _, p := range strings.Split(s, ":") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil, app.Errorf("invalid literal for int() with base 10: '%s'", p)
			}
			out = append(out, n)
		}
		return out, nil
	}
	in, ex := c.Args.Str("internal_protocol_port"), c.Args.Str("external_protocol_port")
	ip, err := parse(in)
	if err != nil {
		return err
	}
	ep, err := parse(ex)
	if err != nil {
		return err
	}
	diff := func(p []int) (int, error) {
		if len(p) == 0 {
			return 0, nil
		}
		d := p[len(p)-1] - p[0]
		if d < 0 {
			return 0, app.Errorf("The last number in port range must be greater or equal to the first")
		}
		return d, nil
	}
	id, err := diff(ip)
	if err != nil {
		return err
	}
	ed, err := diff(ep)
	if err != nil {
		return err
	}
	if id != 0 && id != ed {
		return app.Errorf("The relation between internal and external ports does not match the pattern 1:N and N:N")
	}
	for _, p := range append(append([]int{}, ep...), ip...) {
		if p <= 0 || p > 65535 {
			return app.Errorf("The port number range is <1-65535>")
		}
	}
	if in != "" {
		if strings.Contains(in, ":") {
			attrs["internal_port_range"] = in
		} else {
			attrs["internal_port"] = ip[0]
		}
	}
	if ex != "" {
		if strings.Contains(ex, ":") {
			attrs["external_port_range"] = ex
		} else {
			attrs["external_port"] = ep[0]
		}
	}
	return nil
}

func pfShowObj(o M) any { return app.SDKShow(app.SDK(resPF.SDK, o), nil, resPF.Hidden, nil) }

func pfCreate(c *app.Ctx) (any, error) {
	a := c.Args
	fip, err := resFIP.findFIP(c, a.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if err := portRanges(c, attrs); err != nil {
		return nil, err
	}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		attrs["internal_port_id"] = id
	}
	attrs["internal_ip_address"] = a.Raw("internal_ip_address")
	attrs["protocol"] = a.Raw("protocol")
	setIfNotNone(c, attrs, "description", "description")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := c.PostKey(svc, "/floatingips/"+app.Str(fip["id"])+"/port_forwardings", "port_forwarding", M{"port_forwarding": attrs})
	if err != nil {
		return nil, err
	}
	return pfShowObj(o), nil
}

func pfDelete(c *app.Ctx) (any, error) {
	fip, err := resFIP.findFIP(c, c.Args.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	items := c.Args.List("port_forwarding_id")
	failed := 0
	for _, id := range items {
		if err := c.Delete(svc, "/floatingips/"+app.Str(fip["id"])+"/port_forwardings/"+id); err != nil {
			failed++
			c.Error("Failed to delete floating IP port forwarding '%s': %s", id, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d Port forwarding failed to delete.", failed, len(items))
	}
	return nil, nil
}

func pfList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		q.Set("internal_port_id", id)
	}
	if ex := a.Str("external_protocol_port"); ex != "" {
		if strings.Contains(ex, ":") {
			q.Set("external_port_range", ex)
		} else {
			n, err := strconv.Atoi(ex)
			if err != nil {
				return nil, app.Errorf("invalid literal for int() with base 10: '%s'", ex)
			}
			q.Set("external_port", strconv.Itoa(n))
		}
	}
	if a.IsSet("protocol") {
		q.Set("protocol", a.Str("protocol"))
	}
	fip, err := resFIP.findFIP(c, a.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	data, err := c.List(svc, "/floatingips/"+app.Str(fip["id"])+"/port_forwardings", "port_forwardings", q)
	if err != nil {
		return nil, err
	}
	data = app.SDKList(resPF.SDK, data)
	hdrs := []string{"ID", "Internal Port ID", "Internal IP Address", "Internal Port", "Internal Port Range", "External Port", "External Port Range", "Protocol", "Description"}
	keys := []string{"id", "internal_port_id", "internal_ip_address", "internal_port", "internal_port_range", "external_port", "external_port_range", "protocol", "description"}
	var cols []app.Col
	for i := range hdrs {
		cols = append(cols, app.Col{Header: hdrs[i], Key: keys[i]})
	}
	return List(data, cols), nil
}

func pfSet(c *app.Ctx) (any, error) {
	a := c.Args
	fip, err := resFIP.findFIP(c, a.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	if a.Truthy("port") {
		id, err := resPort.ID(c, a.Str("port"))
		if err != nil {
			return nil, err
		}
		attrs["internal_port_id"] = id
	}
	setIfTruthy(c, attrs, "internal_ip_address", "internal_ip_address")
	if err := portRanges(c, attrs); err != nil {
		return nil, err
	}
	setIfTruthy(c, attrs, "protocol", "protocol")
	setIfNotNone(c, attrs, "description", "description")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = c.Put(svc, "/floatingips/"+app.Str(fip["id"])+"/port_forwardings/"+a.Str("port_forwarding_id"), M{"port_forwarding": attrs})
	return nil, err
}

func pfShow(c *app.Ctx) (any, error) {
	fip, err := resFIP.findFIP(c, c.Args.Str("floating_ip"))
	if err != nil {
		return nil, err
	}
	f := app.Finder{Svc: svc, Path: "/floatingips/" + app.Str(fip["id"]) + "/port_forwardings", Key: "port_forwarding", ListKey: "port_forwardings", Resource: "PortForwarding", NoNameFilter: true}
	o, err := c.Find(f, c.Args.Str("port_forwarding_id"))
	if err != nil {
		return nil, err
	}
	return pfShowObj(o), nil
}

// ---------------- segments ----------------

func segmentCreate(c *app.Ctx) (any, error) {
	a := c.Args
	nid, err := resNetwork.ID(c, a.Str("network"))
	if err != nil {
		return nil, err
	}
	attrs := M{"name": a.Str("name"), "network_id": nid, "network_type": a.Raw("network_type")}
	setIfNotNone(c, attrs, "description", "description")
	setIfNotNone(c, attrs, "physical_network", "physical_network")
	if a.IsSet("segment") {
		attrs["segmentation_id"] = a.Int("segment")
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resSegment.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resSegment.Show(o), nil
}

func segmentList(c *app.Ctx) (any, error) {
	q := url.Values{}
	if c.Args.Truthy("network") {
		id, err := resNetwork.ID(c, c.Args.Str("network"))
		if err != nil {
			return nil, err
		}
		q.Set("network_id", id)
	}
	data, err := resSegment.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	cols := resSegment.Cols("ID", "id", "Name", "name", "Network", "network_id", "Network Type", "network_type", "Segment", "segmentation_id")
	if c.Args.Bool("long") {
		cols = append(cols, resSegment.Cols("Physical Network", "physical_network")...)
	}
	return List(data, cols), nil
}

func segmentSet(c *app.Ctx) (any, error) {
	o, err := resSegment.Find(c, c.Args.Str("network_segment"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "description", "description")
	setIfNotNone(c, attrs, "name", "name")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = resSegment.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

// ---------------- segment ranges ----------------

func checkSegRangeExt(c *app.Ctx, op string) error {
	e, err := findExtension(c, "network-segment-range")
	if err == nil && e == nil {
		err = app.Errorf("No Extension found for network-segment-range")
	}
	if err != nil {
		return app.Errorf("Network segment range%s not supported by Network API: %s", op, err)
	}
	return nil
}

func getRanges(items []any) []any {
	var ns []int
	for _, x := range items {
		n, _ := strconv.Atoi(app.Str(x))
		ns = append(ns, n)
	}
	sort.Ints(ns)
	out := []any{}
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1]-ns[j] == 1 {
			j++
		}
		if ns[i] != ns[j] {
			out = append(out, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		} else {
			out = append(out, strconv.Itoa(ns[i]))
		}
		i = j + 1
	}
	return out
}

func segRangeExtra(d M) {
	d["available"] = getRanges(app.Slice(d["available"]))
	used := map[string][]any{}
	var order []string
	um := app.ToMapAny(d["used"])
	for _, k := range output.KeysInOrder(um) {
		v := app.Str(um[k])
		if _, ok := used[v]; !ok {
			order = append(order, v)
		}
		used[v] = append(used[v], k)
	}
	out := M{}
	for _, k := range order {
		out[k] = getRanges(used[k])
	}
	output.RegisterOrder(out, order)
	d["used"] = out
}

func segRangeShowObj(o M) any {
	d := app.SDK(resSegRange.SDK, o)
	segRangeExtra(d)
	return app.SDKShow(d, nil, resSegRange.Hidden, nil)
}

func segRangeCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if err := checkSegRangeExt(c, " create"); err != nil {
		return nil, err
	}
	if !a.Bool("private") && a.Truthy("project") {
		return nil, app.Errorf("--project is only allowed with --private")
	}
	if strings.ToLower(a.Str("network_type")) != "vlan" && a.Truthy("physical_network") {
		return nil, app.Errorf("--physical-network is only allowed with --network-type vlan")
	}
	attrs := M{}
	if a.Bool("shared") || a.Bool("private") {
		attrs["shared"] = a.Bool("shared")
	} else {
		attrs["shared"] = true
	}
	attrs["network_type"] = a.Raw("network_type")
	attrs["minimum"] = a.Raw("minimum")
	attrs["maximum"] = a.Raw("maximum")
	setIfTruthy(c, attrs, "name", "name")
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	} else if attrs["shared"] == false {
		attrs["project_id"] = c.S().ProjectID()
	}
	setIfTruthy(c, attrs, "physical_network", "physical_network")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resSegRange.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return segRangeShowObj(o), nil
}

func segRangeDelete(c *app.Ctx) (any, error) {
	if err := checkSegRangeExt(c, " delete"); err != nil {
		return nil, err
	}
	return resSegRange.SimpleDelete(c, "network_segment_range", "network segment range", "network segment ranges")
}

func segRangeList(c *app.Ctx) (any, error) {
	a := c.Args
	if err := checkSegRangeExt(c, "s list"); err != nil {
		return nil, err
	}
	data, err := resSegRange.ListObjs(c, nil)
	if err != nil {
		return nil, err
	}
	long := a.Bool("long") || a.Bool("available") || a.Bool("unavailable") || a.Bool("used") || a.Bool("unused")
	cols := resSegRange.Cols("ID", "id", "Name", "name", "Default", "default", "Shared", "shared", "Project ID", "project_id", "Network Type", "network_type",
		"Physical Network", "physical_network", "Minimum ID", "minimum", "Maximum ID", "maximum")
	if long {
		cols = append(cols, resSegRange.Cols("Used", "used", "Available", "available")...)
	}
	var rows []M
	for _, d := range data {
		emptyAvail := !app.Truthy(d["available"])
		emptyUsed := !app.Truthy(d["used"])
		if (a.Bool("available") && emptyAvail) || (a.Bool("unavailable") && !emptyAvail) || (a.Bool("used") && emptyUsed) || (a.Bool("unused") && !emptyUsed) {
			continue
		}
		if long {
			segRangeExtra(d)
		}
		rows = append(rows, d)
	}
	return List(rows, cols), nil
}

func segRangeSet(c *app.Ctx) (any, error) {
	a := c.Args
	if err := checkSegRangeExt(c, " set"); err != nil {
		return nil, err
	}
	if (a.Truthy("minimum") && !a.Truthy("maximum")) || (a.Truthy("maximum") && !a.Truthy("minimum")) {
		return nil, app.Errorf("--minimum and --maximum are both required")
	}
	o, err := resSegRange.Find(c, a.Str("network_segment_range"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfTruthy(c, attrs, "name", "name")
	setIfTruthy(c, attrs, "minimum", "minimum")
	setIfTruthy(c, attrs, "maximum", "maximum")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = resSegRange.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func segRangeShow(c *app.Ctx) (any, error) {
	if err := checkSegRangeExt(c, " show"); err != nil {
		return nil, err
	}
	o, err := resSegRange.Find(c, c.Args.Str("network_segment_range"))
	if err != nil {
		return nil, err
	}
	return segRangeShowObj(o), nil
}

// ---------------- trunks ----------------

func formatSubports(c *app.Ctx, subs []M) ([]any, error) {
	out := []any{}
	for _, s := range subs {
		m := M{}
		if app.Truthy(s["port"]) {
			id, err := resPort.ID(c, app.Str(s["port"]))
			if err != nil {
				return nil, err
			}
			m["port_id"] = id
		}
		if app.Truthy(s["segmentation-id"]) {
			n, err := strconv.Atoi(app.Str(s["segmentation-id"]))
			if err != nil {
				return nil, app.Errorf("Segmentation-id '%s' is not an integer", app.Str(s["segmentation-id"]))
			}
			m["segmentation_id"] = n
		}
		if app.Truthy(s["segmentation-type"]) {
			m["segmentation_type"] = s["segmentation-type"]
		}
		out = append(out, m)
	}
	return out, nil
}

func trunkAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	if a.Bool("enable") {
		attrs["admin_state_up"] = true
	}
	if a.Bool("disable") {
		attrs["admin_state_up"] = false
	}
	if a.IsSet("parent_port") {
		id, err := resPort.ID(c, a.Str("parent_port"))
		if err != nil {
			return nil, err
		}
		attrs["port_id"] = id
	}
	if a.IsSet("add_subports") {
		s, err := formatSubports(c, a.DictList("add_subports"))
		if err != nil {
			return nil, err
		}
		attrs["sub_ports"] = s
	}
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["tenant_id"] = id
	}
	return attrs, nil
}

func trunkCreate(c *app.Ctx) (any, error) {
	attrs, err := trunkAttrs(c)
	if err != nil {
		return nil, err
	}
	o, err := resTrunk.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resTrunk.Show(o), nil
}

func trunkDelete(c *app.Ctx) (any, error) {
	items := c.Args.List("trunk")
	failed := 0
	for _, t := range items {
		o, err := resTrunk.Find(c, t)
		if err == nil {
			err = resTrunk.Delete(c, app.Str(o["id"]))
		}
		if err != nil {
			failed++
			c.Error("Failed to delete trunk with name or ID '%s': %s", t, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d trunks failed to delete.", failed, len(items))
	}
	return nil, nil
}

func trunkList(c *app.Ctx) (any, error) {
	data, err := resTrunk.ListObjs(c, nil)
	if err != nil {
		return nil, err
	}
	cols := resTrunk.Cols("ID", "id", "Name", "name", "Parent Port", "port_id", "Description", "description")
	if c.Args.Bool("long") {
		cols = append(cols, resTrunk.Cols("Status", "status", "State", "admin_state_up", "Created At", "created_at", "Updated At", "updated_at")...)
	}
	return List(data, cols), nil
}

func trunkSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resTrunk.Find(c, a.Str("trunk"))
	if err != nil {
		return nil, err
	}
	id := app.Str(o["id"])
	attrs, err := trunkAttrs(c)
	if err != nil {
		return nil, err
	}
	if _, err := resTrunk.Update(c, id, attrs); err != nil {
		return nil, app.Errorf("Failed to set trunk '%s': %s", a.Str("trunk"), err)
	}
	if a.Truthy("set_subports") {
		s, err := formatSubports(c, a.DictList("set_subports"))
		if err != nil {
			return nil, err
		}
		if _, err := c.Put(svc, "/trunks/"+id+"/add_subports", M{"sub_ports": s}); err != nil {
			return nil, app.Errorf("Failed to add subports to trunk '%s': %s", a.Str("trunk"), err)
		}
	}
	return nil, nil
}

func trunkShow(c *app.Ctx) (any, error) {
	o, err := resTrunk.Find(c, c.Args.Str("trunk"))
	if err != nil {
		return nil, err
	}
	o, err = c.GetKey(svc, "/trunks/"+app.Str(o["id"]), "trunk", nil)
	if err != nil {
		return nil, err
	}
	return resTrunk.Show(o), nil
}

func trunkUnset(c *app.Ctx) (any, error) {
	var subs []any
	for _, s := range c.Args.List("unset_subports") {
		id, err := resPort.ID(c, s)
		if err != nil {
			return nil, err
		}
		subs = append(subs, M{"port_id": id})
	}
	o, err := resTrunk.Find(c, c.Args.Str("trunk"))
	if err != nil {
		return nil, err
	}
	if subs == nil {
		subs = []any{}
	}
	_, err = c.Put(svc, "/trunks/"+app.Str(o["id"])+"/remove_subports", M{"sub_ports": subs})
	return nil, err
}

func subportList(c *app.Ctx) (any, error) {
	o, err := resTrunk.Find(c, c.Args.Str("trunk"))
	if err != nil {
		return nil, err
	}
	r, err := c.Get(svc, "/trunks/"+app.Str(o["id"])+"/get_subports", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(app.ToMaps(r["sub_ports"]), []app.Col{{Header: "Port", Key: "port_id"}, {Header: "Segmentation Type", Key: "segmentation_type"}, {Header: "Segmentation ID", Key: "segmentation_id"}}), nil
}

// ---------------- subnet pools ----------------

func subnetPoolAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	if a.IsSet("prefixes") {
		attrs["prefixes"] = append([]any{}, app.Slice(a.Raw("prefixes"))...)
	}
	setIfNotNone(c, attrs, "default_prefix_length", "default_prefixlen")
	setIfNotNone(c, attrs, "min_prefix_length", "min_prefixlen")
	setIfNotNone(c, attrs, "max_prefix_length", "max_prefixlen")
	if a.IsSet("address_scope") {
		id, err := resAddrScope.ID(c, a.Str("address_scope"))
		if err != nil {
			return nil, err
		}
		attrs["address_scope_id"] = id
	}
	if a.Bool("no_address_scope") {
		attrs["address_scope_id"] = nil
	}
	if a.Bool("default") {
		attrs["is_default"] = true
	}
	if a.Bool("no_default") {
		attrs["is_default"] = false
	}
	boolPair(c, attrs, "share", "no_share", "shared")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	setIfNotNone(c, attrs, "description", "description")
	if a.IsSet("default_quota") {
		n, err := strconv.Atoi(a.Str("default_quota"))
		if err != nil {
			return nil, app.Errorf("invalid literal for int() with base 10: '%s'", a.Str("default_quota"))
		}
		attrs["default_quota"] = n
	}
	return attrs, nil
}

func subnetPoolCreate(c *app.Ctx) (any, error) {
	attrs, err := subnetPoolAttrs(c)
	if err != nil {
		return nil, err
	}
	if _, ok := attrs["prefixes"]; !ok {
		attrs["prefixes"] = []any{}
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resSubnetPool.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	if err := updateTagsForSet(c, "/subnetpools/"+app.Str(o["id"]), o); err != nil {
		return nil, err
	}
	return resSubnetPool.Show(o), nil
}

func subnetPoolList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Bool("share") {
		q.Set("shared", "True")
	} else if a.Bool("no_share") {
		q.Set("shared", "False")
	}
	if a.Bool("default") {
		q.Set("is_default", "True")
	} else if a.Bool("no_default") {
		q.Set("is_default", "False")
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	if a.IsSet("name") {
		q.Set("name", a.Str("name"))
	}
	if a.Truthy("address_scope") {
		id, err := resAddrScope.ID(c, a.Str("address_scope"))
		if err != nil {
			return nil, err
		}
		q.Set("address_scope_id", id)
	}
	tagFilters(c, q)
	data, err := resSubnetPool.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	cols := resSubnetPool.Cols("ID", "id", "Name", "name", "Prefixes", "prefixes")
	if a.Bool("long") {
		cols = append(cols, resSubnetPool.Cols("Default Prefix Length", "default_prefix_length", "Address Scope", "address_scope_id", "Default Subnet Pool", "is_default", "Shared", "is_shared", "Tags", "tags")...)
	}
	return List(data, cols), nil
}

func subnetPoolSet(c *app.Ctx) (any, error) {
	o, err := resSubnetPool.Find(c, c.Args.Str("subnet_pool"))
	if err != nil {
		return nil, err
	}
	attrs, err := subnetPoolAttrs(c)
	if err != nil {
		return nil, err
	}
	if p, ok := attrs["prefixes"]; ok {
		attrs["prefixes"] = append(app.Slice(p), app.Slice(o["prefixes"])...)
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resSubnetPool.Update(c, app.Str(o["id"]), attrs); err != nil {
			return nil, err
		}
	}
	return nil, updateTagsForSet(c, "/subnetpools/"+app.Str(o["id"]), o)
}
