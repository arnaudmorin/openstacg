// Package app is the cliff-like application: global option handling,
// command dispatch, help and output.
package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"gopenstackclient/internal/argparse"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
	"gopenstackclient/internal/spec"
)

const Version = "8.3.0"

// Handler implements a command. It returns *output.Lister, *output.ShowOne
// or nil.
type Handler func(c *Ctx) (any, error)

type entry struct {
	Spec    spec.Command
	Handler Handler
	NoAuth  bool
}

var (
	handlers = map[string]Handler{}
	noAuth   = map[string]bool{}
)

// Register registers the implementation of a command.
func Register(name string, h Handler) {
	if _, ok := handlers[name]; ok {
		panic("duplicate handler " + name)
	}
	handlers[name] = h
}

// RegisterNoAuth registers a command which does not need authentication.
func RegisterNoAuth(name string, h Handler) {
	Register(name, h)
	noAuth[name] = true
}

// CommandError is an error reported to the user without traceback.
type CommandError struct{ Msg string }

func (e *CommandError) Error() string { return e.Msg }

func Errorf(format string, a ...any) error { return &CommandError{fmt.Sprintf(format, a...)} }

type App struct {
	Stdout   io.Writer
	Stderr   io.Writer
	commands map[string]*entry
	names    []string
	global   *argparse.Parser
	Opts     *argparse.Result
	session  *cloud.Session
	cfg      *cloud.Config
	Verbose  int
	Interact bool
}

func New() *App {
	a := &App{Stdout: os.Stdout, Stderr: os.Stderr, commands: map[string]*entry{}}
	for _, c := range spec.Commands() {
		c := c
		a.commands[c.Name] = &entry{Spec: c, Handler: handlers[c.Name], NoAuth: noAuth[c.Name]}
	}
	a.commands["help"] = &entry{Spec: spec.Command{Name: "help", Kind: "command", Description: "print detailed help for another command",
		Actions: []spec.Action{{Dest: "cmd", Nargs: "*", Help: "name of the command"}}}, NoAuth: true}
	a.commands["complete"] = &entry{Spec: spec.Command{Name: "complete", Kind: "command", Description: "print bash completion command",
		Actions: []spec.Action{
			{Opts: []string{"--name"}, Dest: "name", Default: "openstack", Metavar: "<command_name>", Help: "Command name to support with command completion"},
			{Opts: []string{"--shell"}, Dest: "shell", Default: "bash", Metavar: "<shell>", Choices: []any{"bash", "none"}, Help: "Shell being used. Use none for data only (default: bash)"},
		}}, NoAuth: true}
	for n := range a.commands {
		a.names = append(a.names, n)
	}
	sort.Strings(a.names)
	g := spec.GlobalOptions()
	a.global = &argparse.Parser{Prog: "openstack", Description: g.Description, Actions: g.Actions, Mutex: g.Mutex, AllowUnknown: true, NoAutoHelp: true}
	return a
}

// Session returns an authenticated session (lazily created).
func (a *App) Session() (*cloud.Session, error) {
	if a.session != nil {
		return a.session, nil
	}
	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}
	s, err := cloud.NewSession(cfg, a.Opts.Bool("debug"))
	if err != nil {
		return nil, err
	}
	if err := s.Authenticate(); err != nil {
		return nil, err
	}
	a.session = s
	return s, nil
}

func (a *App) Config() (*cloud.Config, error) {
	if a.cfg != nil {
		return a.cfg, nil
	}
	opts := cloud.Options{}
	for k, v := range a.Opts.V {
		opts[k] = v
		if a.Opts.Seen(k) {
			opts["__seen_"+k] = true
		}
	}
	cfg, err := cloud.Load(opts)
	if err != nil {
		return nil, err
	}
	a.cfg = cfg
	return cfg, nil
}

func (a *App) findCommand(argv []string) (string, []string, bool) {
	last := len(argv)
	for i, x := range argv {
		if strings.HasPrefix(x, "-") {
			last = i
			break
		}
	}
	for i := last; i > 0; i-- {
		name := strings.Join(argv[:i], " ")
		if _, ok := a.commands[name]; ok {
			return name, argv[i:], true
		}
		var cands []string
		for _, n := range a.names {
			parts := strings.Fields(n)
			if len(parts) != i {
				continue
			}
			ok := true
			for k := 0; k < i; k++ {
				if !strings.HasPrefix(parts[k], argv[k]) {
					ok = false
					break
				}
			}
			if ok {
				cands = append(cands, n)
			}
		}
		if len(cands) == 1 {
			return cands[0], argv[i:], true
		}
	}
	return "", nil, false
}

