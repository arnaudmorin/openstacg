package baremetal

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var waitFlag = cli.Bool("wait", "Wait for the operation to complete")

// provision describes a provision state verb: its API target and the state reached.
type provision struct {
	verb, target, done, help string
	flags                    []cli.Flag
	excl                     [][]string
}

var (
	configDriveFlag = cli.Str("config-drive", "Config drive: a URL, a gzipped base64 ISO, or a JSON object with meta_data, network_data, user_data and vendor_data (inline or as a file)")
	deployStepsFlag = cli.Str("deploy-steps", "Deploy steps (JSON, or a JSON/YAML file)")
	runbookFlag     = cli.Str("runbook", "Runbook to run instead of steps (UUID or name)")
	ramdiskFlag     = cli.Bool("disable-ramdisk", "Do not boot the ramdisk while running the steps")
)

var provisions = []provision{
	{verb: "deploy", target: "active", done: "active", help: "Deploy the node", flags: []cli.Flag{configDriveFlag, deployStepsFlag}},
	{verb: "rebuild", target: "rebuild", done: "active", help: "Rebuild the node", flags: []cli.Flag{configDriveFlag, deployStepsFlag}},
	{verb: "undeploy", target: "deleted", done: "available", help: "Undeploy the node"},
	{verb: "manage", target: "manage", done: "manageable", help: "Move the node to the manageable state"},
	{verb: "provide", target: "provide", done: "available", help: "Move the node to the available state"},
	{verb: "inspect", target: "inspect", done: "manageable", help: "Inspect the node hardware"},
	{verb: "clean", target: "clean", done: "manageable", help: "Run manual cleaning on the node",
		flags: []cli.Flag{cli.Str("clean-steps", "Clean steps (JSON, or a JSON/YAML file)"), runbookFlag, ramdiskFlag},
		excl:  [][]string{{"clean-steps", "runbook"}}},
	{verb: "service", target: "service", done: "active", help: "Run service steps on an active node",
		flags: []cli.Flag{cli.Str("service-steps", "Service steps (JSON, or a JSON/YAML file)"), runbookFlag, ramdiskFlag},
		excl:  [][]string{{"service-steps", "runbook"}}},
	{verb: "rescue", target: "rescue", done: "rescue", help: "Boot the node into the rescue ramdisk",
		flags: []cli.Flag{cli.Str("rescue-password", "Password to log into the rescue ramdisk").Req()}},
	{verb: "unrescue", target: "unrescue", done: "active", help: "Move the node out of rescue"},
	{verb: "adopt", target: "adopt", done: "active", help: "Adopt an already deployed node"},
	{verb: "abort", target: "abort", help: "Abort the current provision operation"},
	{verb: "unhold", target: "unhold", help: "Resume a node held by a hold step"},
}

func (p provision) run(c *cli.Ctx) error {
	body := M{"target": p.target}
	if c.Has("config-drive") {
		cd, err := configDrive(c.Str("config-drive"))
		if err != nil {
			return err
		}
		body["configdrive"] = cd
	}
	for flag, key := range map[string]string{"deploy-steps": "deploy_steps", "clean-steps": "clean_steps", "service-steps": "service_steps"} {
		if c.Has(flag) {
			v, err := jsonArg(c.Str(flag))
			if err != nil {
				return err
			}
			body[key] = v
		}
	}
	if (p.verb == "clean" || p.verb == "service") && !c.Has(p.verb+"-steps") && !c.Has("runbook") {
		return cli.Errorf("--%s-steps or --runbook is required", p.verb)
	}
	if c.Has("runbook") {
		body["runbook"] = c.Str("runbook")
	}
	if c.Bool("disable-ramdisk") {
		body["disable_ramdisk"] = true
	}
	if c.Has("rescue-password") {
		body["rescue_password"] = c.Str("rescue-password")
	}
	return c.Each(c.Args("node"), "node", func(ref string) error {
		if _, err := c.Put(svc, resNode.item(ref)+"/states/provision", body); err != nil {
			return notFound(err, resNode, ref)
		}
		if c.Bool("wait") && p.done != "" {
			return waitProvision(c, ref, p.done)
		}
		return nil
	})
}

