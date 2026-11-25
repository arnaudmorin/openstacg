package network

import (
	"net"
	"net/url"

	"gopenstackclient/internal/app"
)

var (
	resAddrScope = Res{SDK: "network.AddressScope", Path: "/address-scopes", Key: "address_scope", ListKey: "address_scopes", Resource: "AddressScope",
		ColumnMap: map[string]string{"is_shared": "shared"}, Hidden: []string{"location", "tenant_id"}}
	resIPAvail = Res{SDK: "network.NetworkIPAvailability", Path: "/network-ip-availabilities", Key: "network_ip_availability", ListKey: "network_ip_availabilities",
		Resource: "NetworkIPAvailability", Hidden: []string{"id", "name", "location", "tenant_id"}, Fmt: map[string]func(any) any{"subnet_ip_availability": app.FListDict}, NoName: true}
	resLocalIP = Res{SDK: "network.LocalIP", Path: "/local_ips", Key: "local_ip", ListKey: "local_ips", Resource: "LocalIP", Hidden: []string{"location", "tenant_id"}}
)

func init() {
	resAddrGroup.Hidden = []string{"location", "tenant_id"}
	r := app.Register
	r("address group create", addrGroupCreate)
	r("address group delete", func(c *app.Ctx) (any, error) {
		return resAddrGroup.SimpleDelete(c, "address_group", "address group", "address groups")
	})
	r("address group list", addrGroupList)
	r("address group set", addrGroupSet)
	r("address group show", func(c *app.Ctx) (any, error) { return showRes(c, resAddrGroup, "address_group") })
	r("address group unset", addrGroupUnset)
	r("address scope create", addrScopeCreate)
	r("address scope delete", func(c *app.Ctx) (any, error) {
		return resAddrScope.SimpleDelete(c, "address_scope", "address scope", "address scopes")
	})
	r("address scope list", addrScopeList)
	r("address scope set", addrScopeSet)
	r("address scope show", func(c *app.Ctx) (any, error) { return showRes(c, resAddrScope, "address_scope") })
	r("ip availability list", ipAvailList)
	r("ip availability show", ipAvailShow)
	r("local ip create", localIPCreate)
	r("local ip delete", func(c *app.Ctx) (any, error) { return resLocalIP.SimpleDelete(c, "local_ip", "local IP", "local IPs") })
	r("local ip list", localIPList)
	r("local ip set", localIPSet)
	r("local ip show", func(c *app.Ctx) (any, error) { return showRes(c, resLocalIP, "local_ip") })
	r("local ip association create", lipAssocCreate)
	r("local ip association delete", lipAssocDelete)
	r("local ip association list", lipAssocList)
}

func formatAddresses(l []string) ([]any, error) {
	out := []any{}
	for _, a := range l {
		if ip := net.ParseIP(a); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			} else {
				ip = ip.To4()
			}
			out = append(out, (&net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}).String())
			continue
		}
		ip, n, err := net.ParseCIDR(a)
		if err != nil {
			return nil, app.Errorf("invalid IPNetwork %s", a)
		}
		ones, _ := n.Mask.Size()
		if ip.To4() != nil {
			ip = ip.To4()
		}
		out = append(out, (&net.IPNet{IP: ip, Mask: n.Mask}).IP.String()+"/"+itoa(ones))
	}
	return out, nil
}

func itoa(n int) string { return app.Str(app.Num(n)) }

func addrGroupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{"name": a.Str("name")}
	setIfTruthy(c, attrs, "description", "description")
	addrs, err := formatAddresses(a.List("address"))
	if err != nil {
		return nil, err
	}
	attrs["addresses"] = addrs
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resAddrGroup.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resAddrGroup.Show(o), nil
}

func nameProjectQuery(c *app.Ctx) (url.Values, error) {
	q := url.Values{}
	if c.Args.Truthy("name") {
		q.Set("name", c.Args.Str("name"))
	}
	if c.Args.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	return q, nil
}

func addrGroupList(c *app.Ctx) (any, error) {
	q, err := nameProjectQuery(c)
	if err != nil {
		return nil, err
	}
	data, err := resAddrGroup.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resAddrGroup.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "project_id", "Addresses", "addresses")), nil
}

func addrGroupSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := resAddrGroup.Find(c, a.Str("address_group"))
	if err != nil {
		return nil, err
	}
	id := app.Str(o["id"])
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	if len(attrs) > 0 {
		if _, err := resAddrGroup.Update(c, id, attrs); err != nil {
			return nil, err
		}
	}
	if l := a.List("address"); len(l) > 0 {
		addrs, err := formatAddresses(l)
		if err != nil {
			return nil, err
		}
		_, err = c.Put(svc, "/address-groups/"+id+"/add_addresses", M{"addresses": addrs})
		return nil, err
	}
	return nil, nil
}

func addrGroupUnset(c *app.Ctx) (any, error) {
	o, err := resAddrGroup.Find(c, c.Args.Str("address_group"))
	if err != nil {
		return nil, err
	}
	if l := c.Args.List("address"); len(l) > 0 {
		addrs, err := formatAddresses(l)
		if err != nil {
			return nil, err
		}
		_, err = c.Put(svc, "/address-groups/"+app.Str(o["id"])+"/remove_addresses", M{"addresses": addrs})
		return nil, err
	}
	return nil, nil
}

func addrScopeCreate(c *app.Ctx) (any, error) {
	a := c.Args
	attrs := M{"name": a.Str("name"), "ip_version": a.Int("ip_version")}
	boolPair(c, attrs, "share", "no_share", "shared")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	o, err := resAddrScope.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resAddrScope.Show(o), nil
}

func addrScopeList(c *app.Ctx) (any, error) {
	a := c.Args
	q, err := nameProjectQuery(c)
	if err != nil {
		return nil, err
	}
	if a.Truthy("ip_version") {
		q.Set("ip_version", a.Str("ip_version"))
	}
	if a.Bool("share") {
		q.Set("shared", "True")
	}
	if a.Bool("no_share") {
		q.Set("shared", "False")
	}
	data, err := resAddrScope.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resAddrScope.Cols("ID", "id", "Name", "name", "IP Version", "ip_version", "Shared", "is_shared", "Project", "project_id")), nil
}

func addrScopeSet(c *app.Ctx) (any, error) {
	o, err := resAddrScope.Find(c, c.Args.Str("address_scope"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	boolPair(c, attrs, "share", "no_share", "shared")
	ep, err := extraProps(c, false)
	if err != nil {
		return nil, err
	}
	merge(attrs, ep)
	_, err = resAddrScope.Update(c, app.Str(o["id"]), attrs)
	return nil, err
}

func ipAvailList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("ip_version") {
		q.Set("ip_version", a.Str("ip_version"))
	}
	if a.Truthy("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
	}
	data, err := resIPAvail.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resIPAvail.Cols("Network ID", "network_id", "Network Name", "network_name", "Total IPs", "total_ips", "Used IPs", "used_ips")), nil
}

func ipAvailShow(c *app.Ctx) (any, error) {
	nid, err := resNetwork.ID(c, c.Args.Str("network"))
	if err != nil {
		return nil, err
	}
	o, err := resIPAvail.Find(c, nid)
	if err != nil {
		return nil, err
	}
	return resIPAvail.Show(o), nil
}

func localIPAttrs(c *app.Ctx) (M, error) {
	a := c.Args
	attrs := M{}
	setIfTruthy(c, attrs, "name", "name")
	setIfTruthy(c, attrs, "description", "description")
	if a.IsSet("project") {
		id, err := projectID(c)
		if err != nil {
			return nil, err
		}
		attrs["project_id"] = id
	}
	if a.Truthy("network") {
		id, err := resNetwork.ID(c, a.Str("network"))
		if err != nil {
			return nil, err
		}
		attrs["network_id"] = id
	}
	setIfTruthy(c, attrs, "local_ip_address", "local_ip_address")
	if a.Truthy("local_port") {
		id, err := resPort.ID(c, a.Str("local_port"))
		if err != nil {
			return nil, err
		}
		attrs["local_port_id"] = id
	}
	setIfTruthy(c, attrs, "ip_mode", "ip_mode")
	return attrs, nil
}

