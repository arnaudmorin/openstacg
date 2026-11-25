package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var Version = "dev"

var globalFlags = []Flag{
	Str("os-cloud", "Cloud name in clouds.yaml (env: OS_CLOUD)"),
	Str("os-region-name", "Region name (env: OS_REGION_NAME)"),
	Str("os-auth-url", "Keystone URL (env: OS_AUTH_URL)"),
	Str("os-auth-type", "Auth type: password, token, v3applicationcredential, v3totp, admin_token, none"),
	Str("os-username", "Username"),
	Str("os-user-id", "User ID"),
	Str("os-password", "Password"),
	Str("os-user-domain-name", "User domain name"),
	Str("os-user-domain-id", "User domain ID"),
	Str("os-project-name", "Project name"),
	Str("os-project-id", "Project ID"),
	Str("os-project-domain-name", "Project domain name"),
	Str("os-project-domain-id", "Project domain ID"),
	Str("os-domain-name", "Domain name (domain scope)"),
	Str("os-domain-id", "Domain ID (domain scope)"),
	Str("os-system-scope", "System scope (e.g. all)"),
	Str("os-trust-id", "Trust ID"),
	Str("os-token", "Token"),
	Str("os-endpoint", "Endpoint for admin_token/none auth"),
	Str("os-application-credential-id", "Application credential ID"),
	Str("os-application-credential-name", "Application credential name"),
	Str("os-application-credential-secret", "Application credential secret"),
	Str("os-passcode", "TOTP passcode"),
	Str("os-default-domain", "Default domain for user and project (default: default)"),
	Str("os-interface", "Endpoint interface: public, internal, admin"),
	Str("os-cacert", "CA bundle file"),
	Str("os-cert", "Client certificate file"),
	Str("os-key", "Client key file"),
	Bool("insecure", "Do not verify TLS certificates"),
	Str("os-compute-api-version", "Compute microversion (default: negotiated)"),
	Str("os-volume-api-version", "Volume microversion (default: negotiated)"),
	Str("os-identity-api-version", "Ignored, identity v3 only"),
	Str("os-image-api-version", "Ignored, image v2 only"),
	Str("os-network-api-version", "Ignored, network v2 only"),
	Bool("no-cache", "Do not use or store the cached token (env: OS_TOKEN_CACHE=0)"),
	Str("color", "Colorize output (env: NO_COLOR)").OneOf("auto", "always", "never").Def("auto"),
	Bool("debug", "Print HTTP requests and responses"),
	Bool("timing", "Print the time spent in each API call"),
	Bool("verbose", "Print informational messages").Sh("v"),
	Bool("help", "Show help").Sh("h"),
}

type App struct {
	Stdout, Stderr io.Writer
	global         *parsed
	cfg            *cloud.Config
	session        *cloud.Session
	color          bool
}

// Main runs the command line and returns the exit status.
func Main(argv []string) int {
	a := &App{Stdout: os.Stdout, Stderr: os.Stderr}
	return a.run(argv)
}

