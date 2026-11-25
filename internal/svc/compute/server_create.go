package compute

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	cli.Register("compute", cli.Cmd{
		Name: "server create", Help: "Create a new server", Out: cli.OutShow,
		Args: []cli.Arg{cli.Pos("name", "New server name")},
		Flags: []cli.Flag{
			cli.Str("flavor", "Flavor (name or ID)").Req(),
			cli.Str("image", "Create the boot disk from this image (name or ID)"),
			cli.KV("image-property", "Use the image matching these properties (repeatable)"),
			cli.Str("volume", "Boot from this volume (name or ID)"),
			cli.Str("snapshot", "Boot from a volume created from this snapshot (name or ID)"),
			cli.Int("boot-from-volume", "Create a root volume of this size (GiB) from --image or --image-property").Meta("<size>"),
			cli.List("block-device", "Block device mapping v2: uuid=,source_type=,destination_type=,boot_index=,volume_size=,"+
				"delete_on_termination=,device_name=,device_type=,disk_bus=,guest_format=,tag=,volume_type= (repeatable)").Meta("<key=value,...>"),
			cli.Int("swap", "Create and attach a local swap device of this size (MiB)").Meta("<size>"),
			cli.List("ephemeral", "Create and attach a local ephemeral device: size=<GiB>[,format=<fs>] (repeatable)").Meta("<size=,format=>"),
			cli.List("nic", "Create a NIC: net-id=,port-id=,v4-fixed-ip=,v6-fixed-ip=,tag= or auto or none (repeatable)").Meta("<spec>"),
			cli.List("network", "Create a NIC on this network (name or ID) (repeatable)"),
			cli.List("port", "Create a NIC with this port (name or ID) (repeatable)"),
			cli.Bool("no-network", "Do not attach a network (--nic none)"),
			cli.Bool("auto-network", "Automatically allocate a network (--nic auto)"),
			cli.Str("password", "Set the admin password of the server"),
			cli.List("security-group", "Security group for the server ports (name or ID) (repeatable)"),
			cli.Bool("no-security-group", "Do not associate a security group"),
			cli.Str("key-name", "Keypair to inject into the server"),
			cli.KV("property", "Set a property (metadata) on the server (repeatable)"),
			cli.Str("user-data", "User data file to serve from the metadata server (- for stdin)").Meta("<file>"),
			cli.Str("description", "Server description (2.19)"),
			cli.Str("availability-zone", "Availability zone (<zone>[:<host>[:<node>]])"),
			cli.Str("host", "Requested host (admin only) (2.74)"),
			cli.Str("hypervisor-hostname", "Requested hypervisor hostname (admin only) (2.74)"),
			cli.Str("server-group", "Server group to create the server in (name or ID)"),
			cli.KV("hint", "Scheduler hint (repeatable)"),
			cli.Bool("use-config-drive", "Enable config drive"),
			cli.Bool("no-config-drive", "Disable config drive"),
			cli.Int("min", "Minimum number of servers to launch").Def("1"),
			cli.Int("max", "Maximum number of servers to launch").Def("1"),
			cli.List("tag", "Tag for the server (repeatable) (2.52)"),
			cli.Str("hostname", "Hostname in the metadata service (2.90)"),
			cli.List("trusted-image-cert", "Trusted image certificate ID (repeatable) (2.63)"),
			srvWaitFlag,
		},
		Excl: [][]string{{"image", "image-property", "volume", "snapshot"}, {"security-group", "no-security-group"},
			{"use-config-drive", "no-config-drive"}, {"volume", "boot-from-volume"}, {"snapshot", "boot-from-volume"}},
		Run: srvCreate,
	})
}

func srvKVList(spec string) map[string]string {
	m := map[string]string{}
	for _, kv := range strings.Split(spec, ",") {
		k, v, _ := strings.Cut(kv, "=")
		m[strings.TrimSpace(k)] = v
	}
	return m
}

func srvCreateImage(c *cli.Ctx) (string, error) {
	if c.Has("image") {
		return c.FindID(resImage, c.Str("image"))
	}
	props := c.KV("image-property")
	if props == nil {
		return "", nil
	}
	q := map[string][]string{}
	for k, v := range props {
		q[k] = []string{v}
	}
	l, err := c.GetAll("image", "/images", "images", q)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, im := range l {
		ok := true
		for k, v := range props {
			ok = ok && cli.S(im[k]) == v
		}
		if ok {
			ids = append(ids, cli.S(im["id"]))
		}
	}
	switch len(ids) {
	case 0:
		return "", cli.Errorf("no image matches --image-property")
	case 1:
	default:
		c.Warn("%d images match, using %s", len(ids), ids[0])
	}
	return ids[0], nil
}