func localIPCreate(c *app.Ctx) (any, error) {
	attrs, err := localIPAttrs(c)
	if err != nil {
		return nil, err
	}
	o, err := resLocalIP.Create(c, attrs)
	if err != nil {
		return nil, err
	}
	return resLocalIP.Show(o), nil
}

func localIPList(c *app.Ctx) (any, error) {
	q := url.Values{}
	attrs, err := localIPAttrs(c)
	if err != nil {
		return nil, err
	}
	delete(attrs, "description")
	for k, v := range attrs {
		q.Set(k, app.Str(v))
	}
	data, err := resLocalIP.ListObjs(c, q)
	if err != nil {
		return nil, err
	}
	return List(data, resLocalIP.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "project_id", "Local Port ID", "local_port_id",
		"Network", "network_id", "Local IP address", "local_ip_address", "IP mode", "ip_mode")), nil
}

func localIPSet(c *app.Ctx) (any, error) {
	o, err := resLocalIP.Find(c, c.Args.Str("local_ip"))
	if err != nil {
		return nil, err
	}
	attrs := M{}
	setIfNotNone(c, attrs, "name", "name")
	setIfNotNone(c, attrs, "description", "description")
	if len(attrs) > 0 {
		_, err = resLocalIP.Update(c, app.Str(o["id"]), attrs)
	}
	return nil, err
}

func lipAssocCreate(c *app.Ctx) (any, error) {
	a := c.Args
	pid, err := resPort.ID(c, a.Str("fixed_port"))
	if err != nil {
		return nil, err
	}
	attrs := M{"fixed_port_id": pid}
	setIfTruthy(c, attrs, "fixed_ip", "fixed_ip")
	lip, err := resLocalIP.Find(c, a.Str("local_ip"))
	if err != nil {
		return nil, err
	}
	o, err := c.PostKey(svc, "/local_ips/"+app.Str(lip["id"])+"/port_associations", "port_association", M{"port_association": attrs})
	if err != nil {
		return nil, err
	}
	d := app.SDK("network.LocalIPAssociation", o)
	if d["local_ip_id"] == nil {
		d["local_ip_id"] = lip["id"]
	}
	return app.SDKShow(d, nil, []string{"location", "name", "id", "tenant_id"}, nil), nil
}

func lipAssocDelete(c *app.Ctx) (any, error) {
	a := c.Args
	lip, err := resLocalIP.Find(c, a.Str("local_ip"))
	if err != nil {
		return nil, err
	}
	items := a.List("fixed_port_id")
	failed := 0
	for _, p := range items {
		if err := c.Delete(svc, "/local_ips/"+app.Str(lip["id"])+"/port_associations/"+p); err != nil {
			failed++
			c.Error("Failed to delete fixed port ID '%s': %s", p, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("%d of %d Local IP Associations failed to delete.", failed, len(items))
	}
	return nil, nil
}

func lipAssocList(c *app.Ctx) (any, error) {
	a := c.Args
	lip, err := resLocalIP.Find(c, a.Str("local_ip"))
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if a.Truthy("fixed_port") {
		id, err := resPort.ID(c, a.Str("fixed_port"))
		if err != nil {
			return nil, err
		}
		q.Set("fixed_port_id", id)
	}
	if a.Truthy("fixed_ip") {
		q.Set("fixed_ip", a.Str("fixed_ip"))
	}
	if a.Truthy("host") {
		q.Set("host", a.Str("host"))
	}
	data, err := c.List(svc, "/local_ips/"+app.Str(lip["id"])+"/port_associations", "port_associations", q)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("network.LocalIPAssociation", data)
	return List(data, []app.Col{{Header: "Local IP ID", Key: "local_ip_id"}, {Header: "Local IP Address", Key: "local_ip_address"},
		{Header: "Fixed port ID", Key: "fixed_port_id"}, {Header: "Fixed IP", Key: "fixed_ip"}, {Header: "Host", Key: "host"}}), nil
}
