package loadbalancer

import (
	"net/url"
	"strconv"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var quotaRows = []string{"loadbalancer", "listener", "pool", "healthmonitor", "member", "l7policy", "l7rule"}

var quotaFlags = []struct{ flag, key, what string }{
	{"healthmonitor", "healthmonitor", "health monitor"}, {"listener", "listener", "listener"},
	{"loadbalancer", "loadbalancer", "load balancer"}, {"member", "member", "member"}, {"pool", "pool", "pool"},
	{"l7policy", "l7policy", "l7policy"}, {"l7rule", "l7rule", "l7rule"},
}

func projectArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("project", help)} }

func amphoraArg(help string) []cli.Arg { return []cli.Arg{cli.Pos("amphora-id", help)} }

func azTarget(c *cli.Ctx) (cli.Res, string, error) { return resAZ, c.Arg("availabilityzone"), nil }

func init() {
	var qSet, qUnset []cli.Flag
	for _, q := range quotaFlags {
		qSet = append(qSet, cli.Int(q.flag, "New value for the "+q.what+" quota (-1: unlimited)"))
		qUnset = append(qUnset, cli.Bool(q.flag, "Reset the "+q.what+" quota to the default"))
	}
	ampStatus := []string{"ALLOCATED", "BOOTING", "DELETED", "ERROR", "FAILOVER_STOPPED", "PENDING_CREATE", "PENDING_DELETE", "READY"}

	cli.Register("load-balancer",
		cli.Cmd{
			Name: "loadbalancer quota list", Help: "List quotas", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("project", "Name or UUID of the project")},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := queryProject(c, q); err != nil {
					return err
				}
				items, err := c.GetAll(svc, "/lbaas/quotas", "quotas", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols(append([]string{"project_id"}, quotaRows...)...))
			},
		},
		cli.Cmd{
			Name: "loadbalancer quota show", Help: "Show the quota details for a project", Out: cli.OutShow,
			Args: projectArg("Name or UUID of the project"),
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project"), "")
				if err != nil {
					return err
				}
				return showQuota(c, "/lbaas/quotas/"+url.PathEscape(pid))
			},
		},
		cli.Cmd{Name: "loadbalancer quota defaults show", Help: "Show quota defaults", Out: cli.OutShow,
			Run: func(c *cli.Ctx) error { return showQuota(c, "/lbaas/quotas/defaults") }},
		cli.Cmd{
			Name: "loadbalancer quota set", Help: "Update a quota", Out: cli.OutShow,
			Args: projectArg("Name or UUID of the project"), Flags: qSet,
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				for _, q := range quotaFlags {
					setInt(c, attrs, q.flag, q.key)
				}
				if len(attrs) == 0 {
					return cli.Errorf("at least one quota is required")
				}
				return putQuota(c, attrs, true)
			},
		},
		cli.Cmd{
			Name: "loadbalancer quota reset", Help: "Reset quotas to the defaults",
			Args: projectArg("Project to reset quotas (name or ID)"),
			Run: func(c *cli.Ctx) error {
				pid, err := c.ProjectID(c.Arg("project"), "")
				if err != nil {
					return err
				}
				return c.Delete(svc, "/lbaas/quotas/"+url.PathEscape(pid))
			},
		},
		cli.Cmd{
			Name: "loadbalancer quota unset", Help: "Clear quota settings",
			Args: projectArg("Name or UUID of the project"), Flags: qUnset,
			Run: func(c *cli.Ctx) error {
				attrs := M{}
				for _, q := range quotaFlags {
					if c.Bool(q.flag) {
						attrs[q.key] = nil
					}
				}
				if len(attrs) == 0 {
					return nil
				}
				return putQuota(c, attrs, false)
			},
		},

		cli.Cmd{
			Name: "loadbalancer amphora list", Help: "List amphorae", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("loadbalancer", "Filter by load balancer (name or ID)"),
				cli.Str("compute-id", "Filter by compute ID"),
				cli.Str("role", "Filter by role").OneOf("BACKUP", "MASTER", "STANDALONE").Upper(),
				cli.Str("status", "Filter by amphora provisioning status").OneOf(ampStatus...).Upper(),
				cli.Str("provisioning-status", "Same as --status").OneOf(ampStatus...).Upper(),
				cli.Str("image-id", "Filter by image ID"),
				cli.Bool("long", "Show additional fields"),
			},
			Excl: [][]string{{"status", "provisioning-status"}},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				if err := queryRef(c, q, "loadbalancer", "loadbalancer_id", resLB); err != nil {
					return err
				}
				for _, f := range [][2]string{{"compute-id", "compute_id"}, {"role", "role"}, {"status", "status"},
					{"provisioning-status", "status"}, {"image-id", "image_id"}} {
					queryStr(c, q, f[0], f[1])
				}
				keys := []string{"id", "loadbalancer_id", "status", "role", "lb_network_ip", "ha_ip"}
				if c.Bool("long") {
					keys = append(keys, "compute_id", "cached_zone", "image_id")
				}
				return list(c, resAmphora.Path, "amphorae", q, cols(keys...))
			},
		},
		cli.Cmd{Name: "loadbalancer amphora show", Help: "Show the details of a single amphora", Out: cli.OutShow,
			Args: amphoraArg("UUID of the amphora"), Run: showCmd(amphoraTarget)},
		cli.Cmd{
			Name: "loadbalancer amphora configure", Help: "Update the amphora agent configuration",
			Args: amphoraArg("UUID of the amphora to configure"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error { return amphoraAction(c, "config") },
		},
		cli.Cmd{
			Name: "loadbalancer amphora failover", Help: "Force failover an amphora",
			Args: amphoraArg("UUID of the amphora"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error { return amphoraAction(c, "failover") },
		},
		cli.Cmd{
			Name: "loadbalancer amphora delete", Help: "Delete an amphora",
			Args: amphoraArg("UUID of the amphora to delete"), Flags: []cli.Flag{waitFlag},
			Run: func(c *cli.Ctx) error { return del(c, resAmphora, c.Arg("amphora-id"), nil) },
		},
		cli.Cmd{
			Name: "loadbalancer amphora stats show", Help: "Show the current statistics for an amphora", Out: cli.OutShow,
			Args:  amphoraArg("UUID of the amphora"),
			Flags: []cli.Flag{cli.Str("listener", "Filter by listener (name or ID)")},
			Run:   amphoraStats,
		},

		cli.Cmd{
			Name: "loadbalancer provider list", Help: "List all providers", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, "/lbaas/providers", "providers", nil, cols("name", "description"))
			},
		},
		cli.Cmd{
			Name: "loadbalancer provider capability list", Help: "List the capabilities of a provider driver", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("provider", "Name of the provider driver")},
			Flags: []cli.Flag{
				cli.Bool("flavor", "Get capabilities for flavor only"),
				cli.Bool("availability-zone", "Get capabilities for availability zone only"),
			},
			Excl: [][]string{{"flavor", "availability-zone"}},
			Run:  providerCapabilities,
		},

		cli.Cmd{
			Name: "loadbalancer flavor create", Help: "Create an octavia flavor", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "New flavor name").Req(),
				cli.Str("flavorprofile", "Flavor profile to add the flavor to (name or ID)").Req(),
				cli.Str("description", "Set flavor description"),
				cli.Bool("enable", "Enable flavor"),
				cli.Bool("disable", "Disable flavor"),
			},
			Excl: [][]string{enableExcl},
			Run: func(c *cli.Ctx) error {
				attrs := flavorAttrs(c)
				if err := setRef(c, attrs, "flavorprofile", "flavor_profile_id", resFlavorProfile); err != nil {
					return err
				}
				return createAdmin(c, resFlavor, attrs)
			},
		},
		cli.Cmd{Name: "loadbalancer flavor delete", Help: "Delete flavors",
			Args: []cli.Arg{cli.PosMany("flavor", "Flavor to delete (name or ID)")}, Run: deleteCmd(resFlavor, "flavor")},
		cli.Cmd{
			Name: "loadbalancer flavor list", Help: "List flavors", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("name", "List flavors according to their name"),
				cli.Str("flavorprofile", "List flavors according to their flavor profile (name or ID)"),
				cli.Bool("enable", "List enabled flavors"),
				cli.Bool("disable", "List disabled flavors"),
			},
			Excl: [][]string{enableExcl},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "name", "name")
				queryOnOff(c, q, "enable", "disable", "enabled")
				if err := queryRef(c, q, "flavorprofile", "flavor_profile_id", resFlavorProfile); err != nil {
					return err
				}
				return list(c, resFlavor.Path, "flavors", q, cols("id", "name", "flavor_profile_id", "enabled"))
			},
		},
		cli.Cmd{Name: "loadbalancer flavor show", Help: "Show the details for a single flavor", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("flavor", "Name or UUID of the flavor")}, Run: findShow(resFlavor, "flavor")},
		cli.Cmd{
			Name: "loadbalancer flavor set", Help: "Update a flavor",
			Args: []cli.Arg{cli.Pos("flavor", "Name or UUID of the flavor to update")},
			Flags: []cli.Flag{
				cli.Str("name", "Set the name of the flavor"),
				cli.Str("description", "Set flavor description"),
				cli.Bool("enable", "Enable flavor"),
				cli.Bool("disable", "Disable flavor"),
			},
			Excl: [][]string{enableExcl},
			Run:  setCmd(top(resFlavor, "flavor"), func(c *cli.Ctx) (M, error) { return flavorAttrs(c), nil }),
		},
		cli.Cmd{
			Name: "loadbalancer flavor unset", Help: "Clear flavor settings",
			Args:  []cli.Arg{cli.Pos("flavor", "Flavor to update (name or ID)")},
			Flags: unsetFlags(descUnset("flavor")),
			Run:   unsetCmd(top(resFlavor, "flavor"), descUnset("flavor")),
		},

		cli.Cmd{
			Name: "loadbalancer flavorprofile create", Help: "Create an octavia flavor profile", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "New octavia flavor profile name").Req(),
				cli.Str("provider", "Provider name for the flavor profile").Req(),
				cli.Str("flavor-data", "JSON string containing the flavor metadata").Req(),
			},
			Run: func(c *cli.Ctx) error {
				return createAdmin(c, resFlavorProfile, profileAttrs(c, "flavor-data", "flavor_data"))
			},
		},
		cli.Cmd{Name: "loadbalancer flavorprofile delete", Help: "Delete flavor profiles",
			Args: []cli.Arg{cli.PosMany("flavorprofile", "Flavor profile to delete (name or ID)")}, Run: deleteCmd(resFlavorProfile, "flavorprofile")},
		cli.Cmd{
			Name: "loadbalancer flavorprofile list", Help: "List flavor profiles", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("name", "List flavor profiles by flavor profile name"),
				cli.Str("provider", "List flavor profiles according to their provider"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "name", "name")
				queryStr(c, q, "provider", "provider_name")
				return list(c, resFlavorProfile.Path, "flavorprofiles", q, cols("id", "name", "provider_name"))
			},
		},
		cli.Cmd{Name: "loadbalancer flavorprofile show", Help: "Show the details for a single flavor profile", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("flavorprofile", "Name or UUID of the flavor profile to show")}, Run: findShow(resFlavorProfile, "flavorprofile")},
		cli.Cmd{
			Name: "loadbalancer flavorprofile set", Help: "Update a flavor profile",
			Args: []cli.Arg{cli.Pos("flavorprofile", "Name or UUID of the flavor profile to update")},
			Flags: []cli.Flag{
				cli.Str("name", "Set the name of the flavor profile"),
				cli.Str("provider", "Set the provider of the flavor profile"),
				cli.Str("flavor-data", "Set the flavor data of the flavor profile"),
			},
			Run: setCmd(top(resFlavorProfile, "flavorprofile"), func(c *cli.Ctx) (M, error) {
				return profileAttrs(c, "flavor-data", "flavor_data"), nil
			}),
		},

		cli.Cmd{
			Name: "loadbalancer availabilityzone create", Help: "Create an octavia availability zone", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "New availability zone name").Req(),
				cli.Str("availabilityzoneprofile", "Availability zone profile to add the AZ to (name or ID)").Req(),
				cli.Str("description", "Set the availability zone description"),
				cli.Bool("enable", "Enable the availability zone"),
				cli.Bool("disable", "Disable the availability zone"),
			},
			Excl: [][]string{enableExcl},
			Run: func(c *cli.Ctx) error {
				attrs := flavorAttrs(c)
				if err := setRef(c, attrs, "availabilityzoneprofile", "availability_zone_profile_id", resAZProfile); err != nil {
					return err
				}
				return createAdmin(c, resAZ, attrs)
			},
		},
		cli.Cmd{
			Name: "loadbalancer availabilityzone delete", Help: "Delete availability zones",
			Args: []cli.Arg{cli.PosMany("availabilityzone", "Name of the availability zone to delete")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("availabilityzone"), resAZ.Name, func(name string) error { return del(c, resAZ, name, nil) })
			},
		},
		cli.Cmd{
			Name: "loadbalancer availabilityzone list", Help: "List availability zones", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("name", "List availability zones according to their name"),
				cli.Str("availabilityzoneprofile", "List availability zones according to their AZ profile (name or ID)"),
				cli.Bool("enable", "List enabled availability zones"),
				cli.Bool("disable", "List disabled availability zones"),
			},
			Excl: [][]string{enableExcl},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "name", "name")
				queryOnOff(c, q, "enable", "disable", "enabled")
				if err := queryRef(c, q, "availabilityzoneprofile", "availability_zone_profile_id", resAZProfile); err != nil {
					return err
				}
				return list(c, resAZ.Path, "availability_zones", q, cols("name", "availability_zone_profile_id", "enabled"))
			},
		},
		cli.Cmd{Name: "loadbalancer availabilityzone show", Help: "Show the details for a single availability zone", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("availabilityzone", "Name of the availability zone")}, Run: showCmd(azTarget)},
		cli.Cmd{
			Name: "loadbalancer availabilityzone set", Help: "Update an availability zone",
			Args: []cli.Arg{cli.Pos("availabilityzone", "Name of the availability zone to update")},
			Flags: []cli.Flag{
				cli.Str("description", "Set the description of the availability zone"),
				cli.Bool("enable", "Enable the availability zone"),
				cli.Bool("disable", "Disable the availability zone"),
			},
			Excl: [][]string{enableExcl},
			Run:  setCmd(azTarget, func(c *cli.Ctx) (M, error) { return flavorAttrs(c), nil }),
		},
		cli.Cmd{
			Name: "loadbalancer availabilityzone unset", Help: "Clear availability zone settings",
			Args:  []cli.Arg{cli.Pos("availabilityzone", "Name of the availability zone to update")},
			Flags: unsetFlags(descUnset("availability zone")),
			Run:   unsetCmd(azTarget, descUnset("availability zone")),
		},

		cli.Cmd{
			Name: "loadbalancer availabilityzoneprofile create", Help: "Create an octavia availability zone profile", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "New octavia availability zone profile name").Req(),
				cli.Str("provider", "Provider name for the availability zone profile").Req(),
				cli.Str("availability-zone-data", "JSON string containing the availability zone metadata").Req(),
			},
			Run: func(c *cli.Ctx) error {
				return createAdmin(c, resAZProfile, profileAttrs(c, "availability-zone-data", "availability_zone_data"))
			},
		},
		cli.Cmd{Name: "loadbalancer availabilityzoneprofile delete", Help: "Delete availability zone profiles",
			Args: []cli.Arg{cli.PosMany("availabilityzoneprofile", "Availability zone profile to delete (name or ID)")},
			Run:  deleteCmd(resAZProfile, "availabilityzoneprofile")},
		cli.Cmd{
			Name: "loadbalancer availabilityzoneprofile list", Help: "List availability zone profiles", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("name", "List availability zone profiles by profile name"),
				cli.Str("provider", "List availability zone profiles according to their provider"),
			},
			Run: func(c *cli.Ctx) error {
				q := url.Values{}
				queryStr(c, q, "name", "name")
				queryStr(c, q, "provider", "provider_name")
				return list(c, resAZProfile.Path, "availability_zone_profiles", q, cols("id", "name", "provider_name"))
			},
		},
		cli.Cmd{Name: "loadbalancer availabilityzoneprofile show", Help: "Show the details of a single availability zone profile", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("availabilityzoneprofile", "Name or UUID of the availability zone profile to show")},
			Run:  findShow(resAZProfile, "availabilityzoneprofile")},
		cli.Cmd{
			Name: "loadbalancer availabilityzoneprofile set", Help: "Update an availability zone profile",
			Args: []cli.Arg{cli.Pos("availabilityzoneprofile", "Name or UUID of the availability zone profile to update")},
			Flags: []cli.Flag{
				cli.Str("name", "Set the name of the availability zone profile"),
				cli.Str("provider", "Set the provider of the availability zone profile"),
				cli.Str("availability-zone-data", "Set the availability zone data of the profile"),
			},
			Run: setCmd(top(resAZProfile, "availabilityzoneprofile"), func(c *cli.Ctx) (M, error) {
				return profileAttrs(c, "availability-zone-data", "availability_zone_data"), nil
			}),
		},
	)
}