// configDrive keeps URLs and encoded ISOs as strings and sends JSON objects as objects.
func configDrive(s string) (any, error) {
	if b, err := os.ReadFile(s); err == nil {
		s = strings.TrimSpace(string(b))
	}
	var o M
	if json.Unmarshal([]byte(s), &o) == nil {
		return o, nil
	}
	return s, nil
}

func power(c *cli.Ctx, target string) error {
	body := M{"target": target}
	if c.Bool("soft") {
		body["target"] = "soft " + target
	}
	if c.Has("power-timeout") {
		body["timeout"] = c.Int("power-timeout")
	}
	return c.Each(c.Args("node"), "node", func(ref string) error {
		if _, err := c.Put(svc, resNode.item(ref)+"/states/power", body); err != nil {
			return notFound(err, resNode, ref)
		}
		if c.Bool("wait") {
			return waitPower(c, ref)
		}
		return nil
	})
}

func nodePut(c *cli.Ctx, sub string, body any) error {
	ref := c.Arg("node")
	_, err := c.Put(svc, resNode.item(ref)+sub, body)
	return notFound(err, resNode, ref)
}

func nodeGet(c *cli.Ctx, sub string, q url.Values) (M, error) {
	ref := c.Arg("node")
	m, err := c.Get(svc, resNode.item(ref)+sub, q)
	return m, notFound(err, resNode, ref)
}

func nodeDel(c *cli.Ctx, sub string) error {
	ref := c.Arg("node")
	return notFound(c.Delete(svc, resNode.item(ref)+sub), resNode, ref)
}

func nodeCmd(name, help string, args []cli.Arg, flags []cli.Flag, run func(*cli.Ctx) error) cli.Cmd {
	return cli.Cmd{Name: "baremetal node " + name, Help: help, Args: append(nodeArg("The node (UUID or name)"), args...), Flags: flags, Run: run}
}

func nodeShowCmd(name, help string, args []cli.Arg, flags []cli.Flag, run func(*cli.Ctx) error, out int) cli.Cmd {
	cmd := nodeCmd(name, help, args, flags, run)
	cmd.Out = out
	return cmd
}

