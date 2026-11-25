package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"gopenstackclient/internal/argparse"

	"gopkg.in/yaml.v3"
)

// Lister is the result of a cliff Lister command.
type Lister struct {
	Columns []string
	Rows    [][]any
	NoSort  bool // need_sort_by_cliff == False
}

// ShowOne is the result of a cliff ShowOne command.
type ShowOne struct {
	Columns []string
	Values  []any
}

// Opts are the cliff formatter options.
type Opts struct {
	Format      string
	Columns     []string
	Quote       string
	NoIndent    bool
	MaxWidth    int
	FitWidth    bool
	PrintEmpty  bool
	SortColumns []string
	SortDir     string
	Prefix      string
	Variables   []string
}

func OptsFromArgs(r *argparse.Result) Opts {
	o := Opts{
		Format:      r.Str("formatter"),
		Columns:     r.List("columns"),
		Quote:       r.Str("quote_mode"),
		NoIndent:    r.Bool("noindent"),
		FitWidth:    r.Bool("fit_width"),
		PrintEmpty:  r.Bool("print_empty"),
		SortColumns: r.List("sort_columns"),
		SortDir:     r.Str("sort_direction"),
		Prefix:      r.Str("prefix"),
		Variables:   r.List("variables"),
	}
	if r.Seen("max_width") {
		o.MaxWidth = r.Int("max_width")
	} else if v, err := strconv.Atoi(os.Getenv("CLIFF_MAX_TERM_WIDTH")); err == nil {
		o.MaxWidth = v
	}
	if !r.Seen("fit_width") {
		if v, _ := strconv.Atoi(os.Getenv("CLIFF_FIT_WIDTH")); v != 0 {
			o.FitWidth = true
		}
	}
	if o.Format == "" {
		o.Format = "table"
	}
	if o.Quote == "" {
		o.Quote = "nonnumeric"
	}
	return o
}

func normCol(c string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(c)), " ", "_")
}