func srvBDMs(c *cli.Ctx, image string) ([]any, error) {
	var bdm []any
	switch {
	case c.Has("boot-from-volume"):
		if image == "" {
			return nil, cli.Errorf("--boot-from-volume requires --image or --image-property")
		}
		bdm = append(bdm, M{"uuid": image, "boot_index": 0, "source_type": "image", "destination_type": "volume", "volume_size": c.Int("boot-from-volume")})
	case image != "":
		bdm = append(bdm, M{"uuid": image, "boot_index": 0, "source_type": "image", "destination_type": "local", "delete_on_termination": true})
	case c.Has("volume"):
		id, err := c.FindID(resVolume, c.Str("volume"))
		if err != nil {
			return nil, err
		}
		bdm = append(bdm, M{"uuid": id, "boot_index": 0, "source_type": "volume", "destination_type": "volume"})
	case c.Has("snapshot"):
		id, err := c.FindID(resSnapshot, c.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		bdm = append(bdm, M{"uuid": id, "boot_index": 0, "source_type": "snapshot", "destination_type": "volume", "delete_on_termination": false})
	}
	if c.Has("swap") {
		bdm = append(bdm, M{"boot_index": -1, "source_type": "blank", "destination_type": "local", "guest_format": "swap",
			"volume_size": c.Int("swap"), "delete_on_termination": true})
	}
	for _, e := range c.List("ephemeral") {
		kv := srvKVList(e)
		size, err := strconv.Atoi(kv["size"])
		if err != nil {
			return nil, cli.Errorf("--ephemeral %q: size must be an integer", e)
		}
		d := M{"boot_index": -1, "source_type": "blank", "destination_type": "local", "delete_on_termination": true, "volume_size": size}
		if f := kv["format"]; f != "" {
			d["guest_format"] = f
		}
		bdm = append(bdm, d)
	}
	for _, spec := range c.List("block-device") {
		d, err := srvBlockDevice(c, spec)
		if err != nil {
			return nil, err
		}
		bdm = append(bdm, d)
	}
	return bdm, nil
}

func srvBlockDevice(c *cli.Ctx, spec string) (M, error) {
	d := M{}
	for k, v := range srvKVList(spec) {
		switch k {
		case "boot_index", "volume_size":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, cli.Errorf("--block-device: %s must be an integer", k)
			}
			d[k] = n
		case "delete_on_termination":
			b, err := cli.ParseBool(v)
			if err != nil {
				return nil, cli.Errorf("--block-device: %s must be a boolean", k)
			}
			d[k] = b
		case "uuid", "source_type", "destination_type", "device_name", "device_type", "disk_bus", "guest_format", "tag", "volume_type", "no_device":
			d[k] = v
		default:
			return nil, cli.Errorf("--block-device: unknown key %q", k)
		}
	}
	if d["tag"] != nil {
		if err := c.RequireMV(svc, "2.42", "the tag key of --block-device"); err != nil {
			return nil, err
		}
	}
	if d["volume_type"] != nil {
		if err := c.RequireMV(svc, "2.67", "the volume_type key of --block-device"); err != nil {
			return nil, err
		}
	}
	st := cli.S(d["source_type"])
	if st == "" {
		st = "blank"
		d["source_type"] = st
	}
	if d["destination_type"] == nil {
		d["destination_type"] = map[bool]string{true: "local", false: "volume"}[st == "blank"]
	}
	if d["delete_on_termination"] == nil && d["destination_type"] == "local" {
		d["delete_on_termination"] = true
	}
	if ref := cli.S(d["uuid"]); ref != "" {
		var r *cli.Res
		switch st {
		case "volume":
			r = &resVolume
		case "snapshot":
			r = &resSnapshot
		case "image":
			r = &resImage
		case "blank":
		default:
			return nil, cli.Errorf("--block-device: source_type must be one of volume, image, snapshot, blank")
		}
		if r != nil {
			id, err := c.FindID(*r, ref)
			if err != nil {
				return nil, err
			}
			d["uuid"] = id
		}
	}
	return d, nil
}

func srvNICSpecs(c *cli.Ctx) []string {
	var out []string
	for _, o := range c.Ordered("nic", "network", "port", "no-network", "auto-network") {
		switch o[0] {
		case "nic":
			out = append(out, o[1])
		case "network":
			out = append(out, "net-id="+o[1])
		case "port":
			out = append(out, "port-id="+o[1])
		case "no-network":
			out = append(out, "none")
		case "auto-network":
			out = append(out, "auto")
		}
	}
	return out
}