func init() {
	nodes := []cli.Arg{cli.PosMany("node", "The nodes (UUID or name)")}
	var cmds []cli.Cmd
	for _, p := range provisions {
		f := p.flags
		if p.done != "" {
			f = append(append([]cli.Flag{}, f...), waitFlag)
		}
		cmds = append(cmds, cli.Cmd{Name: "baremetal node " + p.verb, Help: p.help, Args: nodes, Flags: f, Excl: p.excl, Run: p.run})
	}
	powerFlags := []cli.Flag{cli.Int("power-timeout", "Timeout in seconds of the power operation"), waitFlag}
	softFlag := cli.Bool("soft", "Ask the operating system to do it gracefully (ACPI)")
	cmds = append(cmds,
		cli.Cmd{Name: "baremetal node power on", Help: "Power the nodes on", Args: nodes, Flags: powerFlags,
			Run: func(c *cli.Ctx) error { return power(c, "power on") }},
		cli.Cmd{Name: "baremetal node power off", Help: "Power the nodes off", Args: nodes, Flags: append([]cli.Flag{softFlag}, powerFlags...),
			Run: func(c *cli.Ctx) error { return power(c, "power off") }},
		cli.Cmd{Name: "baremetal node reboot", Help: "Reboot the nodes", Args: nodes, Flags: append([]cli.Flag{softFlag}, powerFlags...),
			Run: func(c *cli.Ctx) error { return power(c, "rebooting") }},

		nodeCmd("maintenance set", "Put the node in maintenance mode", nil, []cli.Flag{cli.Str("reason", "Reason for the maintenance")},
			func(c *cli.Ctx) error {
				var body any
				if c.Has("reason") {
					body = M{"reason": c.Str("reason")}
				}
				return nodePut(c, "/maintenance", body)
			}),
		nodeCmd("maintenance unset", "Take the node out of maintenance mode", nil, nil,
			func(c *cli.Ctx) error { return nodeDel(c, "/maintenance") }),

		nodeCmd("boot device set", "Set the boot device of the node",
			[]cli.Arg{cli.Pos("device", "Boot device, e.g. pxe, disk, cdrom, bios, safe")},
			[]cli.Flag{cli.Bool("persistent", "Make the change persistent for all future boots")},
			func(c *cli.Ctx) error {
				return nodePut(c, "/management/boot_device", M{"boot_device": c.Arg("device"), "persistent": c.Bool("persistent")})
			}),
		nodeShowCmd("boot device show", "Show the boot device of the node", nil,
			[]cli.Flag{cli.Bool("supported", "Show the supported boot devices")},
			func(c *cli.Ctx) error {
				if c.Bool("supported") {
					m, err := nodeGet(c, "/management/boot_device/supported", nil)
					if err != nil {
						return err
					}
					return c.PrintPairs("supported_boot_devices", m["supported_boot_devices"])
				}
				m, err := nodeGet(c, "/management/boot_device", nil)
				if err != nil {
					return err
				}
				return c.PrintPairs("boot_device", m["boot_device"], "persistent", m["persistent"])
			}, cli.OutShow),
		nodeCmd("boot mode set", "Set the boot mode of the node for the next boot",
			[]cli.Arg{cli.Pos("mode", "uefi or bios")}, nil,
			func(c *cli.Ctx) error {
				m := c.Arg("mode")
				if m != "uefi" && m != "bios" {
					return cli.Errorf("boot mode must be uefi or bios, not %q", m)
				}
				return nodePut(c, "/states/boot_mode", M{"target": m})
			}),
		nodeCmd("secure boot on", "Turn secure boot on", nil, nil,
			func(c *cli.Ctx) error { return nodePut(c, "/states/secure_boot", M{"target": true}) }),
		nodeCmd("secure boot off", "Turn secure boot off", nil, nil,
			func(c *cli.Ctx) error { return nodePut(c, "/states/secure_boot", M{"target": false}) }),

		nodeCmd("console enable", "Enable the serial console", nil, nil,
			func(c *cli.Ctx) error { return nodePut(c, "/states/console", M{"enabled": true}) }),
		nodeCmd("console disable", "Disable the serial console", nil, nil,
			func(c *cli.Ctx) error { return nodePut(c, "/states/console", M{"enabled": false}) }),
		nodeShowCmd("console show", "Show the console connection information", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/states/console", nil)
				if err != nil {
					return err
				}
				return c.PrintPairs("console_enabled", m["console_enabled"], "console_info", m["console_info"])
			}, cli.OutShow),
		nodeCmd("inject nmi", "Inject a non-maskable interrupt into the node", nil, nil,
			func(c *cli.Ctx) error { return nodePut(c, "/management/inject_nmi", M{}) }),
		nodeShowCmd("validate", "Validate the driver interfaces of the node", nil, nil, nodeValidate, cli.OutList),

		nodeShowCmd("trait list", "List the traits of the node", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/traits", nil)
				if err != nil {
					return err
				}
				return c.PrintList(strList(m["traits"], "trait"), cols("trait"))
			}, cli.OutList),
		nodeCmd("add trait", "Add traits to the node", []cli.Arg{cli.PosMany("trait", "Trait to add")}, nil,
			func(c *cli.Ctx) error {
				return c.Each(c.Args("trait"), "trait", func(t string) error { return nodePut(c, "/traits/"+esc(t), nil) })
			}),
		cli.Cmd{Name: "baremetal node remove trait", Help: "Remove traits from the node",
			Args:  []cli.Arg{cli.Pos("node", "The node (UUID or name)"), cli.PosAny("trait", "Trait to remove")},
			Flags: []cli.Flag{cli.Bool("all", "Remove all traits")},
			Run: func(c *cli.Ctx) error {
				if c.Bool("all") {
					return nodeDel(c, "/traits")
				}
				if len(c.Args("trait")) == 0 {
					return cli.Errorf("give traits to remove, or --all")
				}
				return c.Each(c.Args("trait"), "trait", func(t string) error { return nodeDel(c, "/traits/"+esc(t)) })
			}},

		nodeShowCmd("vif list", "List the VIFs attached to the node", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/vifs", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["vifs"]), cols("id"))
			}, cli.OutList),
		nodeCmd("vif attach", "Attach a VIF to the node", []cli.Arg{cli.Pos("vif", "Network port ID of the VIF")},
			[]cli.Flag{cli.Str("port-uuid", "Ironic port to attach the VIF to"), cli.Str("portgroup-uuid", "Ironic port group to attach the VIF to"),
				cli.KV("vif-info", "Additional VIF information (repeatable)")},
			func(c *cli.Ctx) error {
				body := kvMap(c, "vif-info")
				body["id"] = c.Arg("vif")
				if v := c.Str("port-uuid"); v != "" {
					body["port_uuid"] = v
				}
				if v := c.Str("portgroup-uuid"); v != "" {
					body["portgroup_uuid"] = v
				}
				ref := c.Arg("node")
				_, err := c.Post(svc, resNode.item(ref)+"/vifs", body)
				return notFound(err, resNode, ref)
			}),
		nodeCmd("vif detach", "Detach VIFs from the node", []cli.Arg{cli.PosMany("vif", "Network port ID of the VIF")}, nil,
			func(c *cli.Ctx) error {
				return c.Each(c.Args("vif"), "VIF", func(v string) error { return nodeDel(c, "/vifs/"+esc(v)) })
			}),

		nodeShowCmd("bios setting list", "List the BIOS settings of the node", nil, []cli.Flag{longFlag},
			func(c *cli.Ctx) error {
				q, cs := url.Values(nil), cols("name", "value")
				if c.Bool("long") {
					q = url.Values{"detail": {"True"}}
					cs = cols("name", "value", "attribute_type", "allowable_values", "lower_bound", "upper_bound",
						"min_length", "max_length", "read_only", "reset_required", "unique")
				}
				m, err := nodeGet(c, "/bios", q)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["bios"]), cs)
			}, cli.OutList),
		nodeShowCmd("bios setting show", "Show a BIOS setting of the node", []cli.Arg{cli.Pos("setting", "Setting name")}, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/bios/"+esc(c.Arg("setting")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(cli.Sub(m, c.Arg("setting"))))
			}, cli.OutShow),
		nodeShowCmd("firmware component list", "List the firmware components of the node", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/firmware", nil)
				if err != nil {
					return err
				}
				return c.PrintList(cli.Maps(m["firmware"]), cols("component", "initial_version", "current_version",
					"last_version_flashed", "vendor", "model", "serial_number", "created_at", "updated_at"))
			}, cli.OutList),

		nodeShowCmd("history list", "List the history events of the node", nil, []cli.Flag{longFlag},
			func(c *cli.Ctx) error {
				q, cs := url.Values(nil), cols("uuid", "created_at", "severity", "event")
				if c.Bool("long") {
					q = url.Values{"detail": {"True"}}
					cs = cols("uuid", "created_at", "severity", "event", "event_type", "state", "target_provision_state",
						"conductor", "user", "project", "duration_seconds")
				}
				ref := c.Arg("node")
				items, err := c.GetAll(svc, resNode.item(ref)+"/history", "history", q)
				if err != nil {
					return notFound(err, resNode, ref)
				}
				return c.PrintList(items, cs)
			}, cli.OutList),
		nodeShowCmd("history get", "Show a history event of the node", []cli.Arg{cli.Pos("event", "UUID of the event")}, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/history/"+esc(c.Arg("event")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(clean(m))
			}, cli.OutShow),
		nodeCmd("inventory save", "Print the inventory of the node as JSON, or save it to a file", nil,
			[]cli.Flag{cli.Str("file", "Save the inventory to this file")},
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/inventory", nil)
				if err != nil {
					return err
				}
				if f := c.Str("file"); f != "" {
					b, err := json.MarshalIndent(m, "", "    ")
					if err != nil {
						return err
					}
					return os.WriteFile(f, append(b, '\n'), 0o644)
				}
				return printJSON(c, m)
			}),
		nodeShowCmd("children list", "List the child nodes of the node", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/children", nil)
				if err != nil {
					return err
				}
				return c.PrintList(strList(m["children"], "uuid"), cols("uuid"))
			}, cli.OutList),

		nodeShowCmd("passthru list", "List the vendor passthru methods of the node", nil, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/vendor_passthru/methods", nil)
				if err != nil {
					return err
				}
				return printMethods(c, m)
			}, cli.OutList),
		nodeCmd("passthru call", "Call a vendor passthru method of the node", []cli.Arg{cli.Pos("method", "Method name")}, passthruFlags,
			func(c *cli.Ctx) error { return passthru(c, resNode.item(c.Arg("node"))) }),

		nodeCmd("vmedia attach", "Attach a virtual media image to the node",
			[]cli.Arg{cli.Pos("device_type", "Device type, e.g. CDROM"), cli.Pos("image_url", "URL of the image")},
			[]cli.Flag{cli.Str("image-download-source", "Where the conductor downloads the image from").OneOf("http", "local", "swift")},
			func(c *cli.Ctx) error {
				body := M{"device_type": c.Arg("device_type"), "image_url": c.Arg("image_url")}
				if v := c.Str("image-download-source"); v != "" {
					body["image_download_source"] = v
				}
				ref := c.Arg("node")
				_, err := c.Post(svc, resNode.item(ref)+"/vmedia", body)
				return notFound(err, resNode, ref)
			}),
		nodeCmd("vmedia detach", "Detach the virtual media from the node", nil, nil,
			func(c *cli.Ctx) error { return nodeDel(c, "/vmedia") }),

		nodeShowCmd("indicator list", "List the indicators of the node", nil, nil, indicatorList, cli.OutList),
		nodeShowCmd("indicator show", "Show the state of an indicator",
			[]cli.Arg{cli.Pos("indicator", "Indicator, as <name>@<component>")}, nil,
			func(c *cli.Ctx) error {
				m, err := nodeGet(c, "/management/indicators/"+esc(c.Arg("indicator")), nil)
				if err != nil {
					return err
				}
				return c.PrintPairs("state", m["state"])
			}, cli.OutShow),
		nodeCmd("indicator set", "Set the state of an indicator",
			[]cli.Arg{cli.Pos("indicator", "Indicator, as <name>@<component>")},
			[]cli.Flag{cli.Str("state", "Indicator state").OneOf("ON", "OFF", "BLINKING").Upper().Req()},
			func(c *cli.Ctx) error {
				return nodePut(c, "/management/indicators/"+esc(c.Arg("indicator")), M{"state": c.Str("state")})
			}),
	)
	cli.Register("baremetal", cmds...)
}