func (a *App) run(argv []string) int {
	i := 0
	var lead []string
	for i < len(argv) && strings.HasPrefix(argv[i], "-") {
		if argv[i] == "--version" {
			fmt.Fprintln(a.Stdout, "openstacg", Version)
			return 0
		}
		f, ok := lookup(globalFlags, strings.SplitN(argv[i], "=", 2)[0])
		lead = append(lead, argv[i])
		i++
		if ok && f.takesValue() && !strings.Contains(lead[len(lead)-1], "=") && i < len(argv) {
			lead = append(lead, argv[i])
			i++
		}
	}
	words := argv[i:]
	var cmdWords []string
	for _, w := range words {
		if strings.HasPrefix(w, "-") {
			break
		}
		cmdWords = append(cmdWords, w)
	}
	g, err := parse(lead, globalFlags, nil)
	if err != nil {
		return a.fail(err)
	}
	a.setup(g)
	if len(cmdWords) > 0 {
		switch cmdWords[0] {
		case "help":
			return a.help(cmdWords[1:])
		case "complete":
			fmt.Fprint(a.Stdout, bashCompletion)
			return 0
		case "__complete":
			a.completeWords(words[1:])
			return 0
		}
	}
	cmd, n := find(cmdWords)
	if cmd == nil {
		if len(cmdWords) == 0 {
			a.globalHelp(nil)
			if g.set["help"] {
				return 0
			}
			return 2
		}
		if g.set["help"] || contains(words, "--help") || contains(words, "-h") {
			return a.help(cmdWords)
		}
		return a.unknown(cmdWords)
	}
	rest := words[n:]
	if contains(rest, "--help") || contains(rest, "-h") || g.set["help"] {
		a.cmdHelp(cmd)
		return 0
	}
	all := append(cmd.allFlags(), globalFlags...)
	p, err := parse(append(lead, rest...), all, cmd.Args)
	if err != nil {
		var pe *ParseError
		if errors.As(err, &pe) {
			fmt.Fprintf(a.Stderr, "%s %s\n", a.paint(red+bold, "Error:"), pe.Msg)
			fmt.Fprintf(a.Stderr, "Usage: %s\nSee 'openstack %s --help'.\n", usage(cmd), cmd.Name)
			return 2
		}
		return a.fail(err)
	}
	for _, ex := range cmd.Excl {
		var seen []string
		for _, n := range ex {
			if p.set[n] {
				seen = append(seen, "--"+n)
			}
		}
		if len(seen) > 1 {
			return a.fail(fmt.Errorf("%s are mutually exclusive", strings.Join(seen, " and ")))
		}
	}
	for _, one := range cmd.OneOf {
		n := 0
		for _, f := range one {
			if p.set[f] {
				n++
			}
		}
		if n != 1 {
			return a.fail(fmt.Errorf("exactly one of --%s is required", strings.Join(one, ", --")))
		}
	}
	a.setup(p)
	start := time.Now()
	ctx := &Ctx{Cmd: cmd, app: a, p: p, Out: a.Stdout}
	err = cmd.Run(ctx)
	if p.set["timing"] && a.session != nil {
		a.printTiming(time.Since(start))
	}
	if err != nil {
		var ee *ExitError
		if errors.As(err, &ee) {
			if ee.Msg != "" {
				fmt.Fprintln(a.Stderr, ee.Msg)
			}
			return ee.Code
		}
		return a.fail(err)
	}
	return 0
}

// ExitError ends the command with a status, printing Msg as is.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

func (a *App) setup(p *parsed) {
	a.global = p
	mode := "auto"
	if v := p.vals["color"]; len(v) > 0 {
		mode = v[0]
	}
	switch mode {
	case "always":
		a.color = true
	case "never":
		a.color = false
	default:
		a.color = isTTY(os.Stdout) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	}
}

func (a *App) fail(err error) int {
	fmt.Fprintf(a.Stderr, "%s %s\n", a.paintErr(red+bold, "Error:"), err)
	return 1
}

func (a *App) paintErr(code, s string) string {
	if !a.color || !isTTY(os.Stderr) {
		return s
	}
	return code + s + reset
}

func (a *App) config() (*cloud.Config, error) {
	if a.cfg != nil {
		return a.cfg, nil
	}
	opts := map[string]string{}
	for _, f := range globalFlags {
		v := a.global.vals[f.Name]
		if len(v) == 0 || f.Kind == KBool && f.Name != "insecure" {
			continue
		}
		key := strings.ReplaceAll(strings.TrimPrefix(f.Name, "os-"), "-", "_")
		if f.Name == "os-cloud" {
			key = "cloud"
		}
		opts[key] = v[0]
	}
	cfg, err := cloud.Load(opts)
	if err != nil {
		return nil, err
	}
	a.cfg = cfg
	return cfg, nil
}

