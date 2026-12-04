package share

import (
	"github.com/arnaudmorin/openstacg/internal/cli"
)

var netFields = []field{
	{flag: "name", key: "name"},
	{flag: "description", key: "description"},
	{flag: "neutron-net-id", key: "neutron_net_id", kind: kRef, r: &resNeutronNet},
	{flag: "neutron-subnet-id", key: "neutron_subnet_id", kind: kRef, r: &resNeutronSubnet},
}

var netFlags = []cli.Flag{
	cli.Str("name", "Name of the share network"),
	cli.Str("description", "Description of the share network"),
	cli.Str("neutron-net-id", "Neutron network (name or ID)"),
	cli.Str("neutron-subnet-id", "Neutron subnet (name or ID)"),
}

var secServiceFields = []field{
	{flag: "name", key: "name"}, {flag: "description", key: "description"}, {flag: "dns-ip", key: "dns_ip"},
	{flag: "ou", key: "ou"}, {flag: "server", key: "server"}, {flag: "domain", key: "domain"},
	{flag: "user", key: "user"}, {flag: "password", key: "password"}, {flag: "default-ad-site", key: "default_ad_site"},
}

var secServiceFlags = []cli.Flag{
	cli.Str("name", "Name of the security service"),
	cli.Str("description", "Description of the security service"),
	cli.Str("dns-ip", "DNS server IP used inside the project network"),
	cli.Str("ou", "Organizational unit (active_directory)"),
	cli.Str("server", "Security service IP address or hostname"),
	cli.Str("domain", "Domain of the security service"),
	cli.Str("user", "User or group used by the project"),
	cli.Str("password", "Password of the user"),
	cli.Str("default-ad-site", "Default site of the Active Directory"),
}

func netArg() []cli.Arg { return arg("share_network", "The share network (name or ID)") }

func netID(c *cli.Ctx) (string, error) { return c.FindID(resNetwork, c.Arg("share_network")) }

func subnetPath(c *cli.Ctx) (string, error) {
	id, err := netID(c)
	return resNetwork.Path + "/" + esc(id) + "/subnets", err
}

var subnetArgs = append(netArg(), cli.Pos("subnet", "ID of the share network subnet"))

