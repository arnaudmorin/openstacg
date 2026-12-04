// Package cli is the command framework: registry, flag parsing, help,
// request helpers and output rendering.
package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type Kind int

const (
	KStr Kind = iota
	KBool
	KInt
	KList // repeatable
	KKV   // repeatable key=value
)

type Flag struct {
	Name     string
	Short    string
	Help     string
	Metavar  string
	Kind     Kind
	Default  string
	Choices  []string
	Required bool
	Fold     bool // value upper-cased before the choice check
	Alias    string
	Implicit string // value used when the flag is given without one
}

func Str(name, help string) Flag  { return Flag{Name: name, Help: help, Kind: KStr} }
func Bool(name, help string) Flag { return Flag{Name: name, Help: help, Kind: KBool} }
func Int(name, help string) Flag  { return Flag{Name: name, Help: help, Kind: KInt} }
func List(name, help string) Flag { return Flag{Name: name, Help: help, Kind: KList} }
func KV(name, help string) Flag   { return Flag{Name: name, Help: help, Kind: KKV, Metavar: "key=value"} }

func (f Flag) Meta(m string) Flag     { f.Metavar = m; return f }
func (f Flag) Req() Flag              { f.Required = true; return f }
func (f Flag) Def(v string) Flag      { f.Default = v; return f }
func (f Flag) OneOf(c ...string) Flag { f.Choices = c; return f }
func (f Flag) Sh(s string) Flag       { f.Short = s; return f }
func (f Flag) Upper() Flag            { f.Fold = true; return f }
func (f Flag) Opt(v string) Flag      { f.Implicit = v; return f }
func (f Flag) AliasOf(n string) Flag  { f.Alias = n; f.Help = "Alias of --" + n; return f }
func (f Flag) takesValue() bool       { return f.Kind != KBool }
func (f Flag) meta() string {
	if f.Metavar != "" {
		return f.Metavar
	}
	if len(f.Choices) > 0 {
		return strings.Join(f.Choices, "|")
	}
	n := f.Name
	if i := strings.LastIndex(n, "-"); i >= 0 {
		n = n[i+1:]
	}
	return "<" + n + ">"
}

// Arg is a positional argument.
type Arg struct {
	Name     string
	Help     string
	Optional bool
	Many     bool
}

func Pos(name, help string) Arg     { return Arg{Name: name, Help: help} }
func PosOpt(name, help string) Arg  { return Arg{Name: name, Help: help, Optional: true} }
func PosMany(name, help string) Arg { return Arg{Name: name, Help: help, Many: true} }
func PosAny(name, help string) Arg  { return Arg{Name: name, Help: help, Many: true, Optional: true} }

func (a Arg) usage() string {
	s := "<" + a.Name + ">"
	if a.Many {
		s += "..."
	}
	if a.Optional {
		s = "[" + s + "]"
	}
	return s
}

// Output kinds; they add the matching output flags.
const (
	OutNone = iota
	OutList
	OutShow
)

type Cmd struct {
	Name   string
	Help   string
	Args   []Arg
	Flags  []Flag
	Excl   [][]string // mutually exclusive flag names
	OneOf  [][]string // exactly one of these flags is required
	Out    int
	NoAuth bool
	Run    func(*Ctx) error
	group  string
}

var (
	registry = map[string]*Cmd{}
	names    []string
)

// Register adds commands under a help group (e.g. "compute").
func Register(group string, cmds ...Cmd) {
	for _, c := range cmds {
		if _, dup := registry[c.Name]; dup {
			panic("duplicate command " + c.Name)
		}
		c := c
		c.group = group
		registry[c.Name] = &c
		names = append(names, c.Name)
	}
	sort.Strings(names)
}

// Commands returns the registered command names, sorted.
func Commands() []string { return names }

// Group returns the help group of a command.
func Group(name string) string {
	if c := registry[name]; c != nil {
		return c.group
	}
	return ""
}

var outputFlags = []Flag{
	Str("format", "Output format").Sh("f").OneOf("table", "json", "yaml", "value"),
	List("column", "Column to show (repeatable)").Sh("c").Meta("<column>"),
}

var listFlags = []Flag{
	List("sort-column", "Sort by this column (repeatable)").Meta("<column>"),
	Bool("sort-descending", "Sort in descending order"),
	Int("watch", "Refresh the list every <seconds> (default 1) until interrupted").Opt("1").Meta("[<seconds>]"),
}

func (c *Cmd) allFlags() []Flag {
	fs := append([]Flag{}, c.Flags...)
	if c.Out != OutNone {
		fs = append(fs, outputFlags...)
	}
	if c.Out == OutList {
		fs = append(fs, listFlags...)
	}
	return fs
}

type parsed struct {
	order [][2]string
	vals  map[string][]string
	set   map[string]bool
	args  map[string][]string
}

type ParseError struct{ Msg string }

func (e *ParseError) Error() string { return e.Msg }

func perr(f string, a ...any) error { return &ParseError{fmt.Sprintf(f, a...)} }

// lookup also accepts an unambiguous prefix of a long flag, as argparse does.
func lookup(fs []Flag, tok string) (Flag, bool) {
	for _, f := range fs {
		if tok == "--"+f.Name || (f.Short != "" && tok == "-"+f.Short) {
			return f, true
		}
	}
	if m := prefixed(fs, tok); len(m) == 1 {
		return m[0], true
	}
	return Flag{}, false
}

