package compute

import (
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"github.com/arnaudmorin/openstacg/internal/console"
)

func init() {
	target := cli.Pos("server", "Server (name or ID), or a console URL (ws:// serial, http(s):// noVNC)")
	vncFlags := []cli.Flag{
		cli.List("font", "PSF console font (path or glob) used to recognize characters (repeatable)"),
	}
	cli.Register("compute",
		cli.Cmd{
			Name: "console connect", Help: "Attach the terminal to the console of a server (\"Ctrl+[ d\" disconnects)",
			Args: []cli.Arg{target},
			Flags: append([]cli.Flag{
				cli.Bool("serial", "Use the serial console (default, falls back to noVNC when not enabled)"),
				cli.Bool("novnc", "Use the noVNC console: the text drawn on screen is recognized and mirrored"),
				cli.Bool("no-color", "noVNC: do not reproduce console colors"),
			}, vncFlags...),
			Excl: [][]string{{"serial", "novnc"}},
			Run:  conConnect,
		},
		cli.Cmd{
			Name: "console screenshot", Help: "Print the noVNC console screen of a server as text",
			Args: []cli.Arg{target},
			Flags: append([]cli.Flag{
				cli.Str("type", "Text typed before the screenshot (\\r for Enter)"),
				cli.Str("wait", "How long to let the screen settle").Def("2s"),
			}, vncFlags...),
			Run: conScreenshot,
		},
	)
}

func isConsoleURL(s string) bool {
	for _, p := range []string{"ws://", "wss://", "http://", "https://"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func remoteConsole(c *cli.Ctx, ref, protocol, typ string) (string, error) {
	sid, err := c.FindID(resServer, ref)
	if err != nil {
		return "", err
	}
	m, err := c.Post(svc, "/servers/"+sid+"/remote-consoles", M{"remote_console": M{"protocol": protocol, "type": typ}})
	if err != nil {
		return "", err
	}
	return cli.S(cli.Dig(m, "remote_console", "url")), nil
}

func vncOpts(c *cli.Ctx, u string) console.VNCOptions {
	return console.VNCOptions{URL: u, Fonts: c.List("font"), Color: !c.Bool("no-color")}
}

func conConnect(c *cli.Ctx) error {
	ref := c.Arg("server")
	if isConsoleURL(ref) {
		if strings.HasPrefix(ref, "http") || c.Bool("novnc") {
			return console.RunVNC(vncOpts(c, ref))
		}
		return console.Serial(ref)
	}
	if !c.Bool("novnc") {
		u, err := remoteConsole(c, ref, "serial", "serial")
		if err == nil {
			return console.Serial(u)
		}
		if c.Bool("serial") || !cloud.IsStatus(err, 400, 409, 501) {
			return err
		}
		c.Warn("serial console unavailable (%v), using noVNC", err)
	}
	u, err := remoteConsole(c, ref, "vnc", "novnc")
	if err != nil {
		return err
	}
	return console.RunVNC(vncOpts(c, u))
}

func conScreenshot(c *cli.Ctx) error {
	wait, err := time.ParseDuration(c.Str("wait"))
	if err != nil {
		return cli.Errorf("--wait: %v", err)
	}
	u := c.Arg("server")
	if !isConsoleURL(u) {
		if u, err = remoteConsole(c, u, "vnc", "novnc"); err != nil {
			return err
		}
	}
	o := vncOpts(c, u)
	o.Screenshot, o.Wait, o.Type = true, wait, strings.ReplaceAll(c.Str("type"), `\r`, "\r")
	return console.RunVNC(o)
}
