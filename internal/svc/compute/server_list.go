package compute

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var srvPowerStates = map[string]string{"0": "NOSTATE", "1": "Running", "3": "Paused", "4": "Shutdown", "6": "Crashed", "7": "Suspended"}

func init() {
	cli.Register("compute", cli.Cmd{
		Name: "server list", Help: "List servers", Out: cli.OutList,
		Flags: []cli.Flag{
			cli.Str("reservation-id", "Only return instances that match the reservation"),
			cli.Str("ip", "Regular expression to match IP addresses"),
			cli.Str("ip6", "Regular expression to match IPv6 addresses"),
			cli.Str("name", "Regular expression to match names"),
			cli.Str("instance-name", "Regular expression to match instance name (admin only)"),
			cli.Str("status", "Search by server status").OneOf("ACTIVE", "BUILD", "DELETED", "ERROR", "HARD_REBOOT", "MIGRATING",
				"PASSWORD", "PAUSED", "REBOOT", "REBUILD", "RESCUE", "RESIZE", "REVERT_RESIZE", "SHELVED", "SHELVED_OFFLOADED",
				"SHUTOFF", "SOFT_DELETED", "SUSPENDED", "VERIFY_RESIZE"),
			cli.Str("flavor", "Search by flavor (name or ID)"),
			cli.Str("image", "Search by image (name or ID)"),
			cli.Str("host", "Search by hostname"),
			srvAllFlag,
			cli.Str("project", "Search by project (admin only) (name or ID)"),
			cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
			cli.Str("user", "Search by user (name or ID)"),
			cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
			cli.Bool("deleted", "Only display deleted servers (admin only)"),
			cli.Str("availability-zone", "Search by availability zone"),
			cli.Str("key-name", "Search by keypair name"),
			cli.Bool("config-drive", "Only display servers with a config drive attached"),
			cli.Bool("no-config-drive", "Only display servers without a config drive attached"),
			cli.Int("progress", "Search by progress value (%)"),
			cli.Str("vm-state", "Search by vm_state value").OneOf("active", "building", "deleted", "error", "paused", "stopped",
				"suspended", "rescued", "resized", "shelved", "shelved_offloaded", "soft-delete"),
			cli.Str("task-state", "Search by task_state value"),
			cli.Str("power-state", "Search by power_state value").OneOf("pending", "running", "paused", "shutdown", "crashed", "suspended"),
			cli.Bool("long", "List additional fields in output"),
			cli.Bool("no-name-lookup", "Skip image and flavor name lookup").Sh("n"),
			cli.Bool("name-lookup-one-by-one", "Look image and flavor names up one by one"),
			cli.Int("limit", "Maximum number of servers to return (no pagination)"),
			cli.Str("marker", "List servers after this one (name or ID)"),
			cli.Str("changes-before", "Only servers changed before this ISO 8601 time (2.66)"),
			cli.Str("changes-since", "Only servers changed after this ISO 8601 time"),
			cli.Bool("locked", "Only display locked servers (2.73)"),
			cli.Bool("unlocked", "Only display unlocked servers (2.73)"),
			cli.List("tags", "Only servers with this tag (repeatable) (2.26)"),
			cli.List("not-tags", "Only servers without this tag (repeatable) (2.26)"),
		},
		Excl: [][]string{{"config-drive", "no-config-drive"}, {"no-name-lookup", "name-lookup-one-by-one"}, {"locked", "unlocked"}},
		Run:  srvList,
	})
}

