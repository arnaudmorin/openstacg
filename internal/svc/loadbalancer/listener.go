package loadbalancer

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func listenerArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("listener", help)} }

func init() {
	common := []cli.Flag{
		cli.Str("description", "Set the description of this listener"),
		cli.Str("default-pool", "Pool used by the listener if no L7 policies match (name or ID)"),
		cli.Str("default-tls-container-ref", "URI of the key manager secrets container with the certificate and key for TERMINATED_TLS listeners"),
		cli.List("sni-container-refs", "URI of a key manager secrets container for TERMINATED_TLS SNI (repeatable)").Meta("<container_ref>"),
		cli.Str("insert-headers", "Headers to insert into the request before it is sent to the backend member").Meta("<header=value,...>"),
		cli.Int("timeout-client-data", "Frontend client inactivity timeout in milliseconds (default: 50000)"),
		cli.Int("timeout-member-connect", "Backend member connection timeout in milliseconds (default: 5000)"),
		cli.Int("timeout-member-data", "Backend member inactivity timeout in milliseconds (default: 50000)"),
		cli.Int("timeout-tcp-inspect", "Time in milliseconds to wait for additional TCP packets for content inspection (default: 0)"),
		cli.Str("client-ca-tls-container-ref", "URI of the key manager secrets container with the CA certificate for TERMINATED_TLS listeners"),
		cli.Str("client-authentication", "TLS client authentication mode for TERMINATED_TLS listeners").OneOf("NONE", "OPTIONAL", "MANDATORY").Upper(),
		cli.Str("client-crl-container-ref", "URI of the key manager secrets container with the CA revocation list for TERMINATED_TLS listeners"),
		cli.List("allowed-cidr", "CIDR to allow access to the listener (repeatable)"),
		cli.Str("tls-ciphers", "TLS ciphers to be used by the listener, in OpenSSL format"),
		cli.List("tls-version", "TLS protocol version to be used by the listener (repeatable)"),
		cli.List("alpn-protocol", "ALPN protocol to be used by the listener (repeatable)"),
		cli.Int("hsts-max-age", "max_age directive of the Strict-Transport-Security header (enables HSTS)"),
		cli.Bool("hsts-include-subdomains", "Add the includeSubDomains directive to the Strict-Transport-Security header"),
		cli.Bool("hsts-preload", "Add the preload directive to the Strict-Transport-Security header"),
		waitFlag,
	}
	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer listener create", Help: "Create a listener", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("loadbalancer", "Load balancer for the listener (name or ID)")},
			Flags: join([]cli.Flag{
				cli.Str("name", "Set the listener name"),
				cli.Str("protocol", "The protocol for the listener").Req().OneOf("TCP", "HTTP", "HTTPS", "TERMINATED_HTTPS", "UDP", "SCTP", "PROMETHEUS").Upper(),
				cli.Int("connection-limit", "Maximum number of connections permitted for this listener"),
				cli.Int("protocol-port", "Protocol port number for the listener").Req().Meta("<port>"),
			}, common, enableFlags("listener (default)"), tagCreateFlags("listener")),
			Excl: [][]string{enableExcl},
			Run:  listenerCreate,
		},
		cli.Cmd{Name: "loadbalancer listener delete", Help: "Delete listeners",
			Args:  []cli.Arg{cli.PosMany("listener", "Listener to delete (name or ID)")},
			Flags: []cli.Flag{waitFlag}, Run: deleteCmd(resListener, "listener")},
		cli.Cmd{
			Name: "loadbalancer listener list", Help: "List listeners", Out: cli.OutList,
			Flags: join([]cli.Flag{
				cli.Str("name", "List listeners by listener name"),
				cli.Str("loadbalancer", "Filter by load balancer (name or ID)"),
				cli.Bool("enable", "List enabled listeners"),
				cli.Bool("disable", "List disabled listeners"),
				cli.Str("project", "List listeners by project (name or ID)"),
			}, tagFilterFlags("listener")),
			Excl: [][]string{enableExcl},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "name", "name")
				queryOnOff(c, q, "enable", "disable", "admin_state_up")
				if err := queryRef(c, q, "loadbalancer", "loadbalancer_id", resLB); err != nil {
					return err
				}
				if err := queryProject(c, q); err != nil {
					return err
				}
				return list(c, resListener.Path, "listeners", q,
					cols("id", "default_pool_id", "name", "project_id", "protocol", "protocol_port", "admin_state_up"))
			},
		},
		cli.Cmd{Name: "loadbalancer listener show", Help: "Show the details of a single listener", Out: cli.OutShow,
			Args: listenerArg("Name or UUID of the listener"), Run: findShow(resListener, "listener")},
		cli.Cmd{
			Name: "loadbalancer listener set", Help: "Update a listener",
			Args: listenerArg("Listener to modify (name or ID)"),
			Flags: join([]cli.Flag{
				cli.Str("name", "Set the listener name"),
				cli.Int("connection-limit", "Maximum number of connections permitted for this listener (-1: unlimited)"),
			}, common, enableFlags("listener"), tagSetFlags("listener")),
			Excl: [][]string{enableExcl},
			Run:  setCmd(top(resListener, "listener"), listenerAttrs),
		},
		cli.Cmd{
			Name: "loadbalancer listener unset", Help: "Clear listener settings",
			Args:  listenerArg("Listener to modify (name or ID)"),
			Flags: join(unsetFlags(listenerUnset), []cli.Flag{waitFlag}, tagUnsetFlags("listener")),
			Excl:  [][]string{{"tag", "all-tag"}},
			Run:   unsetCmd(top(resListener, "listener"), listenerUnset),
		},
		cli.Cmd{
			Name: "loadbalancer listener stats show", Help: "Show the current statistics for a listener", Out: cli.OutShow,
			Args: listenerArg("Name or UUID of the listener"),
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resListener, c.Arg("listener"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, resListener.Path+"/"+url.PathEscape(id)+"/stats", nil)
				if err != nil {
					return err
				}
				return printStats(c, cli.Sub(m, "stats"))
			},
		},
	)
}