func init() {
	cli.Register("share",
		cli.Cmd{Name: "share network create", Help: "Create a share network", Out: cli.OutShow,
			Flags: append(netFlags, cli.Str("availability-zone", "Availability zone of the default subnet")),
			Run:   createCmd(resNetwork, append(netFields, field{flag: "availability-zone", key: "availability_zone"}), nil)},
		cli.Cmd{Name: "share network list", Help: "List share networks", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("description", "Filter by description"),
				cli.Str("name-contains", "Filter by a part of the name"), cli.Str("description-contains", "Filter by a part of the description"),
				cli.Str("neutron-net-id", "Filter by neutron network ID"), cli.Str("neutron-subnet-id", "Filter by neutron subnet ID"),
				cli.Str("network-type", "Filter by network type"), cli.Int("segmentation-id", "Filter by segmentation ID"),
				cli.Str("cidr", "Filter by CIDR"), cli.Int("ip-version", "Filter by IP version"),
				cli.Str("security-service", "Filter by security service (name or ID)"),
				cli.Str("created-since", "Created after this date"), cli.Str("created-before", "Created before this date"),
				cli.Str("project", "Filter by project (name or ID, admin)"), allFlag, longFlag,
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "description": "description", "name-contains": "name~", "description-contains": "description~",
					"neutron-net-id": "neutron_net_id", "neutron-subnet-id": "neutron_subnet_id", "network-type": "network_type",
					"segmentation-id": "segmentation_id", "cidr": "cidr", "ip-version": "ip_version",
					"created-since": "created_since", "created-before": "created_before"}.values(c)
				if err := refQuery(c, q, "security-service", "security_service_id", resSecService); err != nil {
					return err
				}
				if err := projectQuery(c, q); err != nil {
					return err
				}
				return list(c, "/share-networks/detail", "share_networks", q, cols("id", "name"),
					cols("id", "name", "description", "status", "project_id", "share_network_subnets", "created_at"))
			}},
		cli.Cmd{Name: "share network show", Help: "Show share network details", Out: cli.OutShow, Args: netArg(), Run: showCmd(resNetwork, "share_network")},
		cli.Cmd{Name: "share network delete", Help: "Delete share networks", Args: many("share_network", "Share networks to delete (name or ID)"),
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resNetwork, "share_network")},
		cli.Cmd{Name: "share network set", Help: "Set share network properties", Args: netArg(),
			Flags: append(append([]cli.Flag{}, netFlags...),
				statusFlag("share network", "active", "error", "network_change"),
				cli.Str("new-security-service", "Security service to add, or to replace --current-security-service with (name or ID)"),
				cli.Str("current-security-service", "Security service to replace (name or ID)"),
				cli.Bool("check-only", "Only check that the security service change is possible"),
				cli.Bool("restart-check", "Restart the check instead of returning its last result")),
			Run: netSet},
		cli.Cmd{Name: "share network unset", Help: "Unset share network properties", Args: netArg(),
			Flags: append(unsetFlags(netFields[:2]), cli.Str("security-service", "Security service to remove (name or ID)")),
			Run: func(c *cli.Ctx) error {
				if err := unsetCmd(resNetwork, "share_network", netFields[:2], false)(c); err != nil {
					return err
				}
				if !c.Has("security-service") {
					return nil
				}
				id, err := netID(c)
				if err != nil {
					return err
				}
				ss, err := c.FindID(resSecService, c.Str("security-service"))
				if err != nil {
					return err
				}
				_, err = action(c, resNetwork, id, "remove_security_service", M{"security_service_id": ss})
				return err
			}},

		cli.Cmd{Name: "share network subnet create", Help: "Create a share network subnet", Out: cli.OutShow, Args: netArg(),
			Flags: []cli.Flag{cli.Str("neutron-net-id", "Neutron network (name or ID)"), cli.Str("neutron-subnet-id", "Neutron subnet (name or ID)"),
				cli.Str("availability-zone", "Availability zone of the subnet"), propSetFlag},
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				body, err := fields(c, append(netFields[2:], field{flag: "availability-zone", key: "availability_zone"},
					field{flag: "property", key: "metadata", kind: kKV}))
				if err != nil {
					return err
				}
				m, err := c.Post(svc, p, M{"share-network-subnet": body})
				if err != nil {
					return err
				}
				return c.PrintObj(clean(cli.Sub(m, "share_network_subnet")))
			}},
		cli.Cmd{Name: "share network subnet list", Help: "List the subnets of a share network", Out: cli.OutList, Args: netArg(),
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["share_network_subnets"]), cols("id", "availability_zone", "neutron_net_id", "neutron_subnet_id", "cidr", "network_type", "segmentation_id"))
			}},
		cli.Cmd{Name: "share network subnet show", Help: "Show a share network subnet", Out: cli.OutShow, Args: subnetArgs,
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p+"/"+esc(c.Arg("subnet")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(cli.Sub(m, "share_network_subnet")))
			}},
		cli.Cmd{Name: "share network subnet delete", Help: "Delete share network subnets",
			Args: append(netArg(), cli.PosMany("subnet", "IDs of the subnets to delete")),
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				return c.Each(c.Args("subnet"), "share network subnet", func(id string) error { return c.Delete(svc, p+"/"+esc(id)) })
			}},
		cli.Cmd{Name: "share network subnet set", Help: "Set the metadata of a share network subnet", Args: subnetArgs,
			Flags: []cli.Flag{propSetFlag},
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				return setMetadata(c, p+"/"+esc(c.Arg("subnet")))
			}},
		cli.Cmd{Name: "share network subnet unset", Help: "Unset the metadata of a share network subnet", Args: subnetArgs,
			Flags: []cli.Flag{propUnsetFlag},
			Run: func(c *cli.Ctx) error {
				p, err := subnetPath(c)
				if err != nil {
					return err
				}
				return unsetMetadata(c, p+"/"+esc(c.Arg("subnet")))
			}},

		cli.Cmd{Name: "security service create", Help: "Create a security service", Out: cli.OutShow,
			Args:  arg("type", "Type of the security service (ldap, kerberos, active_directory)"),
			Flags: secServiceFlags,
			Run: createCmd(resSecService, secServiceFields, func(c *cli.Ctx, body M) error {
				body["type"] = c.Arg("type")
				return nil
			})},
		cli.Cmd{Name: "security service list", Help: "List security services", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "Filter by name"), cli.Str("type", "Filter by type"), cli.Str("status", "Filter by status"),
				cli.Str("share-network", "Filter by share network (name or ID)"), cli.Str("dns-ip", "Filter by DNS IP"),
				cli.Str("server", "Filter by server"), cli.Str("domain", "Filter by domain"), cli.Str("user", "Filter by user"),
				allFlag, longFlag,
			}, pageFlags),
			Run: func(c *cli.Ctx) error {
				q := query{"name": "name", "type": "type", "status": "status", "dns-ip": "dns_ip", "server": "server",
					"domain": "domain", "user": "user"}.values(c)
				if err := refQuery(c, q, "share-network", "share_network_id", resNetwork); err != nil {
					return err
				}
				return list(c, "/security-services/detail", "security_services", q, cols("id", "name", "status", "type"),
					cols("id", "name", "status", "type", "description", "dns_ip", "server", "domain", "ou", "user", "share_networks", "project_id"))
			}},
		cli.Cmd{Name: "security service show", Help: "Show security service details", Out: cli.OutShow,
			Args: arg("security_service", "The security service (name or ID)"), Run: showCmd(resSecService, "security_service")},
		cli.Cmd{Name: "security service set", Help: "Set security service properties",
			Args: arg("security_service", "The security service (name or ID)"), Flags: secServiceFlags,
			Run: setCmd(resSecService, "security_service", secServiceFields, false)},
		cli.Cmd{Name: "security service unset", Help: "Unset security service properties",
			Args: arg("security_service", "The security service (name or ID)"), Flags: unsetFlags(secServiceFields),
			Run: unsetCmd(resSecService, "security_service", secServiceFields, false)},
		cli.Cmd{Name: "security service delete", Help: "Delete security services",
			Args: many("security_service", "Security services to delete (name or ID)"), Run: deleteCmd(resSecService, "security_service")},
	)
}

func netSet(c *cli.Ctx) error {
	if err := setCmd(resNetwork, "share_network", netFields, false)(c); err != nil {
		return err
	}
	if !c.Has("new-security-service") {
		if c.Has("current-security-service") || c.Bool("check-only") {
			return cli.Errorf("--new-security-service is required")
		}
		return nil
	}
	id, err := netID(c)
	if err != nil {
		return err
	}
	newID, err := c.FindID(resSecService, c.Str("new-security-service"))
	if err != nil {
		return err
	}
	name, args := "add_security_service", M{"security_service_id": newID}
	if c.Has("current-security-service") {
		cur, err := c.FindID(resSecService, c.Str("current-security-service"))
		if err != nil {
			return err
		}
		name, args = "update_security_service", M{"current_service_id": cur, "new_service_id": newID}
	}
	if c.Bool("check-only") {
		name += "_check"
		args["reset_operation"] = c.Bool("restart-check")
		m, err := action(c, resNetwork, id, name, args)
		if err != nil {
			return err
		}
		return c.PrintObj(m)
	}
	_, err = action(c, resNetwork, id, name, args)
	return err
}
