// Package argparse implements the subset of Python's argparse semantics used
// by python-openstackclient, driven by the specs extracted from it, so that
// the Go client accepts exactly the same command lines.
package argparse

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopenstackclient/internal/spec"
)

type Parser struct {
	Prog        string
	Description string
	Actions     []spec.Action
	Mutex       []spec.Mutex
	// AllowUnknown makes Parse return unknown args instead of failing
	// (used for global options parsing).
	AllowUnknown bool
	// StopAtPositional stops parsing at the first positional token.
	StopAtPositional bool
	// NoAutoHelp: -h/--help is part of Actions (global parser)
	NoAutoHelp bool
}

// Error is an argparse usage error (exit status 2).
type Error struct {
	Prog  string
	Usage string
	Msg   string
}

func (e *Error) Error() string { return e.Msg }

type Result struct {
	V       map[string]any
	seen    map[string]bool
	Unknown []string
}

var negNum = regexp.MustCompile(`^-\d+$|^-\d*\.\d+$`)

func (p *Parser) optionByName(name string) (*spec.Action, string, error) {
	for i := range p.Actions {
		for _, o := range p.Actions[i].Opts {
			if o == name {
				return &p.Actions[i], o, nil
			}
		}
	}
	// unique prefix matching for long options (argparse allow_abbrev)
	if strings.HasPrefix(name, "--") {
		var matches []*spec.Action
		var mnames []string
		for i := range p.Actions {
			for _, o := range p.Actions[i].Opts {
				if strings.HasPrefix(o, "--") && strings.HasPrefix(o, name) {
					matches = append(matches, &p.Actions[i])
					mnames = append(mnames, o)
				}
			}
		}
		if len(matches) == 1 {
			return matches[0], mnames[0], nil
		}
		if len(matches) > 1 {
			return nil, "", fmt.Errorf("ambiguous option: %s could match %s", name, strings.Join(mnames, ", "))
		}
	}
	return nil, "", nil
}

func isOptionLike(tok string) bool {
	if !strings.HasPrefix(tok, "-") || tok == "-" {
		return false
	}
	if negNum.MatchString(tok) {
		return false
	}
	if strings.Contains(tok, " ") && !strings.HasPrefix(tok, "--") {
		return false
	}
	if strings.Contains(tok, " ") {
		// argparse: if it contains a space and is not a known option prefix
		eq := strings.Index(tok, "=")
		if eq < 0 || strings.Index(tok, " ") < eq {
			return false
		}
	}
	return true
}

func nargsOf(a *spec.Action) any {
	switch a.Kind {
	case "_StoreTrueAction", "_StoreFalseAction", "_StoreConstAction", "_CountAction",
		"_AppendConstAction", "NoneNICAction", "AutoNICAction", "_VersionAction", "_HelpAction":
		return 0
	}
	if a.Nargs == nil {
		return nil
	}
	if f, ok := a.Nargs.(float64); ok {
		return int(f)
	}
	return a.Nargs
}

