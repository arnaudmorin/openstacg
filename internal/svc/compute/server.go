package compute

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

const imageStringForBFV = "N/A (booted from volume)"

func init() {
	r := app.Register
	r("server add fixed ip", serverAddFixedIP)
	r("server add floating ip", serverAddFloatingIP)
	r("server add port", func(c *app.Ctx) (any, error) { return serverAddInterface(c, "port") })
	r("server add network", func(c *app.Ctx) (any, error) { return serverAddInterface(c, "network") })
	r("server add security group", func(c *app.Ctx) (any, error) { return serverSecGroup(c, true) })
	r("server remove security group", func(c *app.Ctx) (any, error) { return serverSecGroup(c, false) })
	r("server add volume", serverAddVolume)
	r("server create", serverCreate)
	r("server dump create", serverDumpCreate)
	r("server delete", serverDelete)
	r("server list", serverList)
	r("server lock", serverLock)
	r("server migrate", serverMigrate)
	r("server reboot", serverReboot)
	r("server rebuild", serverRebuild)
	r("server evacuate", serverEvacuate)
	r("server remove fixed ip", serverRemoveFixedIP)
	r("server remove floating ip", serverRemoveFloatingIP)
	r("server remove port", serverRemovePort)
	r("server remove network", serverRemoveNetwork)
	r("server remove volume", serverRemoveVolume)
	r("server rescue", serverRescue)
	r("server resize", serverResize)
	for _, n := range []string{"server resize confirm", "server migrate confirm", "server migration confirm"} {
		n := n
		r(n, func(c *app.Ctx) (any, error) {
			if n == "server migrate confirm" {
				c.Warn("The 'server migrate confirm' command has been deprecated in favour of the 'server migration confirm' command.")
			}
			return serverSimpleAction(c, "confirmResize", nil)
		})
	}
	for _, n := range []string{"server resize revert", "server migrate revert", "server migration revert"} {
		n := n
		r(n, func(c *app.Ctx) (any, error) {
			if n == "server migrate revert" {
				c.Warn("The 'server migrate revert' command has been deprecated in favour of the 'server migration revert' command.")
			}
			return serverSimpleAction(c, "revertResize", nil)
		})
	}
	r("server pause", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "pause", false) })
	r("server unpause", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "unpause", false) })
	r("server suspend", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "suspend", false) })
	r("server resume", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "resume", false) })
	r("server restore", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "restore", false) })
	r("server unlock", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "unlock", false) })
	r("server start", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "os-start", true) })
	r("server stop", func(c *app.Ctx) (any, error) { return serverMultiAction(c, "os-stop", true) })
	r("server unrescue", func(c *app.Ctx) (any, error) { return serverSimpleAction(c, "unrescue", nil) })
	r("server set", serverSet)
	r("server shelve", serverShelve)
	r("server show", serverShow)
	r("server ssh", serverSSH)
	r("server unset", serverUnset)
	r("server unshelve", serverUnshelve)
}

// ---------------- helpers ----------------

func serverFinder(allProjects bool) app.Finder {
	f := app.Finder{Svc: svc, Path: "/servers", ListPath: "/servers/detail", Key: "server", ListKey: "servers", Resource: "Server", NameFilter: "name"}
	if noDetails {
		f.ListPath = "/servers"
	}
	if allProjects {
		f.Query = url.Values{"all_tenants": {"True"}}
	}
	return f
}

// findServer mimics compute.find_server(name_or_id, ignore_missing=False).
func findServer(c *app.Ctx, name string) (M, error) {
	return c.Find(serverFinder(false), name)
}

// noDetails is set for find_server(details=False) callers
var noDetails bool

func findServerAll(c *app.Ctx, name string, all bool) (M, error) {
	return c.Find(serverFinder(all), name)
}

func findServerNoDetails(c *app.Ctx, name string, all bool) (M, error) {
	noDetails = true
	defer func() { noDetails = false }()
	return c.Find(serverFinder(all), name)
}

func serverAction(c *app.Ctx, id string, body M) error {
	_, err := c.Request(svc, "POST", "/servers/"+id+"/action", body, nil, nil)
	return err
}

func serverSimpleAction(c *app.Ctx, action string, arg any) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	return nil, serverAction(c, app.Str(s["id"]), M{action: arg})
}

func serverMultiAction(c *app.Ctx, action string, allProjects bool) (any, error) {
	for _, n := range c.Args.List("server") {
		find := findServerAll
		if allProjects {
			find = findServerNoDetails
		}
		s, err := find(c, n, allProjects && c.Args.Bool("all_projects"))
		if err != nil {
			return nil, err
		}
		if err := serverAction(c, app.Str(s["id"]), M{action: nil}); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// networkEnabled mimics client_manager.is_network_endpoint_enabled().
func networkEnabled(c *app.Ctx) bool {
	_, err := c.S().Endpoint("network")
	return err == nil
}

var (
	fNetwork = app.Finder{Svc: "network", Path: "/networks", Key: "network", ListKey: "networks", Resource: "Network", NameFilter: "name"}
	fPort    = app.Finder{Svc: "network", Path: "/ports", Key: "port", ListKey: "ports", Resource: "Port", NameFilter: "name"}
	fSecGrp  = app.Finder{Svc: "network", Path: "/security-groups", Key: "security_group", ListKey: "security_groups", Resource: "SecurityGroup", NameFilter: "name"}
	fImage   = app.Finder{Svc: "image", Path: "/images", ListKey: "images", Resource: "Image", NameFilter: "name"}
	fVolume  = app.Finder{Svc: "volume", Path: "/volumes", ListPath: "/volumes/detail", Key: "volume", ListKey: "volumes", Resource: "Volume", NameFilter: "name"}
	fSnap    = app.Finder{Svc: "volume", Path: "/snapshots", ListPath: "/snapshots/detail", Key: "snapshot", ListKey: "snapshots", Resource: "Snapshot", NameFilter: "name"}
)

func findImageID(c *app.Ctx, name string) (string, error) {
	return c.FindID(fImage, name)
}

// waitForStatus mimics osc_lib utils.wait_for_status.
func waitForStatus(c *app.Ctx, id string, success []string) bool {
	for {
		s, err := c.GetKey(svc, "/servers/"+id, "server", nil)
		if err != nil {
			return false
		}
		st := strings.ToLower(app.Str(s["status"]))
		if p := app.Str(s["progress"]); p != "" && p != "0" {
			fmt.Fprintf(c.Out, "\rProgress: %s", p)
		}
		for _, x := range success {
			if st == x {
				return true
			}
		}
		if st == "error" {
			return false
		}
		time.Sleep(5 * time.Second)
	}
}

// ---------------- server detail ----------------

var serverColumnMap = map[string]string{"access_ipv4": "accessIPv4", "access_ipv6": "accessIPv6", "admin_password": "adminPass", "attached_volumes": "volumes_attached",
	"availability_zone": "OS-EXT-AZ:availability_zone", "compute_host": "OS-EXT-SRV-ATTR:host", "created_at": "created", "disk_config": "OS-DCF:diskConfig",
	"has_config_drive": "config_drive", "host_id": "hostId", "fault": "fault", "hostname": "OS-EXT-SRV-ATTR:hostname", "hypervisor_hostname": "OS-EXT-SRV-ATTR:hypervisor_hostname",
	"instance_name": "OS-EXT-SRV-ATTR:instance_name", "is_locked": "locked", "kernel_id": "OS-EXT-SRV-ATTR:kernel_id", "launch_index": "OS-EXT-SRV-ATTR:launch_index",
	"launched_at": "OS-SRV-USG:launched_at", "power_state": "OS-EXT-STS:power_state", "project_id": "tenant_id", "ramdisk_id": "OS-EXT-SRV-ATTR:ramdisk_id",
	"reservation_id": "OS-EXT-SRV-ATTR:reservation_id", "root_device_name": "OS-EXT-SRV-ATTR:root_device_name", "task_state": "OS-EXT-STS:task_state",
	"terminated_at": "OS-SRV-USG:terminated_at", "updated_at": "updated", "user_data": "OS-EXT-SRV-ATTR:user_data", "vm_state": "OS-EXT-STS:vm_state"}

var powerStates = []string{"NOSTATE", "Running", "", "Paused", "Shutdown", "", "Crashed", "Suspended"}

func powerStateColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		n, err := strconv.Atoi(app.Str(v))
		if err != nil || n < 0 || n >= len(powerStates) {
			return "N/A"
		}
		return powerStates[n]
	}}
}

func addrMap(v any) M {
	out := M{}
	for k, l := range app.ToMapAny(v) {
		var addrs []any
		for _, i := range app.ToMaps(l) {
			if a, ok := i["addr"]; ok {
				addrs = append(addrs, a)
			}
		}
		if addrs == nil {
			addrs = []any{}
		}
		out[k] = addrs
	}
	return out
}

func addressesColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if v == nil {
			return "N/A"
		}
		if _, ok := v.(M); !ok {
			return "N/A"
		}
		return output.FormatDictOfList(addrMap(v), "; ")
	}, M: func(v any) any { return addrMap(v) }}
}

func hostColumn(v any) any {
	return output.FuncColumn{V: v, H: func(v any) string {
		if v == nil {
			return ""
		}
		return app.Str(v)
	}}
}

// sdkServer converts a server API object to an SDK dict (with nested flavor/image).
func sdkServer(o M) M {
	d := app.SDK("compute.Server", o)
	if f, ok := d["flavor"].(M); ok {
		fd := app.SDK("compute.Flavor", f)
		if fd["id"] == nil {
			for _, k := range []string{"id", "name", "original_name"} {
				if app.Truthy(f[k]) {
					fd["id"] = f[k]
					break
				}
			}
		}
		d["flavor"] = fd
	}
	if im, ok := d["image"].(M); ok {
		d["image"] = app.SDK("compute.Image", im)
	} else if d["image"] == "" {
		d["image"] = app.SDK("compute.Image", M{})
	}
	var vols []any
	for _, v := range app.ToMaps(d["attached_volumes"]) {
		vols = append(vols, app.SDK("compute.VolumeAttachment", v))
	}
	if d["attached_volumes"] != nil {
		if vols == nil {
			vols = []any{}
		}
		d["attached_volumes"] = vols
	}
	return d
}

// prepServerDetail mimics _prep_server_detail.
func prepServerDetail(c *app.Ctx, server M, refresh bool) (map[string]any, error) {
	info := M{}
	for k, v := range server {
		info[k] = v
	}
	if refresh {
		o, err := c.GetKey(svc, "/servers/"+app.Str(info["id"]), "server", nil)
		if err != nil {
			return nil, err
		}
		for k, v := range sdkServer(o) {
			if _, ok := info[k]; !ok || app.Truthy(v) {
				info[k] = v
			}
		}
	}
	cm := map[string]string{}
	for k, v := range serverColumnMap {
		cm[k] = v
	}
	if c.SupportsMV(svc, "2.96") {
		cm["pinned_availability_zone"] = "pinned_availability_zone"
	}
	if c.SupportsMV(svc, "2.100") {
		cm["scheduler_hints"] = "scheduler_hints"
	}
	ignored := map[string]bool{"interface_ip": true, "location": true, "private_v4": true, "private_v6": true, "public_v4": true, "public_v6": true, "block_device_mapping": true,
		"flavor_id": true, "host": true, "image_id": true, "max_count": true, "min_count": true, "networks": true, "personality": true, "volumes": true, "links": true}
	optional := map[string]bool{"admin_password": true, "fault": true, "security_groups": true}
	data := map[string]any{}
	for k, v := range info {
		if ignored[k] || (optional[k] && v == nil) {
			continue
		}
		if a, ok := cm[k]; ok {
			data[a] = v
		} else {
			data[k] = v
		}
	}
	if !c.SupportsMV(svc, "2.100") {
		delete(data, "scheduler_hints")
	}
	if !c.SupportsMV(svc, "2.96") {
		delete(data, "pinned_availability_zone")
	}
	imageInfo := app.ToMapAny(data["image"])
	anyVal := false
	for _, v := range imageInfo {
		if app.Truthy(v) {
			anyVal = true
		}
	}
	if anyVal {
		id := app.Str(imageInfo["id"])
		if im, err := c.Get("image", "/images/"+id, nil); err == nil {
			data["image"] = fmt.Sprintf("%s (%s)", app.Str(im["name"]), id)
		} else {
			data["image"] = id
		}
	} else {
		data["image"] = imageStringForBFV
	}
	fl := app.ToMapAny(data["flavor"])
	if fl["original_name"] == nil {
		fid := app.Str(fl["id"])
		if f, err := findFlavor(c, fid, false); err == nil {
			data["flavor"] = fmt.Sprintf("%s (%s)", app.Str(f["name"]), fid)
		} else {
			data["flavor"] = fid
		}
	} else {
		data["flavor"] = app.FDict(fl)
	}
	if v, ok := data["volumes_attached"]; ok {
		var l []any
		for _, vol := range app.ToMaps(v) {
			m := M{}
			var keys []string
			for _, k := range output.KeysInOrder(vol) {
				if x := vol[k]; x != nil && k != "location" {
					m[k] = x
					keys = append(keys, k)
				}
			}
			output.RegisterOrder(m, keys)
			l = append(l, m)
		}
		data["volumes_attached"] = app.FListDict(l)
	}
	if v, ok := data["security_groups"]; ok {
		data["security_groups"] = app.FListDict(v)
	}
	if v, ok := data["tags"]; ok {
		if v == nil {
			v = []any{}
		}
		data["tags"] = app.FList(v)
	}
	if v, ok := data["networks"]; ok {
		data["addresses"] = app.FDictList(v)
		delete(data, "networks")
	} else {
		var a any = M{}
		if v, ok := data["addresses"]; ok {
			a = v
		}
		data["addresses"] = addressesColumn(a)
	}
	data["properties"] = app.FDict(data["metadata"])
	delete(data, "metadata")
	if v, ok := data["tenant_id"]; ok {
		data["project_id"] = v
		delete(data, "tenant_id")
	}
	if v, ok := data["OS-EXT-STS:power_state"]; ok {
		data["OS-EXT-STS:power_state"] = powerStateColumn(v)
	}
	if c.SupportsMV(svc, "2.100") {
		if v, ok := data["scheduler_hints"]; ok {
			data["scheduler_hints"] = app.FDictList(v)
		}
	}
	return data, nil
}

// ---------------- create ----------------

