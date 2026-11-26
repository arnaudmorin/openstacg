package loadbalancer

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	provisioningStatus = []string{"ACTIVE", "ERROR", "PENDING_CREATE", "PENDING_UPDATE", "PENDING_DELETE"}
	operatingStatus    = []string{"ONLINE", "DRAINING", "OFFLINE", "DEGRADED", "ERROR", "NO_MONITOR"}
)

func lbArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("load_balancer", help)} }

func init() {
	common := []cli.Flag{
		cli.Str("description", "Set load balancer description"),
		cli.Str("vip-qos-policy-id", "Set QoS policy for the VIP port (name or ID, 'None' to unset)"),
		cli.List("vip-sg-id", "Custom security group for the VIP port (name or ID, repeatable)"),
	}
	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer create", Help: "Create a load balancer", Out: cli.OutShow,
			Flags: join([]cli.Flag{
				cli.Str("name", "New load balancer name"),
				cli.Str("vip-address", "Set the VIP IP address"),
				cli.Str("vip-port-id", "Set port for the load balancer (name or ID)"),
				cli.Str("vip-subnet-id", "Set subnet for the load balancer (name or ID)"),
				cli.Str("vip-network-id", "Set network for the load balancer (name or ID)"),
				cli.List("additional-vip", "Expose an additional VIP (repeatable)").Meta("subnet-id=<name-or-uuid>[,ip-address=<ip>]"),
				cli.Str("project", "Project for the load balancer (name or ID)"),
				cli.Str("provider", "Provider name for the load balancer"),
				cli.Str("availability-zone", "Availability zone for the load balancer"),
				cli.Str("flavor", "Flavor for the load balancer (name or ID)"),
				waitFlag,
			}, common, enableFlags("load balancer (default)"), tagCreateFlags("load balancer")),
			Excl: [][]string{enableExcl, {"vip-port-id", "vip-network-id"}},
			Run:  lbCreate,
		},
		cli.Cmd{
			Name: "loadbalancer delete", Help: "Delete load balancers",
			Args: []cli.Arg{cli.PosMany("load_balancer", "Load balancer to delete (name or ID)")},
			Flags: []cli.Flag{
				cli.Bool("cascade", "Cascade the delete to all child elements of the load balancer"),
				waitFlag,
			},
			Run: func(c *cli.Ctx) error {
				var q url.Values
				if c.Bool("cascade") {
					q = url.Values{"cascade": {"true"}}
				}
				return c.Each(c.Args("load_balancer"), "load balancer", func(ref string) error {
					id, err := c.FindID(resLB, ref)
					if err != nil {
						return err
					}
					return del(c, resLB, id, q)
				})
			},
		},
		cli.Cmd{
			Name: "loadbalancer failover", Help: "Trigger load balancer failover",
			Args: lbArg("Name or UUID of the load balancer"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resLB, c.Arg("load_balancer"))
				if err != nil {
					return err
				}
				if _, err := c.Put(svc, resLB.Path+"/"+url.PathEscape(id)+"/failover", nil); err != nil {
					return err
				}
				if c.Bool("wait") {
					_, err = waitActive(c, resLB, id)
				}
				return err
			},
		},
		cli.Cmd{
			Name: "loadbalancer list", Help: "List load balancers", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "List load balancers according to their name"),
				cli.Bool("enable", "List enabled load balancers"),
				cli.Bool("disable", "List disabled load balancers"),
				cli.Str("project", "List load balancers according to their project (name or ID)"),
				cli.Str("vip-network-id", "List load balancers according to their VIP network (name or ID)"),
				cli.Str("vip-subnet-id", "List load balancers according to their VIP subnet (name or ID)"),
				cli.Str("vip-qos-policy-id", "List load balancers according to their VIP QoS policy (name or ID)"),
				cli.Str("vip-port-id", "List load balancers according to their VIP port (name or ID)"),
				cli.Str("provisioning-status", "List load balancers according to their provisioning status").OneOf(provisioningStatus...).Upper(),
				cli.Str("operating-status", "List load balancers according to their operating status").OneOf(operatingStatus...).Upper(),
				cli.Str("provider", "List load balancers according to their provider"),
				cli.Str("flavor", "List load balancers according to their flavor (name or ID)"),
				cli.Str("availability-zone", "List load balancers according to their availability zone"),
			}, tagFilterFlags("load balancer")),
			Excl: [][]string{enableExcl},
			Run:  lbList,
		},
		cli.Cmd{Name: "loadbalancer show", Help: "Show the details for a single load balancer", Out: cli.OutShow,
			Args: lbArg("Name or UUID of the load balancer"), Run: findShow(resLB, "load_balancer")},
		cli.Cmd{
			Name: "loadbalancer set", Help: "Update a load balancer",
			Args:  lbArg("Name or UUID of the load balancer to update"),
			Flags: join([]cli.Flag{cli.Str("name", "Set load balancer name")}, common, enableFlags("load balancer"), []cli.Flag{waitFlag}, tagSetFlags("load balancer")),
			Excl:  [][]string{enableExcl},
			Run:   setCmd(top(resLB, "load_balancer"), lbAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer unset", Help: "Clear load balancer settings",
			Args:  lbArg("Name or UUID of the load balancer to update"),
			Flags: join(unsetFlags(lbUnset), []cli.Flag{waitFlag}, tagUnsetFlags("load balancer")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(top(resLB, "load_balancer"), lbUnset),
		},
		cli.Cmd{
			Name: "loadbalancer stats show", Help: "Show the current statistics for a load balancer", Out: cli.OutShow,
			Args: lbArg("Name or UUID of the load balancer"),
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resLB, c.Arg("load_balancer"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, resLB.Path+"/"+url.PathEscape(id)+"/stats", nil)
				if err != nil {
					return err
				}
				return printStats(c, cli.Sub(m, "stats"))
			},
		},
		cli.Cmd{
			Name: "loadbalancer status show", Help: "Display load balancer status tree in JSON format",
			Args: lbArg("Name or UUID of the load balancer"),
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resLB, c.Arg("load_balancer"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, resLB.Path+"/"+url.PathEscape(id)+"/status", nil)
				if err != nil {
					return err
				}
				b, err := json.MarshalIndent(cli.Sub(m, "statuses"), "", "    ")
				if err != nil {
					return err
				}
				fmt.Fprintln(c.Out, string(b))
				return nil
			},
		},
	)
}

