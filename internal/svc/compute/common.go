// Package compute implements the Compute API v2.1 commands
// (https://docs.openstack.org/api-ref/compute/).
package compute

import "github.com/arnaudmorin/openstacg/internal/cli"

type M = cli.M

const svc = "compute"

var (
	resServer     = cli.Res{Svc: svc, Path: "/servers", Key: "server", ListKey: "servers", Name: "server", ListPath: "/servers/detail"}
	resFlavor     = cli.Res{Svc: svc, Path: "/flavors", Key: "flavor", ListKey: "flavors", Name: "flavor", ListPath: "/flavors/detail", AnyID: true, NoFilter: true, Query: map[string][]string{"is_public": {"None"}}}
	resKeypair    = cli.Res{Svc: svc, Path: "/os-keypairs", Key: "keypair", Name: "keypair", AnyID: true}
	resAggregate  = cli.Res{Svc: svc, Path: "/os-aggregates", Key: "aggregate", ListKey: "aggregates", Name: "aggregate", AnyID: true, NoFilter: true}
	resHypervisor = cli.Res{Svc: svc, Path: "/os-hypervisors", Key: "hypervisor", ListKey: "hypervisors", Name: "hypervisor", NameKey: "hypervisor_hostname", ListPath: "/os-hypervisors/detail", NoFilter: true}
	resSrvGroup   = cli.Res{Svc: svc, Path: "/os-server-groups", Key: "server_group", ListKey: "server_groups", Name: "server group", NoFilter: true}
	resImage      = cli.Res{Svc: "image", Path: "/images", ListKey: "images", Name: "image"}
	resVolume     = cli.Res{Svc: "volume", Path: "/volumes", Key: "volume", ListKey: "volumes", Name: "volume", ListPath: "/volumes/detail"}
	resNetwork    = cli.Res{Svc: "network", Path: "/networks", Key: "network", ListKey: "networks", Name: "network"}
	resPort       = cli.Res{Svc: "network", Path: "/ports", Key: "port", ListKey: "ports", Name: "port"}
)
