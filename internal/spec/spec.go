// Package spec embeds the command-line surface of python-openstackclient
// (option names, help, metavars, defaults...) extracted by tools/dump.py.
package spec

import (
	_ "embed"
	"encoding/json"
)

//go:embed commands.json
var commandsJSON []byte

//go:embed globals.json
var globalsJSON []byte

type Action struct {
	Opts         []string `json:"opts"`
	Dest         string   `json:"dest"`
	Kind         string   `json:"kind"`
	Nargs        any      `json:"nargs"`
	Metavar      any      `json:"metavar"`
	Help         string   `json:"help"`
	Choices      []any    `json:"choices"`
	Required     bool     `json:"required"`
	Default      any      `json:"default"`
	Const        any      `json:"const"`
	Type         string   `json:"type"`
	RequiredKeys []string `json:"required_keys"`
	OptionalKeys []string `json:"optional_keys"`
	Group        string   `json:"-"`
}

type Mutex struct {
	Required bool     `json:"required"`
	Dests    []string `json:"dests"`
}

type Command struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"` // lister, show, command
	Group       string   `json:"group"`
	Module      string   `json:"module"`
	Description string   `json:"description"`
	Actions     []Action `json:"actions"`
	Mutex       []Mutex  `json:"mutex"`
}

type Globals struct {
	Description string   `json:"description"`
	Actions     []Action `json:"actions"`
	Mutex       []Mutex  `json:"mutex"`
}

func Commands() []Command {
	var c []Command
	if err := json.Unmarshal(commandsJSON, &c); err != nil {
		panic(err)
	}
	return c
}

func GlobalOptions() Globals {
	var g Globals
	if err := json.Unmarshal(globalsJSON, &g); err != nil {
		panic(err)
	}
	return g
}

// Formatter options added by cliff depending on the command kind.
func ListerActions() []Action {
	return []Action{
		{Opts: []string{"-f", "--format"}, Dest: "formatter", Choices: []any{"csv", "json", "table", "value", "yaml"}, Default: "table", Help: "the output format, defaults to table", Metavar: "{csv,json,table,value,yaml}", Group: "output formatters"},
		{Opts: []string{"-c", "--column"}, Dest: "columns", Kind: "_AppendAction", Metavar: "COLUMN", Help: "specify the column(s) to include, can be repeated to show multiple columns", Group: "output formatters"},
		{Opts: []string{"--quote"}, Dest: "quote_mode", Choices: []any{"all", "minimal", "none", "nonnumeric"}, Default: "nonnumeric", Help: "when to include quotes, defaults to nonnumeric", Metavar: "{all,minimal,none,nonnumeric}", Group: "CSV Formatter"},
		{Opts: []string{"--noindent"}, Dest: "noindent", Kind: "_StoreTrueAction", Help: "whether to disable indenting the JSON", Group: "json formatter"},
		{Opts: []string{"--max-width"}, Dest: "max_width", Type: "int", Metavar: "<integer>", Help: "Maximum display width, <1 to disable. You can also use the CLIFF_MAX_TERM_WIDTH environment variable, but the parameter takes precedence.", Group: "table formatter"},
		{Opts: []string{"--fit-width"}, Dest: "fit_width", Kind: "_StoreTrueAction", Help: "Fit the table to the display width. Implied if --max-width greater than 0. Set the environment variable CLIFF_FIT_WIDTH=1 to always enable", Group: "table formatter"},
		{Opts: []string{"--print-empty"}, Dest: "print_empty", Kind: "_StoreTrueAction", Help: "Print empty table if there is no data to show.", Group: "table formatter"},
		{Opts: []string{"--sort-column"}, Dest: "sort_columns", Kind: "_AppendAction", Metavar: "SORT_COLUMN", Help: "specify the column(s) to sort the data (columns specified first have a priority, non-existing columns are ignored), column names are case-insensitive and accept underscores for spaces, can be repeated", Group: "output formatters"},
		{Opts: []string{"--sort-ascending"}, Dest: "sort_direction", Kind: "_StoreConstAction", Const: "asc", Help: "sort the column(s) in ascending order", Group: "output formatters"},
		{Opts: []string{"--sort-descending"}, Dest: "sort_direction", Kind: "_StoreConstAction", Const: "desc", Help: "sort the column(s) in descending order", Group: "output formatters"},
	}
}

func ShowActions() []Action {
	return []Action{
		{Opts: []string{"-f", "--format"}, Dest: "formatter", Choices: []any{"json", "shell", "table", "value", "yaml"}, Default: "table", Help: "the output format, defaults to table", Metavar: "{json,shell,table,value,yaml}", Group: "output formatters"},
		{Opts: []string{"-c", "--column"}, Dest: "columns", Kind: "_AppendAction", Metavar: "COLUMN", Help: "specify the column(s) to include, can be repeated to show multiple columns", Group: "output formatters"},
		{Opts: []string{"--noindent"}, Dest: "noindent", Kind: "_StoreTrueAction", Help: "whether to disable indenting the JSON", Group: "json formatter"},
		{Opts: []string{"--prefix"}, Dest: "prefix", Default: "", Metavar: "PREFIX", Help: "add a prefix to all variable names", Group: "shell formatter"},
		{Opts: []string{"--variable"}, Dest: "variables", Kind: "_AppendAction", Metavar: "VARIABLE", Help: "==SUPPRESS==", Group: "shell formatter"},
		{Opts: []string{"--max-width"}, Dest: "max_width", Type: "int", Metavar: "<integer>", Help: "Maximum display width, <1 to disable. You can also use the CLIFF_MAX_TERM_WIDTH environment variable, but the parameter takes precedence.", Group: "table formatter"},
		{Opts: []string{"--fit-width"}, Dest: "fit_width", Kind: "_StoreTrueAction", Help: "Fit the table to the display width. Implied if --max-width greater than 0. Set the environment variable CLIFF_FIT_WIDTH=1 to always enable", Group: "table formatter"},
		{Opts: []string{"--print-empty"}, Dest: "print_empty", Kind: "_StoreTrueAction", Help: "Print empty table if there is no data to show.", Group: "table formatter"},
	}
}

//go:embed sdk.json
var sdkJSON []byte

// SDKAttr is an openstacksdk resource attribute: [attr, server name, kind, default]
type SDKResource struct {
	Attrs    [][]any `json:"attrs"`
	Unknown  bool    `json:"unknown"`
	BasePath string  `json:"base_path"`
	Key      any     `json:"key"`
	Keys     any     `json:"keys"`
	MaxMV    any     `json:"max_mv"`
}

var sdkRes map[string]SDKResource

func SDK(name string) SDKResource {
	if sdkRes == nil {
		if err := json.Unmarshal(sdkJSON, &sdkRes); err != nil {
			panic(err)
		}
	}
	r, ok := sdkRes[name]
	if !ok {
		panic("unknown sdk resource " + name)
	}
	return r
}

// SDKAll returns all SDK resources.
func SDKAll() map[string]SDKResource {
	SDK("compute.Flavor")
	return sdkRes
}