func (a *App) Session() (*cloud.Session, error) {
	if a.session != nil {
		return a.session, nil
	}
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	cache := !a.global.set["no-cache"] && os.Getenv("OS_TOKEN_CACHE") != "0"
	s, err := cloud.NewSession(cfg, a.global.set["debug"], cache)
	if err != nil {
		return nil, err
	}
	if err := s.Authenticate(); err != nil {
		return nil, err
	}
	a.session = s
	return s, nil
}

func (a *App) printTiming(total time.Duration) {
	w := a.Stderr
	for _, t := range a.session.Timing {
		fmt.Fprintf(w, "%7.3fs  %d  %s %s\n", t.Dur.Seconds(), t.Status, t.Method, t.URL)
	}
	fmt.Fprintf(w, "%7.3fs  total (%d calls", total.Seconds(), len(a.session.Timing))
	if a.session.FromCache() {
		fmt.Fprint(w, ", cached token")
	}
	fmt.Fprintln(w, ")")
}

func (a *App) unknown(words []string) int {
	fmt.Fprintf(a.Stderr, "%s unknown command '%s'\n", a.paintErr(red+bold, "Error:"), strings.Join(words, " "))
	var sugg []string
	for k := len(words); k > 0 && len(sugg) == 0; k-- {
		sugg = matching(words[:k])
	}
	if len(sugg) == 0 {
		seen := map[string]bool{}
		for _, n := range names {
			first := strings.Fields(n)[0]
			if !seen[first] && distance(first, words[0]) <= 2 {
				seen[first] = true
				sugg = append(sugg, matching([]string{first})...)
			}
		}
	}
	if len(sugg) > 0 {
		fmt.Fprintln(a.Stderr, "Did you mean:")
		for i, s := range sugg {
			if i == 15 {
				fmt.Fprintf(a.Stderr, "  ... (%d more)\n", len(sugg)-i)
				break
			}
			fmt.Fprintln(a.Stderr, "  "+s)
		}
	}
	return 2
}

func usage(c *Cmd) string {
	parts := []string{"openstack", c.Name}
	for _, f := range c.Flags {
		if f.Required {
			parts = append(parts, "--"+f.Name+" "+f.meta())
		}
	}
	parts = append(parts, "[flags]")
	for _, ar := range c.Args {
		parts = append(parts, ar.usage())
	}
	return strings.Join(parts, " ")
}

func (a *App) help(words []string) int {
	if len(words) == 0 {
		a.globalHelp(nil)
		return 0
	}
	if c, n := find(words); c != nil && n == len(words) {
		a.cmdHelp(c)
		return 0
	}
	m := matching(words)
	if len(m) == 0 {
		return a.unknown(words)
	}
	a.globalHelp(m)
	return 0
}

