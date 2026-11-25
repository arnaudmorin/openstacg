package network

import (
	"net"
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	m1LocalIP = res("/local_ips", "local_ip", "local_ips", "local IP")
	m1IPAvail = cli.Res{Svc: svc, Path: "/network-ip-availabilities", Key: "network_ip_availability", ListKey: "network_ip_availabilities", Name: "IP availability"}
)

func init() {
	ag := []cli.Arg{cli.Pos("address-group", "Address group (name or ID)")}
	as := []cli.Arg{cli.Pos("address-scope", "Address scope (name or ID)")}
	lip := []cli.Arg{cli.Pos("local-ip", "Local IP (name or ID)")}
	fip := []cli.Arg{cli.Pos("floating-ip", "Floating IP (IP address or ID)")}
	share := []cli.Flag{cli.Bool("share", "Share between projects"), cli.Bool("no-share", "Do not share between projects")}
	shareExcl := [][]string{{"share", "no-share"}}
	nameFilter := cli.Str("name", "Filter by name")

	cli.Register("network",
		cli.Cmd{
			Name: "address group create", Help: "Create an address group", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New address group name")},
			Flags: join([]cli.Flag{
				cli.Str("description", "Address group description"),
				cli.List("address", "IP address or CIDR (repeatable)"),
			}, projectFlags),
			Run: addrGroupCreate,
		},
		cli.Cmd{Name: "address group delete", Help: "Delete address groups", Args: []cli.Arg{cli.PosMany("address-group", "Address group (name or ID)")}, Run: del(resAddrGroup, "address-group")},
		cli.Cmd{
			Name: "address group list", Help: "List address groups", Out: cli.OutList,
			Flags: join([]cli.Flag{nameFilter}, projectFlags),
			Run: func(c *cli.Ctx) error {
				return m1List(c, resAddrGroup, nil, cli.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "project_id", "Addresses", "addresses"))
			},
		},
		cli.Cmd{
			Name: "address group set", Help: "Set address group properties", Args: ag,
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("description", "New description"),
				cli.List("address", "IP address or CIDR to add (repeatable)"),
			},
			Run: func(c *cli.Ctx) error { return addrGroupAddresses(c, "add_addresses") },
		},
		cli.Cmd{Name: "address group show", Help: "Show address group details", Out: cli.OutShow, Args: ag, Run: show(resAddrGroup, "address-group")},
		cli.Cmd{
			Name: "address group unset", Help: "Unset address group properties", Args: ag,
			Flags: []cli.Flag{cli.List("address", "IP address or CIDR to remove (repeatable)")},
			Run:   func(c *cli.Ctx) error { return addrGroupAddresses(c, "remove_addresses") },
		},

		cli.Cmd{
			Name: "address scope create", Help: "Create an address scope", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "New address scope name")},
			Flags: join([]cli.Flag{cli.Str("ip-version", "IP version").OneOf("4", "6").Def("4")}, share, projectFlags),
			Excl:  shareExcl,
			Run:   addrScopeCreate,
		},
		cli.Cmd{Name: "address scope delete", Help: "Delete address scopes", Args: []cli.Arg{cli.PosMany("address-scope", "Address scope (name or ID)")}, Run: del(resAddrScope, "address-scope")},
		cli.Cmd{
			Name: "address scope list", Help: "List address scopes", Out: cli.OutList,
			Flags: join([]cli.Flag{nameFilter, cli.Str("ip-version", "Filter by IP version").OneOf("4", "6")}, share, projectFlags),
			Excl:  shareExcl,
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				boolQuery(c, q, "share", "no-share", "shared")
				if v := c.Str("ip-version"); v != "" {
					q.Set("ip_version", v)
				}
				return m1List(c, resAddrScope, q, cli.Cols("ID", "id", "Name", "name", "IP Version", "ip_version", "Shared", "shared", "Project", "project_id"))
			},
		},
		cli.Cmd{
			Name: "address scope set", Help: "Set address scope properties", Args: as,
			Flags: join([]cli.Flag{cli.Str("name", "New name")}, share),
			Excl:  shareExcl,
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setBool(c, attrs, "share", "no-share", "shared")
				return m1Update(c, resAddrScope, "address-scope", attrs)
			},
		},
		cli.Cmd{Name: "address scope show", Help: "Show address scope details", Out: cli.OutShow, Args: as, Run: show(resAddrScope, "address-scope")},

		cli.Cmd{
			Name: "ip availability list", Help: "List IP availability of networks", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("ip-version", "IP version").OneOf("4", "6").Def("4")}, projectFlags),
			Run: func(c *cli.Ctx) error {
				q := url.Values{"ip_version": {c.Str("ip-version")}}
				return m1List(c, m1IPAvail, q, cli.Cols("Network ID", "network_id", "Network Name", "network_name", "Total IPs", "total_ips", "Used IPs", "used_ips"))
			},
		},
		cli.Cmd{
			Name: "ip availability show", Help: "Show IP availability of a network", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("network", "Network (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resNetwork, c.Arg("network"))
				if err != nil {
					return err
				}
				o, err := c.GetRes(m1IPAvail, id)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},

		cli.Cmd{
			Name: "local ip create", Help: "Create a local IP", Out: cli.OutShow,
			Flags: join([]cli.Flag{
				cli.Str("name", "Local IP name"),
				cli.Str("description", "Local IP description"),
				cli.Str("network", "Network to allocate the local IP from (name or ID)"),
				cli.Str("local-port", "Port to allocate the local IP from (name or ID)"),
				cli.Str("local-ip-address", "IP address or CIDR"),
				cli.Str("ip-mode", "IP mode"),
			}, projectFlags),
			Run: func(c *cli.Ctx) error {
				attrs, err := localIPAttrs(c)
				if err != nil {
					return err
				}
				setStr(c, attrs, "description", "description")
				o, err := create(c, m1LocalIP, attrs)
				if err != nil {
					return err
				}
				return c.PrintObj(o)
			},
		},
		cli.Cmd{Name: "local ip delete", Help: "Delete local IPs", Args: []cli.Arg{cli.PosMany("local-ip", "Local IP (name or ID)")}, Run: del(m1LocalIP, "local-ip")},
		cli.Cmd{
			Name: "local ip list", Help: "List local IPs", Out: cli.OutList,
			Flags: join([]cli.Flag{
				nameFilter,
				cli.Str("network", "Filter by network (name or ID)"),
				cli.Str("local-port", "Filter by local port (name or ID)"),
				cli.Str("local-ip-address", "Filter by local IP address"),
				cli.Str("ip-mode", "Filter by IP mode"),
			}, projectFlags),
			Run: localIPList,
		},
		cli.Cmd{
			Name: "local ip set", Help: "Set local IP properties", Args: lip,
			Flags: []cli.Flag{cli.Str("name", "New name"), cli.Str("description", "New description")},
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				setStr(c, attrs, "name", "name")
				setStr(c, attrs, "description", "description")
				return m1Update(c, m1LocalIP, "local-ip", attrs)
			},
		},
		cli.Cmd{Name: "local ip show", Help: "Show local IP details", Out: cli.OutShow, Args: lip, Run: show(m1LocalIP, "local-ip")},
		cli.Cmd{
			Name: "local ip association create", Help: "Associate a local IP with a port", Out: cli.OutShow,
			Args:  []cli.Arg{lip[0], cli.Pos("fixed-port", "Port (name or ID)")},
			Flags: []cli.Flag{cli.Str("fixed-ip", "Fixed IP of the port")},
			Run:   lipAssocCreate,
		},
		cli.Cmd{
			Name: "local ip association delete", Help: "Delete local IP associations",
			Args: []cli.Arg{lip[0], cli.PosMany("fixed-port-id", "Fixed port ID of the association")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(m1LocalIP, c.Arg("local-ip"))
				if err != nil {
					return err
				}
				return c.Each(c.Args("fixed-port-id"), "local IP association", func(p string) error {
					return c.Delete(svc, "/local_ips/"+id+"/port_associations/"+url.PathEscape(p))
				})
			},
		},
		cli.Cmd{
			Name: "local ip association list", Help: "List local IP associations", Out: cli.OutList,
			Args: lip,
			Flags: []cli.Flag{
				cli.Str("fixed-port", "Filter by fixed port (name or ID)"),
				cli.Str("fixed-ip", "Filter by fixed IP"),
				cli.Str("host", "Filter by host"),
			},
			Run: lipAssocList,
		},

		cli.Cmd{
			Name: "floating ip create", Help: "Create a floating IP", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("network", "Network to allocate the floating IP from (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("subnet", "Subnet to allocate the floating IP from (name or ID)"),
				cli.Str("port", "Port to associate with the floating IP (name or ID)"),
				cli.Str("floating-ip-address", "Floating IP address"),
				cli.Str("fixed-ip-address", "Fixed IP address mapped to the floating IP"),
				cli.Str("qos-policy", "QoS policy (name or ID)"),
				cli.Str("description", "Floating IP description"),
				cli.Str("dns-domain", "DNS domain"),
				cli.Str("dns-name", "DNS name"),
				cli.Str("router", "Router hosting the floating IP (name or ID)"),
			}, projectFlags, tagSetFlags("floating IP")),
			Run: fipCreate,
		},
		cli.Cmd{Name: "floating ip delete", Help: "Delete floating IPs", Args: []cli.Arg{cli.PosMany("floating-ip", "Floating IP (IP address or ID)")}, Run: del(resFloatingIP, "floating-ip")},
		cli.Cmd{
			Name: "floating ip list", Help: "List floating IPs", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Bool("long", "List more fields"),
				cli.List("network", "Filter by floating network (name or ID, repeatable)"),
				cli.List("port", "Filter by port (name or ID, repeatable)"),
				cli.List("router", "Filter by router (name or ID, repeatable)"),
				cli.Str("fixed-ip-address", "Filter by fixed IP address"),
				cli.Str("floating-ip-address", "Filter by floating IP address"),
				cli.Str("status", "Filter by status").OneOf("ACTIVE", "DOWN"),
			}, projectFlags, tagFilterFlags("floating IP")),
			Run: fipList,
		},
		cli.Cmd{
			Name: "floating ip set", Help: "Set floating IP properties", Args: fip,
			Flags: join([]cli.Flag{
				cli.Str("port", "Associate the floating IP with this port (name or ID)"),
				cli.Str("fixed-ip-address", "Fixed IP of the port (when it has several)"),
				cli.Str("description", "New description"),
				cli.Str("qos-policy", "QoS policy (name or ID)"),
				cli.Bool("no-qos-policy", "Remove the QoS policy"),
				cli.Str("router", "Router hosting the floating IP (name or ID)"),
			}, tagSetFlags("floating IP")),
			Excl: [][]string{{"qos-policy", "no-qos-policy"}},
			Run:  fipSet,
		},
		cli.Cmd{Name: "floating ip show", Help: "Show floating IP details", Out: cli.OutShow, Args: fip, Run: show(resFloatingIP, "floating-ip")},
		cli.Cmd{
			Name: "floating ip unset", Help: "Unset floating IP properties", Args: fip,
			Flags: join([]cli.Flag{
				cli.Bool("port", "Disassociate the port"),
				cli.Bool("qos-policy", "Remove the QoS policy"),
			}, tagUnsetFlags("floating IP")),
			Excl: [][]string{{"tag", "all-tag"}},
			Run:  fipUnset,
		},
	)
}