func strList(v any, key string) []M {
	s, _ := v.([]any)
	out := make([]M, 0, len(s))
	for _, x := range s {
		out = append(out, M{key: x})
	}
	return out
}

func nodeValidate(c *cli.Ctx) error {
	m, err := nodeGet(c, "/validate", nil)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]M, 0, len(keys))
	for _, k := range keys {
		r := cli.Sub(m, k)
		rows = append(rows, M{"interface": k, "result": r["result"], "reason": r["reason"]})
	}
	return c.PrintList(rows, cols("interface", "result", "reason"))
}

func indicatorList(c *cli.Ctx) error {
	m, err := nodeGet(c, "/management/indicators", nil)
	if err != nil {
		return err
	}
	var rows []M
	for _, comp := range cli.Maps(m["components"]) {
		name := cli.S(comp["name"])
		sub, err := nodeGet(c, "/management/indicators/"+esc(name), nil)
		if err != nil {
			return err
		}
		for _, ind := range cli.Maps(sub["indicators"]) {
			rows = append(rows, M{"indicator": cli.S(ind["name"]) + "@" + name, "component": name,
				"readonly": ind["readonly"], "states": ind["states"]})
		}
	}
	return c.PrintList(rows, cols("indicator", "component", "readonly", "states"))
}

var passthruFlags = []cli.Flag{
	cli.KV("arg", "Argument passed to the method (repeatable)"),
	cli.Str("http-method", "HTTP method of the call").OneOf("GET", "POST", "PUT", "DELETE", "PATCH").Upper().Def("POST"),
}

func passthru(c *cli.Ctx, base string) error {
	var body any
	if c.Has("arg") {
		body = kvMap(c, "arg")
	}
	r, err := c.Do(svc, cloud.Req{Method: c.Str("http-method"), URL: base + "/vendor_passthru",
		Query: url.Values{"method": {c.Arg("method")}}, Body: body})
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(r.Body))) == 0 {
		return nil
	}
	v, err := cloud.Decode(r.Body)
	if err != nil {
		c.Out.Write(r.Body)
		return nil
	}
	return printJSON(c, v)
}

func printMethods(c *cli.Ctx, m M) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]M, 0, len(keys))
	for _, k := range keys {
		o := cli.Sub(m, k)
		o["name"] = k
		rows = append(rows, o)
	}
	return c.PrintList(rows, cols("name", "http_methods", "async", "attach", "require_exclusive_lock", "description"))
}
