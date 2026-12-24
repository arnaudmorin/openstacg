package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cloud"
)

// Runner runs commands in-process and sends raw API calls, sharing one
// authenticated session. It is safe for concurrent use.
type Runner struct{ app *App }

// Runner returns a runner sharing the configuration and session of c.
func (c *Ctx) Runner() (*Runner, error) {
	if _, err := c.app.Session(); err != nil {
		return nil, err
	}
	return &Runner{app: c.app}, nil
}

// NewRunner parses global flags and authenticates.
func NewRunner(globals []string) (*Runner, error) {
	p, err := parse(globals, globalFlags, nil)
	if err != nil {
		return nil, err
	}
	a := &App{Stdout: io.Discard, Stderr: os.Stderr}
	a.setup(p)
	a.color = false
	if _, err := a.Session(); err != nil {
		return nil, err
	}
	return &Runner{app: a}, nil
}

func (r *Runner) Session() *cloud.Session { return r.app.session }

// Config returns the resolved cloud configuration.
func (r *Runner) Config() *cloud.Config { return r.app.cfg }

var notInProcess = []string{"web", "console connect"}

// Exec runs a command line (without the program name). Commands with output
// get "-f json". Long commands report to progress.
func (r *Runner) Exec(argv []string, progress func(string)) (stdout, stderr []byte, code int) {
	var words []string
	for _, w := range argv {
		if strings.HasPrefix(w, "-") {
			break
		}
		words = append(words, w)
	}
	cmd, _ := find(words)
	switch {
	case cmd == nil:
		return nil, fmt.Appendf(nil, "unknown command %q", strings.Join(words, " ")), 2
	case contains(notInProcess, cmd.Name):
		return nil, fmt.Appendf(nil, "%s cannot run from the web UI", cmd.Name), 2
	case contains(argv, "-"), contains(argv, "--watch"):
		return nil, []byte("stdin and --watch are not available from the web UI"), 2
	}
	if err := r.app.session.Refresh(); err != nil {
		return nil, []byte(err.Error()), 1
	}
	if cmd.Out != OutNone {
		argv = append(argv[:len(argv):len(argv)], "-f", "json")
	}
	if progress == nil {
		progress = func(string) {}
	}
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, cfg: r.app.cfg, session: r.app.session, progress: progress}
	code = a.run(argv)
	return out.Bytes(), errOut.Bytes(), code
}

// Call sends a request to a service; rq.URL is relative to its endpoint.
func (r *Runner) Call(svc string, rq cloud.Req) (*cloud.Resp, error) {
	c, err := r.Ctx()
	if err != nil {
		return nil, err
	}
	return c.Do(svc, rq)
}

// Ctx returns a context to call the APIs without running a command.
func (r *Runner) Ctx() (*Ctx, error) {
	if err := r.app.session.Refresh(); err != nil {
		return nil, err
	}
	return &Ctx{app: r.app, p: r.app.global}, nil
}

type SpecArg struct {
	Name     string `json:"name"`
	Help     string `json:"help,omitempty"`
	Optional bool   `json:"optional,omitempty"`
	Many     bool   `json:"many,omitempty"`
}

type SpecFlag struct {
	Name     string   `json:"name"`
	Short    string   `json:"short,omitempty"`
	Help     string   `json:"help,omitempty"`
	Kind     string   `json:"kind"`
	Metavar  string   `json:"metavar,omitempty"`
	Default  string   `json:"default,omitempty"`
	Choices  []string `json:"choices,omitempty"`
	Required bool     `json:"required,omitempty"`
	Alias    string   `json:"alias,omitempty"`
	Implicit string   `json:"implicit,omitempty"`
}

type SpecCmd struct {
	Name  string     `json:"name"`
	Group string     `json:"group"`
	Help  string     `json:"help"`
	Out   string     `json:"out"`
	Args  []SpecArg  `json:"args"`
	Flags []SpecFlag `json:"flags"`
	Excl  [][]string `json:"excl,omitempty"`
	OneOf [][]string `json:"oneOf,omitempty"`
}

var kindNames = map[Kind]string{KStr: "str", KBool: "bool", KInt: "int", KList: "list", KKV: "kv"}

// Spec describes every registered command that can run in-process.
func Spec() []SpecCmd {
	out := make([]SpecCmd, 0, len(names))
	for _, n := range names {
		c := registry[n]
		if contains(notInProcess, c.Name) {
			continue
		}
		sc := SpecCmd{Name: c.Name, Group: c.group, Help: c.Help, Out: [...]string{"none", "list", "show"}[c.Out],
			Args: []SpecArg{}, Flags: []SpecFlag{}, Excl: c.Excl, OneOf: c.OneOf}
		for _, a := range c.Args {
			sc.Args = append(sc.Args, SpecArg{a.Name, a.Help, a.Optional, a.Many})
		}
		for _, f := range c.Flags {
			sc.Flags = append(sc.Flags, SpecFlag{Name: f.Name, Short: f.Short, Help: f.Help, Kind: kindNames[f.Kind],
				Metavar: f.Metavar, Default: f.Default, Choices: f.Choices, Required: f.Required, Alias: f.Alias,
				Implicit: f.Implicit})
		}
		out = append(out, sc)
	}
	return out
}