func readUserData(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", app.Errorf("Can't open '%s': %s", path, err)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func serverCreate(c *app.Ctx) (any, error) {
	a := c.Args
	var image M
	if a.Truthy("image") {
		var err error
		if image, err = c.Find(fImage, a.Str("image")); err != nil {
			return nil, err
		}
	}
	if image == nil && a.Truthy("image_properties") {
		images, err := c.List("image", "/images", "images", nil)
		if err != nil {
			return nil, err
		}
		want := a.Dict("image_properties")
		var matched []M
		for _, img := range images {
			ok := true
			for k, v := range want {
				iv, has := img[k]
				if !has {
					if p, ok2 := img["properties"].(M); ok2 {
						iv, has = p[k]
					}
				}
				if !has || app.Str(iv) != app.Str(v) {
					ok = false
				}
			}
			if ok {
				matched = append(matched, img)
			}
		}
		if len(matched) > 1 {
			var ids []string
			for _, m := range matched {
				ids = append(ids, app.Str(m["id"]))
			}
			c.Warn("Multiple matching images: %s\nUsing image: %s", output.PyRepr(ids), ids[0])
		}
		if len(matched) == 0 {
			return nil, app.Errorf("No images match the property expected by --image-property")
		}
		image = matched[0]
	}
	var volume, snapshot string
	if a.Truthy("volume") {
		if a.Truthy("boot_from_volume") {
			return nil, app.Errorf("--volume is not allowed with --boot-from-volume")
		}
		v, err := c.FindID(fVolume, a.Str("volume"))
		if err != nil {
			return nil, err
		}
		volume = v
	}
	if a.Truthy("snapshot") {
		if a.Truthy("boot_from_volume") {
			return nil, app.Errorf("--snapshot is not allowed with --boot-from-volume")
		}
		v, err := c.FindID(fSnap, a.Str("snapshot"))
		if err != nil {
			return nil, err
		}
		snapshot = v
	}
	flavor, err := findFlavor(c, a.Str("flavor"), false)
	if err != nil {
		return nil, err
	}
	files := M{}
	if len(a.List("file")) > 0 && c.SupportsMV(svc, "2.57") {
		return nil, app.Errorf("Personality files are deprecated and are not supported for --os-compute-api-version greater than 2.56; use user data instead")
	}
	var personality []any
	for _, f := range a.List("file") {
		dst, src, _ := strings.Cut(f, "=")
		b, err := os.ReadFile(src)
		if err != nil {
			return nil, app.Errorf("Can't open '%s': %s", src, err)
		}
		files[dst] = true
		personality = append(personality, M{"path": dst, "contents": base64.StdEncoding.EncodeToString(b)})
	}
	mn, mx := a.Int("min"), a.Int("max")
	if mn > mx {
		return nil, app.Errorf("min instances should be <= max instances")
	}
	if mn < 1 {
		return nil, app.Errorf("min instances should be > 0")
	}
	if mx < 1 {
		return nil, app.Errorf("max instances should be > 0")
	}
	userData := ""
	if a.Truthy("user_data") {
		if userData, err = readUserData(a.Str("user_data")); err != nil {
			return nil, err
		}
	}
	if a.Truthy("description") && !c.SupportsMV(svc, "2.19") {
		return nil, app.Errorf("--os-compute-api-version 2.19 or greater is required to support the --description option")
	}
	bdm := []any{}
	switch {
	case a.Truthy("boot_from_volume"):
		if image == nil {
			return nil, app.Errorf("An image (--image or --image-property) is required to support --boot-from-volume option")
		}
		bdm = []any{M{"uuid": image["id"], "boot_index": 0, "source_type": "image", "destination_type": "volume", "volume_size": a.Int("boot_from_volume")}}
		image = nil
	case image != nil:
		bdm = []any{M{"uuid": image["id"], "boot_index": 0, "source_type": "image", "destination_type": "local", "delete_on_termination": true}}
	case volume != "":
		bdm = []any{M{"uuid": volume, "boot_index": 0, "source_type": "volume", "destination_type": "volume"}}
	case snapshot != "":
		bdm = []any{M{"uuid": snapshot, "boot_index": 0, "source_type": "snapshot", "destination_type": "volume", "delete_on_termination": false}}
	}
	if a.Truthy("swap") {
		bdm = append(bdm, M{"boot_index": -1, "source_type": "blank", "destination_type": "local", "guest_format": "swap", "volume_size": a.Int("swap"), "delete_on_termination": true})
	}
	for _, m := range a.DictList("ephemerals") {
		d := M{"boot_index": -1, "source_type": "blank", "destination_type": "local", "delete_on_termination": true, "volume_size": m["size"]}
		if f, ok := m["format"]; ok {
			d["guest_format"] = f
		}
		bdm = append(bdm, d)
	}
	for _, m := range a.DictList("block_device_mapping") {
		switch m["source_type"] {
		case "volume":
			id, err := c.FindID(fVolume, app.Str(m["uuid"]))
			if err != nil {
				return nil, err
			}
			m["uuid"] = id
		case "snapshot":
			id, err := c.FindID(fSnap, app.Str(m["uuid"]))
			if err != nil {
				return nil, err
			}
			m["uuid"] = id
		case "image":
			id, err := findImageID(c, app.Str(m["uuid"]))
			if err != nil {
				return nil, err
			}
			m["uuid"] = id
		}
		bdm = append(bdm, m)
	}
	for _, m := range a.DictList("block_devices") {
		if bi, ok := m["boot_index"]; ok {
			n, err := strconv.Atoi(app.Str(bi))
			if err != nil {
				return nil, app.Errorf("The boot_index key of --block-device should be an integer")
			}
			m["boot_index"] = n
		}
		if _, ok := m["tag"]; ok && !c.SupportsMV(svc, "2.42") {
			return nil, app.Errorf("--os-compute-api-version 2.42 or greater is required to support the tag key of --block-device")
		}
		if _, ok := m["volume_type"]; ok && !c.SupportsMV(svc, "2.67") {
			return nil, app.Errorf("--os-compute-api-version 2.67 or greater is required to support the volume_type key of --block-device")
		}
		if st, ok := m["source_type"]; ok {
			switch st {
			case "volume", "image", "snapshot", "blank":
			default:
				return nil, app.Errorf("The source_type key of --block-device should be one of: volume, image, snapshot, blank")
			}
		} else {
			m["source_type"] = "blank"
		}
		if dt, ok := m["destination_type"]; ok {
			if dt != "local" && dt != "volume" {
				return nil, app.Errorf("The destination_type key of --block-device should be one of: local, volume")
			}
		} else if m["source_type"] == "blank" {
			m["destination_type"] = "local"
		} else {
			m["destination_type"] = "volume"
		}
		if dot, ok := m["delete_on_termination"]; ok {
			switch strings.ToLower(app.Str(dot)) {
			case "1", "t", "true", "on", "y", "yes":
				m["delete_on_termination"] = true
			case "0", "f", "false", "off", "n", "no":
				m["delete_on_termination"] = false
			default:
				return nil, app.Errorf("The delete_on_termination key of --block-device should be a boolean-like value")
			}
		} else if m["destination_type"] == "local" {
			m["delete_on_termination"] = true
		}
		bdm = append(bdm, m)
	}
	hasBoot := false
	for _, b := range bdm {
		if bi := app.ToMapAny(b)["boot_index"]; bi == 0 || app.Str(bi) == "0" {
			hasBoot = true
		}
	}
	if !hasBoot {
		return nil, app.Errorf("An image (--image, --image-property) or bootable volume (--volume, --snapshot, --block-device) is required")
	}
	nics := app.Slice(a.Raw("nics"))
	var networks any = []any{}
	hasSpecial := false
	for _, n := range nics {
		if n == "auto" || n == "none" {
			hasSpecial = true
		}
	}
	if hasSpecial {
		if len(nics) > 1 {
			return nil, app.Errorf("Specifying a --nic of auto or none cannot be used with any other --nic, --network or --port value.")
		}
		if !c.SupportsMV(svc, "2.37") {
			return nil, app.Errorf("--os-compute-api-version 2.37 or greater is required to support explicit auto-allocation of a network or to disable network allocation")
		}
		networks = nics[0]
	} else {
		netEnabled := networkEnabled(c)
		var nets []any
		for _, n := range nics {
			nic := app.ToMapAny(n)
			if _, ok := nic["tag"]; ok && !c.SupportsMV(svc, "2.43") {
				return nil, app.Errorf("--os-compute-api-version 2.43 or greater is required to support the --nic tag field")
			}
			if netEnabled {
				if app.Truthy(nic["net-id"]) {
					id, err := c.FindID(fNetwork, app.Str(nic["net-id"]))
					if err != nil {
						return nil, err
					}
					nic["net-id"] = id
				}
				if app.Truthy(nic["port-id"]) {
					id, err := c.FindID(fPort, app.Str(nic["port-id"]))
					if err != nil {
						return nil, err
					}
					nic["port-id"] = id
				}
			} else if app.Truthy(nic["port-id"]) {
				return nil, app.Errorf("Can't create server with port specified since network endpoint not enabled")
			}
			net := M{}
			if app.Truthy(nic["net-id"]) {
				net["uuid"] = nic["net-id"]
			}
			if app.Truthy(nic["port-id"]) {
				net["port"] = nic["port-id"]
			}
			if app.Truthy(nic["v4-fixed-ip"]) {
				net["fixed_ip"] = nic["v4-fixed-ip"]
			} else if app.Truthy(nic["v6-fixed-ip"]) {
				net["fixed_ip"] = nic["v6-fixed-ip"]
			}
			if app.Truthy(nic["tag"]) {
				net["tag"] = nic["tag"]
			}
			nets = append(nets, net)
		}
		if nets != nil {
			networks = nets
		}
	}
	if len(nics) == 0 && c.SupportsMV(svc, "2.37") {
		networks = "auto"
	}
	var secGroups []any
	if a.IsSet("security_groups") {
		secGroups = []any{}
		for _, sg := range a.List("security_groups") {
			id, err := c.FindID(fSecGrp, sg)
			if err != nil {
				return nil, err
			}
			secGroups = append(secGroups, M{"name": id})
		}
	}
	hints := M{}
	for k, v := range a.Dict("hints") {
		l := app.Slice(v)
		if len(l) == 1 {
			hints[k] = l[0]
		} else {
			hints[k] = l
		}
	}
	if a.Truthy("server_group") {
		sg, err := c.Find(fServerGroup, a.Str("server_group"))
		if err != nil {
			return nil, err
		}
		hints["group"] = sg["id"]
	}
	var configDrive any
	switch v := a.Raw("config_drive").(type) {
	case bool:
		if v {
			configDrive = true
		}
	default:
		s := strings.ToLower(app.Str(v))
		switch s {
		case "true", "1":
			configDrive = true
		case "false", "0", "", "none":
		default:
			configDrive = app.Str(v)
		}
	}
	imageRef := ""
	if image != nil {
		imageRef = app.Str(image["id"])
	}
	body := M{"name": a.Str("server_name"), "imageRef": imageRef, "flavorRef": flavor["id"], "min_count": mn, "max_count": mx}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("availability_zone") {
		body["availability_zone"] = a.Str("availability_zone")
	}
	if a.Truthy("password") {
		body["adminPass"] = a.Str("password")
	}
	if p := a.Dict("properties"); len(p) > 0 {
		body["metadata"] = p
	}
	if a.Truthy("key_name") {
		body["key_name"] = a.Str("key_name")
	}
	if userData != "" {
		body["user_data"] = userData
	}
	if len(personality) > 0 {
		body["personality"] = personality
	}
	if secGroups != nil {
		body["security_groups"] = secGroups
	}
	if len(bdm) > 0 {
		body["block_device_mapping_v2"] = bdm
	}
	body["networks"] = networks
	if configDrive != nil {
		body["config_drive"] = configDrive
	}
	if tags := a.List("tags"); len(tags) > 0 {
		if !c.SupportsMV(svc, "2.52") {
			return nil, app.Errorf("--os-compute-api-version 2.52 or greater is required to support the --tag option")
		}
		body["tags"] = app.Slice(a.Raw("tags"))
	}
	for _, x := range []struct{ dest, key, mv string }{{"host", "host", "2.74"}, {"hypervisor_hostname", "hypervisor_hostname", "2.74"}, {"hostname", "hostname", "2.90"}} {
		if a.Truthy(x.dest) {
			if !c.SupportsMV(svc, x.mv) {
				return nil, app.Errorf("--os-compute-api-version %s or greater is required to support the --%s option", x.mv, strings.ReplaceAll(x.dest, "_", "-"))
			}
			body[x.key] = a.Str(x.dest)
		}
	}
	if certs := a.List("trusted_image_certs"); len(certs) > 0 {
		if image == nil || a.Truthy("boot_from_volume") {
			return nil, app.Errorf("--trusted-image-cert option is only supported for servers booted directly from images")
		}
		if !c.SupportsMV(svc, "2.63") {
			return nil, app.Errorf("--os-compute-api-version 2.63 or greater is required to support the --trusted-image-cert option")
		}
		body["trusted_image_certificates"] = app.Slice(a.Raw("trusted_image_certs"))
	}
	req := M{"server": body}
	if len(hints) > 0 {
		req["OS-SCH-HNT:scheduler_hints"] = hints
	}
	o, err := c.PostKey(svc, "/servers", "server", req)
	if err != nil {
		return nil, err
	}
	if a.Bool("wait") {
		if !waitForStatus(c, app.Str(o["id"]), []string{"active"}) {
			return nil, app.Errorf("Error creating server: %s", a.Str("server_name"))
		}
	}
	data, err := prepServerDetail(c, sdkServer(o), true)
	if err != nil {
		return nil, err
	}
	return app.ShowMap(data), nil
}