func (a *App) globalHelp(only []string) {
	w := a.Stdout
	if only == nil {
		fmt.Fprintf(w, "%s openstack [global flags] <command> [flags] [args]\n\n", a.paint(bold, "Usage:"))
		fmt.Fprintln(w, a.paint(bold, "Global flags:"))
		a.flagTable(globalFlags)
		fmt.Fprintln(w)
		only = names
	}
	byGroup := map[string][]string{}
	for _, n := range only {
		g := registry[n].group
		byGroup[g] = append(byGroup[g], n)
	}
	groups := make([]string, 0, len(byGroup))
	for g := range byGroup {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		fmt.Fprintln(w, a.paint(bold, strings.ToUpper(g[:1])+g[1:]+" commands:"))
		width := 0
		for _, n := range byGroup[g] {
			width = max(width, len(n))
		}
		for _, n := range byGroup[g] {
			fmt.Fprintf(w, "  %s%s  %s\n", a.paint(cyan, n), strings.Repeat(" ", width-len(n)), registry[n].Help)
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintln(w, "Command words can be abbreviated (e.g. 'openstack ser li'). Use 'openstack help <command>' for details.")
}

func (a *App) cmdHelp(c *Cmd) {
	w := a.Stdout
	fmt.Fprintf(w, "%s %s\n\n%s\n", a.paint(bold, "Usage:"), usage(c), c.Help)
	if len(c.Args) > 0 {
		fmt.Fprintln(w, "\n"+a.paint(bold, "Arguments:"))
		width := 0
		for _, ar := range c.Args {
			width = max(width, len(ar.usage()))
		}
		for _, ar := range c.Args {
			fmt.Fprintf(w, "  %s%s  %s\n", a.paint(green, ar.usage()), strings.Repeat(" ", width-len(ar.usage())), ar.Help)
		}
	}
	if len(c.Flags) > 0 {
		fmt.Fprintln(w, "\n"+a.paint(bold, "Flags:"))
		a.flagTable(c.Flags)
	}
	if c.Out != OutNone {
		fmt.Fprintln(w, "\n"+a.paint(bold, "Output flags:"))
		fs := outputFlags
		if c.Out == OutList {
			fs = append(append([]Flag{}, fs...), listFlags...)
		}
		a.flagTable(fs)
	}
	if len(c.Excl) > 0 {
		fmt.Fprintln(w)
		for _, ex := range c.Excl {
			fmt.Fprintf(w, "Mutually exclusive: --%s\n", strings.Join(ex, ", --"))
		}
	}
	fmt.Fprintln(w, "\nGlobal flags are listed by 'openstack --help'.")
}

func (a *App) flagTable(fs []Flag) {
	left := make([]string, len(fs))
	width := 0
	for i, f := range fs {
		s := "    --" + f.Name
		if f.Short != "" {
			s = "-" + f.Short + ", --" + f.Name
		}
		if f.takesValue() {
			s += " " + f.meta()
		}
		left[i] = s
		width = max(width, len(s))
	}
	width = min(width, 44)
	for i, f := range fs {
		help := f.Help
		if f.Kind == KList || f.Kind == KKV {
			if !strings.Contains(help, "repeat") {
				help += " (repeatable)"
			}
		}
		if f.Required {
			help += " (required)"
		}
		pad := width - len(left[i])
		sep := "  "
		if pad < 0 {
			sep = "\n" + strings.Repeat(" ", width+4)
			pad = 0
		}
		fmt.Fprintf(a.Stdout, "  %s%s%s%s\n", a.paint(cyan, left[i]), strings.Repeat(" ", pad), sep, help)
	}
}

func (a *App) completeWords(words []string) {
	if len(words) == 0 {
		return
	}
	cur := words[len(words)-1]
	prev := words[:len(words)-1]
	var cmdWords []string
	for _, w := range prev {
		if strings.HasPrefix(w, "-") {
			break
		}
		cmdWords = append(cmdWords, w)
	}
	var out []string
	if c, n := find(cmdWords); c != nil && n == len(cmdWords) && registry[strings.Join(cmdWords, " ")] != nil {
		if strings.HasPrefix(cur, "-") {
			for _, f := range append(c.allFlags(), globalFlags...) {
				out = append(out, "--"+f.Name)
			}
		}
	} else {
		seen := map[string]bool{}
		for _, n := range matching(append(cmdWords, cur)) {
			w := strings.Fields(n)[len(cmdWords)]
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	for _, o := range out {
		if strings.HasPrefix(o, cur) {
			fmt.Fprintln(a.Stdout, o)
		}
	}
}

const bashCompletion = `_openstack()
{
  local cur="${COMP_WORDS[COMP_CWORD]}"
  COMPREPLY=( $(openstack __complete "${COMP_WORDS[@]:1:COMP_CWORD-1}" "$cur" 2>/dev/null) )
  [ ${#COMPREPLY[@]} -eq 0 ] && COMPREPLY=( $(compgen -f -- "$cur") )
  return 0
}
complete -F _openstack openstack
`