func srvListQuery(c *cli.Ctx) (url.Values, bool, error) {
	q := url.Values{}
	all := srvAllProjects(c)
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return nil, false, err
		}
		q.Set("project_id", id)
		all = true
	}
	if c.Has("user") {
		id, err := c.UserID(c.Str("user"), c.Str("user-domain"))
		if err != nil {
			return nil, false, err
		}
		q.Set("user_id", id)
	}
	if c.Has("flavor") {
		id, err := c.FindID(resFlavor, c.Str("flavor"))
		if err != nil {
			return nil, false, err
		}
		q.Set("flavor", id)
	}
	if c.Has("image") {
		id, err := c.FindID(resImage, c.Str("image"))
		if err != nil {
			return nil, false, err
		}
		q.Set("image", id)
	}
	for flag, key := range map[string]string{"reservation-id": "reservation_id", "ip": "ip", "ip6": "ip6", "name": "name",
		"instance-name": "instance_name", "status": "status", "host": "host", "availability-zone": "availability_zone",
		"key-name": "key_name", "progress": "progress", "vm-state": "vm_state", "task-state": "task_state",
		"changes-since": "changes-since", "changes-before": "changes-before"} {
		if c.Has(flag) {
			q.Set(key, c.Str(flag))
		}
	}
	for _, f := range []string{"changes-since", "changes-before"} {
		if c.Has(f) && !srvISOTime(c.Str(f)) {
			return nil, false, cli.Errorf("invalid --%s value %q (expected ISO 8601)", f, c.Str(f))
		}
	}
	if c.Has("changes-before") {
		if err := c.RequireMV(svc, "2.66", "--changes-before"); err != nil {
			return nil, false, err
		}
	}
	if ps := c.Str("power-state"); ps != "" {
		q.Set("power_state", map[string]string{"pending": "0", "running": "1", "paused": "3", "shutdown": "4", "crashed": "6", "suspended": "7"}[ps])
	}
	if c.Bool("config-drive") {
		q.Set("config_drive", "true")
	} else if c.Bool("no-config-drive") {
		q.Set("config_drive", "false")
	}
	if c.Bool("deleted") {
		q.Set("deleted", "true")
	}
	if all {
		q.Set("all_tenants", "true")
	}
	if c.Bool("locked") || c.Bool("unlocked") {
		if err := c.RequireMV(svc, "2.73", "--locked/--unlocked"); err != nil {
			return nil, false, err
		}
		q.Set("locked", strconv.FormatBool(c.Bool("locked")))
	}
	for flag, key := range map[string]string{"tags": "tags", "not-tags": "not-tags"} {
		if l := c.List(flag); len(l) > 0 {
			if err := c.RequireMV(svc, "2.26", "--"+flag); err != nil {
				return nil, false, err
			}
			q.Set(key, strings.Join(l, ","))
		}
	}
	if c.Has("limit") {
		q.Set("limit", c.Str("limit"))
	}
	if m := c.Str("marker"); m != "" {
		if !c.Bool("deleted") {
			var err error
			if m, err = c.FindID(srvRes(all), m); err != nil {
				return nil, false, err
			}
		}
		q.Set("marker", m)
	}
	return q, all, nil
}

func srvISOTime(s string) bool {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02", "2006-01-02T15:04:05.999999", "2006-01-02 15:04:05"} {
		if _, err := time.Parse(l, s); err == nil {
			return true
		}
	}
	return false
}

