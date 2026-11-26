package loadbalancer

import (
	"net/url"
	"strconv"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func poolArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("pool", help)} }

func init() {
	common := []cli.Flag{
		cli.Str("description", "Set pool description"),
		cli.Str("session-persistence", "Session persistence for the pool").Meta("<key=value,...>"),
		cli.Str("tls-container-ref", "URI of the key manager secrets container with the certificate and key for TLS to members ('None' to unset)"),
		cli.Str("ca-tls-container-ref", "URI of the key manager secrets container with the CA certificate for TLS to members ('None' to unset)"),
		cli.Str("crl-container-ref", "URI of the key manager secrets container with the CA revocation list for TLS to members ('None' to unset)"),
		cli.Bool("enable-tls", "Enable backend member re-encryption"),
		cli.Bool("disable-tls", "Disable backend member re-encryption"),
		cli.Str("tls-ciphers", "TLS ciphers to be used by the pool, in OpenSSL format"),
		cli.List("tls-version", "TLS protocol version to be used by the pool (repeatable)"),
		cli.List("alpn-protocol", "ALPN protocol to be used by the pool (repeatable)"),
		waitFlag,
	}
	algorithms := []string{"SOURCE_IP", "ROUND_ROBIN", "LEAST_CONNECTIONS", "SOURCE_IP_PORT"}
	excl := [][]string{enableExcl, {"enable-tls", "disable-tls"}}
	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer pool create", Help: "Create a pool", Out: cli.OutShow,
			Flags: join([]cli.Flag{
				cli.Str("name", "Set pool name"),
				cli.Str("protocol", "Set the pool protocol").Req().OneOf("TCP", "HTTP", "HTTPS", "PROXY", "PROXYV2", "UDP", "SCTP").Upper(),
				cli.Str("listener", "Listener to add the pool to (name or ID)"),
				cli.Str("loadbalancer", "Load balancer to add the pool to (name or ID)"),
				cli.Str("lb-algorithm", "Load balancing algorithm to use").Req().OneOf(algorithms...).Upper(),
			}, common, enableFlags("pool (default)"), tagCreateFlags("pool")),
			Excl:  excl,
			OneOf: [][]string{{"listener", "loadbalancer"}},
			Run:   poolCreate,
		},
		cli.Cmd{Name: "loadbalancer pool delete", Help: "Delete pools",
			Args:  []cli.Arg{cli.PosMany("pool", "Pool to delete (name or ID)")},
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resPool, "pool")},
		cli.Cmd{
			Name: "loadbalancer pool list", Help: "List pools", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("loadbalancer", "Filter by load balancer (name or ID)")}, tagFilterFlags("pool")),
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := queryRef(c, q, "loadbalancer", "loadbalancer_id", resLB); err != nil {
					return err
				}
				return list(c, resPool.Path, "pools", q,
					cols("id", "name", "project_id", "provisioning_status", "protocol", "lb_algorithm", "admin_state_up"))
			},
		},
		cli.Cmd{Name: "loadbalancer pool show", Help: "Show the details of a single pool", Out: cli.OutShow,
			Args: poolArg("Name or UUID of the pool"), Run: findShow(resPool, "pool")},
		cli.Cmd{
			Name: "loadbalancer pool set", Help: "Update a pool",
			Args: poolArg("Pool to update (name or ID)"),
			Flags: join([]cli.Flag{
				cli.Str("name", "Set the name of the pool"),
				cli.Str("lb-algorithm", "Set the load balancing algorithm to use").OneOf(algorithms...).Upper(),
			}, common, enableFlags("pool"), tagSetFlags("pool")),
			Excl: excl,
			Run:  setCmd(top(resPool, "pool"), poolAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer pool unset", Help: "Clear pool settings",
			Args:  poolArg("Pool to modify (name or ID)"),
			Flags: join(unsetFlags(poolUnset), []cli.Flag{waitFlag}, tagUnsetFlags("pool")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(top(resPool, "pool"), poolUnset),
		},
	)
}

var poolUnset = []unsetField{
	{"name", "name", "Clear the pool name"},
	{"description", "description", "Clear the description of this pool"},
	{"ca-tls-container-ref", "ca_tls_container_ref", "Clear the certificate authority certificate reference on this pool"},
	{"crl-container-ref", "crl_container_ref", "Clear the certificate revocation list reference on this pool"},
	{"session-persistence", "session_persistence", "Disable session persistence on the pool"},
	{"tls-container-ref", "tls_container_ref", "Clear the certificate reference for this pool"},
	{"tls-versions", "tls_versions", "Clear all TLS versions from the pool"},
	{"tls-ciphers", "tls_ciphers", "Clear all TLS ciphers from the pool"},
	{"alpn-protocols", "alpn_protocols", "Clear all ALPN protocols from the pool"},
}

func poolAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setStr(c, attrs, "lb-algorithm", "lb_algorithm")
	setStr(c, attrs, "tls-ciphers", "tls_ciphers")
	setList(c, attrs, "tls-version", "tls_versions")
	setList(c, attrs, "alpn-protocol", "alpn_protocols")
	setNullable(c, attrs, "tls-container-ref", "tls_container_ref")
	setNullable(c, attrs, "ca-tls-container-ref", "ca_tls_container_ref")
	setNullable(c, attrs, "crl-container-ref", "crl_container_ref")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	setOnOff(c, attrs, "enable-tls", "disable-tls", "tls_enabled")
	if err := setKVList(c, attrs, "session-persistence", "session_persistence"); err != nil {
		return nil, err
	}
	if sp, ok := attrs["session_persistence"].(M); ok {
		if n, err := strconv.Atoi(cli.S(sp["persistence_timeout"])); err == nil {
			sp["persistence_timeout"] = n
		}
	}
	return attrs, nil
}

func poolCreate(c *cli.Ctx) error {
	attrs, err := poolAttrs(c)
	if err != nil {
		return err
	}
	setStr(c, attrs, "protocol", "protocol")
	if err := setRef(c, attrs, "listener", "listener_id", resListener); err != nil {
		return err
	}
	if err := setRef(c, attrs, "loadbalancer", "loadbalancer_id", resLB); err != nil {
		return err
	}
	createTags(c, attrs)
	return create(c, resPool, attrs, firstLB)
}
