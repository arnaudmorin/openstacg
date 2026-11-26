package loadbalancer

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"gopkg.in/yaml.v3"
)

func memberArgs(pool, member string) []cli.Arg {
	return []cli.Arg{cli.Pos("pool", pool), cli.Pos("member", member)}
}

func init() {
	common := []cli.Flag{
		cli.Str("name", "Name of the member"),
		cli.Bool("disable-backup", "Disable member backup (default)"),
		cli.Bool("enable-backup", "Enable member backup"),
		cli.Int("weight", "Weight of the member (0-256): portion of requests or connections it services compared to the others"),
		cli.Int("monitor-port", "Alternate protocol port used for health monitoring a backend member"),
		cli.Str("monitor-address", "Alternate IP address used for health monitoring a backend member"),
		waitFlag,
	}
	excl := [][]string{enableExcl, {"enable-backup", "disable-backup"}}
	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer member create", Help: "Create a member in a pool", Out: cli.OutShow,
			Args: poolArg("ID or name of the pool to create the member for"),
			Flags: join(common, []cli.Flag{
				cli.Str("address", "IP address of the backend member server").Req().Meta("<ip_address>"),
				cli.Str("subnet-id", "Subnet the member service is accessible from (name or ID)"),
				cli.Int("protocol-port", "Protocol port number the backend member server is listening on").Req(),
				cli.Bool("request-sriov", "Request that the member port be created using an SR-IOV VF"),
			}, enableFlags("member (default)"), tagCreateFlags("member")),
			Excl: excl,
			Run:  memberCreate,
		},
		cli.Cmd{
			Name: "loadbalancer member delete", Help: "Delete members from a pool",
			Args:  []cli.Arg{cli.Pos("pool", "Pool name or ID to delete the member from"), cli.PosMany("member", "Name or ID of the member to delete")},
			Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				pid, err := c.FindID(resPool, c.Arg("pool"))
				if err != nil {
					return err
				}
				return deleteCmd(resMember(pid), "member")(c)
			},
		},
		cli.Cmd{
			Name: "loadbalancer member list", Help: "List members in a pool", Out: cli.OutList,
			Args:  poolArg("Pool name or ID to list the members of"),
			Flags: tagFilterFlags("member"),
			Run: func(c *cli.Ctx) error {
				pid, err := c.FindID(resPool, c.Arg("pool"))
				if err != nil {
					return err
				}
				return list(c, resMember(pid).Path, "members", nil,
					cols("id", "name", "project_id", "provisioning_status", "address", "protocol_port", "operating_status", "weight"))
			},
		},
		cli.Cmd{Name: "loadbalancer member show", Help: "Show details of a single member", Out: cli.OutShow,
			Args: memberArgs("Pool name or ID to show the member of", "Name or ID of the member to show"), Run: showCmd(memberTarget)},
		cli.Cmd{
			Name: "loadbalancer member set", Help: "Update a member",
			Args:  memberArgs("Pool that the member to update belongs to (name or ID)", "Name or ID of the member to update"),
			Flags: join(common, enableFlags("member"), tagSetFlags("member")),
			Excl:  excl,
			Run:   setCmd(memberTarget, memberAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer member unset", Help: "Clear member settings",
			Args:  memberArgs("Pool that the member to update belongs to (name or ID)", "Member to modify (name or ID)"),
			Flags: join(unsetFlags(memberUnset), []cli.Flag{waitFlag}, tagUnsetFlags("member")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(memberTarget, memberUnset),
		},
		cli.Cmd{
			Name: "loadbalancer member batch update", Help: "Replace all members of a pool (members not listed are deleted)",
			Args: poolArg("Pool to update (name or ID)"),
			Flags: []cli.Flag{
				cli.List("member", "Member of the pool (repeatable)").Meta("address=<ip>,protocol-port=<port>[,name=..,weight=..,subnet-id=..,monitor-address=..,monitor-port=..,backup=..,admin-state-up=..,request-sriov=..]"),
				cli.Str("file", "JSON or YAML file with the list of members (API format)"),
				cli.Bool("additive-only", "Only add or update members, do not delete the missing ones"),
				waitFlag,
			},
			Run: memberBatch,
		},
	)
}