var lbUnset = []unsetField{
	{"name", "name", "Clear the load balancer name"},
	{"description", "description", "Clear the load balancer description"},
	{"vip-qos-policy-id", "vip_qos_policy_id", "Clear the load balancer QoS policy"},
	{"vip-sg-id", "vip_sg_ids", "Clear the custom security groups"},
}

func lbAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	if c.Has("vip-qos-policy-id") {
		if isNone(c.Str("vip-qos-policy-id")) {
			attrs["vip_qos_policy_id"] = nil
		} else if err := setRef(c, attrs, "vip-qos-policy-id", "vip_qos_policy_id", resQoS); err != nil {
			return nil, err
		}
	}
	return attrs, setRefs(c, attrs, "vip-sg-id", "vip_sg_ids", resSecGroup)
}

func lbCreate(c *cli.Ctx) error {
	if !c.Has("vip-port-id") && !c.Has("vip-subnet-id") && !c.Has("vip-network-id") {
		return cli.Errorf("one of --vip-subnet-id, --vip-network-id or --vip-port-id is required")
	}
	attrs, err := lbAttrs(c)
	if err != nil {
		return err
	}
	setStr(c, attrs, "vip-address", "vip_address")
	setStr(c, attrs, "provider", "provider")
	setStr(c, attrs, "availability-zone", "availability_zone")
	for _, x := range []struct {
		flag, key string
		r         cli.Res
	}{{"vip-port-id", "vip_port_id", resPort}, {"vip-subnet-id", "vip_subnet_id", resSubnet},
		{"vip-network-id", "vip_network_id", resNetwork}, {"flavor", "flavor_id", resFlavor}} {
		if err := setRef(c, attrs, x.flag, x.key, x.r); err != nil {
			return err
		}
	}
	if err := setProject(c, attrs); err != nil {
		return err
	}
	if c.Has("additional-vip") {
		vips := []M{}
		for _, v := range c.List("additional-vip") {
			kv, err := kvList("additional-vip", v)
			if err != nil {
				return err
			}
			vip := M{}
			for k, val := range kv {
				vip[strings.ReplaceAll(k, "-", "_")] = val
			}
			sub, ok := vip["subnet_id"].(string)
			if !ok {
				return cli.Errorf("--additional-vip: subnet-id is required")
			}
			if vip["subnet_id"], err = c.FindID(resSubnet, sub); err != nil {
				return err
			}
			vips = append(vips, vip)
		}
		attrs["additional_vips"] = vips
	}
	createTags(c, attrs)
	m, err := c.Post(svc, resLB.Path, M{"loadbalancer": attrs})
	if err != nil {
		return err
	}
	o := cli.Sub(m, "loadbalancer")
	if c.Bool("wait") {
		if o, err = waitActive(c, resLB, cli.S(o["id"])); err != nil {
			return err
		}
	}
	return c.PrintObj(o)
}

func lbList(c *cli.Ctx) error {
	q := url.Values{}
	queryStr(c, q, "name", "name")
	queryOnOff(c, q, "enable", "disable", "admin_state_up")
	queryStr(c, q, "provisioning-status", "provisioning_status")
	queryStr(c, q, "operating-status", "operating_status")
	queryStr(c, q, "provider", "provider")
	queryStr(c, q, "availability-zone", "availability_zone")
	for _, x := range []struct {
		flag, key string
		r         cli.Res
	}{{"vip-network-id", "vip_network_id", resNetwork}, {"vip-subnet-id", "vip_subnet_id", resSubnet},
		{"vip-qos-policy-id", "vip_qos_policy_id", resQoS}, {"vip-port-id", "vip_port_id", resPort},
		{"flavor", "flavor_id", resFlavor}} {
		if err := queryRef(c, q, x.flag, x.key, x.r); err != nil {
			return err
		}
	}
	if err := queryProject(c, q); err != nil {
		return err
	}
	return list(c, resLB.Path, "loadbalancers", q,
		cols("id", "name", "project_id", "vip_address", "provisioning_status", "operating_status", "provider"))
}