func (p *Parser) Parse(args []string) (*Result, error) {
	r := &Result{V: map[string]any{}, seen: map[string]bool{}}
	// defaults
	for _, a := range p.Actions {
		if _, done := r.V[a.Dest]; done {
			continue
		}
		if a.Default != nil {
			if s, ok := a.Default.(string); ok && s == "==SUPPRESS==" {
				continue
			}
			r.V[a.Dest] = cloneDefault(a.Default)
			if f, ok := a.Default.(float64); ok && a.Type == "float" {
				r.V[a.Dest] = json.Number(pyFloatStr(f))
			}
		} else if _, ok := r.V[a.Dest]; !ok {
			r.V[a.Dest] = nil
		}
		if a.Kind == "NICAction" || a.Kind == "NoneNICAction" || a.Kind == "AutoNICAction" {
			if r.V[a.Dest] == nil {
				r.V[a.Dest] = []any{}
			}
		}
	}
	var positionals []string
	usedActs := map[*spec.Action]string{}
	i := 0
	onlyPos := false
	for i < len(args) {
		tok := args[i]
		i++
		if onlyPos {
			positionals = append(positionals, tok)
			continue
		}
		if tok == "--" {
			if p.AllowUnknown && !p.hasPositionals() {
				r.Unknown = append(r.Unknown, args[i-1:]...)
				break
			}
			onlyPos = true
			continue
		}
		if !isOptionLike(tok) {
			if p.StopAtPositional {
				r.Unknown = append(r.Unknown, args[i-1:]...)
				break
			}
			if p.AllowUnknown && !p.hasPositionals() {
				r.Unknown = append(r.Unknown, tok)
				continue
			}
			positionals = append(positionals, tok)
			continue
		}
		name, inline, hasInline := tok, "", false
		if strings.HasPrefix(tok, "--") {
			if k := strings.Index(tok, "="); k >= 0 {
				name, inline, hasInline = tok[:k], tok[k+1:], true
			}
		}
		act, optName, err := p.optionByName(name)
		if err != nil {
			return nil, p.err(err.Error())
		}
		if act == nil && !strings.HasPrefix(tok, "--") && len(tok) > 2 {
			// short option with attached value or combined flags
			if a2, o2, _ := p.optionByName(tok[:2]); a2 != nil {
				act, optName = a2, o2
				if nargsOf(a2) == 0 {
					// combined flags like -vvv
					rest := tok[2:]
					args = append(append(append([]string{}, args[:i]...), "-"+rest), args[i:]...)
				} else {
					inline, hasInline = tok[2:], true
				}
			}
		}
		if act == nil {
			if p.AllowUnknown {
				r.Unknown = append(r.Unknown, tok)
				if p.StopAtPositional {
					// unknown option: keep everything else for the command
					r.Unknown = append(r.Unknown, args[i:]...)
					break
				}
				continue
			}
			return nil, p.err("unrecognized arguments: " + tok)
		}
		// mutual exclusion
		for _, m := range p.Mutex {
			if !contains(m.Dests, act.Dest) {
				continue
			}
			for other, oname := range usedActs {
				if other != act && contains(m.Dests, other.Dest) {
					return nil, p.err(fmt.Sprintf("argument %s: not allowed with argument %s", strings.Join(act.Opts, "/"), strings.Join(other.Opts, "/")))
				}
				_ = oname
			}
		}
		usedActs[act] = optName
		var vals []string
		n := nargsOf(act)
		switch nv := n.(type) {
		case int:
			if nv == 0 {
				if hasInline {
					return nil, p.err(fmt.Sprintf("argument %s: ignored explicit argument '%s'", strings.Join(act.Opts, "/"), inline))
				}
			} else {
				if hasInline {
					vals = append(vals, inline)
				}
				for len(vals) < nv {
					if i >= len(args) || isOptionLike(args[i]) {
						return nil, p.err(fmt.Sprintf("argument %s: expected %d arguments", strings.Join(act.Opts, "/"), nv))
					}
					vals = append(vals, args[i])
					i++
				}
			}
		case nil:
			if hasInline {
				vals = []string{inline}
			} else {
				if i >= len(args) || (isOptionLike(args[i]) && args[i] != "--") || args[i] == "--" {
					return nil, p.err(fmt.Sprintf("argument %s: expected one argument", strings.Join(act.Opts, "/")))
				}
				vals = []string{args[i]}
				i++
			}
		case string:
			if hasInline {
				vals = []string{inline}
			} else {
				for i < len(args) && !isOptionLike(args[i]) && args[i] != "--" {
					vals = append(vals, args[i])
					i++
					if nv == "?" {
						break
					}
				}
			}
			if nv == "+" && len(vals) == 0 {
				return nil, p.err(fmt.Sprintf("argument %s: expected at least one argument", strings.Join(act.Opts, "/")))
			}
		}
		if err := p.apply(r, act, optName, vals, n); err != nil {
			return nil, err
		}
	}
	// positionals
	var pos []*spec.Action
	for i := range p.Actions {
		if len(p.Actions[i].Opts) == 0 {
			pos = append(pos, &p.Actions[i])
		}
	}
	mins := make([]int, len(pos))
	total := 0
	for k, a := range pos {
		switch nv := nargsOf(a).(type) {
		case nil:
			mins[k] = 1
		case int:
			mins[k] = nv
		case string:
			if nv == "+" {
				mins[k] = 1
			}
		}
		total += mins[k]
	}
	idx := 0
	remainingMin := total
	for k, a := range pos {
		remainingMin -= mins[k]
		avail := len(positionals) - idx - remainingMin
		var take []string
		switch nv := nargsOf(a).(type) {
		case nil:
			if avail < 1 {
				return nil, p.missing(pos[k:])
			}
			take = positionals[idx : idx+1]
		case int:
			if avail < nv {
				return nil, p.missing(pos[k:])
			}
			take = positionals[idx : idx+nv]
		case string:
			switch nv {
			case "?":
				if avail >= 1 {
					take = positionals[idx : idx+1]
				}
			case "*", "+":
				if nv == "+" && avail < 1 {
					return nil, p.missing(pos[k:])
				}
				if avail > 0 {
					take = positionals[idx : idx+avail]
				}
			case "...", "A...":
				take = positionals[idx:]
			}
		}
		idx += len(take)
		if len(take) == 0 {
			if s, ok := nargsOf(a).(string); ok && (s == "?" || s == "*") {
				if s == "*" && a.Default == nil {
					r.V[a.Dest] = []any{}
				}
				continue
			}
		}
		if err := p.apply(r, a, a.Dest, take, nargsOf(a)); err != nil {
			return nil, err
		}
	}
	if idx < len(positionals) {
		if p.AllowUnknown {
			r.Unknown = append(r.Unknown, positionals[idx:]...)
		} else {
			return nil, p.err("unrecognized arguments: " + strings.Join(positionals[idx:], " "))
		}
	}
	// required options
	var missing []string
	for _, a := range p.Actions {
		if a.Required && len(a.Opts) > 0 && !r.seen[a.Dest] {
			missing = append(missing, strings.Join(a.Opts, "/"))
		}
	}
	if len(missing) > 0 {
		return nil, p.err("the following arguments are required: " + strings.Join(missing, ", "))
	}
	for _, m := range p.Mutex {
		if m.Required {
			found := false
			var names []string
			for _, d := range m.Dests {
				if r.seen[d] {
					found = true
				}
				for _, a := range p.Actions {
					if a.Dest == d && a.Help != "==SUPPRESS==" {
						names = append(names, a.Opts[len(a.Opts)-1])
					}
				}
			}
			if !found {
				return nil, p.err("one of the arguments " + strings.Join(uniq(names), " ") + " is required")
			}
		}
	}
	return r, nil
}

