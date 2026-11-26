package loadbalancer

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	hmCommon := []cli.Flag{
		cli.Str("name", "Set the health monitor name"),
		cli.Int("delay", "Time in seconds between sending probes to members"),
		cli.Str("domain-name", "Domain name injected into the HTTP Host header sent to the backend server for HTTP health checks"),
		cli.Str("expected-codes", "HTTP status codes expected from a healthy member, e.g. 200, 200,202 or 200-204"),
		cli.Str("http-method", "HTTP method used by the health monitor").OneOf("GET", "POST", "DELETE", "PUT", "HEAD", "OPTIONS", "PATCH", "CONNECT", "TRACE").Upper(),
		cli.Str("http-version", "HTTP version").OneOf("1.0", "1.1"),
		cli.Int("timeout", "Maximum time in seconds a monitor waits to connect before it times out (must be less than the delay)"),
		cli.Int("max-retries", "Number of successful checks before changing the operating status of the member to ONLINE (1-10)"),
		cli.Int("max-retries-down", "Number of allowed check failures before changing the operating status of the member to ERROR (1-10)"),
		cli.Str("url-path", "HTTP URL path of the request sent by the monitor"),
		waitFlag,
	}
	hmArg := func(help string) []cli.Arg { return []cli.Arg{cli.Pos("health_monitor", help)} }

	l7pCommon := []cli.Flag{
		cli.Str("name", "Set the l7policy name"),
		cli.Str("description", "Set l7policy description"),
		cli.Str("redirect-pool", "Pool to redirect requests to (name or ID)"),
		cli.Str("redirect-url", "URL to redirect requests to"),
		cli.Str("redirect-prefix", "URL prefix to redirect requests to"),
		cli.Int("redirect-http-code", "HTTP response code for REDIRECT_URL or REDIRECT_PREFIX actions").OneOf("301", "302", "303", "307", "308"),
		cli.Int("position", "Sequence number of this l7policy"),
		waitFlag,
	}
	actions := []string{"REDIRECT_TO_URL", "REDIRECT_TO_POOL", "REDIRECT_PREFIX", "REJECT"}
	l7pExcl := [][]string{enableExcl, {"redirect-pool", "redirect-url", "redirect-prefix"}}
	l7pArg := func(help string) []cli.Arg { return []cli.Arg{cli.Pos("l7policy", help)} }

	l7rCommon := []cli.Flag{
		cli.Bool("invert", "Invert l7rule"),
		cli.Str("key", "Key for the l7rule's value to match on"),
		waitFlag,
	}
	compareTypes := []string{"REGEX", "EQUAL_TO", "CONTAINS", "ENDS_WITH", "STARTS_WITH"}
	ruleTypes := []string{"FILE_TYPE", "PATH", "COOKIE", "HOST_NAME", "HEADER", "SSL_CONN_HAS_CERT", "SSL_VERIFY_RESULT", "SSL_DN_FIELD"}
	l7rArgs := func(policy, rule string) []cli.Arg {
		return []cli.Arg{cli.Pos("l7policy", policy), cli.Pos("l7rule", rule)}
	}

	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer healthmonitor create", Help: "Create a health monitor", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("pool", "Pool for the health monitor (name or ID)")},
			Flags: join(required(hmCommon, "delay", "timeout", "max-retries"), []cli.Flag{
				cli.Str("type", "Health monitor type").Req().OneOf("PING", "HTTP", "TCP", "HTTPS", "TLS-HELLO", "UDP-CONNECT", "SCTP").Upper(),
			}, enableFlags("health monitor (default)"), tagCreateFlags("health monitor")),
			Excl: [][]string{enableExcl},
			Run:  hmCreate,
		},
		cli.Cmd{Name: "loadbalancer healthmonitor delete", Help: "Delete health monitors",
			Args:  []cli.Arg{cli.PosMany("health_monitor", "Health monitor to delete (name or ID)")},
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resHM, "health_monitor")},
		cli.Cmd{
			Name: "loadbalancer healthmonitor list", Help: "List health monitors", Out: cli.OutList,
			Flags: tagFilterFlags("health monitor"),
			Run: func(c *cli.Ctx) error {
				return list(c, resHM.Path, "healthmonitors", nil, cols("id", "name", "project_id", "type", "admin_state_up"))
			},
		},
		cli.Cmd{Name: "loadbalancer healthmonitor show", Help: "Show the details of a single health monitor", Out: cli.OutShow,
			Args: hmArg("Name or UUID of the health monitor"), Run: findShow(resHM, "health_monitor")},
		cli.Cmd{
			Name: "loadbalancer healthmonitor set", Help: "Update a health monitor",
			Args:  hmArg("Health monitor to update (name or ID)"),
			Flags: join(hmCommon, enableFlags("health monitor"), tagSetFlags("health monitor")),
			Excl:  [][]string{enableExcl},
			Run:   setCmd(top(resHM, "health_monitor"), hmAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer healthmonitor unset", Help: "Clear health monitor settings",
			Args:  hmArg("Health monitor to update (name or ID)"),
			Flags: join(unsetFlags(hmUnset), []cli.Flag{waitFlag}, tagUnsetFlags("health monitor")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(top(resHM, "health_monitor"), hmUnset),
		},

		cli.Cmd{
			Name: "loadbalancer l7policy create", Help: "Create a l7policy", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("listener", "Listener to add the l7policy to (name or ID)")},
			Flags: join([]cli.Flag{cli.Str("action", "Action of the policy").Req().OneOf(actions...).Upper()},
				l7pCommon, enableFlags("l7policy (default)"), tagCreateFlags("l7policy")),
			Excl: l7pExcl,
			Run:  l7policyCreate,
		},
		cli.Cmd{Name: "loadbalancer l7policy delete", Help: "Delete l7policies",
			Args:  []cli.Arg{cli.PosMany("l7policy", "l7policy to delete (name or ID)")},
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resL7Policy, "l7policy")},
		cli.Cmd{
			Name: "loadbalancer l7policy list", Help: "List l7policies", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("listener", "List l7policies applied to the given listener (name or ID)")}, tagFilterFlags("l7policy")),
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := queryRef(c, q, "listener", "listener_id", resListener); err != nil {
					return err
				}
				return list(c, resL7Policy.Path, "l7policies", q,
					cols("id", "name", "project_id", "provisioning_status", "action", "position", "admin_state_up"))
			},
		},
		cli.Cmd{Name: "loadbalancer l7policy show", Help: "Show the details of a single l7policy", Out: cli.OutShow,
			Args: l7pArg("Name or UUID of the l7policy"), Run: findShow(resL7Policy, "l7policy")},
		cli.Cmd{
			Name: "loadbalancer l7policy set", Help: "Update a l7policy",
			Args: l7pArg("l7policy to update (name or ID)"),
			Flags: join([]cli.Flag{cli.Str("action", "Action of the policy").OneOf(actions...).Upper()},
				l7pCommon, enableFlags("l7policy"), tagSetFlags("l7policy")),
			Excl: l7pExcl,
			Run:  setCmd(top(resL7Policy, "l7policy"), l7policyAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer l7policy unset", Help: "Clear l7policy settings",
			Args:  l7pArg("l7policy to update (name or ID)"),
			Flags: join(unsetFlags(l7policyUnset), []cli.Flag{waitFlag}, tagUnsetFlags("l7policy")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(top(resL7Policy, "l7policy"), l7policyUnset),
		},

		cli.Cmd{
			Name: "loadbalancer l7rule create", Help: "Create a l7rule", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("l7policy", "l7policy to add the l7rule to (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("compare-type", "Compare type for the l7rule").Req().OneOf(compareTypes...).Upper(),
				cli.Str("value", "Rule value to match on").Req(),
				cli.Str("type", "Type of the l7rule").Req().OneOf(ruleTypes...).Upper(),
			}, l7rCommon, enableFlags("l7rule (default)"), tagCreateFlags("l7rule")),
			Excl: [][]string{enableExcl},
			Run:  l7ruleCreate,
		},
		cli.Cmd{
			Name: "loadbalancer l7rule delete", Help: "Delete l7rules",
			Args:  []cli.Arg{cli.Pos("l7policy", "l7policy to delete the rule from (name or ID)"), cli.PosMany("l7rule", "l7rule to delete (ID)")},
			Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error {
				pid, err := c.FindID(resL7Policy, c.Arg("l7policy"))
				if err != nil {
					return err
				}
				r := resL7Rule(pid)
				return c.Each(c.Args("l7rule"), r.Name, func(id string) error { return del(c, r, id, nil) })
			},
		},
		cli.Cmd{
			Name: "loadbalancer l7rule list", Help: "List l7rules of a l7policy", Out: cli.OutList,
			Args:  []cli.Arg{cli.Pos("l7policy", "l7policy to list the rules of (name or ID)")},
			Flags: tagFilterFlags("l7rule"),
			Run: func(c *cli.Ctx) error {
				pid, err := c.FindID(resL7Policy, c.Arg("l7policy"))
				if err != nil {
					return err
				}
				return list(c, resL7Rule(pid).Path, "rules", nil,
					cols("id", "project_id", "provisioning_status", "compare_type", "type", "key", "value", "invert", "admin_state_up"))
			},
		},
		cli.Cmd{Name: "loadbalancer l7rule show", Help: "Show the details of a single l7rule", Out: cli.OutShow,
			Args: l7rArgs("l7policy to show the rule from (name or ID)", "l7rule to show (ID)"), Run: showCmd(ruleTarget)},
		cli.Cmd{
			Name: "loadbalancer l7rule set", Help: "Update a l7rule",
			Args: l7rArgs("l7policy to update the l7rule on (name or ID)", "l7rule to update (ID)"),
			Flags: join([]cli.Flag{
				cli.Str("compare-type", "Compare type for the l7rule").OneOf(compareTypes...).Upper(),
				cli.Str("value", "Rule value to match on"),
				cli.Str("type", "Type of the l7rule").OneOf(ruleTypes...).Upper(),
			}, l7rCommon, enableFlags("l7rule"), tagSetFlags("l7rule")),
			Excl: [][]string{enableExcl},
			Run:  setCmd(ruleTarget, l7ruleAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer l7rule unset", Help: "Clear l7rule settings",
			Args:  l7rArgs("l7policy to update (name or ID)", "l7rule to update (ID)"),
			Flags: join(unsetFlags(l7ruleUnset), []cli.Flag{waitFlag}, tagUnsetFlags("l7rule")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(ruleTarget, l7ruleUnset),
		},
	)
}

var hmUnset = []unsetField{
	{"domain-name", "domain_name", "Clear the health monitor domain name"},
	{"expected-codes", "expected_codes", "Reset the health monitor expected codes to the API default"},
	{"http-method", "http_method", "Reset the health monitor HTTP method to the API default"},
	{"http-version", "http_version", "Reset the health monitor HTTP version to the API default"},
	{"max-retries-down", "max_retries_down", "Reset the health monitor max retries down to the API default"},
	{"name", "name", "Clear the health monitor name"},
	{"url-path", "url_path", "Clear the health monitor URL path"},
}

var l7policyUnset = []unsetField{
	{"description", "description", "Clear the l7policy description"},
	{"name", "name", "Clear the l7policy name"},
	{"redirect-http-code", "redirect_http_code", "Clear the l7policy redirect HTTP code"},
}

var l7ruleUnset = []unsetField{
	{"invert", "invert", "Reset the l7rule invert to the API default"},
	{"key", "key", "Clear the l7rule key"},
}

func hmAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	for _, f := range [][2]string{{"name", "name"}, {"domain-name", "domain_name"}, {"expected-codes", "expected_codes"},
		{"http-method", "http_method"}, {"url-path", "url_path"}, {"type", "type"}} {
		setStr(c, attrs, f[0], f[1])
	}
	for _, f := range [][2]string{{"delay", "delay"}, {"timeout", "timeout"}, {"max-retries", "max_retries"}, {"max-retries-down", "max_retries_down"}} {
		setInt(c, attrs, f[0], f[1])
	}
	if c.Has("http-version") {
		attrs["http_version"] = map[string]float64{"1.0": 1.0, "1.1": 1.1}[c.Str("http-version")]
	}
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	return attrs, nil
}