func prefixed(fs []Flag, tok string) []Flag {
	var out []Flag
	seen := map[string]bool{}
	if !strings.HasPrefix(tok, "--") || len(tok) < 3 {
		return nil
	}
	for _, f := range fs {
		if !strings.HasPrefix("--"+f.Name, tok) {
			continue
		}
		key := f.Name
		if f.Alias != "" {
			key = f.Alias
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	return out
}

// parse parses argv against flags (command flags first, then globals) and
// positional args.
func parse(argv []string, flags []Flag, args []Arg) (*parsed, error) {
	p := &parsed{vals: map[string][]string{}, set: map[string]bool{}, args: map[string][]string{}}
	var pos []string
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if tok == "--" {
			pos = append(pos, argv[i+1:]...)
			break
		}
		_, isFlag := lookup(flags, strings.SplitN(tok, "=", 2)[0])
		if len(tok) < 2 || tok[0] != '-' || (isNumber(tok) && !isFlag) {
			pos = append(pos, tok)
			continue
		}
		name, val, hasVal := strings.Cut(tok, "=")
		f, ok := lookup(flags, name)
		if !ok {
			if m := prefixed(flags, name); len(m) > 1 {
				names := make([]string, len(m))
				for i, f := range m {
					names[i] = "--" + f.Name
				}
				return nil, perr("ambiguous flag %s: could match %s", name, strings.Join(names, ", "))
			}
			return nil, perr("unknown flag %s%s", name, suggestFlag(flags, name))
		}
		if !f.takesValue() {
			if hasVal {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return nil, perr("flag %s takes no value", name)
				}
				if !b {
					delete(p.set, f.Name)
					delete(p.vals, f.Name)
					continue
				}
			}
			p.vals[f.Name] = []string{"true"}
			p.set[f.Name] = true
			p.order = append(p.order, [2]string{f.Name, ""})
			continue
		}
		if !hasVal && f.Implicit != "" {
			val = f.Implicit
			if _, err := strconv.Atoi(argv[min(i+1, len(argv)-1)]); err == nil && i+1 < len(argv) {
				i++
				val = argv[i]
			}
		} else if !hasVal {
			if i+1 >= len(argv) {
				return nil, perr("flag %s needs a value", name)
			}
			i++
			val = argv[i]
		}
		switch f.Kind {
		case KInt:
			if _, err := strconv.Atoi(val); err != nil {
				return nil, perr("flag %s: %q is not an integer", name, val)
			}
		case KKV:
			if !strings.Contains(val, "=") {
				return nil, perr("flag %s: expected key=value, got %q", name, val)
			}
		}
		if f.Fold {
			val = strings.ToUpper(val)
		}
		if len(f.Choices) > 0 && !contains(f.Choices, val) {
			return nil, perr("flag %s: %q is not one of %s", name, val, strings.Join(f.Choices, ", "))
		}
		if f.Kind == KList || f.Kind == KKV {
			p.vals[f.Name] = append(p.vals[f.Name], val)
		} else {
			p.vals[f.Name] = []string{val}
		}
		p.set[f.Name] = true
		p.order = append(p.order, [2]string{f.Name, val})
	}
	for _, f := range flags {
		if f.Required && !p.set[f.Name] {
			return nil, perr("missing required flag --%s", f.Name)
		}
		if !p.set[f.Name] && f.Default != "" {
			p.vals[f.Name] = []string{f.Default}
		}
	}
	for i, a := range args {
		switch {
		case a.Many:
			rest := len(args) - i - 1
			n := len(pos) - rest
			if n < 1 && !a.Optional {
				return nil, perr("missing argument <%s>", a.Name)
			}
			if n > 0 {
				p.args[a.Name] = pos[:n]
				pos = pos[n:]
			}
		case len(pos) > 0:
			p.args[a.Name] = pos[:1]
			pos = pos[1:]
		case !a.Optional:
			return nil, perr("missing argument <%s>", a.Name)
		}
	}
	if len(pos) > 0 {
		return nil, perr("unexpected argument %q", pos[0])
	}
	return p, nil
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func contains(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

func suggestFlag(fs []Flag, name string) string {
	n := strings.TrimLeft(name, "-")
	best, bestD := "", 3
	for _, f := range fs {
		if d := distance(n, f.Name); d < bestD {
			best, bestD = f.Name, d
		}
	}
	if best == "" {
		return ""
	}
	return " (did you mean --" + best + "?)"
}

func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// find resolves command words; each word may be a unique prefix.
func find(words []string) (*Cmd, int) {
	for n := len(words); n > 0; n-- {
		if c, ok := registry[strings.Join(words[:n], " ")]; ok {
			return c, n
		}
		var cand *Cmd
		count := 0
		for _, name := range names {
			parts := strings.Fields(name)
			if len(parts) != n {
				continue
			}
			ok := true
			for k := 0; k < n && ok; k++ {
				ok = strings.HasPrefix(parts[k], words[k])
			}
			if ok {
				cand = registry[name]
				count++
			}
		}
		if count == 1 {
			return cand, n
		}
	}
	return nil, 0
}

func matching(prefix []string) []string {
	var out []string
	for _, name := range names {
		parts := strings.Fields(name)
		if len(parts) < len(prefix) {
			continue
		}
		ok := true
		for k := range prefix {
			if k == len(prefix)-1 {
				ok = ok && strings.HasPrefix(parts[k], prefix[k])
			} else {
				ok = ok && parts[k] == prefix[k]
			}
		}
		if ok {
			out = append(out, name)
		}
	}
	return out
}
