package network

import (
	"net/url"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resBGPPeer    = res("/bgp-peers", "bgp_peer", "bgp_peers", "BGP peer")
	resBGPSpeaker = res("/bgp-speakers", "bgp_speaker", "bgp_speakers", "BGP speaker")
)

func init() {
	peer := gspec{
		cmd: "bgp peer", what: "BGP peer", arg: "bgp_peer", r: resBGPPeer, named: true, project: true,
		fields: []gf{
			{flag: "name", key: "name", help: "New name", mode: gU},
			{flag: "peer-ip", key: "peer_ip", help: "Peer IP address", req: true, mode: gC},
			{flag: "remote-as", key: "remote_as", help: "Peer AS number (1-4294967295)", kind: gInt, req: true, mode: gC},
			{flag: "auth-type", key: "auth_type", help: "Authentication algorithm (default: none)", oneOf: []string{"none", "md5"}, mode: gC},
			{flag: "password", key: "password", help: "Authentication password", mode: gCU},
		},
		cols: []string{"ID", "id", "Name", "name", "Peer IP", "peer_ip", "Remote AS", "remote_as"},
	}
	speaker := gspec{
		cmd: "bgp speaker", what: "BGP speaker", arg: "bgp_speaker", r: resBGPSpeaker, named: true, project: true,
		fields: []gf{
			{flag: "name", key: "name", help: "New name", mode: gU},
			{flag: "local-as", key: "local_as", help: "Local AS number (1-4294967295)", kind: gInt, req: true, mode: gC},
			{flag: "ip-version", key: "ip_version", help: "IP version (default: 4)", kind: gInt, oneOf: []string{"4", "6"}, mode: gC},
			{flag: "advertise-floating-ip-host-routes", off: "no-advertise-floating-ip-host-routes", key: "advertise_floating_ip_host_routes",
				help: "Advertise floating IP host routes", kind: gBool, mode: gCU},
			{flag: "advertise-tenant-networks", off: "no-advertise-tenant-networks", key: "advertise_tenant_networks",
				help: "Advertise tenant networks", kind: gBool, mode: gCU},
		},
		cols: []string{"ID", "id", "Name", "name", "Local AS", "local_as", "IP Version", "ip_version"},
	}
	speakerCmds := speaker.cmds()
	for i := range speakerCmds {
		if speakerCmds[i].Name == "bgp speaker list" {
			speakerCmds[i].Flags = append(speakerCmds[i].Flags, cli.Str("agent", "List BGP speakers hosted by this dynamic routing agent (ID)"))
			speakerCmds[i].Run = func(c *cli.Ctx) error {
				if !c.Has("agent") {
					return speaker.list(c)
				}
				items, err := c.GetAll(svc, "/agents/"+url.PathEscape(c.Str("agent"))+"/bgp-drinstances", "bgp_speakers", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols(speaker.cols...))
			}
		}
	}
	speakerArg := cli.Pos("bgp_speaker", "BGP speaker (name or ID)")
	speakerAction := func(op, kind string) cli.Cmd {
		r, action, key := resNetwork, "_gateway_network", "network_id"
		if kind == "peer" {
			r, action, key = resBGPPeer, "_bgp_peer", "bgp_peer_id"
		}
		return cli.Cmd{
			Name: "bgp speaker " + op + " " + kind, Help: map[string]string{"add": "Add a ", "remove": "Remove a "}[op] + r.Name +
				map[string]string{"add": " to a BGP speaker", "remove": " from a BGP speaker"}[op],
			Args: []cli.Arg{speakerArg, cli.Pos(kind, r.Name+" (name or ID)")},
			Run: func(c *cli.Ctx) error {
				sid, err := c.FindID(resBGPSpeaker, c.Arg("bgp_speaker"))
				if err != nil {
					return err
				}
				id, err := c.FindID(r, c.Arg(kind))
				if err != nil {
					return err
				}
				_, err = c.Put(svc, resBGPSpeaker.Path+"/"+sid+"/"+op+action, M{key: id})
				return err
			},
		}
	}
	dragentArgs := []cli.Arg{cli.Pos("dragent_id", "Dynamic routing agent (ID)"), speakerArg}
	cmds := append(peer.cmds(), speakerCmds...)
	cmds = append(cmds,
		speakerAction("add", "network"), speakerAction("remove", "network"), speakerAction("add", "peer"), speakerAction("remove", "peer"),
		cli.Cmd{
			Name: "bgp speaker list advertised routes", Help: "List the routes advertised by a BGP speaker", Out: cli.OutList,
			Args: []cli.Arg{speakerArg},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resBGPSpeaker, c.Arg("bgp_speaker"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, resBGPSpeaker.Path+"/"+id+"/get_advertised_routes", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["advertised_routes"]), cli.Cols("Destination", "destination", "Nexthop", "next_hop"))
			},
		},
		cli.Cmd{
			Name: "bgp dragent add speaker", Help: "Schedule a BGP speaker on a dynamic routing agent", Args: dragentArgs,
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resBGPSpeaker, c.Arg("bgp_speaker"))
				if err != nil {
					return err
				}
				_, err = c.Post(svc, "/agents/"+url.PathEscape(c.Arg("dragent_id"))+"/bgp-drinstances", M{"bgp_speaker_id": id})
				return err
			},
		},
		cli.Cmd{
			Name: "bgp dragent remove speaker", Help: "Unschedule a BGP speaker from a dynamic routing agent", Args: dragentArgs,
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resBGPSpeaker, c.Arg("bgp_speaker"))
				if err != nil {
					return err
				}
				return c.Delete(svc, "/agents/"+url.PathEscape(c.Arg("dragent_id"))+"/bgp-drinstances/"+id)
			},
		},
		cli.Cmd{
			Name: "bgp dragent list", Help: "List dynamic routing agents", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("bgp-speaker", "List the agents hosting this BGP speaker (name or ID)")},
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("ID", "id", "Host", "host", "State", "admin_state_up", "Alive", "alive")
				cols[2].Fmt = adminState
				cols[3].Fmt = func(v any, _ M) any {
					if cli.Truthy(v) {
						return ":-)"
					}
					return "XXX"
				}
				path, q := "/agents", url.Values{"agent_type": {m2AgentTypes["bgp"]}}
				if c.Has("bgp-speaker") {
					id, err := c.FindID(resBGPSpeaker, c.Str("bgp-speaker"))
					if err != nil {
						return err
					}
					path, q = resBGPSpeaker.Path+"/"+id+"/bgp-dragents", nil
				}
				items, err := c.GetAll(svc, path, "agents", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},
	)
	cli.Register("network", cmds...)
}