func hmCreate(c *cli.Ctx) error {
	pid, err := c.FindID(resPool, c.Arg("pool"))
	if err != nil {
		return err
	}
	attrs, _ := hmAttrs(c)
	attrs["pool_id"] = pid
	createTags(c, attrs)
	return create(c, resHM, attrs, func(M) (string, error) { return lbOf(c, resPool, pid) })
}

func l7policyAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	for _, f := range [][2]string{{"name", "name"}, {"description", "description"}, {"action", "action"},
		{"redirect-url", "redirect_url"}, {"redirect-prefix", "redirect_prefix"}} {
		setStr(c, attrs, f[0], f[1])
	}
	setInt(c, attrs, "redirect-http-code", "redirect_http_code")
	setInt(c, attrs, "position", "position")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	return attrs, setRef(c, attrs, "redirect-pool", "redirect_pool_id", resPool)
}

func l7policyCreate(c *cli.Ctx) error {
	lid, err := c.FindID(resListener, c.Arg("listener"))
	if err != nil {
		return err
	}
	attrs, err := l7policyAttrs(c)
	if err != nil {
		return err
	}
	attrs["listener_id"] = lid
	createTags(c, attrs)
	return create(c, resL7Policy, attrs, func(M) (string, error) { return lbOf(c, resListener, lid) })
}

func l7ruleAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	for _, f := range [][2]string{{"compare-type", "compare_type"}, {"value", "value"}, {"key", "key"}, {"type", "type"}} {
		setStr(c, attrs, f[0], f[1])
	}
	setTrue(c, attrs, "invert", "invert")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	return attrs, nil
}

func l7ruleCreate(c *cli.Ctx) error {
	pid, err := c.FindID(resL7Policy, c.Arg("l7policy"))
	if err != nil {
		return err
	}
	attrs, _ := l7ruleAttrs(c)
	createTags(c, attrs)
	return create(c, resL7Rule(pid), attrs, func(M) (string, error) {
		p, err := c.GetRes(resL7Policy, pid)
		if err != nil {
			return "", err
		}
		return lbOf(c, resListener, cli.S(p["listener_id"]))
	})
}