func srvList(c *cli.Ctx) error {
	q, all, err := srvListQuery(c)
	if err != nil {
		return err
	}
	var items []M
	if c.Has("limit") {
		items, err = c.GetPage(svc, "/servers/detail", "servers", q)
	} else {
		items, err = c.GetAll(svc, "/servers/detail", "servers", q)
	}
	if err != nil {
		return err
	}
	long, noLookup := c.Bool("long"), c.Bool("no-name-lookup")
	embedded := c.MVAtLeast(svc, "2.47")
	images := map[string]string{}
	flavors := map[string]string{}

	col := func(title, key string, f func(v any, o M) any) cli.Col {
		return cli.Col{Title: title, Key: key, Fmt: f}
	}
	imageName := func(_ any, o M) any {
		id := srvImageID(o)
		if id == srvBFV {
			return id
		}
		return images[id]
	}
	imageID := func(_ any, o M) any { return srvImageID(o) }
	flavorID := func(_ any, o M) any { return cli.S(cli.Dig(o, "flavor", "id")) }
	flavorName := func(_ any, o M) any {
		if embedded {
			return cli.S(cli.Dig(o, "flavor", "original_name"))
		}
		return flavors[cli.S(cli.Dig(o, "flavor", "id"))]
	}
	networks := func(v any, _ M) any {
		if srvStructured(c) {
			return srvAddrMap(v)
		}
		return strings.Join(srvAddrLines(v), "; ")
	}
	power := func(v any, _ M) any { return srvPowerStates[cli.S(v)] }
	sgs := func(v any, _ M) any { return srvPluck(v, "name") }

	cols := []cli.Col{col("ID", "id", nil), col("Name", "name", nil), col("Status", "status", nil)}
	if long {
		cols = append(cols, col("Task State", "OS-EXT-STS:task_state", nil), col("Power State", "OS-EXT-STS:power_state", power))
	}
	cols = append(cols, col("Networks", "addresses", networks))
	switch {
	case long:
		cols = append(cols, col("Image Name", "image", imageName), col("Image ID", "image", imageID))
	case noLookup:
		cols = append(cols, col("Image", "image", imageID))
	default:
		cols = append(cols, col("Image", "image", imageName))
	}
	switch {
	case embedded:
		cols = append(cols, col("Flavor", "flavor", flavorName))
	case long:
		cols = append(cols, col("Flavor Name", "flavor", flavorName), col("Flavor ID", "flavor", flavorID))
	case noLookup:
		cols = append(cols, col("Flavor", "flavor", flavorID))
	default:
		cols = append(cols, col("Flavor", "flavor", flavorName))
	}
	if long {
		cols = append(cols, col("Availability Zone", "OS-EXT-AZ:availability_zone", nil),
			col("Host", "OS-EXT-SRV-ATTR:hypervisor_hostname", nil), col("Properties", "metadata", nil))
		if c.MVAtLeast(svc, "2.96") {
			cols = append(cols, col("Pinned Availability Zone", "pinned_availability_zone", nil))
		}
		if c.MVAtLeast(svc, "2.100") {
			cols = append(cols, col("Scheduler Hints", "scheduler_hints", nil))
		}
		for _, o := range items {
			if o["host_status"] != nil {
				cols = append(cols, col("Host Status", "host_status", nil))
				break
			}
		}
	}
	if all {
		cols = append(cols, col("Project ID", "tenant_id", nil))
	}
	if c.Has("column") {
		for _, x := range []cli.Col{col("Project ID", "tenant_id", nil), col("User ID", "user_id", nil), col("Created At", "created", nil),
			col("Security Groups", "security_groups", sgs), col("Task State", "OS-EXT-STS:task_state", nil),
			col("Power State", "OS-EXT-STS:power_state", power), col("Image Name", "image", imageName), col("Image ID", "image", imageID),
			col("Flavor Name", "flavor", flavorName), col("Flavor ID", "flavor", flavorID),
			col("Availability Zone", "OS-EXT-AZ:availability_zone", nil), col("Host", "OS-EXT-SRV-ATTR:hypervisor_hostname", nil),
			col("Properties", "metadata", nil), col("Host Status", "host_status", nil),
			col("Pinned Availability Zone", "pinned_availability_zone", nil), col("Scheduler Hints", "scheduler_hints", nil)} {
			if !srvHasCol(cols, x.Title) {
				cols = append(cols, x)
			}
		}
	}

	if !noLookup && len(items) > 0 {
		if srvShown(c, cols, "Image", "Image Name") {
			if err := srvImageNames(c, items, images); err != nil {
				c.Warn("image name lookup failed: %v", err)
			}
		}
		if !embedded && srvShown(c, cols, "Flavor", "Flavor Name") {
			srvFlavorNames(c, items, flavors)
		}
	}
	return c.PrintList(items, cols)
}

func srvHasCol(cols []cli.Col, title string) bool {
	for _, x := range cols {
		if x.Title == title {
			return true
		}
	}
	return false
}

func srvNorm(s string) string { return strings.ToLower(strings.ReplaceAll(s, " ", "_")) }

func srvShown(c *cli.Ctx, cols []cli.Col, titles ...string) bool {
	want := c.List("column")
	for _, t := range titles {
		if len(want) == 0 && srvHasCol(cols, t) {
			return true
		}
		for _, w := range want {
			if srvNorm(w) == srvNorm(t) {
				return true
			}
		}
	}
	return false
}

func srvImageNames(c *cli.Ctx, items []M, names map[string]string) error {
	var ids []string
	seen := map[string]bool{}
	for _, o := range items {
		if id := srvImageID(o); id != srvBFV && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if c.Bool("name-lookup-one-by-one") {
		for _, id := range ids {
			if im, err := c.GetRes(resImage, id); err == nil {
				names[id] = cli.S(im["name"])
			}
		}
		return nil
	}
	for len(ids) > 0 {
		n := min(len(ids), 100)
		l, err := c.GetPage("image", "/images", "images", url.Values{"id": {"in:" + strings.Join(ids[:n], ",")}, "limit": {strconv.Itoa(n)}})
		if err != nil {
			return err
		}
		for _, im := range l {
			names[cli.S(im["id"])] = cli.S(im["name"])
		}
		ids = ids[n:]
	}
	return nil
}

func srvFlavorNames(c *cli.Ctx, items []M, names map[string]string) {
	for _, o := range items {
		id := cli.S(cli.Dig(o, "flavor", "id"))
		if _, done := names[id]; done || id == "" {
			continue
		}
		names[id] = ""
		if f, err := c.GetRes(resFlavor, id); err == nil {
			names[id] = cli.S(f["name"])
		}
	}
}