func serverDumpCreate(c *app.Ctx) (any, error) {
	for _, n := range c.Args.List("server") {
		s, err := findServer(c, n)
		if err != nil {
			return nil, err
		}
		if err := serverAction(c, app.Str(s["id"]), M{"trigger_crash_dump": nil}); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func serverDelete(c *app.Ctx) (any, error) {
	a := c.Args
	var deleted []string
	items := a.List("server")
	for _, n := range items {
		s, err := findServerAll(c, n, a.Bool("all_projects"))
		if err == nil {
			if a.Bool("force") {
				err = serverAction(c, app.Str(s["id"]), M{"forceDelete": nil})
			} else {
				err = c.Delete(svc, "/servers/"+app.Str(s["id"]))
			}
		}
		if err != nil {
			c.Error("Failed to delete server with name or ID '%s': %s", n, err)
			continue
		}
		deleted = append(deleted, app.Str(s["id"]))
	}
	if a.Bool("wait") {
		for _, id := range deleted {
			for {
				_, err := c.GetKey(svc, "/servers/"+id, "server", nil)
				if cloud.IsNotFound(err) {
					break
				}
				time.Sleep(2 * time.Second)
			}
		}
	}
	if f := len(items) - len(deleted); f > 0 {
		return nil, app.Errorf("%d of %d servers failed to delete.", f, len(items))
	}
	return nil, nil
}

// ---------------- list ----------------

func serverList(c *app.Ctx) (any, error) {
	a := c.Args
	allProjects := a.Bool("all_projects")
	q := url.Values{}
	if a.Truthy("project") {
		id, err := findProjectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("project_id", id)
		allProjects = true
	}
	if a.Truthy("user") {
		id, err := findUserID(c, a.Str("user"), a.Str("user_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("user_id", id)
	}
	flavorID := ""
	if a.Truthy("flavor") {
		f, err := findFlavor(c, a.Str("flavor"), false)
		if err != nil {
			return nil, err
		}
		flavorID = app.Str(f["id"])
		q.Set("flavor", flavorID)
	}
	imageID := ""
	if a.Truthy("image") {
		id, err := findImageID(c, a.Str("image"))
		if err != nil {
			return nil, err
		}
		imageID = id
		q.Set("image", id)
	}
	for dest, key := range map[string]string{"reservation_id": "reservation_id", "ip": "ip", "ip6": "ip6", "name": "name", "status": "status", "host": "host", "changes_before": "changes-before", "changes_since": "changes-since"} {
		if a.IsSet(dest) {
			q.Set(key, a.Str(dest))
		}
	}
	if allProjects {
		q.Set("all_tenants", "True")
	}
	q.Set("deleted", app.PyBool(a.Bool("deleted")))
	if a.IsSet("instance_name") {
		q.Set("instance_name", a.Str("instance_name"))
	}
	if a.Truthy("availability_zone") {
		q.Set("availability_zone", a.Str("availability_zone"))
	}
	if a.Truthy("key_name") {
		q.Set("key_name", a.Str("key_name"))
	}
	if a.IsSet("has_config_drive") {
		q.Set("config_drive", app.PyBool(a.Bool("has_config_drive")))
	}
	if a.IsSet("progress") {
		q.Set("progress", a.Str("progress"))
	}
	if a.Truthy("vm_state") {
		q.Set("vm_state", a.Str("vm_state"))
	}
	if a.Truthy("task_state") {
		q.Set("task_state", a.Str("task_state"))
	}
	if a.Truthy("power_state") {
		ps := map[string]int{"pending": 0, "running": 1, "paused": 3, "shutdown": 4, "crashed": 6, "suspended": 7}[a.Str("power_state")]
		q.Set("power_state", strconv.Itoa(ps))
	}
	for _, t := range []struct{ dest, key, opt string }{{"tags", "tags", "--tag"}, {"not_tags", "not-tags", "--not-tag"}} {
		if l := a.List(t.dest); len(l) > 0 {
			if !c.SupportsMV(svc, "2.26") {
				return nil, app.Errorf("--os-compute-api-version 2.26 or greater is required to support the %s option", t.opt)
			}
			q.Set(t.key, strings.Join(l, ","))
		}
	}
	if a.Bool("locked") {
		if !c.SupportsMV(svc, "2.73") {
			return nil, app.Errorf("--os-compute-api-version 2.73 or greater is required to support the --locked option")
		}
		q.Set("locked", "True")
	} else if a.Bool("unlocked") {
		if !c.SupportsMV(svc, "2.73") {
			return nil, app.Errorf("--os-compute-api-version 2.73 or greater is required to support the --unlocked option")
		}
		q.Set("locked", "False")
	}
	paginated := true
	if a.IsSet("limit") {
		q.Set("limit", a.Str("limit"))
		paginated = false
	}
	if a.Truthy("changes_before") {
		if !c.SupportsMV(svc, "2.66") {
			return nil, app.Errorf("--os-compute-api-version 2.66 or later is required")
		}
		if _, err := parseISO(a.Str("changes_before")); err != nil {
			return nil, app.Errorf("Invalid changes-before value: %s", a.Str("changes_before"))
		}
	}
	if a.Truthy("changes_since") {
		if _, err := parseISO(a.Str("changes_since")); err != nil {
			return nil, app.Errorf("Invalid changes-since value: %s", a.Str("changes_since"))
		}
	}
	type col struct{ h, k string }
	var cols []col
	add := func(h, k string) { cols = append(cols, col{h, k}) }
	add("ID", "id")
	add("Name", "name")
	add("Status", "status")
	long := a.Bool("long")
	if long {
		add("Task State", "task_state")
		add("Power State", "power_state")
	}
	add("Networks", "addresses")
	if long {
		add("Image Name", "image_name")
		add("Image ID", "image_id")
	} else if a.Bool("no_name_lookup") {
		add("Image", "image_id")
	} else {
		add("Image", "image_name")
	}
	mv247 := c.SupportsMV(svc, "2.47")
	switch {
	case mv247:
		add("Flavor", "flavor_name")
	case long:
		add("Flavor Name", "flavor_name")
		add("Flavor ID", "flavor_id")
	case a.Bool("no_name_lookup"):
		add("Flavor", "flavor_id")
	default:
		add("Flavor", "flavor_name")
	}
	if long {
		add("Availability Zone", "availability_zone")
		add("Host", "hypervisor_hostname")
		add("Properties", "metadata")
		if c.SupportsMV(svc, "2.96") {
			add("Pinned Availability Zone", "pinned_availability_zone")
		}
		if c.SupportsMV(svc, "2.100") {
			add("Scheduler Hints", "scheduler_hints")
		}
	}
	if allProjects {
		add("Project ID", "project_id")
	}
	if colsReq := a.List("columns"); len(colsReq) > 0 {
		for _, cc := range colsReq {
			switch cc {
			case "Project ID", "project_id":
				add("Project ID", "project_id")
			case "User ID", "user_id":
				add("User ID", "user_id")
			case "Created At", "created_at":
				add("Created At", "created_at")
			case "Security Groups", "security_groups":
				add("Security Groups", "security_groups_name")
			case "Task State", "task_state":
				add("Task State", "task_state")
			case "Power State", "power_state":
				add("Power State", "power_state")
			case "Image ID", "image_id":
				add("Image ID", "image_id")
			case "Flavor ID", "flavor_id":
				add("Flavor ID", "flavor_id")
			case "Availability Zone", "availability_zone":
				add("Availability Zone", "availability_zone")
			case "pinned_availability_zone", "Pinned Availability Zone":
				if c.SupportsMV(svc, "2.96") {
					add("Pinned Availability Zone", "pinned_availability_zone")
				}
			case "Host", "host":
				add("Host", "hypervisor_hostname")
			case "Properties", "properties":
				add("Properties", "metadata")
			case "scheduler_hints", "Scheduler Hints":
				if c.SupportsMV(svc, "2.100") {
					add("Scheduler Hints", "scheduler_hints")
				}
			}
		}
		// dict.fromkeys on headers and columns independently
		seenH := map[string]bool{}
		var dedup []col
		for _, x := range cols {
			if !seenH[x.h] {
				seenH[x.h] = true
				dedup = append(dedup, x)
			}
		}
		cols = dedup
	}
	if a.IsSet("marker") {
		if a.Bool("deleted") {
			q.Set("marker", a.Str("marker"))
		} else {
			s, err := findServer(c, a.Str("marker"))
			if err != nil {
				return nil, err
			}
			q.Set("marker", app.Str(s["id"]))
		}
	}
	var raw []M
	var err error
	if paginated {
		raw, err = c.List(svc, "/servers/detail", "servers", q)
	} else {
		raw, err = c.ListPage(svc, "/servers/detail", "servers", q)
	}
	if err != nil {
		return nil, err
	}
	data := make([]M, len(raw))
	for i, o := range raw {
		data[i] = sdkServer(o)
	}
	images := map[string]M{}
	flavors := map[string]M{}
	if len(data) > 0 && !a.Bool("no_name_lookup") {
		var ids []string
		seen := map[string]bool{}
		for _, s := range data {
			if id := app.Str(app.ToMapAny(s["image"])["id"]); id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		if a.Bool("name_lookup_one_by_one") || imageID != "" {
			for _, id := range ids {
				if im, err := c.Get("image", "/images/"+id, nil); err == nil {
					images[id] = im
				}
			}
		} else {
			if l, err := c.List("image", "/images", "images", url.Values{"id": {"in:" + strings.Join(ids, ",")}}); err == nil {
				for _, im := range l {
					images[app.Str(im["id"])] = im
				}
			}
		}
		if a.Bool("name_lookup_one_by_one") || flavorID != "" {
			seenF := map[string]bool{}
			for _, s := range data {
				id := app.Str(app.ToMapAny(s["flavor"])["id"])
				if id == "" || seenF[id] {
					continue
				}
				seenF[id] = true
				if f, err := findFlavor(c, id, false); err == nil {
					flavors[id] = f
				}
			}
		} else {
			if l, err := c.List(svc, "/flavors/detail", "flavors", url.Values{"is_public": {"None"}}); err == nil {
				for _, f := range l {
					flavors[app.Str(f["id"])] = f
				}
			}
		}
	}
	var rows []M
	mv269 := c.SupportsMV(svc, "2.69")
	for _, s := range data {
		if mv269 && app.Str(s["status"]) == "UNKNOWN" {
			continue
		}
		im := app.ToMapAny(s["image"])
		if im["id"] != nil {
			id := app.Str(im["id"])
			if x, ok := images[id]; ok {
				s["image_name"] = x["name"]
			} else {
				s["image_name"] = ""
			}
			s["image_id"] = im["id"]
		} else {
			s["image_name"] = imageStringForBFV
			s["image_id"] = imageStringForBFV
		}
		fl := app.ToMapAny(s["flavor"])
		if !mv247 {
			id := app.Str(fl["id"])
			if x, ok := flavors[id]; ok {
				s["flavor_name"] = x["name"]
			} else {
				s["flavor_name"] = ""
			}
			s["flavor_id"] = fl["id"]
		} else {
			s["flavor_name"] = fl["original_name"]
			if _, ok := s["flavor_id"]; !ok {
				s["flavor_id"] = nil
			}
		}
		if sg := s["security_groups"]; sg != nil {
			var names []any
			for _, x := range app.ToMaps(sg) {
				names = append(names, x["name"])
			}
			if names == nil {
				names = []any{}
			}
			s["security_groups_name"] = names
		} else {
			s["security_groups_name"] = []any{}
		}
		rows = append(rows, s)
	}
	if c.SupportsMV(svc, "2.16") && long {
		for _, s := range data {
			if s["host_status"] != nil {
				add("Host Status", "host_status")
				break
			}
		}
	}
	fmts := map[string]func(any) any{"power_state": powerStateColumn, "addresses": addressesColumn, "metadata": app.FDict, "security_groups_name": app.FList, "hypervisor_hostname": hostColumn, "scheduler_hints": app.FDictList}
	var acols []app.Col
	for _, x := range cols {
		k := x.k
		acols = append(acols, app.Col{Header: x.h, Get: func(o M) any {
			v, ok := o[k]
			if !ok {
				return ""
			}
			return v
		}, Fmt: fmts[k]})
	}
	if rows == nil {
		rows = []M{}
	}
	return app.MakeList(rows, acols), nil
}

func parseISO(s string) (time.Time, error) {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02", "2006-01-02T15:04:05.999999", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid")
}

// ---------------- other server commands ----------------

func serverLock(c *app.Ctx) (any, error) {
	var arg any
	if c.Args.Truthy("reason") {
		if !c.SupportsMV(svc, "2.73") {
			return nil, app.Errorf("--os-compute-api-version 2.73 or greater is required to use the --reason option")
		}
		arg = M{"locked_reason": c.Args.Str("reason")}
	}
	for _, n := range c.Args.List("server") {
		s, err := findServer(c, n)
		if err != nil {
			return nil, err
		}
		if err := serverAction(c, app.Str(s["id"]), M{"lock": arg}); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func serverMigrate(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	if a.Bool("live_migration") {
		body := M{}
		var bm any = a.Raw("block_migration")
		if !a.IsSet("block_migration") || !a.Seen("block_migration") {
			if !c.SupportsMV(svc, "2.25") {
				bm = false
			} else {
				bm = "auto"
			}
		}
		body["block_migration"] = bm
		if a.Truthy("host") && !c.SupportsMV(svc, "2.30") {
			return nil, app.Errorf("--os-compute-api-version 2.30 or greater is required when using --host")
		}
		body["host"] = a.Raw("host")
		if !c.SupportsMV(svc, "2.25") {
			do := a.Raw("disk_overcommit")
			if do == nil {
				do = false
			}
			body["disk_over_commit"] = do
		} else if a.IsSet("disk_overcommit") {
			c.Warn("The --disk-overcommit and --no-disk-overcommit options are only supported by --os-compute-api-version 2.24 or below; this will be an error in a future release")
		}
		var hdr map[string]string
		if c.SupportsMV(svc, "2.30") {
			hdr = cloud.MicroversionHeaders(svc, "2.30")
		} else if c.SupportsMV(svc, "2.25") {
			hdr = cloud.MicroversionHeaders(svc, "2.25")
		}
		if _, err := c.Request(svc, "POST", "/servers/"+id+"/action", M{"os-migrateLive": body}, nil, hdr); err != nil {
			return nil, err
		}
	} else {
		if a.Bool("block_migration") || a.Bool("disk_overcommit") {
			return nil, app.Errorf("--live-migration must be specified if --block-migration or --disk-overcommit is specified")
		}
		var arg any
		if a.Truthy("host") {
			if !c.SupportsMV(svc, "2.56") {
				return nil, app.Errorf("--os-compute-api-version 2.56 or greater is required to use --host without --live-migration.")
			}
			arg = M{"host": a.Str("host")}
		}
		if err := serverAction(c, id, M{"migrate": arg}); err != nil {
			return nil, err
		}
	}
	if a.Bool("wait") {
		if waitForStatus(c, id, []string{"active", "verify_resize"}) {
			fmt.Fprint(c.Out, "Complete, check success/failure by openstack server migration/event list/show\n")
		} else {
			return nil, app.Errorf("Error migrating server: %s", id)
		}
	}
	return nil, nil
}

func serverReboot(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	if err := serverAction(c, id, M{"reboot": M{"type": c.Args.Str("reboot_type")}}); err != nil {
		return nil, err
	}
	if c.Args.Bool("wait") {
		if waitForStatus(c, id, []string{"active"}) {
			fmt.Fprint(c.Out, "Complete\n")
		} else {
			return nil, app.Errorf("Error rebooting server: %s", id)
		}
	}
	return nil, nil
}

func serverRebuild(c *app.Ctx) (any, error) {
	a := c.Args
	so, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	s := sdkServer(so)
	id := app.Str(s["id"])
	sImage := app.ToMapAny(s["image"])
	var imageID string
	if a.Truthy("image") {
		if imageID, err = findImageID(c, a.Str("image")); err != nil {
			return nil, err
		}
	} else {
		if sImage["id"] == nil {
			return nil, app.Errorf("The --image option is required when rebuilding a volume-backed server")
		}
		im, err := c.Get("image", "/images/"+app.Str(sImage["id"]), nil)
		if err != nil {
			return nil, err
		}
		imageID = app.Str(im["id"])
	}
	body := M{"imageRef": imageID}
	if a.IsSet("name") {
		body["name"] = a.Str("name")
	}
	if a.IsSet("password") {
		body["adminPass"] = a.Str("password")
	}
	if a.IsSet("preserve_ephemeral") {
		body["preserve_ephemeral"] = a.Bool("preserve_ephemeral")
	}
	if p := a.Dict("properties"); len(p) > 0 {
		body["metadata"] = p
	}
	check := func(mv, opt string) error {
		if !c.SupportsMV(svc, mv) {
			return app.Errorf("--os-compute-api-version %s or greater is required to support the %s option", mv, opt)
		}
		return nil
	}
	if a.Truthy("description") {
		if err := check("2.19", "--description"); err != nil {
			return nil, err
		}
		body["description"] = a.Str("description")
	}
	if a.Truthy("key_name") {
		if err := check("2.54", "--key-name"); err != nil {
			return nil, err
		}
		body["key_name"] = a.Str("key_name")
	} else if a.Bool("no_key_name") {
		if err := check("2.54", "--no-key-name"); err != nil {
			return nil, err
		}
		body["key_name"] = nil
	}
	if a.Truthy("user_data") {
		if err := check("2.54", "--user-data"); err != nil {
			return nil, err
		}
		ud, err := readUserData(a.Str("user_data"))
		if err != nil {
			return nil, err
		}
		body["user_data"] = ud
	} else if a.Bool("no_user_data") {
		if err := check("2.54", "--no-user-data"); err != nil {
			return nil, err
		}
		body["user_data"] = nil
	}
	if certs := a.List("trusted_image_certs"); len(certs) > 0 {
		if err := check("2.63", "--trusted-certs"); err != nil {
			return nil, err
		}
		body["trusted_image_certificates"] = app.Slice(a.Raw("trusted_image_certs"))
	} else if a.Bool("no_trusted_image_certs") {
		if err := check("2.63", "--no-trusted-certs"); err != nil {
			return nil, err
		}
		body["trusted_image_certificates"] = nil
	}
	if a.Truthy("hostname") {
		if err := check("2.90", "--hostname"); err != nil {
			return nil, err
		}
		body["hostname"] = a.Str("hostname")
	}
	if a.Bool("reimage_boot_volume") {
		if err := check("2.93", "--reimage-boot-volume"); err != nil {
			return nil, err
		}
	} else if sImage["id"] == nil {
		if c.SupportsMV(svc, "2.93") {
			return nil, app.Errorf("--reimage-boot-volume is required to rebuild a volume-backed server")
		}
		c.Warn("Attempting to rebuild a volume-backed server using --os-compute-api-version 2.92 or earlier, which will only succeed if the image is identical to the one initially used. This will be an error in a future release.")
	}
	var success []string
	switch strings.ToLower(app.Str(s["status"])) {
	case "shutoff":
		success = []string{"shutoff"}
	case "error", "active":
		success = []string{"active"}
	default:
		return nil, app.Errorf("The server status is not ACTIVE, SHUTOFF or ERROR.")
	}
	r, err := c.Request(svc, "POST", "/servers/"+id+"/action", M{"rebuild": body}, nil, nil)
	if err != nil {
		return nil, err
	}
	m, _ := r.JSON()
	ns, _ := m["server"].(M)
	if ns == nil {
		ns = so
	}
	if a.Bool("wait") {
		if waitForStatus(c, id, success) {
			fmt.Fprint(c.Out, "Complete\n")
		} else {
			return nil, app.Errorf("Error rebuilding server: %s", id)
		}
	}
	data, err := prepServerDetail(c, sdkServer(ns), false)
	if err != nil {
		return nil, err
	}
	return app.ShowMap(data), nil
}

func serverEvacuate(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("host") && !c.SupportsMV(svc, "2.29") {
		return nil, app.Errorf("--os-compute-api-version 2.29 or later is required to specify a preferred host.")
	}
	if a.Bool("shared_storage") && c.SupportsMV(svc, "2.14") {
		return nil, app.Errorf("--os-compute-api-version 2.13 or earlier is required to specify shared-storage.")
	}
	body := M{}
	if a.Truthy("host") {
		body["host"] = a.Str("host")
	}
	if a.Truthy("password") {
		body["adminPass"] = a.Str("password")
	}
	if !c.SupportsMV(svc, "2.14") {
		body["onSharedStorage"] = a.Bool("shared_storage")
	}
	so, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(so["id"])
	if err := serverAction(c, id, M{"evacuate": body}); err != nil {
		return nil, err
	}
	if a.Bool("wait") {
		success := []string{"active"}
		if app.Str(so["status"]) == "SHUTOFF" {
			success = append(success, "shutoff")
		}
		if waitForStatus(c, id, success) {
			fmt.Fprint(c.Out, "Complete\n")
		} else {
			return nil, app.Errorf("Error evacuating server: %s", id)
		}
	}
	data, err := prepServerDetail(c, sdkServer(so), true)
	if err != nil {
		return nil, err
	}
	return app.ShowMap(data), nil
}

func serverAddFixedIP(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	if a.Truthy("tag") && !c.SupportsMV(svc, "2.49") {
		return nil, app.Errorf("--os-compute-api-version 2.49 or greater is required to support the --tag option")
	}
	netID := a.Str("network")
	if networkEnabled(c) {
		if netID, err = c.FindID(fNetwork, netID); err != nil {
			return nil, err
		}
	}
	body := M{"net_id": netID}
	if a.Truthy("fixed_ip_address") {
		body["fixed_ips"] = []any{M{"ip_address": a.Str("fixed_ip_address")}}
	}
	if a.Truthy("tag") {
		body["tag"] = a.Str("tag")
	}
	o, err := c.PostKey(svc, "/servers/"+app.Str(s["id"])+"/os-interface", "interfaceAttachment", M{"interfaceAttachment": body})
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.ServerInterface", o)
	kv := []any{"Port ID", d["port_id"], "Server ID", d["server_id"], "Network ID", d["net_id"], "MAC Address", d["mac_addr"], "Port State", d["port_state"], "Fixed IPs", app.FListDict(d["fixed_ips"])}
	if a.Truthy("tag") && c.SupportsMV(svc, "2.49") {
		kv = append(kv, "Tag", d["tag"])
	}
	return app.ShowPairs(kv...), nil
}

func serverAddInterface(c *app.Ctx, kind string) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	body := M{}
	if kind == "port" {
		id := a.Str("port")
		if networkEnabled(c) {
			if id, err = c.FindID(fPort, id); err != nil {
				return nil, err
			}
		}
		body["port_id"] = id
	} else {
		id := a.Str("network")
		if networkEnabled(c) {
			if id, err = c.FindID(fNetwork, id); err != nil {
				return nil, err
			}
		}
		body["net_id"] = id
	}
	if a.Truthy("tag") {
		if !c.SupportsMV(svc, "2.49") {
			return nil, app.Errorf("--os-compute-api-version 2.49 or greater is required to support the --tag option")
		}
		body["tag"] = a.Str("tag")
	}
	_, err = c.Post(svc, "/servers/"+app.Str(s["id"])+"/os-interface", M{"interfaceAttachment": body})
	return nil, err
}

func serverSecGroup(c *app.Ctx, add bool) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	groups := c.Args.List("security_groups")
	action, verb, past := "addSecurityGroup", "add", "added"
	if !add {
		action, verb, past = "removeSecurityGroup", "remove", "removed"
	}
	errs := 0
	for _, g := range groups {
		if err := serverAction(c, app.Str(s["id"]), M{action: M{"name": g}}); err != nil {
			errs++
			prep := "to"
			if !add {
				prep = "from"
			}
			c.Error("Failed to %s security group with name or ID '%s' %s server '%s': %s", verb, g, prep, app.Str(s["id"]), err)
		}
	}
	if errs > 0 {
		return nil, app.Errorf("%d of %d security groups were not %s.", errs, len(groups), past)
	}
	return nil, nil
}

func serverAddVolume(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	vid, err := c.FindID(fVolume, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	body := M{"volumeId": vid, "device": a.Raw("device")}
	if a.Truthy("tag") {
		if !c.SupportsMV(svc, "2.49") {
			return nil, app.Errorf("--os-compute-api-version 2.49 or greater is required to support the --tag option")
		}
		body["tag"] = a.Str("tag")
	}
	for _, x := range []struct {
		dest string
		val  bool
	}{{"enable_delete_on_termination", true}, {"disable_delete_on_termination", false}} {
		if a.Bool(x.dest) {
			if !c.SupportsMV(svc, "2.79") {
				return nil, app.Errorf("--os-compute-api-version 2.79 or greater is required to support the --%s option.", strings.ReplaceAll(x.dest, "_", "-"))
			}
			body["delete_on_termination"] = x.val
		}
	}
	o, err := c.PostKey(svc, "/servers/"+app.Str(s["id"])+"/os-volume_attachments", "volumeAttachment", M{"volumeAttachment": body})
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.VolumeAttachment", o)
	d["server_id"] = s["id"]
	kv := []any{"ID", d["id"], "Server ID", d["server_id"], "Volume ID", d["volume_id"], "Device", d["device"]}
	if c.SupportsMV(svc, "2.49") {
		kv = append(kv, "Tag", d["tag"])
	}
	if c.SupportsMV(svc, "2.79") {
		kv = append(kv, "Delete On Termination", d["delete_on_termination"])
	}
	return app.ShowPairs(kv...), nil
}

func serverRemoveFixedIP(c *app.Ctx) (any, error) {
	return serverSimpleAction(c, "removeFixedIp", M{"address": c.Args.Str("ip_address")})
}

var fFloatingIP = app.Finder{Svc: "network", Path: "/floatingips", Key: "floatingip", ListKey: "floatingips", Resource: "FloatingIP", NameKey: "floating_ip_address", NameFilter: "floating_ip_address"}

func serverAddFloatingIP(c *app.Ctx) (any, error) {
	a := c.Args
	if !networkEnabled(c) {
		return serverSimpleAction(c, "addFloatingIp", func() M {
			m := M{"address": a.Str("ip_address")}
			if a.Truthy("fixed_ip_address") {
				m["fixed_address"] = a.Str("fixed_ip_address")
			}
			return m
		}())
	}
	fip, err := c.Find(fFloatingIP, a.Str("ip_address"))
	if err != nil {
		return nil, err
	}
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	ports, err := c.List("network", "/ports", "ports", url.Values{"device_id": {app.Str(s["id"])}})
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, app.Errorf("No attached ports found to associate floating IP with")
	}
	path := "/floatingips/" + app.Str(fip["id"])
	if a.Truthy("fixed_ip_address") {
		fa := a.Str("fixed_ip_address")
		attrs := M{"fixed_ip_address": fa}
		for _, p := range ports {
			for _, ip := range app.ToMaps(p["fixed_ips"]) {
				if app.Str(ip["ip_address"]) == fa {
					attrs["port_id"] = p["id"]
				}
			}
			if attrs["port_id"] != nil {
				break
			}
		}
		if attrs["port_id"] == nil {
			return nil, app.Errorf("No port found for fixed IP address %s", fa)
		}
		_, err = c.Put("network", path, M{"floatingip": attrs})
		return nil, err
	}
	var lastErr error
	for _, p := range ports {
		_, err := c.Put("network", path, M{"floatingip": M{"port_id": p["id"]}})
		if err == nil {
			return nil, nil
		}
		if !cloud.IsNotFound(err) {
			return nil, err
		}
		c.Info("Skipped port %s because it is not attached to an external gateway", app.Str(p["id"]))
		lastErr = err
	}
	return nil, lastErr
}

func serverRemoveFloatingIP(c *app.Ctx) (any, error) {
	if !networkEnabled(c) {
		return serverSimpleAction(c, "removeFloatingIp", M{"address": c.Args.Str("ip_address")})
	}
	fip, err := c.Find(fFloatingIP, c.Args.Str("ip_address"))
	if err != nil {
		return nil, err
	}
	_, err = c.Put("network", "/floatingips/"+app.Str(fip["id"]), M{"floatingip": M{"port_id": nil}})
	return nil, err
}

func serverRemovePort(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	pid := c.Args.Str("port")
	if networkEnabled(c) {
		if pid, err = c.FindID(fPort, pid); err != nil {
			return nil, err
		}
	}
	return nil, c.Delete(svc, "/servers/"+app.Str(s["id"])+"/os-interface/"+pid)
}

func serverRemoveNetwork(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	nid := c.Args.Str("network")
	if networkEnabled(c) {
		if nid, err = c.FindID(fNetwork, nid); err != nil {
			return nil, err
		}
	}
	ifs, err := c.List(svc, "/servers/"+app.Str(s["id"])+"/os-interface", "interfaceAttachments", nil)
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if app.Str(i["net_id"]) == nid {
			if err := c.Delete(svc, "/servers/"+app.Str(s["id"])+"/os-interface/"+app.Str(i["port_id"])); err != nil && !cloud.IsNotFound(err) {
				return nil, err
			}
		}
	}
	return nil, nil
}

func serverRemoveVolume(c *app.Ctx) (any, error) {
	s, err := findServer(c, c.Args.Str("server"))
	if err != nil {
		return nil, err
	}
	vid, err := c.FindID(fVolume, c.Args.Str("volume"))
	if err != nil {
		return nil, err
	}
	return nil, c.Delete(svc, "/servers/"+app.Str(s["id"])+"/os-volume_attachments/"+vid)
}

func serverRescue(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("image") {
		id, err := findImageID(c, a.Str("image"))
		if err != nil {
			return nil, err
		}
		body["rescue_image_ref"] = id
	}
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	if a.Truthy("password") {
		body["adminPass"] = a.Str("password")
	}
	return nil, serverAction(c, app.Str(s["id"]), M{"rescue": body})
}

func serverResize(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	switch {
	case a.Truthy("flavor"):
		if !app.Truthy(s["image"]) {
			c.Warn("The root disk size in flavor will not be applied while booting from a persistent volume.")
		}
		f, err := findFlavor(c, a.Str("flavor"), false)
		if err != nil {
			return nil, err
		}
		if err := serverAction(c, id, M{"resize": M{"flavorRef": f["id"]}}); err != nil {
			return nil, err
		}
		if a.Bool("wait") {
			if !waitForStatus(c, id, []string{"active", "verify_resize"}) {
				return nil, app.Errorf("Error resizing server: %s", id)
			}
			fmt.Fprint(c.Out, "Complete\n")
		}
	case a.Bool("confirm"):
		c.Warn("The --confirm option has been deprecated. Please use the 'openstack server resize confirm' command instead.")
		return nil, serverAction(c, id, M{"confirmResize": nil})
	case a.Bool("revert"):
		c.Warn("The --revert option has been deprecated. Please use the 'openstack server resize revert' command instead.")
		return nil, serverAction(c, id, M{"revertResize": nil})
	}
	return nil, nil
}

func serverSet(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	if a.Truthy("description") && !c.SupportsMV(svc, "2.19") {
		return nil, app.Errorf("--os-compute-api-version 2.19 or greater is required to support the --description option")
	}
	if len(a.List("tags")) > 0 && !c.SupportsMV(svc, "2.26") {
		return nil, app.Errorf("--os-compute-api-version 2.26 or greater is required to support the --tag option")
	}
	if a.Truthy("hostname") && !c.SupportsMV(svc, "2.90") {
		return nil, app.Errorf("--os-compute-api-version 2.90 or greater is required to support the --hostname option")
	}
	upd := M{}
	for _, k := range []string{"name", "description", "hostname"} {
		if a.Truthy(k) {
			upd[k] = a.Str(k)
		}
	}
	if len(upd) > 0 {
		if _, err := c.Put(svc, "/servers/"+id, M{"server": upd}); err != nil {
			return nil, err
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		if _, err := c.Request(svc, "POST", "/servers/"+id+"/metadata", M{"metadata": p}, nil, app.NoMV()); err != nil {
			return nil, err
		}
	}
	if a.Truthy("state") {
		if !a.Bool("auto_approve") {
			for {
				ans, err := cloud.PromptPassword("Resetting the server state can make it much harder to recover a server from an error state. If the server is in error status due to a failed move operation then this is likely not the correct approach to fix the problem. Do you wish to continue? [y/n]: ")
				if err != nil {
					return nil, err
				}
				if ans == "y" || ans == "Y" || ans == "yes" {
					break
				}
				if ans == "n" || ans == "N" || ans == "no" {
					return nil, nil
				}
			}
		}
		if err := serverAction(c, id, M{"os-resetState": M{"state": a.Str("state")}}); err != nil {
			return nil, err
		}
	}
	switch {
	case a.Bool("root_password"):
		p1, _ := cloud.PromptPassword("New password: ")
		p2, _ := cloud.PromptPassword("Retype new password: ")
		if p1 != p2 {
			return nil, app.Errorf("Passwords do not match, password unchanged")
		}
		if err := serverAction(c, id, M{"changePassword": M{"adminPass": p1}}); err != nil {
			return nil, err
		}
	case a.Truthy("password"):
		if err := serverAction(c, id, M{"changePassword": M{"adminPass": a.Str("password")}}); err != nil {
			return nil, err
		}
	case a.Bool("no_password"):
		if err := c.Delete(svc, "/servers/"+id+"/os-server-password"); err != nil {
			return nil, err
		}
	}
	for _, t := range a.List("tags") {
		if _, err := c.Request(svc, "PUT", "/servers/"+id+"/tags/"+t, nil, nil, nil); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func serverShelve(c *app.Ctx) (any, error) {
	a := c.Args
	var ids []string
	for _, n := range a.List("servers") {
		s, err := findServer(c, n)
		if err != nil {
			return nil, err
		}
		st := strings.ToLower(app.Str(s["status"]))
		if st == "shelved" || st == "shelved_offloaded" {
			continue
		}
		ids = append(ids, app.Str(s["id"]))
		if err := serverAction(c, app.Str(s["id"]), M{"shelve": nil}); err != nil {
			return nil, err
		}
	}
	if !a.Bool("wait") && !a.Bool("offload") {
		return nil, nil
	}
	for _, id := range ids {
		if !waitForStatus(c, id, []string{"shelved", "shelved_offloaded"}) {
			return nil, app.Errorf("Error shelving server: %s", id)
		}
	}
	if !a.Bool("offload") {
		return nil, nil
	}
	for _, id := range ids {
		s, err := c.GetKey(svc, "/servers/"+id, "server", nil)
		if err != nil {
			return nil, err
		}
		if strings.ToLower(app.Str(s["status"])) == "shelved_offloaded" {
			continue
		}
		if err := serverAction(c, id, M{"shelveOffload": nil}); err != nil {
			return nil, err
		}
	}
	if !a.Bool("wait") {
		return nil, nil
	}
	for _, id := range ids {
		if !waitForStatus(c, id, []string{"shelved_offloaded"}) {
			return nil, app.Errorf("Error offloading shelved server: %s", id)
		}
	}
	return nil, nil
}

func serverShow(c *app.Ctx) (any, error) {
	a := c.Args
	so, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(so["id"])
	if a.Bool("diagnostics") {
		d, err := c.SDKFetch(svc, "/servers/"+id+"/diagnostics", "", "ServerDiagnostics", nil)
		if err != nil {
			return nil, err
		}
		return app.ShowMap(app.SDK("compute.ServerDiagnostics", d)), nil
	}
	var topology any
	if a.Bool("topology") {
		if !c.SupportsMV(svc, "2.78") {
			return nil, app.Errorf("--os-compute-api-version 2.78 or greater is required to support the --topology option")
		}
		t, err := c.Get(svc, "/servers/"+id+"/topology", nil)
		if err != nil {
			return nil, err
		}
		topology = t
	}
	data, err := prepServerDetail(c, sdkServer(so), false)
	if err != nil {
		return nil, err
	}
	if app.Truthy(topology) {
		data["topology"] = app.FDict(topology)
	}
	return app.ShowMap(data), nil
}

func getIPAddress(addresses M, addrType string, families []int) (string, error) {
	inFam := func(v any) bool {
		n, _ := strconv.Atoi(app.Str(v))
		for _, f := range families {
			if f == n {
				return true
			}
		}
		return false
	}
	if l, ok := addresses[addrType]; ok {
		for _, a := range app.ToMaps(l) {
			if inFam(a["version"]) {
				return app.Str(a["addr"]), nil
			}
		}
	}
	nt := addrType
	if addrType == "public" {
		nt = "floating"
	}
	if addrType == "private" {
		nt = "fixed"
	}
	for _, net := range output.SortedKeys(addresses) {
		for _, a := range app.ToMaps(addresses[net]) {
			if t, ok := a["OS-EXT-IPS:type"]; ok && app.Str(t) == nt && inFam(a["version"]) {
				return app.Str(a["addr"]), nil
			}
		}
	}
	return "", app.Errorf("ERROR: No %s IP version %s address found", addrType, output.PyRepr(func() []any {
		var l []any
		for _, f := range families {
			l = append(l, f)
		}
		return l
	}()))
}

func serverSSH(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	if a.Truthy("port") || a.Truthy("identity") || a.Truthy("option") || a.Truthy("login") || a.Bool("verbose") {
		c.Warn("The ssh options have been deprecated. The ssh equivalent options can be used instead as arguments after \"--\" on the command line.")
	}
	fam := []int{4, 6}
	if a.Bool("ipv4") {
		fam = []int{4}
	}
	if a.Bool("ipv6") {
		fam = []int{6}
	}
	args := a.List("ssh_args")
	if a.Truthy("port") {
		args = append(args, "-p", a.Str("port"))
	}
	if a.Truthy("identity") {
		args = append(args, "-i", a.Str("identity"))
	}
	if a.Truthy("option") {
		args = append(args, "-o", a.Str("option"))
	}
	if a.Truthy("login") {
		args = append(args, "-l", a.Str("login"))
	} else {
		has := false
		for _, x := range args {
			if x == "-l" {
				has = true
			}
		}
		if !has {
			u := app.ToMapAny(c.S().TokenBody["user"])
			args = append(args, "-l", app.Str(u["name"]))
		}
	}
	if a.Bool("verbose") {
		args = append(args, "-v")
	}
	ip, err := getIPAddress(app.ToMapAny(s["addresses"]), a.Str("address_type"), fam)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("sh", "-c", strings.Join(append([]string{"ssh", ip}, args...), " "))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Run()
	return nil, nil
}

func serverUnset(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	id := app.Str(s["id"])
	if props := a.List("properties"); len(props) > 0 || a.Bool("all_properties") {
		if len(props) == 0 {
			m, err := c.GetNoMV(svc, "/servers/"+id+"/metadata")
			if err != nil {
				return nil, err
			}
			props = output.SortedKeys(app.ToMapAny(m["metadata"]))
		}
		for _, k := range props {
			if _, err := c.Request(svc, "DELETE", "/servers/"+id+"/metadata/"+k, nil, nil, app.NoMV()); err != nil {
				return nil, err
			}
		}
	}
	if a.Bool("description") {
		if !c.SupportsMV(svc, "2.19") {
			return nil, app.Errorf("--os-compute-api-version 2.19 or greater is required to support the --description option")
		}
		if _, err := c.Put(svc, "/servers/"+id, M{"server": M{"description": ""}}); err != nil {
			return nil, err
		}
	}
	if len(a.List("tags")) > 0 || a.Bool("all_tags") {
		if !c.SupportsMV(svc, "2.26") {
			return nil, app.Errorf("--os-compute-api-version 2.26 or greater is required to support the --tag option")
		}
		for _, t := range a.List("tags") {
			if err := c.Delete(svc, "/servers/"+id+"/tags/"+t); err != nil {
				return nil, err
			}
		}
		if a.Bool("all_tags") {
			if err := c.Delete(svc, "/servers/"+id+"/tags"); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func serverUnshelve(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("availability_zone") {
		if !c.SupportsMV(svc, "2.77") {
			return nil, app.Errorf("--os-compute-api-version 2.77 or greater is required to support the --availability-zone option")
		}
		body["availability_zone"] = a.Str("availability_zone")
	}
	if a.Truthy("host") {
		if !c.SupportsMV(svc, "2.91") {
			return nil, app.Errorf("--os-compute-api-version 2.91 or greater is required to support the --host option")
		}
		body["host"] = a.Str("host")
	}
	if a.Bool("no_availability_zone") {
		if !c.SupportsMV(svc, "2.91") {
			return nil, app.Errorf("--os-compute-api-version 2.91 or greater is required to support the --no-availability-zone option")
		}
		body["availability_zone"] = nil
	}
	var arg any
	if len(body) > 0 {
		arg = body
	}
	for _, n := range a.List("server") {
		s, err := findServer(c, n)
		if err != nil {
			return nil, err
		}
		st := strings.ToLower(app.Str(s["status"]))
		if st != "shelved" && st != "shelved_offloaded" {
			continue
		}
		id := app.Str(s["id"])
		if err := serverAction(c, id, M{"unshelve": arg}); err != nil {
			return nil, err
		}
		if a.Bool("wait") && !waitForStatus(c, id, []string{"active", "shutoff"}) {
			return nil, app.Errorf("Error unshelving server: %s", id)
		}
	}
	return nil, nil
}
