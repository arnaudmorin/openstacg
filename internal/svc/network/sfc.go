package network

import (
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var (
	resPortPair       = res("/sfc/port_pairs", "port_pair", "port_pairs", "port pair")
	resPortPairGroup  = res("/sfc/port_pair_groups", "port_pair_group", "port_pair_groups", "port pair group")
	resFlowClassifier = res("/sfc/flow_classifiers", "flow_classifier", "flow_classifiers", "flow classifier")
	resPortChain      = res("/sfc/port_chains", "port_chain", "port_chains", "port chain")
	resServiceGraph   = res("/sfc/service_graphs", "service_graph", "service_graphs", "service graph")
)

func init() {
	nameDesc := func(what string) []gf {
		return []gf{
			{flag: "name", key: "name", help: "New name", mode: gU},
			{flag: "description", key: "description", help: what + " description", mode: gCU},
		}
	}
	pair := gspec{
		cmd: "sfc port pair", what: "port pair", arg: "port_pair", r: resPortPair, named: true, project: true,
		fields: append(nameDesc("Port pair"),
			gf{flag: "ingress", key: "ingress", help: "Ingress port of the service function (name or ID)", kind: gRef, res: &resPort, req: true, mode: gC},
			gf{flag: "egress", key: "egress", help: "Egress port of the service function (name or ID)", kind: gRef, res: &resPort, req: true, mode: gC},
			gf{flag: "service-function-parameters", key: "service_function_parameters", help: "Service function parameters", kind: gKV,
				meta: "correlation=<mpls|nsh>,weight=<int>", mode: gC},
		),
		preCreate: func(c *cli.Ctx, attrs M) error { return sfcInts(attrs, "service_function_parameters", "weight") },
		cols:      []string{"ID", "id", "Name", "name", "Ingress Logical Port", "ingress", "Egress Logical Port", "egress"},
		long:      []string{"Service Function Parameters", "service_function_parameters", "Description", "description", "Project", "project_id"},
	}
	group := gspec{
		cmd: "sfc port pair group", what: "port pair group", arg: "port_pair_group", r: resPortPairGroup, named: true, project: true,
		fields: append(nameDesc("Port pair group"),
			gf{flag: "port-pair", key: "port_pairs", help: "Port pair (name or ID, repeatable)", kind: gRefs, res: &resPortPair, mode: gC},
			gf{flag: "enable-tap", off: "disable-tap", key: "tap_enabled", help: "Port pairs of this group are deployed as passive tap service functions", kind: gBool, mode: gC},
			gf{flag: "port-pair-group-parameters", key: "port_pair_group_parameters", help: "Port pair group parameters", kind: gKV,
				meta: "lb-fields=<field>[&<field>...]", mode: gC},
		),
		setFlags: []cli.Flag{
			cli.List("port-pair", "Port pair to add (name or ID, repeatable)"),
			cli.Bool("no-port-pair", "Remove all port pairs (with --port-pair: replace them)"),
		},
		preCreate: sfcPPGParams,
		preSet: func(c *cli.Ctx, o, attrs M) (err error) {
			if c.Has("port-pair") || c.Bool("no-port-pair") {
				attrs["port_pairs"], err = gMerge(c, resPortPair, o, "port_pairs", c.List("port-pair"), true, c.Bool("no-port-pair"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Port Pair", "port_pairs", "Port Pair Group Parameters", "port_pair_group_parameters", "Tap Enabled", "tap_enabled"},
		long: []string{"Description", "description", "Loadbalance ID", "group_id", "Project", "project_id"},
	}
	fc := gspec{
		cmd: "sfc flow classifier", what: "flow classifier", arg: "flow_classifier", r: resFlowClassifier, named: true, project: true,
		fields: append(nameDesc("Flow classifier"),
			gf{flag: "protocol", key: "protocol", help: "IP protocol name, e.g. tcp", mode: gC},
			gf{flag: "ethertype", key: "ethertype", help: "L2 ethertype (default: IPv4)", oneOf: []string{"IPv4", "IPv6"}, mode: gC},
			gf{flag: "source-ip-prefix", key: "source_ip_prefix", help: "Source IP address in CIDR notation", mode: gC},
			gf{flag: "destination-ip-prefix", key: "destination_ip_prefix", help: "Destination IP address in CIDR notation", mode: gC},
			gf{flag: "logical-source-port", key: "logical_source_port", help: "Neutron source port (name or ID)", kind: gRef, res: &resPort, mode: gC},
			gf{flag: "logical-destination-port", key: "logical_destination_port", help: "Neutron destination port (name or ID)", kind: gRef, res: &resPort, mode: gC},
			gf{flag: "l7-parameters", key: "l7_parameters", help: "L7 parameters (repeatable)", kind: gKV, mode: gC},
		),
		cols: []string{"ID", "id", "Name", "name", "Protocol", "protocol", "Ethertype", "ethertype", "Source IP", "source_ip_prefix", "Destination IP", "destination_ip_prefix"},
		long: []string{"Source Port Min", "source_port_range_min", "Source Port Max", "source_port_range_max",
			"Destination Port Min", "destination_port_range_min", "Destination Port Max", "destination_port_range_max",
			"Logical Source Port", "logical_source_port", "Logical Destination Port", "logical_destination_port",
			"L7 Parameters", "l7_parameters", "Description", "description", "Project", "project_id"},
	}
	fc.preCreate = func(c *cli.Ctx, attrs M) error {
		for _, d := range []string{"source", "destination"} {
			if !c.Has(d + "-port") {
				continue
			}
			first, last, err := m3PortRange(d+"-port", c.Str(d+"-port"))
			if err != nil {
				return err
			}
			attrs[d+"_port_range_min"], attrs[d+"_port_range_max"] = first, last
		}
		return nil
	}
	fcCmds := fc.cmds()
	for i := range fcCmds {
		if fcCmds[i].Name == "sfc flow classifier create" {
			fcCmds[i].Flags = append(fcCmds[i].Flags,
				cli.Str("source-port", "Source protocol port or range").Meta("<min>[:<max>]"),
				cli.Str("destination-port", "Destination protocol port or range").Meta("<min>[:<max>]"))
		}
	}
	chain := gspec{
		cmd: "sfc port chain", what: "port chain", arg: "port_chain", r: resPortChain, named: true, project: true,
		fields: append(nameDesc("Port chain"),
			gf{flag: "port-pair-group", key: "port_pair_groups", help: "Port pair group, in order (name or ID, repeatable)", kind: gRefs, res: &resPortPairGroup, req: true, mode: gC},
			gf{flag: "flow-classifier", key: "flow_classifiers", help: "Flow classifier (name or ID, repeatable)", kind: gRefs, res: &resFlowClassifier, mode: gC},
			gf{flag: "chain-parameters", key: "chain_parameters", help: "Chain parameters", kind: gKV, meta: "correlation=<mpls|nsh>,symmetric=<bool>", mode: gC},
		),
		preCreate: func(c *cli.Ctx, attrs M) error {
			p, ok := attrs["chain_parameters"].(M)
			if v, has := p["symmetric"]; ok && has {
				b, err := cli.ParseBool(cli.S(v))
				if err != nil {
					return cli.Errorf("--chain-parameters: symmetric must be a boolean")
				}
				p["symmetric"] = b
			}
			return nil
		},
		setFlags: []cli.Flag{
			cli.List("port-pair-group", "Port pair group to append (name or ID, repeatable)"),
			cli.Bool("no-port-pair-group", "Remove all port pair groups (requires --port-pair-group: replace them)"),
			cli.List("flow-classifier", "Flow classifier to add (name or ID, repeatable)"),
			cli.Bool("no-flow-classifier", "Remove all flow classifiers (with --flow-classifier: replace them)"),
		},
		preSet: func(c *cli.Ctx, o, attrs M) (err error) {
			if c.Bool("no-port-pair-group") && !c.Has("port-pair-group") {
				return cli.Errorf("--no-port-pair-group requires --port-pair-group: a port chain needs one")
			}
			if c.Has("port-pair-group") {
				if attrs["port_pair_groups"], err = gMerge(c, resPortPairGroup, o, "port_pair_groups", c.List("port-pair-group"), true, c.Bool("no-port-pair-group")); err != nil {
					return err
				}
			}
			if c.Has("flow-classifier") || c.Bool("no-flow-classifier") {
				attrs["flow_classifiers"], err = gMerge(c, resFlowClassifier, o, "flow_classifiers", c.List("flow-classifier"), true, c.Bool("no-flow-classifier"))
			}
			return err
		},
		cols: []string{"ID", "id", "Name", "name", "Port Pair Groups", "port_pair_groups", "Flow Classifiers", "flow_classifiers", "Chain Parameters", "chain_parameters"},
		long: []string{"Description", "description", "Chain ID", "chain_id", "Project", "project_id"},
	}
	graph := gspec{
		cmd: "sfc service graph", what: "service graph", arg: "service_graph", r: resServiceGraph, named: true, project: true,
		fields: nameDesc("Service graph"),
		preCreate: func(c *cli.Ctx, attrs M) error {
			pcs := M{}
			for _, bp := range c.List("branching-point") {
				src, dsts, ok := strings.Cut(bp, ":")
				if !ok || dsts == "" {
					return cli.Errorf("--branching-point: expected SRC_CHAIN:DST_CHAIN[,DST_CHAIN...], got %q", bp)
				}
				sid, err := c.FindID(resPortChain, src)
				if err != nil {
					return err
				}
				ids, err := gIDs(c, resPortChain, strings.Split(dsts, ","))
				if err != nil {
					return err
				}
				pcs[sid] = ids
			}
			attrs["port_chains"] = pcs
			return nil
		},
		cols: []string{"ID", "id", "Name", "name", "Branching Points", "port_chains"},
		long: []string{"Description", "description", "Project", "project_id"},
	}
	graphCmds := graph.cmds()
	for i := range graphCmds {
		if graphCmds[i].Name == "sfc service graph create" {
			graphCmds[i].Flags = append(graphCmds[i].Flags, cli.List("branching-point", "Port chain branching point (repeatable)").
				Meta("<src-chain>:<dst-chain>[,<dst-chain>...]").Req())
		}
	}
	cmds := append(pair.cmds(), group.cmds()...)
	cmds = append(cmds, group.unset(gu{flag: "port-pair", key: "port_pairs", help: "Port pair to remove (name or ID, repeatable)", list: true, res: &resPortPair, all: "all-port-pair"}))
	cmds = append(cmds, fcCmds...)
	cmds = append(cmds, chain.cmds()...)
	cmds = append(cmds, chain.unset(
		gu{flag: "flow-classifier", key: "flow_classifiers", help: "Flow classifier to remove (name or ID, repeatable)", list: true, res: &resFlowClassifier, all: "all-flow-classifier"},
		gu{flag: "port-pair-group", key: "port_pair_groups", help: "Port pair group to remove (name or ID, repeatable)", list: true, res: &resPortPairGroup},
	))
	cmds = append(cmds, graphCmds...)
	cli.Register("network", cmds...)
}

func sfcInts(attrs M, key string, ints ...string) error {
	p, ok := attrs[key].(M)
	if !ok {
		return nil
	}
	for _, k := range ints {
		if v, has := p[k]; has {
			n, err := strconv.Atoi(cli.S(v))
			if err != nil {
				return cli.Errorf("%s: %s must be an integer", key, k)
			}
			p[k] = n
		}
	}
	return nil
}

func sfcPPGParams(c *cli.Ctx, attrs M) error {
	p, ok := attrs["port_pair_group_parameters"].(M)
	if !ok {
		return nil
	}
	if v, has := p["lb-fields"]; has {
		delete(p, "lb-fields")
		p["lb_fields"] = gAny(strings.FieldsFunc(cli.S(v), func(r rune) bool { return r == '&' }))
	}
	return nil
}