var memberUnset = []unsetField{
	{"backup", "backup", "Clear the backup member flag"},
	{"monitor-address", "monitor_address", "Clear the member monitor address"},
	{"monitor-port", "monitor_port", "Clear the member monitor port"},
	{"name", "name", "Clear the member name"},
	{"weight", "weight", "Reset the member weight to the API default"},
}

func memberAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setInt(c, attrs, "weight", "weight")
	setInt(c, attrs, "monitor-port", "monitor_port")
	setStr(c, attrs, "monitor-address", "monitor_address")
	setOnOff(c, attrs, "enable-backup", "disable-backup", "backup")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	return attrs, nil
}

func memberCreate(c *cli.Ctx) error {
	pid, err := c.FindID(resPool, c.Arg("pool"))
	if err != nil {
		return err
	}
	attrs, _ := memberAttrs(c)
	setStr(c, attrs, "address", "address")
	setInt(c, attrs, "protocol-port", "protocol_port")
	setTrue(c, attrs, "request-sriov", "request_sriov")
	if err := setRef(c, attrs, "subnet-id", "subnet_id", resSubnet); err != nil {
		return err
	}
	createTags(c, attrs)
	return create(c, resMember(pid), attrs, func(M) (string, error) { return lbOf(c, resPool, pid) })
}

var (
	memberInts  = map[string]bool{"protocol_port": true, "weight": true, "monitor_port": true}
	memberBools = map[string]bool{"backup": true, "admin_state_up": true, "request_sriov": true}
)

func memberSpec(c *cli.Ctx, spec string) (M, error) {
	kv, err := kvList("member", spec)
	if err != nil {
		return nil, err
	}
	m := M{}
	for k, v := range kv {
		k = strings.ReplaceAll(k, "-", "_")
		var val any = v
		switch {
		case memberInts[k]:
			n, err := strconv.Atoi(cli.S(v))
			if err != nil {
				return nil, fmt.Errorf("--member: %s must be an integer", k)
			}
			val = n
		case memberBools[k]:
			b, err := cli.ParseBool(cli.S(v))
			if err != nil {
				return nil, fmt.Errorf("--member: %s: %v", k, err)
			}
			val = b
		case k == "subnet_id":
			if val, err = c.FindID(resSubnet, cli.S(v)); err != nil {
				return nil, err
			}
		}
		m[k] = val
	}
	return m, nil
}

func memberBatch(c *cli.Ctx) error {
	pid, err := c.FindID(resPool, c.Arg("pool"))
	if err != nil {
		return err
	}
	if !c.Has("member") && !c.Has("file") {
		return cli.Errorf("--member or --file is required")
	}
	members := []any{}
	if f := c.Str("file"); f != "" {
		b, err := cli.ReadFile(f)
		if err != nil {
			return err
		}
		var v any
		if err := yaml.Unmarshal(b, &v); err != nil {
			return fmt.Errorf("%s: %v", f, err)
		}
		if m, ok := v.(map[string]any); ok {
			v = m["members"]
		}
		l, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: a list of members (or {\"members\": [...]}) is expected", f)
		}
		members = append(members, l...)
	}
	for _, spec := range c.List("member") {
		m, err := memberSpec(c, spec)
		if err != nil {
			return err
		}
		members = append(members, m)
	}
	var q url.Values
	if c.Bool("additive-only") {
		q = url.Values{"additive_only": {"true"}}
	}
	if _, err := c.Do(svc, cloud.Req{Method: "PUT", URL: resMember(pid).Path, Body: M{"members": members}, Query: q}); err != nil {
		return err
	}
	if !c.Bool("wait") {
		return nil
	}
	lb, err := lbOf(c, resPool, pid)
	if err != nil {
		return err
	}
	_, err = waitActive(c, resLB, lb)
	return err
}