func (p *Parser) hasPositionals() bool {
	for _, a := range p.Actions {
		if len(a.Opts) == 0 {
			return true
		}
	}
	return false
}

func uniq(s []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func (p *Parser) findByDest(dest, opt string) *spec.Action {
	for i := range p.Actions {
		if p.Actions[i].Dest == dest && contains(p.Actions[i].Opts, opt) {
			return &p.Actions[i]
		}
	}
	return nil
}

func (p *Parser) missing(pos []*spec.Action) error {
	var names []string
	for _, a := range pos {
		if s, ok := nargsOf(a).(string); ok && (s == "?" || s == "*") {
			continue
		}
		names = append(names, metavarOf(a))
	}
	return p.err("the following arguments are required: " + strings.Join(names, ", "))
}

func (p *Parser) err(msg string) error {
	return &Error{Prog: p.Prog, Usage: p.Usage(), Msg: msg}
}

func cloneDefault(v any) any {
	switch t := v.(type) {
	case []any:
		return append([]any{}, t...)
	case map[string]any:
		m := map[string]any{}
		for k, x := range t {
			m[k] = x
		}
		return m
	case float64:
		if t == float64(int(t)) {
			return int(t)
		}
	}
	return v
}

func contains(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

func (p *Parser) convert(a *spec.Action, opt, v string) (any, error) {
	var out any = v
	switch a.Type {
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, p.err(fmt.Sprintf("argument %s: invalid int value: '%s'", argName(a), v))
		}
		out = n
	case "float":
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, p.err(fmt.Sprintf("argument %s: invalid float value: '%s'", argName(a), v))
		}
		out = json.Number(pyFloatStr(f))
	case "convert_to_lowercase":
		out = strings.ToLower(v)
	case "upper":
		out = strings.ToUpper(v)
	case "convert_ipvx_case":
		if strings.ToLower(v) == "ipv4" {
			out = "IPv4"
		} else if strings.ToLower(v) == "ipv6" {
			out = "IPv6"
		}
	case "<lambda>", "":
	}
	if len(a.Choices) > 0 {
		ok := false
		var cs []string
		for _, c := range a.Choices {
			cs = append(cs, "'"+fmt.Sprint(c)+"'")
			if fmt.Sprint(c) == fmt.Sprint(out) {
				ok = true
			}
		}
		if !ok {
			return nil, p.err(fmt.Sprintf("argument %s: invalid choice: '%v' (choose from %s)", argName(a), out, strings.Join(cs, ", ")))
		}
	}
	return out, nil
}