func damerau(s1, s2 string) int {
	const cw, cs, ca, cd = 0, 2, 1, 3
	if s1 == s2 {
		return 0
	}
	l1, l2 := len(s1), len(s2)
	if l1 == 0 {
		return l2 * ca
	}
	if l2 == 0 {
		return l1 * cd
	}
	row1 := make([]int, l2+1)
	for i := range row1 {
		row1[i] = i * ca
	}
	row2 := append([]int{}, row1...)
	row0 := append([]int{}, row1...)
	for i := 0; i < l1; i++ {
		row2[0] = (i + 1) * cd
		for j := 0; j < l2; j++ {
			sub := row1[j]
			if s1[i] != s2[j] {
				sub += cs
			}
			ins := row2[j] + ca
			del := row1[j+1] + cd
			m := min(sub, ins, del)
			if i > 0 && j > 0 && s1[i-1] == s2[j] && s1[i] == s2[j-1] {
				m = min(m, row0[j-1]+cw)
			}
			row2[j+1] = m
		}
		row0, row1, row2 = row1, row2, row0
	}
	return row1[l2]
}

func (a *App) fuzzy(cmd string) []string {
	type d struct {
		n int
		c string
	}
	var ds []d
	for _, c := range a.names {
		if strings.HasPrefix(c, cmd) {
			ds = append(ds, d{0, c})
			continue
		}
		prefix := strings.Split(c, " ")[0]
		ds = append(ds, d{damerau(cmd, prefix) + 1, c})
	}
	sort.Slice(ds, func(i, j int) bool {
		if ds[i].n != ds[j].n {
			return ds[i].n < ds[j].n
		}
		return ds[i].c < ds[j].c
	})
	var out []string
	md := 0
	for _, x := range ds {
		if x.n > md {
			if md != 0 {
				break
			}
			md = x.n
		}
		out = append(out, x.c)
	}
	return out
}

func (a *App) printGlobalHelp() {
	fmt.Fprint(a.Stdout, a.global.Help())
	fmt.Fprint(a.Stdout, "\nCommands:\n")
	for _, n := range a.names {
		desc := strings.TrimRight(strings.SplitN(a.commands[n].Spec.Description, "\n", 2)[0], ".")
		if n == "help" || n == "complete" {
			desc += " (cliff)"
		}
		fmt.Fprintf(a.Stdout, "  %-13s  %s\n", n, desc)
	}
}

func (a *App) parserFor(name string) *argparse.Parser {
	e := a.commands[name]
	acts := append([]spec.Action{}, e.Spec.Actions...)
	switch e.Spec.Kind {
	case "lister":
		acts = append(spec.ListerActions(), acts...)
	case "show":
		acts = append(spec.ShowActions(), acts...)
	}
	// cliff puts formatter options in groups after the command's own options
	var own, fmtActs []spec.Action
	for _, x := range acts {
		if x.Group != "" || x.Dest == "formatter" {
			if x.Group == "" {
				x.Group = "output formatters"
			}
			fmtActs = append(fmtActs, x)
		} else {
			own = append(own, x)
		}
	}
	prog := "openstack " + name
	if a.Interact {
		prog = name
	}
	mutex := append([]spec.Mutex{}, e.Spec.Mutex...)
	if e.Spec.Kind == "lister" {
		mutex = append(mutex, spec.Mutex{Dests: []string{"sort_direction"}})
	}
	return &argparse.Parser{Prog: prog, Description: e.Spec.Description, Actions: append(fmtActs, own...), Mutex: mutex}
}

// Run executes the command line and returns the exit status.
func (a *App) Run(argv []string) int {
	opts, err := a.global.Parse(argv)
	if err != nil {
		var pe *argparse.Error
		if errors.As(err, &pe) {
			fmt.Fprintln(a.Stderr, pe.Usage)
			fmt.Fprintf(a.Stderr, "%s: error: %s\n", pe.Prog, pe.Msg)
			return 2
		}
		fmt.Fprintln(a.Stderr, err)
		return 1
	}
	a.Opts = opts
	if opts.Bool("version") {
		fmt.Fprintf(a.Stdout, "openstack %s\n", Version)
		return 0
	}
	a.Verbose = 1
	if opts.IsSet("verbose_level") {
		a.Verbose = opts.Int("verbose_level")
	}
	if opts.Bool("debug") && a.Verbose < 2 {
		a.Verbose = 2
	}
	if f := opts.Str("log_file"); f != "" {
		if lf, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			defer lf.Close()
			a.Stderr = io.MultiWriter(a.Stderr, lf)
		}
	}
	rest := opts.Unknown
	if len(rest) == 0 {
		if opts.Bool("deferred_help") {
			a.printGlobalHelp()
			return 0
		}
		return a.interactive()
	}
	if opts.Bool("deferred_help") {
		rest = append([]string{"help"}, rest...)
	}
	return a.runCommand(rest)
}