func srvNetworks(c *cli.Ctx) (any, error) {
	specs := srvNICSpecs(c)
	if len(specs) == 0 {
		if c.MVAtLeast(svc, "2.37") {
			return "auto", nil
		}
		return nil, nil
	}
	for _, s := range specs {
		if s == "auto" || s == "none" {
			if len(specs) > 1 {
				return nil, cli.Errorf("--nic auto/none cannot be combined with other --nic, --network or --port")
			}
			return s, nil
		}
	}
	var nets []any
	for _, s := range specs {
		n := M{}
		for k, v := range srvKVList(s) {
			var err error
			switch k {
			case "net-id":
				n["uuid"], err = c.FindID(resNetwork, v)
			case "port-id":
				n["port"], err = c.FindID(resPort, v)
			case "v4-fixed-ip", "v6-fixed-ip":
				n["fixed_ip"] = v
			case "tag":
				err = c.RequireMV(svc, "2.43", "the --nic tag field")
				n["tag"] = v
			default:
				err = cli.Errorf("--nic %q: unknown key %q", s, k)
			}
			if err != nil {
				return nil, err
			}
		}
		if n["uuid"] == nil && n["port"] == nil {
			return nil, cli.Errorf("--nic %q: net-id or port-id is required", s)
		}
		nets = append(nets, n)
	}
	return nets, nil
}

func srvCreate(c *cli.Ctx) error {
	mn, mx := c.Int("min"), c.Int("max")
	if mn < 1 || mx < 1 || mn > mx {
		return cli.Errorf("--min and --max must be > 0 and --min <= --max")
	}
	for flag, mv := range map[string]string{"description": "2.19", "tag": "2.52", "trusted-image-cert": "2.63", "host": "2.74",
		"hypervisor-hostname": "2.74", "hostname": "2.90", "no-network": "2.37", "auto-network": "2.37"} {
		if c.Has(flag) {
			if err := c.RequireMV(svc, mv, "--"+flag); err != nil {
				return err
			}
		}
	}
	flavor, err := c.FindID(resFlavor, c.Str("flavor"))
	if err != nil {
		return err
	}
	image, err := srvCreateImage(c)
	if err != nil {
		return err
	}
	bdm, err := srvBDMs(c, image)
	if err != nil {
		return err
	}
	boot := false
	for _, b := range bdm {
		boot = boot || b.(M)["boot_index"] == 0
	}
	if !boot {
		return cli.Errorf("an image (--image, --image-property) or a bootable volume (--volume, --snapshot, --block-device) is required")
	}
	if c.Has("trusted-image-cert") && (image == "" || c.Has("boot-from-volume")) {
		return cli.Errorf("--trusted-image-cert is only supported for servers booted directly from images")
	}
	networks, err := srvNetworks(c)
	if err != nil {
		return err
	}
	body := M{"name": c.Arg("name"), "flavorRef": flavor, "min_count": mn, "max_count": mx, "block_device_mapping_v2": bdm}
	if image != "" && !c.Has("boot-from-volume") {
		body["imageRef"] = image
	}
	if networks != nil {
		body["networks"] = networks
	}
	for flag, key := range map[string]string{"password": "adminPass", "key-name": "key_name", "description": "description",
		"availability-zone": "availability_zone", "host": "host", "hypervisor-hostname": "hypervisor_hostname", "hostname": "hostname"} {
		if c.Has(flag) {
			body[key] = c.Str(flag)
		}
	}
	if p := c.KVAny("property"); p != nil {
		body["metadata"] = p
	}
	if c.Has("user-data") {
		b, err := cli.ReadFile(c.Str("user-data"))
		if err != nil {
			return err
		}
		body["user_data"] = base64.StdEncoding.EncodeToString(b)
	}
	if c.Bool("no-security-group") {
		body["security_groups"] = []any{}
	}
	for _, sg := range c.List("security-group") {
		l, _ := body["security_groups"].([]any)
		body["security_groups"] = append(l, M{"name": sg})
	}
	if c.Bool("use-config-drive") {
		body["config_drive"] = true
	} else if c.Bool("no-config-drive") {
		body["config_drive"] = false
	}
	if t := c.List("tag"); t != nil {
		body["tags"] = t
	}
	if t := c.List("trusted-image-cert"); t != nil {
		body["trusted_image_certificates"] = t
	}
	hints := M{}
	for _, kv := range c.List("hint") {
		k, v, _ := strings.Cut(kv, "=")
		switch cur := hints[k].(type) {
		case nil:
			hints[k] = v
		case string:
			hints[k] = []string{cur, v}
		case []string:
			hints[k] = append(cur, v)
		}
	}
	if c.Has("server-group") {
		id, err := c.FindID(resSrvGroup, c.Str("server-group"))
		if err != nil {
			return err
		}
		hints["group"] = id
	}
	req := M{"server": body}
	if len(hints) > 0 {
		req["OS-SCH-HNT:scheduler_hints"] = hints
	}
	r, err := c.Post(svc, "/servers", req)
	if err != nil {
		return err
	}
	created := cli.Sub(r, "server")
	id := cli.S(created["id"])
	if id == "" {
		return c.PrintObj(r)
	}
	var o M
	if c.Bool("wait") {
		o, err = srvWait(c, id, "ACTIVE")
	} else {
		o, err = c.GetRes(resServer, id)
	}
	if err != nil {
		return err
	}
	if p, ok := created["adminPass"]; ok {
		o["adminPass"] = p
	}
	return srvPrint(c, o)
}