func argName(a *spec.Action) string {
	if len(a.Opts) > 0 {
		return strings.Join(a.Opts, "/")
	}
	return metavarOf(a)
}

func (p *Parser) aerr(a *spec.Action, msg string) error {
	return p.err(fmt.Sprintf("argument %s: %s", argName(a), msg))
}

func (p *Parser) apply(r *Result, a *spec.Action, opt string, vals []string, n any) error {
	r.seen[a.Dest] = true
	conv := func() ([]any, error) {
		out := make([]any, 0, len(vals))
		for _, v := range vals {
			c, err := p.convert(a, opt, v)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		return out, nil
	}
	single := func() (any, error) {
		cv, err := conv()
		if err != nil {
			return nil, err
		}
		switch nv := n.(type) {
		case nil:
			return cv[0], nil
		case string:
			if nv == "?" {
				if len(cv) == 0 {
					return a.Const, nil
				}
				return cv[0], nil
			}
			return cv, nil
		default:
			return cv, nil
		}
	}
	switch a.Kind {
	case "", "_StoreAction":
		v, err := single()
		if err != nil {
			return err
		}
		r.V[a.Dest] = v
	case "_StoreTrueAction":
		r.V[a.Dest] = true
	case "_StoreFalseAction":
		r.V[a.Dest] = false
	case "_StoreConstAction":
		r.V[a.Dest] = cloneDefault(a.Const)
	case "_CountAction":
		c, _ := r.V[a.Dest].(int)
		r.V[a.Dest] = c + 1
	case "_AppendAction":
		v, err := single()
		if err != nil {
			return err
		}
		l, _ := r.V[a.Dest].([]any)
		r.V[a.Dest] = append(append([]any{}, l...), v)
	case "_AppendConstAction":
		l, _ := r.V[a.Dest].([]any)
		r.V[a.Dest] = append(l, a.Const)
	case "_VersionAction", "_HelpAction":
		r.V[a.Dest] = true
	case "_CommaListAction":
		r.V[a.Dest] = toAny(strings.Split(vals[0], ","))
	case "NonNegativeAction":
		x, err := strconv.Atoi(vals[0])
		if err != nil || x < 0 {
			return p.aerr(a, fmt.Sprintf("%s expected a non-negative integer", opt))
		}
		v, _ := single()
		r.V[a.Dest] = v
	case "PercentAction":
		x, err := strconv.Atoi(vals[0])
		if err != nil || x <= 0 || x > 100 {
			return p.aerr(a, "Must be between 0 and 100")
		}
		r.V[a.Dest] = x
	case "RangeAction":
		parts := strings.Split(vals[0], ":")
		var lo, hi int
		var err1, err2 error
		switch len(parts) {
		case 1:
			lo, err1 = strconv.Atoi(parts[0])
			hi = lo
		case 2:
			lo, err1 = strconv.Atoi(parts[0])
			hi, err2 = strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil && lo > hi {
				return p.aerr(a, fmt.Sprintf("Invalid range, %s is not less than %s", parts[0], parts[1]))
			}
		default:
			return p.aerr(a, "Invalid range, too many values")
		}
		if err1 != nil || err2 != nil {
			return p.aerr(a, fmt.Sprintf("invalid literal for int() with base 10: '%s'", vals[0]))
		}
		r.V[a.Dest] = []any{lo, hi}
	case "KeyValueAction", "KeyValueAppendAction", "KeyValueHintAction":
		v := vals[0]
		d, _ := r.V[a.Dest].(map[string]any)
		if d == nil {
			d = map[string]any{}
		}
		k, val, ok := strings.Cut(v, "=")
		if !ok {
			return p.aerr(a, "Expected 'key=value' type, but got: "+v)
		}
		if k == "" {
			return p.aerr(a, "Property key must be specified: "+v)
		}
		appendMode := a.Kind == "KeyValueAppendAction" ||
			(a.Kind == "KeyValueHintAction" && (strings.HasPrefix(v, "same_host") || strings.HasPrefix(v, "different_host")))
		if appendMode {
			l, _ := d[k].([]any)
			d[k] = append(l, val)
		} else {
			d[k] = val
		}
		r.V[a.Dest] = d
	case "JSONKeyValueAction":
		d, _ := r.V[a.Dest].(map[string]any)
		if d == nil {
			d = map[string]any{}
		}
		var j map[string]any
		if err := json.Unmarshal([]byte(vals[0]), &j); err == nil {
			for k, x := range j {
				d[k] = x
			}
		} else if k, v, ok := strings.Cut(vals[0], "="); ok {
			d[k] = v
		} else {
			return p.aerr(a, fmt.Sprintf("Expected '<key>=<value>' or JSON data for option %s, but encountered JSON parsing error: %v", opt, err))
		}
		r.V[a.Dest] = d
	case "MultiKeyValueAction", "MultiKeyValueCommaAction", "BDMAction":
		l, _ := r.V[a.Dest].([]any)
		var params map[string]any
		if a.Kind == "BDMAction" {
			if data, err := os.ReadFile(vals[0]); err == nil {
				if err := json.Unmarshal(data, &params); err != nil {
					return p.aerr(a, err.Error())
				}
			}
		}
		if params == nil {
			params = map[string]any{}
			key := ""
			for _, kv := range strings.Split(vals[0], ",") {
				if k, v, ok := strings.Cut(kv, "="); ok {
					if k == "" {
						if a.Kind == "MultiKeyValueCommaAction" {
							return p.aerr(a, "A key must be specified before '=': "+kv)
						}
						return p.aerr(a, "Each property key must be specified: "+kv)
					}
					params[k] = v
					key = k
				} else if a.Kind == "MultiKeyValueCommaAction" {
					if prev, ok := params[key]; ok {
						params[key] = prev.(string) + "," + kv
					} else {
						return p.aerr(a, "A key=value pair is required: "+kv)
					}
				} else {
					return p.aerr(a, "Expected comma separated 'key=value' pairs, but got: "+kv)
				}
			}
		}
		req, opt2 := a.RequiredKeys, a.OptionalKeys
		if a.Kind == "BDMAction" {
			req = nil
			opt2 = []string{"uuid", "source_type", "destination_type", "disk_bus", "device_type", "device_name", "volume_size", "guest_format", "boot_index", "delete_on_termination", "tag", "volume_type"}
		}
		valid := append(append([]string{}, req...), opt2...)
		if len(valid) > 0 {
			var invalid []string
			keys := sortedKeys(params)
			for _, k := range keys {
				if !contains(valid, k) {
					invalid = append(invalid, k)
				}
			}
			if len(invalid) > 0 {
				return p.aerr(a, fmt.Sprintf("Invalid keys %s specified.\nValid keys are: %s", strings.Join(invalid, ", "), strings.Join(valid, ", ")))
			}
		}
		var miss []string
		for _, k := range req {
			if _, ok := params[k]; !ok {
				miss = append(miss, k)
			}
		}
		if len(miss) > 0 {
			return p.aerr(a, fmt.Sprintf("Missing required keys %s.\nRequired keys are: %s", strings.Join(miss, ", "), strings.Join(req, ", ")))
		}
		r.V[a.Dest] = append(l, params)
	case "NoneNICAction":
		l, _ := r.V[a.Dest].([]any)
		r.V[a.Dest] = append(l, "none")
	case "AutoNICAction":
		l, _ := r.V[a.Dest].([]any)
		r.V[a.Dest] = append(l, "auto")
	case "NICAction":
		l, _ := r.V[a.Dest].([]any)
		v := vals[0]
		key := ""
		switch {
		case contains(a.Opts, "--network"):
			key = "net-id"
		case contains(a.Opts, "--port"):
			key = "port-id"
		}
		if key != "" {
			if strings.ContainsAny(v, ",=") {
				return p.aerr(a, fmt.Sprintf("Invalid argument %s; characters ',' and '=' are not allowed", v))
			}
			v = key + "=" + v
		} else if v == "auto" || v == "none" {
			r.V[a.Dest] = append(l, v)
			return nil
		}
		info := map[string]any{"net-id": "", "port-id": "", "v4-fixed-ip": "", "v6-fixed-ip": ""}
		for _, kv := range strings.Split(v, ",") {
			k, val, _ := strings.Cut(kv, "=")
			_, known := info[k]
			if (!known && k != "tag") || val == "" {
				return p.aerr(a, fmt.Sprintf("Invalid argument %s; argument must be of form 'net-id=net-uuid,port-id=port-uuid,v4-fixed-ip=ip-addr,v6-fixed-ip=ip-addr,tag=tag'", v))
			}
			info[k] = val
		}
		if info["net-id"] != "" && info["port-id"] != "" {
			return p.aerr(a, fmt.Sprintf("Invalid argument %s; either 'network' or 'port' should be specified but not both", v))
		}
		if info["v4-fixed-ip"] != "" && info["v6-fixed-ip"] != "" {
			return p.aerr(a, fmt.Sprintf("Invalid argument %s; either 'v4-fixed-ip' or 'v6-fixed-ip' should be specified but not both", v))
		}
		r.V[a.Dest] = append(l, info)
	case "BDMLegacyAction":
		l, _ := r.V[a.Dest].([]any)
		v := vals[0]
		dev, dm, _ := strings.Cut(v, "=")
		var parts []string
		if dm != "" {
			parts = strings.Split(dm, ":")
		}
		if dev == "" || len(parts) == 0 || len(parts) > 4 {
			return p.aerr(a, fmt.Sprintf("Invalid argument %s; argument must be of form 'dev-name=id[:type[:size[:delete-on-terminate]]]'", v))
		}
		m := map[string]any{"device_name": dev, "uuid": parts[0], "source_type": "volume", "destination_type": "volume"}
		if len(parts) > 1 && parts[1] != "" {
			if !contains([]string{"volume", "snapshot", "image"}, parts[1]) {
				return p.aerr(a, fmt.Sprintf("Invalid argument %s; 'type' must be one of: volume, snapshot, image", v))
			}
			m["source_type"] = parts[1]
		}
		if len(parts) > 2 && parts[2] != "" {
			m["volume_size"] = parts[2]
		}
		if len(parts) > 3 && parts[3] != "" {
			m["delete_on_termination"] = parts[3]
		}
		r.V[a.Dest] = append(l, m)
	default:
		v, err := single()
		if err != nil {
			return err
		}
		r.V[a.Dest] = v
	}
	return nil
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---- accessors ----

func (r *Result) Raw(d string) any { return r.V[d] }

// Seen reports whether the option was given on the command line.
func (r *Result) Seen(d string) bool { return r.seen[d] }

// IsSet reports whether the value is not None (Python "is not None").
func (r *Result) IsSet(d string) bool { return r.V[d] != nil }

// Truthy mimics Python truthiness of the parsed value.
func (r *Result) Truthy(d string) bool { return Truthy(r.V[d]) }

func Truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case int:
		return t != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	case json.Number:
		f, err := t.Float64()
		return err != nil || f != 0
	}
	return true
}

func (r *Result) Str(d string) string {
	switch t := r.V[d].(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func (r *Result) Bool(d string) bool {
	b, _ := r.V[d].(bool)
	return b
}

func (r *Result) Int(d string) int {
	switch t := r.V[d].(type) {
	case int:
		return t
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(t)
		return n
	}
	return 0
}

func (r *Result) List(d string) []string {
	switch t := r.V[d].(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	case string:
		return []string{t}
	}
	return nil
}

func (r *Result) Dict(d string) map[string]any {
	m, _ := r.V[d].(map[string]any)
	return m
}

func (r *Result) DictList(d string) []map[string]any {
	l, _ := r.V[d].([]any)
	var out []map[string]any
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (r *Result) Set(d string, v any) { r.V[d] = v }

func pyFloatStr(f float64) string {
	if f == float64(int64(f)) && f < 1e16 && f > -1e16 {
		return strconv.FormatFloat(f, 'f', 1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