func m1List(c *cli.Ctx, r cli.Res, q url.Values, cols []cli.Col) error {
	if q == nil {
		q = url.Values{}
	}
	if v := c.Str("name"); v != "" {
		q.Set("name", v)
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	fields(q, cols)
	items, err := c.GetAll(svc, r.Path, r.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func m1Update(c *cli.Ctx, r cli.Res, arg string, attrs M) error {
	id, err := c.FindID(r, c.Arg(arg))
	if err != nil || len(attrs) == 0 {
		return err
	}
	_, err = update(c, r, id, attrs)
	return err
}

func m1CIDRs(l []string) ([]any, error) {
	out := make([]any, 0, len(l))
	for _, a := range l {
		if ip := net.ParseIP(a); ip != nil {
			bits := 128
			if ip4 := ip.To4(); ip4 != nil {
				ip, bits = ip4, 32
			}
			out = append(out, (&net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}).String())
			continue
		}
		if _, _, err := net.ParseCIDR(a); err != nil {
			return nil, cli.Errorf("invalid IP address or CIDR %q", a)
		}
		out = append(out, a)
	}
	return out, nil
}

func addrGroupCreate(c *cli.Ctx) error {
	addrs, err := m1CIDRs(c.List("address"))
	if err != nil {
		return err
	}
	attrs := M{"name": c.Arg("name"), "addresses": addrs}
	setStr(c, attrs, "description", "description")
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resAddrGroup, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func addrGroupAddresses(c *cli.Ctx, action string) error {
	id, err := c.FindID(resAddrGroup, c.Arg("address-group"))
	if err != nil {
		return err
	}
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	if len(attrs) > 0 {
		if _, err := update(c, resAddrGroup, id, attrs); err != nil {
			return err
		}
	}
	if !c.Has("address") {
		return nil
	}
	addrs, err := m1CIDRs(c.List("address"))
	if err != nil {
		return err
	}
	_, err = c.Put(svc, resAddrGroup.Path+"/"+id+"/"+action, M{"addresses": addrs})
	return err
}

func addrScopeCreate(c *cli.Ctx) error {
	attrs := M{"name": c.Arg("name"), "ip_version": 4}
	if c.Str("ip-version") == "6" {
		attrs["ip_version"] = 6
	}
	setBool(c, attrs, "share", "no-share", "shared")
	if c.Has("project") {
		var err error
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resAddrScope, attrs)
	if err != nil {
		return err
	}
	return c.PrintObj(o)
}

func localIPAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "local-ip-address", "local_ip_address")
	setStr(c, attrs, "ip-mode", "ip_mode")
	var err error
	if c.Has("network") {
		if attrs["network_id"], err = c.FindID(resNetwork, c.Str("network")); err != nil {
			return nil, err
		}
	}
	if c.Has("local-port") {
		if attrs["local_port_id"], err = c.FindID(resPort, c.Str("local-port")); err != nil {
			return nil, err
		}
	}
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return nil, err
		}
	}
	return attrs, nil
}