func (a *App) runCommand(argv []string) int {
	name, args, ok := a.findCommand(argv)
	if !ok {
		matches := a.fuzzy(argv[0])
		if len(matches) > 0 {
			fmt.Fprintf(a.Stdout, "openstack: '%s' is not an openstack command. See 'openstack --help'.\n", strings.Join(argv, " "))
			fmt.Fprintln(a.Stdout, "Did you mean one of these?")
			for _, m := range matches {
				fmt.Fprintf(a.Stdout, "  %s\n", m)
			}
		} else {
			fmt.Fprintf(a.Stderr, "Unknown command %s\n", output.PyRepr(argv))
		}
		return 2
	}
	p := a.parserFor(name)
	res, err := p.Parse(args)
	if err != nil {
		var pe *argparse.Error
		if errors.As(err, &pe) {
			fmt.Fprintln(a.Stderr, pe.Usage)
			fmt.Fprintf(a.Stderr, "%s: error: %s\n", pe.Prog, pe.Msg)
			return 2
		}
		fmt.Fprintln(a.Stderr, err)
		return 2
	}
	e := a.commands[name]
	start := time.Now()
	rc := a.execute(name, e, p, res)
	if a.Opts.Bool("timing") && a.session != nil {
		a.printTiming(time.Since(start))
	}
	return rc
}

func (a *App) printTiming(total time.Duration) {
	l := &output.Lister{Columns: []string{"URL", "Seconds"}}
	for _, t := range a.session.Timing {
		l.Rows = append(l.Rows, []any{t.Method + " " + t.URL, t.Dur.Seconds()})
	}
	l.Rows = append(l.Rows, []any{"Total", total.Seconds()})
	output.EmitList(a.Stdout, l, output.Opts{Format: "table"})
}

func (a *App) execute(name string, e *entry, p *argparse.Parser, res *argparse.Result) (rc int) {
	switch name {
	case "help":
		return a.help(res.List("cmd"))
	case "complete":
		return a.complete(res.Str("shell"))
	}
	if e.Handler == nil {
		fmt.Fprintf(a.Stderr, "Command '%s' is not implemented in this client\n", name)
		return 1
	}
	ctx := &Ctx{Name: name, Args: res, App: a, Out: a.Stdout, Kind: e.Spec.Kind}
	if !a.Opts.Bool("debug") {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintln(a.Stderr, r)
				rc = 1
			}
		}()
	}
	result, err := e.Handler(ctx)
	if err != nil {
		fmt.Fprintln(a.Stderr, err.Error())
		if ce, ok := err.(*ExitError); ok {
			return ce.Code
		}
		return 1
	}
	o := output.OptsFromArgs(res)
	switch r := result.(type) {
	case *output.Lister:
		if err := output.EmitList(a.Stdout, r, o); err != nil {
			fmt.Fprintln(a.Stderr, err)
			return 1
		}
	case *output.ShowOne:
		if err := output.EmitOne(a.Stdout, r, o); err != nil {
			fmt.Fprintln(a.Stderr, err)
			return 1
		}
	case int:
		return r
	}
	if ctx.ExitCode != 0 {
		return ctx.ExitCode
	}
	return 0
}

// ExitError carries a specific exit status.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

func (a *App) help(cmd []string) int {
	if len(cmd) == 0 {
		a.printGlobalHelp()
		return 0
	}
	name, _, ok := a.findCommand(cmd)
	if !ok {
		// cliff: list commands starting with the given words
		prefix := strings.Join(cmd, " ")
		var found []string
		for _, n := range a.names {
			if strings.HasPrefix(n, prefix) {
				found = append(found, n)
			}
		}
		if len(found) == 0 {
			fmt.Fprintf(a.Stderr, "Unknown command %s\n", output.PyRepr(cmd))
			return 1
		}
		fmt.Fprintln(a.Stdout, "Command \""+prefix+"\" matches:")
		for _, n := range found {
			fmt.Fprintln(a.Stdout, "  "+n)
		}
		return 0
	}
	fmt.Fprint(a.Stdout, a.parserFor(name).Help())
	return 0
}