func selectColumns(names []string, requested []string) ([]int, error) {
	if len(requested) == 0 {
		idx := make([]int, len(names))
		for i := range names {
			idx[i] = i
		}
		return idx, nil
	}
	want := map[string]bool{}
	for _, c := range requested {
		want[normCol(c)] = true
	}
	var idx []int
	for i, n := range names {
		if want[normCol(n)] {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil, fmt.Errorf("No recognized column names in %s. Recognized columns are %s.", pyList(requested), pyTuple(names))
	}
	return idx, nil
}

func pyList(s []string) string { return PyRepr(s) }
func pyTuple(s []string) string {
	r := PyRepr(s)
	r = "(" + r[1:len(r)-1]
	if len(s) == 1 {
		r += ","
	}
	return r + ")"
}

func sortKey(v any) (isNone bool, num float64, isNum bool, s string) {
	if c, ok := v.(Cell); ok {
		v = c.Machine()
	}
	switch t := v.(type) {
	case nil:
		return true, 0, false, ""
	case json.Number:
		f, _ := t.Float64()
		return false, f, true, ""
	case int:
		return false, float64(t), true, ""
	case float64:
		return false, t, true, ""
	case bool:
		if t {
			return false, 1, true, ""
		}
		return false, 0, true, ""
	}
	return false, 0, false, PyStr(v)
}

// EmitList renders a Lister result.
func EmitList(w io.Writer, l *Lister, o Opts) error {
	// sorting (cliff)
	rows := l.Rows
	if len(o.SortColumns) > 0 && !l.NoSort {
		var indexes []int
		for _, c := range o.SortColumns {
			for i, n := range l.Columns {
				if n == c || normCol(n) == normCol(c) {
					indexes = append(indexes, i)
					break
				}
			}
		}
		rows = append([][]any{}, rows...)
		reverse := o.SortDir == "desc"
		for k := len(indexes) - 1; k >= 0; k-- {
			idx := indexes[k]
			sort.SliceStable(rows, func(a, b int) bool {
				na, fa, numa, sa := sortKey(rows[a][idx])
				nb, fb, numb, sb := sortKey(rows[b][idx])
				less := func(x, y int) bool { return false }
				_ = less
				var lt bool
				if na != nb {
					lt = !na && nb
				} else if numa && numb {
					lt = fa < fb
				} else {
					lt = sa < sb
				}
				if reverse {
					// reverse of stable sort keeps equal elements' order
					var gt bool
					if na != nb {
						gt = na && !nb
					} else if numa && numb {
						gt = fa > fb
					} else {
						gt = sa > sb
					}
					return gt
				}
				return lt
			})
		}
	}
	idx, err := selectColumns(l.Columns, o.Columns)
	if err != nil {
		return err
	}
	cols := pick(l.Columns, idx)
	data := make([][]any, len(rows))
	for i, r := range rows {
		data[i] = pickAny(r, idx)
	}
	switch o.Format {
	case "table":
		t := newTable(cols, o.PrintEmpty)
		if len(data) > 0 {
			for i, v := range data[0] {
				t.align[i] = alignmentOf(v)
			}
		}
		for _, r := range data {
			t.addRow(humanRow(r))
		}
		t.assignMaxWidths(o.MaxWidth, 8, o.FitWidth)
		fmt.Fprintln(w, t.String())
	case "value":
		for _, r := range data {
			s := make([]string, len(r))
			for i, v := range r {
				s[i] = PyStr(machine(v))
			}
			fmt.Fprintln(w, strings.Join(s, " "))
		}
	case "json":
		items := make([]any, len(data))
		for i, r := range data {
			m := NewOrderedMap()
			for k, c := range cols {
				m.Set(c, machine(r[k]))
			}
			items[i] = m
		}
		indent := 2
		if o.NoIndent {
			indent = -1
		}
		fmt.Fprintln(w, MarshalPyJSON(items, indent))
	case "yaml":
		items := make([]any, len(data))
		for i, r := range data {
			m := map[string]any{}
			for k, c := range cols {
				m[c] = machine(r[k])
			}
			items[i] = m
		}
		io.WriteString(w, PyYAML(items))
	case "csv":
		writeCSVRow(w, toAnyS(cols), o.Quote, false)
		for _, r := range data {
			row := make([]any, len(r))
			for i, v := range r {
				if c, ok := v.(Cell); ok {
					row[i] = PyStr(c.Machine())
				} else {
					row[i] = v
				}
			}
			writeCSVRow(w, row, o.Quote, true)
		}
	default:
		return fmt.Errorf("unknown formatter %s", o.Format)
	}
	return nil
}

func toAnyS(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

func machine(v any) any {
	if c, ok := v.(Cell); ok {
		return c.Machine()
	}
	return v
}

func humanRow(r []any) []string {
	out := make([]string, len(r))
	for i, v := range r {
		var s string
		if c, ok := v.(Cell); ok {
			s = c.Human()
		} else {
			s = PyStr(v)
		}
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", " ")
		out[i] = s
	}
	return out
}

func alignmentOf(v any) byte {
	switch t := v.(type) {
	case int, int64, float64:
		return 'r'
	case json.Number:
		_ = t
		return 'r'
	}
	return 'l'
}

func pick(s []string, idx []int) []string {
	out := make([]string, len(idx))
	for i, k := range idx {
		out[i] = s[k]
	}
	return out
}

func pickAny(s []any, idx []int) []any {
	out := make([]any, len(idx))
	for i, k := range idx {
		if k < len(s) {
			out[i] = s[k]
		}
	}
	return out
}

// EmitOne renders a ShowOne result.
func EmitOne(w io.Writer, s *ShowOne, o Opts) error {
	idx, err := selectColumns(s.Columns, o.Columns)
	if err != nil {
		return err
	}
	cols := pick(s.Columns, idx)
	vals := pickAny(s.Values, idx)
	switch o.Format {
	case "table":
		t := newTable([]string{"Field", "Value"}, false)
		for i, c := range cols {
			r := humanRow([]any{c, vals[i]})
			t.addRow(r)
		}
		t.assignMaxWidths(o.MaxWidth, 16, o.FitWidth)
		fmt.Fprintln(w, t.String())
	case "value":
		for _, v := range vals {
			fmt.Fprintln(w, PyStr(machine(v)))
		}
	case "json":
		m := NewOrderedMap()
		for i, c := range cols {
			m.Set(c, machine(vals[i]))
		}
		indent := 2
		if o.NoIndent {
			indent = -1
		}
		fmt.Fprintln(w, MarshalPyJSON(m, indent))
	case "yaml":
		for i, c := range cols {
			io.WriteString(w, PyYAML(map[string]any{c: machine(vals[i])}))
		}
	case "shell":
		for i, c := range cols {
			name := strings.ReplaceAll(strings.ToLower(c), " ", "_")
			if len(o.Variables) > 0 && !containsStr(o.Variables, name) {
				continue
			}
			v := vals[i]
			var sv string
			if cell, ok := v.(Cell); ok {
				sv = PyStr(cell.Machine())
			} else {
				sv = PyStr(v)
			}
			if _, isStr := machineOrSelf(v).(string); isStr || isCell(v) {
				sv = strings.ReplaceAll(sv, `"`, `\"`)
			}
			name = strings.ReplaceAll(name, ":", "_")
			name = strings.ReplaceAll(name, "-", "_")
			fmt.Fprintf(w, "%s%s=\"%s\"\n", o.Prefix, name, sv)
		}
	default:
		return fmt.Errorf("unknown formatter %s", o.Format)
	}
	return nil
}

func isCell(v any) bool { _, ok := v.(Cell); return ok }
func machineOrSelf(v any) any {
	if c, ok := v.(Cell); ok {
		return c.Machine()
	}
	return v
}

func containsStr(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

func writeCSVRow(w io.Writer, row []any, mode string, data bool) {
	out := make([]string, len(row))
	for i, v := range row {
		var s string
		numeric := false
		switch t := v.(type) {
		case nil:
			s = ""
			numeric = true // None is written unquoted as ''
		case json.Number, int, int64, float64, bool:
			s = PyStr(t)
			numeric = true
		default:
			s = PyStr(v)
		}
		quote := false
		switch mode {
		case "all":
			quote = true
		case "nonnumeric":
			quote = !numeric
		case "minimal":
			quote = strings.ContainsAny(s, ",\"\r\n")
		}
		if mode == "none" {
			s = strings.ReplaceAll(s, `\`, `\\`)
			s = strings.ReplaceAll(s, `,`, `\,`)
			s = strings.ReplaceAll(s, `"`, `\"`)
			s = strings.ReplaceAll(s, "\n", "\\\n")
		} else {
			s = strings.ReplaceAll(s, `\`, `\\`)
			s = strings.ReplaceAll(s, `"`, `""`)
		}
		if quote {
			s = `"` + s + `"`
		}
		out[i] = s
	}
	fmt.Fprintln(w, strings.Join(out, ","))
}

// PyYAML emits data like yaml.safe_dump(default_flow_style=False).
func PyYAML(v any) string {
	var b strings.Builder
	yamlNode(&b, normalizeYAML(v), 0, false)
	return b.String()
}

func normalizeYAML(v any) any {
	switch t := v.(type) {
	case Cell:
		return normalizeYAML(t.Machine())
	case *OrderedMap:
		m := map[string]any{}
		for k, x := range t.Values {
			m[k] = normalizeYAML(x)
		}
		return m
	case map[string]any:
		m := map[string]any{}
		for k, x := range t {
			m[k] = normalizeYAML(x)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = normalizeYAML(x)
		}
		return l
	case []string:
		return toAnyS(t)
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		f, _ := t.Float64()
		return f
	}
	return v
}

func yamlScalar(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return pyFloat(t)
	case string:
		out, err := yaml.Marshal(t)
		if err != nil {
			return "'" + t + "'"
		}
		s := strings.TrimSuffix(string(out), "\n")
		if strings.HasPrefix(s, "|") || strings.HasPrefix(s, ">") {
			// PyYAML uses quoted scalars for multi-line strings
			return jsonStr(t)
		}
		if strings.HasPrefix(s, `"`) && !strings.Contains(t, `\`) && !strings.ContainsAny(t, "\n\t") && !strings.Contains(t, "'") {
			return "'" + t + "'"
		}
		return s
	}
	return fmt.Sprint(v)
}

func yamlNode(b *strings.Builder, v any, indent int, inList bool) {
	pad := strings.Repeat(" ", indent)
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			b.WriteString("{}\n")
			return
		}
		for i, k := range SortedKeys(t) {
			if !(inList && i == 0) {
				b.WriteString(pad)
			}
			b.WriteString(yamlScalar(k) + ":")
			x := t[k]
			switch xv := x.(type) {
			case map[string]any:
				if len(xv) == 0 {
					b.WriteString(" {}\n")
				} else {
					b.WriteString("\n")
					yamlNode(b, xv, indent+2, false)
				}
			case []any:
				if len(xv) == 0 {
					b.WriteString(" []\n")
				} else {
					b.WriteString("\n")
					yamlNode(b, xv, indent, false)
				}
			default:
				b.WriteString(" " + yamlScalar(x) + "\n")
			}
		}
	case []any:
		if len(t) == 0 {
			b.WriteString(pad + "[]\n")
			return
		}
		for _, x := range t {
			b.WriteString(pad + "- ")
			switch xv := x.(type) {
			case map[string]any:
				if len(xv) == 0 {
					b.WriteString("{}\n")
				} else {
					yamlNode(b, xv, indent+2, true)
				}
			case []any:
				if len(xv) == 0 {
					b.WriteString("[]\n")
				} else {
					// nested list: PyYAML writes "- - a"
					var sub strings.Builder
					yamlNode(&sub, xv, indent+2, false)
					b.WriteString(strings.TrimLeft(sub.String(), " "))
				}
			default:
				b.WriteString(yamlScalar(x) + "\n")
			}
		}
	default:
		b.WriteString(pad + yamlScalar(v) + "\n")
	}
}