var listenerUnset = []unsetField{
	{"name", "name", "Clear the listener name"},
	{"description", "description", "Clear the description of this listener"},
	{"connection-limit", "connection_limit", "Reset the connection limit to the API default"},
	{"default-pool", "default_pool_id", "Clear the default pool from the listener"},
	{"default-tls-container-ref", "default_tls_container_ref", "Remove the default TLS container reference from the listener"},
	{"sni-container-refs", "sni_container_refs", "Remove the TLS SNI container references from the listener"},
	{"insert-headers", "insert_headers", "Clear the insert headers from the listener"},
	{"timeout-client-data", "timeout_client_data", "Reset the client data timeout to the API default"},
	{"timeout-member-connect", "timeout_member_connect", "Reset the member connect timeout to the API default"},
	{"timeout-member-data", "timeout_member_data", "Reset the member data timeout to the API default"},
	{"timeout-tcp-inspect", "timeout_tcp_inspect", "Reset the TCP inspection timeout to the API default"},
	{"client-ca-tls-container-ref", "client_ca_tls_container_ref", "Clear the client CA TLS container reference from the listener"},
	{"client-authentication", "client_authentication", "Reset the client authentication setting to the API default"},
	{"client-crl-container-ref", "client_crl_container_ref", "Clear the client CRL container reference from the listener"},
	{"allowed-cidrs", "allowed_cidrs", "Clear all allowed CIDRs from the listener"},
	{"tls-versions", "tls_versions", "Clear all TLS versions from the listener"},
	{"tls-ciphers", "tls_ciphers", "Clear all TLS ciphers from the listener"},
	{"alpn-protocols", "alpn_protocols", "Clear all ALPN protocols from the listener"},
	{"hsts-max-age", "hsts_max_age", "Disable HTTP Strict Transport Security (HSTS) for the listener"},
	{"hsts-include-subdomains", "hsts_include_subdomains", "Remove the includeSubDomains directive from the Strict-Transport-Security header"},
	{"hsts-preload", "hsts_preload", "Remove the preload directive from the Strict-Transport-Security header"},
}

func listenerAttrs(c *cli.Ctx) (M, error) {
	attrs := M{}
	for _, f := range [][2]string{{"name", "name"}, {"description", "description"},
		{"default-tls-container-ref", "default_tls_container_ref"}, {"tls-ciphers", "tls_ciphers"}, {"client-authentication", "client_authentication"}} {
		setStr(c, attrs, f[0], f[1])
	}
	for _, f := range [][2]string{{"connection-limit", "connection_limit"}, {"timeout-client-data", "timeout_client_data"},
		{"timeout-member-connect", "timeout_member_connect"}, {"timeout-member-data", "timeout_member_data"},
		{"timeout-tcp-inspect", "timeout_tcp_inspect"}, {"hsts-max-age", "hsts_max_age"}} {
		setInt(c, attrs, f[0], f[1])
	}
	for _, f := range [][2]string{{"sni-container-refs", "sni_container_refs"}, {"allowed-cidr", "allowed_cidrs"},
		{"tls-version", "tls_versions"}, {"alpn-protocol", "alpn_protocols"}} {
		setList(c, attrs, f[0], f[1])
	}
	setNullable(c, attrs, "client-ca-tls-container-ref", "client_ca_tls_container_ref")
	setNullable(c, attrs, "client-crl-container-ref", "client_crl_container_ref")
	setOnOff(c, attrs, "enable", "disable", "admin_state_up")
	setTrue(c, attrs, "hsts-include-subdomains", "hsts_include_subdomains")
	setTrue(c, attrs, "hsts-preload", "hsts_preload")
	if err := setKVList(c, attrs, "insert-headers", "insert_headers"); err != nil {
		return nil, err
	}
	return attrs, setRef(c, attrs, "default-pool", "default_pool_id", resPool)
}

func listenerCreate(c *cli.Ctx) error {
	attrs, err := listenerAttrs(c)
	if err != nil {
		return err
	}
	if attrs["loadbalancer_id"], err = c.FindID(resLB, c.Arg("loadbalancer")); err != nil {
		return err
	}
	setStr(c, attrs, "protocol", "protocol")
	setInt(c, attrs, "protocol-port", "protocol_port")
	createTags(c, attrs)
	return create(c, resListener, attrs, firstLB)
}