func (a *App) complete(shell string) int {
	// cliff's CompleteCommand: emit data or a bash completion function
	words := map[string][]string{}
	for _, n := range a.names {
		parts := strings.Fields(n)
		for i := range parts {
			key := strings.Join(parts[:i], "_")
			if !containsS(words[key], parts[i]) {
				words[key] = append(words[key], parts[i])
			}
		}
		key := strings.Join(parts, "_")
		var opts []string
		for _, x := range a.parserFor(n).Actions {
			opts = append(opts, x.Opts...)
		}
		words[key] = append(words[key], opts...)
	}
	var gopts []string
	for _, x := range a.global.Actions {
		gopts = append(gopts, x.Opts...)
	}
	keys := output.SortedKeys(words)
	if shell == "none" {
		for _, k := range keys {
			name := k
			if name == "" {
				name = "cmds"
				fmt.Fprintf(a.Stdout, "%s='%s'\n", name, strings.Join(append(append([]string{}, gopts...), words[k]...), " "))
				continue
			}
			fmt.Fprintf(a.Stdout, "cmds_%s='%s'\n", k, strings.Join(words[k], " "))
		}
		return 0
	}
	fmt.Fprintln(a.Stdout, "_openstack()\n{\n  local cur prev words\n  COMPREPLY=()\n  _get_comp_words_by_ref -n : cur prev words\n\n  # Command data:")
	for _, k := range keys {
		if k == "" {
			fmt.Fprintf(a.Stdout, "  cmds='%s'\n", strings.Join(append(append([]string{}, gopts...), words[k]...), " "))
		} else {
			fmt.Fprintf(a.Stdout, "  cmds_%s='%s'\n", k, strings.Join(words[k], " "))
		}
	}
	fmt.Fprint(a.Stdout, `
  dash=-
  underscore=_
  cmd=""
  words[0]=""
  completed="${cmds}"
  for var in "${words[@]:1}"
  do
    if [[ ${var} == -* ]] ; then
      break
    fi
    if [ -z "${cmd}" ] ; then
      proposed="${var}"
    else
      proposed="${cmd}_${var}"
    fi
    local i="cmds_${proposed}"
    i=${i//$dash/$underscore}
    local comp="${!i}"
    if [ -z "${comp}" ] ; then
      break
    fi
    if [[ ${comp} == -* ]] ; then
      if [[ ${cur} != -* ]] ; then
        completed=""
        break
      fi
    fi
    cmd="${proposed}"
    completed="${comp}"
  done

  if [ -z "${completed}" ] ; then
    COMPREPLY=( $( compgen -f -- "$cur" ) $( compgen -d -- "$cur" ) )
  else
    COMPREPLY=( $(compgen -W "${completed}" -- ${cur}) )
  fi
  return 0
}
complete -F _openstack openstack
`)
	return 0
}

func containsS(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

func (a *App) interactive() int {
	a.Interact = true
	in := bufio.NewScanner(os.Stdin)
	for {
		fmt.Fprint(a.Stdout, "(openstack) ")
		if !in.Scan() {
			fmt.Fprintln(a.Stdout)
			return 0
		}
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		if line == "quit" || line == "exit" || line == "EOF" {
			return 0
		}
		words, err := Shlex(line)
		if err != nil {
			fmt.Fprintln(a.Stderr, err)
			continue
		}
		a.runCommand(words)
	}
}

// Shlex splits a line like Python's shlex.split.
func Shlex(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inWord := false
	var quote rune
	esc := false
	for _, r := range s {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\\' && quote == '"' {
				esc = true
			} else {
				cur.WriteRune(r)
			}
		case r == '\\':
			esc = true
			inWord = true
		case r == '\'' || r == '"':
			quote = r
			inWord = true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("No closing quotation")
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, nil
}

// Commands returns all command names (for "command list").
func (a *App) Commands() []spec.Command {
	var out []spec.Command
	for _, n := range a.names {
		out = append(out, a.commands[n].Spec)
	}
	return out
}

// Unimplemented lists spec commands without a handler.
func Unimplemented() []string {
	var out []string
	for _, c := range spec.Commands() {
		if _, ok := handlers[c.Name]; !ok {
			out = append(out, c.Name)
		}
	}
	return out
}

// Rescope re-authenticates the session scoped to another project
// (openstacksdk connect_as_project).
func (a *App) Rescope(projectID string) error {
	cfg, err := a.Config()
	if err != nil {
		return err
	}
	nc := *cfg
	nc.Auth = map[string]string{}
	for k, v := range cfg.Auth {
		switch k {
		case "project_name", "project_domain_id", "project_domain_name", "domain_id", "domain_name", "system_scope":
			continue
		}
		nc.Auth[k] = v
	}
	nc.Auth["project_id"] = projectID
	s, err := cloud.NewSession(&nc, a.Opts.Bool("debug"))
	if err != nil {
		return err
	}
	if err := s.Authenticate(); err != nil {
		return err
	}
	a.session = s
	return nil
}