func showQuota(c *cli.Ctx, path string) error {
	m, err := c.Get(svc, path, nil)
	if err != nil {
		return err
	}
	q := cli.Sub(m, "quota")
	kv := make([]any, 0, 2*len(quotaRows))
	for _, k := range quotaRows {
		kv = append(kv, k, q[k])
	}
	return c.PrintPairs(kv...)
}

func putQuota(c *cli.Ctx, attrs M, show bool) error {
	pid, err := c.ProjectID(c.Arg("project"), "")
	if err != nil {
		return err
	}
	path := "/lbaas/quotas/" + url.PathEscape(pid)
	if _, err := c.Put(svc, path, M{"quota": attrs}); err != nil || !show {
		return err
	}
	return showQuota(c, path)
}

// amphorae have no name: the ID is used as is.
func amphoraTarget(c *cli.Ctx) (cli.Res, string, error) { return resAmphora, c.Arg("amphora-id"), nil }

func amphoraAction(c *cli.Ctx, action string) error {
	id := c.Arg("amphora-id")
	var amp M
	if c.Bool("wait") {
		var err error
		if amp, err = c.GetRes(resAmphora, id); err != nil {
			return err
		}
	}
	if _, err := c.Put(svc, resAmphora.Path+"/"+url.PathEscape(id)+"/"+action, nil); err != nil || amp == nil {
		return err
	}
	if lb := cli.S(amp["loadbalancer_id"]); lb != "" {
		_, err := waitActive(c, resLB, lb)
		return err
	}
	if action == "failover" {
		return waitGone(c, resAmphora, id)
	}
	return nil
}

