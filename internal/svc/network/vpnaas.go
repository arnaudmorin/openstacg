package network

import (
	"strconv"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resVPNService  = res("/vpn/vpnservices", "vpnservice", "vpnservices", "VPN service")
	resVPNEPGroup  = res("/vpn/endpoint-groups", "endpoint_group", "endpoint_groups", "VPN endpoint group")
	resIKEPolicy   = res("/vpn/ikepolicies", "ikepolicy", "ikepolicies", "IKE policy")
	resIPsecPolicy = res("/vpn/ipsecpolicies", "ipsecpolicy", "ipsecpolicies", "IPsec policy")
	resIPsecConn   = res("/vpn/ipsec-site-connections", "ipsec_site_connection", "ipsec_site_connections", "IPsec site connection")
)

func init() {
	name := gf{flag: "name", key: "name", help: "New name", mode: gU}
	desc := func(what string) gf {
		return gf{flag: "description", key: "description", help: what + " description", mode: gCU}
	}
	lifetime := gf{flag: "lifetime", key: "lifetime", help: "Security association lifetime", kind: gKV, meta: "units=seconds,value=<int>", mode: gCU}
	pfs := gf{flag: "pfs", key: "pfs", help: "Perfect Forward Secrecy group, e.g. group14", mode: gCU}
	authAlg := gf{flag: "auth-algorithm", key: "auth_algorithm", help: "Authentication algorithm, e.g. sha256", mode: gCU}
	encAlg := gf{flag: "encryption-algorithm", key: "encryption_algorithm", help: "Encryption algorithm, e.g. aes-256", mode: gCU}
	lifetimeInt := func(c *cli.Ctx, attrs M) error {
		lt, ok := attrs["lifetime"].(M)
		if !ok {
			return nil
		}
		if v, ok := lt["value"].(string); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				return cli.Errorf("--lifetime: value must be an integer")
			}
			lt["value"] = n
		}
		return nil
	}

	service := gspec{
		cmd: "vpn service", what: "VPN service", arg: "vpnservice", r: resVPNService, named: true, project: true,
		fields: []gf{
			name, desc("VPN service"),
			{flag: "router", key: "router_id", help: "Router for the VPN service (name or ID)", kind: gRef, res: &resRouter, req: true, mode: gC},
			{flag: "subnet", key: "subnet_id", help: "Local private subnet (name or ID)", kind: gRef, res: &resSubnet, mode: gC},
			{flag: "flavor", key: "flavor_id", help: "Flavor for the VPN service (name or ID)", kind: gRef, res: &resNetFlavor, mode: gC},
			{flag: "enable", off: "disable", key: "admin_state_up", help: "Enable the VPN service", kind: gBool, mode: gCU},
		},
		cols: []string{"ID", "id", "Name", "name", "Router", "router_id", "Subnet", "subnet_id", "Flavor", "flavor_id", "State", "admin_state_up", "Status", "status"},
		long: []string{"Description", "description", "Project", "project_id"},
	}
	epg := gspec{
		cmd: "vpn endpoint group", what: "VPN endpoint group", arg: "endpoint_group", r: resVPNEPGroup, named: true, project: true,
		fields: []gf{
			name, desc("Endpoint group"),
			{flag: "type", key: "type", help: "Type of the endpoints", oneOf: []string{"subnet", "cidr"}, req: true, mode: gC},
			{flag: "value", key: "endpoints", help: "Endpoint: a subnet (name or ID) or a CIDR, depending on --type (repeatable)", kind: gList, req: true, mode: gC},
		},
		preCreate: func(c *cli.Ctx, attrs M) (err error) {
			if c.Str("type") == "subnet" {
				attrs["endpoints"], err = gIDs(c, resSubnet, c.List("value"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Type", "type", "Endpoints", "endpoints"},
		long: []string{"Description", "description", "Project", "project_id"},
	}
	ike := gspec{
		cmd: "vpn ike policy", what: "IKE policy", arg: "ikepolicy", r: resIKEPolicy, named: true, project: true,
		fields: []gf{
			name, desc("IKE policy"), authAlg, encAlg, pfs, lifetime,
			{flag: "phase1-negotiation-mode", key: "phase1_negotiation_mode", help: "IKE phase1 negotiation mode", oneOf: []string{"main", "aggressive"}, mode: gCU},
			{flag: "ike-version", key: "ike_version", help: "IKE version", oneOf: []string{"v1", "v2"}, mode: gCU},
		},
		fixAttrs: lifetimeInt,
		cols: []string{"ID", "id", "Name", "name", "Authentication Algorithm", "auth_algorithm", "Encryption Algorithm", "encryption_algorithm",
			"IKE Version", "ike_version", "Perfect Forward Secrecy (PFS)", "pfs"},
		long: []string{"Description", "description", "Phase1 Negotiation Mode", "phase1_negotiation_mode", "Project", "project_id", "Lifetime", "lifetime"},
	}
	ipsec := gspec{
		cmd: "vpn ipsec policy", what: "IPsec policy", arg: "ipsecpolicy", r: resIPsecPolicy, named: true, project: true,
		fields: []gf{
			name, desc("IPsec policy"), authAlg, encAlg, pfs, lifetime,
			{flag: "encapsulation-mode", key: "encapsulation_mode", help: "Encapsulation mode", oneOf: []string{"tunnel", "transport"}, mode: gCU},
			{flag: "transform-protocol", key: "transform_protocol", help: "Transform protocol", oneOf: []string{"esp", "ah", "ah-esp"}, mode: gCU},
		},
		fixAttrs: lifetimeInt,
		cols: []string{"ID", "id", "Name", "name", "Authentication Algorithm", "auth_algorithm", "Encapsulation Mode", "encapsulation_mode",
			"Transform Protocol", "transform_protocol", "Encryption Algorithm", "encryption_algorithm"},
		long: []string{"Perfect Forward Secrecy (PFS)", "pfs", "Description", "description", "Project", "project_id", "Lifetime", "lifetime"},
	}
	dpdInt := func(c *cli.Ctx, attrs M) error {
		dpd, ok := attrs["dpd"].(M)
		if !ok {
			return nil
		}
		for k, v := range dpd {
			if k == "interval" || k == "timeout" {
				n, err := strconv.Atoi(cli.S(v))
				if err != nil {
					return cli.Errorf("--dpd: %s must be an integer", k)
				}
				dpd[k] = n
			}
		}
		return nil
	}
	conn := gspec{
		cmd: "vpn ipsec site connection", what: "IPsec site connection", arg: "ipsec_site_connection", r: resIPsecConn, named: true, project: true,
		fields: []gf{
			name, desc("IPsec site connection"),
			{flag: "peer-id", key: "peer_id", help: "Peer router identity (IPv4/IPv6 address, e-mail, key ID or FQDN)", req: true, mode: gCU},
			{flag: "peer-address", key: "peer_address", help: "Peer gateway public IPv4/IPv6 address or FQDN", req: true, mode: gCU},
			{flag: "psk", key: "psk", help: "Pre-shared key", req: true, mode: gCU},
			{flag: "vpnservice", key: "vpnservice_id", help: "VPN service (name or ID)", kind: gRef, res: &resVPNService, req: true, mode: gC},
			{flag: "ikepolicy", key: "ikepolicy_id", help: "IKE policy (name or ID)", kind: gRef, res: &resIKEPolicy, req: true, mode: gC},
			{flag: "ipsecpolicy", key: "ipsecpolicy_id", help: "IPsec policy (name or ID)", kind: gRef, res: &resIPsecPolicy, req: true, mode: gC},
			{flag: "local-id", key: "local_id", help: "Local ID (IPv4/IPv6 address, e-mail, key ID or FQDN)", mode: gCU},
			{flag: "peer-cidr", key: "peer_cidrs", help: "Remote subnet in CIDR notation (repeatable, deprecated in favor of endpoint groups)", kind: gList, mode: gCU},
			{flag: "local-endpoint-group", key: "local_ep_group_id", help: "Local endpoint group (name or ID)", kind: gRef, res: &resVPNEPGroup, mode: gCU},
			{flag: "peer-endpoint-group", key: "peer_ep_group_id", help: "Peer endpoint group (name or ID)", kind: gRef, res: &resVPNEPGroup, mode: gCU},
			{flag: "mtu", key: "mtu", help: "MTU size for the connection", kind: gInt, mode: gCU},
			{flag: "initiator", key: "initiator", help: "Initiator state", oneOf: []string{"bi-directional", "response-only"}, mode: gCU},
			{flag: "dpd", key: "dpd", help: "Dead peer detection", kind: gKV, meta: "action=<hold|clear|disabled|restart|restart-by-peer>,interval=<int>,timeout=<int>", mode: gCU},
			{flag: "enable", off: "disable", key: "admin_state_up", help: "Enable the connection", kind: gBool, mode: gCU},
		},
		fixAttrs: dpdInt,
		cols:     []string{"ID", "id", "Name", "name", "Peer Address", "peer_address", "Authentication Mode", "auth_mode", "Status", "status"},
		long: []string{"Peer CIDRs", "peer_cidrs", "VPN Service", "vpnservice_id", "IPsec Policy", "ipsecpolicy_id", "IKE Policy", "ikepolicy_id",
			"MTU", "mtu", "Initiator", "initiator", "State", "admin_state_up", "Description", "description", "Project", "project_id",
			"Local ID", "local_id", "Local Endpoint Group", "local_ep_group_id", "Peer Endpoint Group", "peer_ep_group_id"},
	}
	var cmds []cli.Cmd
	for _, s := range []gspec{service, epg, ike, ipsec, conn} {
		cmds = append(cmds, s.cmds()...)
	}
	cli.Register("network", cmds...)
}