func localIPList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Name", "name", "Description", "description", "Project", "project_id", "Local Port ID", "local_port_id",
		"Network", "network_id", "Local IP address", "local_ip_address", "IP mode", "ip_mode")
	attrs, err := localIPAttrs(c)
	if err != nil {
		return err
	}
	q := url.Values{}
	for k, v := range attrs {
		q.Set(k, cli.S(v))
	}
	fields(q, cols)
	items, err := c.GetAll(svc, m1LocalIP.Path, m1LocalIP.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func lipAssocCreate(c *cli.Ctx) error {
	id, err := c.FindID(m1LocalIP, c.Arg("local-ip"))
	if err != nil {
		return err
	}
	pid, err := c.FindID(resPort, c.Arg("fixed-port"))
	if err != nil {
		return err
	}
	attrs := M{"fixed_port_id": pid}
	setStr(c, attrs, "fixed-ip", "fixed_ip")
	m, err := c.Post(svc, m1LocalIP.Path+"/"+id+"/port_associations", M{"port_association": attrs})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, "port_association"))
}

func lipAssocList(c *cli.Ctx) error {
	id, err := c.FindID(m1LocalIP, c.Arg("local-ip"))
	if err != nil {
		return err
	}
	cols := cli.Cols("Local IP ID", "local_ip_id", "Local IP Address", "local_ip_address", "Fixed port ID", "fixed_port_id",
		"Fixed IP", "fixed_ip", "Host", "host")
	q := url.Values{}
	if v := c.Str("fixed-port"); v != "" {
		pid, err := c.FindID(resPort, v)
		if err != nil {
			return err
		}
		q.Set("fixed_port_id", pid)
	}
	for flag, key := range map[string]string{"fixed-ip": "fixed_ip", "host": "host"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	fields(q, cols)
	items, err := c.GetAll(svc, m1LocalIP.Path+"/"+id+"/port_associations", "port_associations", q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func fipAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "floating-ip-address", "floating_ip_address")
	setStr(c, attrs, "fixed-ip-address", "fixed_ip_address")
	setStr(c, attrs, "description", "description")
	setStr(c, attrs, "dns-domain", "dns_domain")
	setStr(c, attrs, "dns-name", "dns_name")
	var err error
	for flag, x := range map[string]struct {
		r   cli.Res
		key string
	}{"subnet": {resSubnet, "subnet_id"}, "port": {resPort, "port_id"}, "qos-policy": {resQoSPolicy, "qos_policy_id"}, "router": {resRouter, "router_id"}} {
		if v := c.Str(flag); v != "" {
			if attrs[x.key], err = c.FindID(x.r, v); err != nil {
				return nil, err
			}
		}
	}
	if c.Bool("no-qos-policy") {
		attrs["qos_policy_id"] = nil
	}
	return attrs, nil
}

func fipCreate(c *cli.Ctx) error {
	attrs, err := fipAttrs(c)
	if err != nil {
		return err
	}
	if attrs["floating_network_id"], err = c.FindID(resNetwork, c.Arg("network")); err != nil {
		return err
	}
	if c.Has("project") {
		if attrs["project_id"], err = c.ProjectFlag("project"); err != nil {
			return err
		}
	}
	o, err := create(c, resFloatingIP, attrs)
	if err != nil {
		return err
	}
	if o, err = snTagged(c, resFloatingIP, o); err != nil {
		return err
	}
	return c.PrintObj(o)
}

func fipList(c *cli.Ctx) error {
	cols := cli.Cols("ID", "id", "Floating IP Address", "floating_ip_address", "Fixed IP Address", "fixed_ip_address",
		"Port", "port_id", "Floating Network", "floating_network_id", "Project", "project_id")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Router", "router_id", "Status", "status", "Description", "description", "Tags", "tags",
			"DNS Name", "dns_name", "DNS Domain", "dns_domain")...)
	}
	q := url.Values{}
	for flag, x := range map[string]struct {
		r   cli.Res
		key string
	}{"network": {resNetwork, "floating_network_id"}, "port": {resPort, "port_id"}, "router": {resRouter, "router_id"}} {
		for _, v := range c.List(flag) {
			id, err := c.FindID(x.r, v)
			if err != nil {
				return err
			}
			q.Add(x.key, id)
		}
	}
	for flag, key := range map[string]string{"fixed-ip-address": "fixed_ip_address", "floating-ip-address": "floating_ip_address", "status": "status"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("project_id", id)
	}
	tagFilters(c, q)
	fields(q, cols)
	items, err := c.GetAll(svc, resFloatingIP.Path, resFloatingIP.ListKey, q)
	if err != nil {
		return err
	}
	return c.PrintList(items, cols)
}

func fipSet(c *cli.Ctx) error {
	attrs, err := fipAttrs(c)
	if err != nil {
		return err
	}
	return fipUpdate(c, attrs, false)
}

func fipUnset(c *cli.Ctx) error {
	attrs := M{}
	if c.Bool("port") {
		attrs["port_id"] = nil
	}
	if c.Bool("qos-policy") {
		attrs["qos_policy_id"] = nil
	}
	return fipUpdate(c, attrs, true)
}

func fipUpdate(c *cli.Ctx, attrs M, unset bool) error {
	tags := c.Has("tag") || c.Has("no-tag") || c.Has("all-tag")
	if !tags {
		return m1Update(c, resFloatingIP, "floating-ip", attrs)
	}
	o, err := c.Find(resFloatingIP, c.Arg("floating-ip"))
	if err != nil {
		return err
	}
	id := cli.S(o["id"])
	if len(attrs) > 0 {
		if _, err := update(c, resFloatingIP, id, attrs); err != nil {
			return err
		}
	}
	return applyTags(c, resFloatingIP.Path+"/"+id, o, unset)
}