func amphoraStats(c *cli.Ctx) error {
	lid := ""
	if c.Has("listener") {
		var err error
		if lid, err = c.FindID(resListener, c.Str("listener")); err != nil {
			return err
		}
	}
	m, err := c.Get(svc, resAmphora.Path+"/"+url.PathEscape(c.Arg("amphora-id"))+"/stats", nil)
	if err != nil {
		return err
	}
	total := map[string]float64{}
	for _, st := range cli.Maps(m["amphora_stats"]) {
		if lid != "" && cli.S(st["listener_id"]) != lid {
			continue
		}
		for _, k := range statsRows {
			n, _ := strconv.ParseFloat(cli.S(st[k]), 64)
			total[k] += n
		}
	}
	o := M{}
	for _, k := range statsRows {
		o[k] = total[k]
	}
	return printStats(c, o)
}

func providerCapabilities(c *cli.Ctx) error {
	base := "/lbaas/providers/" + url.PathEscape(c.Arg("provider"))
	items := []M{}
	for _, x := range []struct{ skip, path, key, typ string }{
		{"availability-zone", "/flavor_capabilities", "flavor_capabilities", "flavor"},
		{"flavor", "/availability_zone_capabilities", "availability_zone_capabilities", "availability_zone"},
	} {
		if c.Bool(x.skip) {
			continue
		}
		caps, err := c.GetAll(svc, base+x.path, x.key, nil)
		if err != nil {
			return err
		}
		for _, cp := range caps {
			cp["type"] = x.typ
			items = append(items, cp)
		}
	}
	return c.PrintList(items, cols("type", "name", "description"))
}

func flavorAttrs(c *cli.Ctx) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "description", "description")
	setOnOff(c, attrs, "enable", "disable", "enabled")
	return attrs
}

func profileAttrs(c *cli.Ctx, dataFlag, dataKey string) M {
	attrs := M{}
	setStr(c, attrs, "name", "name")
	setStr(c, attrs, "provider", "provider_name")
	setStr(c, attrs, dataFlag, dataKey)
	return attrs
}

func descUnset(what string) []unsetField {
	return []unsetField{{"description", "description", "Clear the " + what + " description"}}
}

func createAdmin(c *cli.Ctx, r cli.Res, attrs M) error {
	m, err := c.Post(svc, r.Path, M{r.Key: attrs})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, r.Key))
}
