package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
)

func isTTY(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

func (a *App) paint(code, s string) string {
	if !a.color {
		return s
	}
	return code + s + reset
}

// Col is a list column: Title is displayed, Key is read from the object
// (dotted paths allowed), Fmt optionally transforms the value.
type Col struct {
	Title string
	Key   string
	Fmt   func(v any, o M) any
}

// Cols builds columns from title/key pairs.
func Cols(pairs ...string) []Col {
	cols := make([]Col, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		cols = append(cols, Col{Title: pairs[i], Key: pairs[i+1]})
	}
	return cols
}

func (col Col) value(o M) any {
	v, ok := o[col.Key]
	if !ok && strings.Contains(col.Key, ".") {
		v = Dig(o, strings.Split(col.Key, ".")...)
	}
	if col.Fmt != nil {
		v = col.Fmt(v, o)
	}
	return v
}

func (c *Ctx) format() string {
	if f := c.Str("format"); f != "" {
		return f
	}
	return "table"
}

func norm(s string) string { return strings.ToLower(strings.ReplaceAll(s, " ", "_")) }

func pickColumns(titles, keys []string, want []string) ([]int, error) {
	if len(want) == 0 {
		idx := make([]int, len(titles))
		for i := range idx {
			idx[i] = i
		}
		return idx, nil
	}
	var idx []int
	for _, w := range want {
		found := false
		for i := range titles {
			if norm(titles[i]) == norm(w) || keys[i] == w {
				idx, found = append(idx, i), true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("no column %q (available: %s)", w, strings.Join(titles, ", "))
		}
	}
	return idx, nil
}

// PrintList renders a list of objects.
func (c *Ctx) PrintList(items []M, cols []Col) error {
	titles := make([]string, len(cols))
	keys := make([]string, len(cols))
	for i, col := range cols {
		titles[i], keys[i] = col.Title, col.Key
	}
	idx, err := pickColumns(titles, keys, c.List("column"))
	if err != nil {
		return err
	}
	rows := make([][]any, len(items))
	for r, o := range items {
		rows[r] = make([]any, len(idx))
		for j, i := range idx {
			rows[r][j] = cols[i].value(o)
		}
	}
	if sc := c.List("sort-column"); len(sc) > 0 {
		sortRows(rows, titles, keys, idx, sc, c.Bool("sort-descending"))
	}
	sel := make([]string, len(idx))
	for j, i := range idx {
		sel[j] = titles[i]
	}
	return c.render(sel, rows, false)
}

func sortRows(rows [][]any, titles, keys []string, idx []int, by []string, desc bool) {
	var pos []int
	for _, b := range by {
		for j, i := range idx {
			if norm(titles[i]) == norm(b) || keys[i] == b {
				pos = append(pos, j)
			}
		}
	}
	sort.SliceStable(rows, func(a, b int) bool {
		for _, p := range pos {
			x, y := rows[a][p], rows[b][p]
			if cmp := compare(x, y); cmp != 0 {
				return (cmp < 0) != desc
			}
		}
		return false
	})
}

func compare(x, y any) int {
	fx, ex := strconv.ParseFloat(S(x), 64)
	fy, ey := strconv.ParseFloat(S(y), 64)
	if ex == nil && ey == nil {
		switch {
		case fx < fy:
			return -1
		case fx > fy:
			return 1
		}
		return 0
	}
	return strings.Compare(S(x), S(y))
}

// PrintObj renders one object, fields sorted by name.
func (c *Ctx) PrintObj(o M) error {
	keys := make([]string, 0, len(o))
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]any, 0, 2*len(keys))
	for _, k := range keys {
		pairs = append(pairs, k, o[k])
	}
	return c.PrintPairs(pairs...)
}

// PrintPairs renders ordered field/value pairs.
func (c *Ctx) PrintPairs(kv ...any) error {
	var fields []string
	var vals []any
	for i := 0; i+1 < len(kv); i += 2 {
		fields = append(fields, fmt.Sprint(kv[i]))
		vals = append(vals, kv[i+1])
	}
	idx, err := pickColumns(fields, fields, c.List("column"))
	if err != nil {
		return err
	}
	f := make([]string, len(idx))
	row := make([]any, len(idx))
	for j, i := range idx {
		f[j], row[j] = fields[i], vals[i]
	}
	return c.render(f, [][]any{row}, true)
}

func (c *Ctx) render(cols []string, rows [][]any, one bool) error {
	switch c.format() {
	case "json":
		return c.emitJSON(cols, rows, one)
	case "yaml":
		return c.emitYAML(cols, rows, one)
	case "value":
		sep := " "
		if one {
			sep = "\n"
		}
		for _, r := range rows {
			s := make([]string, len(r))
			for i, v := range r {
				s[i] = human(v, ", ")
			}
			fmt.Fprintln(c.Out, strings.Join(s, sep))
		}
		return nil
	}
	if one {
		return c.table([]string{"Field", "Value"}, transpose(cols, rows[0]), true)
	}
	return c.table(cols, rows, false)
}

func transpose(cols []string, row []any) [][]any {
	out := make([][]any, len(cols))
	for i := range cols {
		out[i] = []any{cols[i], row[i]}
	}
	return out
}

func objects(cols []string, rows [][]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for r, row := range rows {
		m := map[string]any{}
		for i, col := range cols {
			m[col] = row[i]
		}
		out[r] = m
	}
	return out
}

func (c *Ctx) emitJSON(cols []string, rows [][]any, one bool) error {
	var v any = objects(cols, rows)
	if one {
		v = objects(cols, rows)[0]
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func (c *Ctx) emitYAML(cols []string, rows [][]any, one bool) error {
	var v any = objects(cols, rows)
	if one {
		v = objects(cols, rows)[0]
	}
	enc := yaml.NewEncoder(c.Out)
	enc.SetIndent(2)
	defer enc.Close()
	return enc.Encode(plain(v))
}

// plain converts json.Number to Go numbers so YAML does not quote them.
func plain(v any) any {
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		f, _ := t.Float64()
		return f
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = plain(x)
		}
		return m
	case []map[string]any:
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = plain(x)
		}
		return l
	case []any:
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = plain(x)
		}
		return l
	}
	return v
}

// human renders a value for table/value output.
func human(v any, listSep string) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []string:
		return strings.Join(t, listSep)
	case []any:
		parts := make([]string, len(t))
		sep := listSep
		for i, x := range t {
			if _, ok := x.(map[string]any); ok {
				parts[i] = human(x, ",")
				if sep == ", " {
					sep = "; "
				}
			} else {
				parts[i] = human(x, ", ")
			}
		}
		return strings.Join(parts, sep)
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + scalar(t[k])
		}
		return strings.Join(parts, listSep)
	}
	return S(v)
}

func scalar(v any) string {
	switch v.(type) {
	case map[string]any, []any:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return S(v)
}

var statusColor = map[string]string{
	"active": green, "available": green, "in-use": green, "up": green, "running": green, "online": green, "enabled": green, "success": green,
	"idle": cyan, "cancelled": yellow, "pending": cyan, "draining": cyan, "no_monitor": yellow,
	"build": cyan, "building": cyan, "creating": cyan, "attaching": cyan, "detaching": cyan, "deleting": cyan,
	"downloading": cyan, "uploading": cyan, "queued": cyan, "saving": cyan, "importing": cyan, "pending_create": cyan,
	"pending_update": cyan, "pending_delete": cyan, "rebuild": cyan, "resize": cyan, "migrating": cyan, "reserved": cyan,
	"backing-up": cyan, "restoring-backup": cyan, "extending": cyan, "retyping": cyan, "verify_resize": yellow,
	"shutoff": yellow, "paused": yellow, "suspended": yellow, "shelved": yellow, "shelved_offloaded": yellow,
	"down": yellow, "stopped": yellow, "inactive": yellow, "deactivated": yellow, "disabled": yellow, "offline": yellow,
	"error": red + bold, "error_deleting": red + bold, "error_restoring": red + bold, "error_extending": red + bold,
	"error_managing": red + bold, "killed": red + bold, "degraded": red, "unknown": red,
	"power on": green, "power off": yellow, "manageable": cyan, "enroll": yellow, "verifying": cyan,
	"inspecting": cyan, "cleaning": cyan, "deploying": cyan, "adopting": cyan, "rescuing": cyan,
	"unrescuing": cyan, "servicing": cyan, "rescue": yellow, "deploy hold": yellow, "clean hold": yellow,
	"service hold": yellow, "allocating": cyan,
}

// colColor colors values that only mean a state in one column.
var colColor = map[string]map[string]string{
	"maintenance": {"true": yellow},
	"alive":       {"true": green, "false": red + bold},
}

var statusCols = map[string]bool{
	"status": true, "state": true, "power state": true, "power_state": true, "vm_state": true,
	"provisioning status": true, "provisioning_status": true, "operating status": true, "operating_status": true,
	"health status": true, "health_status": true, "task state": false,
	"provision_state": true, "target_power_state": true, "target_provision_state": true,
}

func (c *Ctx) colorize(col string, s string) string {
	col = strings.ToLower(col)
	if !c.app.color {
		return s
	}
	if code, ok := colColor[col][strings.ToLower(s)]; ok {
		return code + s + reset
	}
	if !statusCols[col] {
		return s
	}
	v := strings.ToLower(s)
	if code, ok := statusColor[v]; ok {
		return code + s + reset
	}
	switch {
	case strings.HasSuffix(v, " failed"):
		return red + bold + s + reset
	case strings.HasSuffix(v, " wait"), v == "wait call-back":
		return cyan + s + reset
	}
	return s
}

func termWidth() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 20 {
		return w
	}
	return 0
}

func (c *Ctx) table(cols []string, rows [][]any, kv bool) error {
	if len(rows) == 0 && !kv {
		return nil
	}
	sep := "\n"
	if !isTTY(os.Stdout) {
		sep = ", "
	}
	cells := make([][]string, len(rows))
	for r, row := range rows {
		cells[r] = make([]string, len(row))
		for i, v := range row {
			cells[r][i] = human(v, sep)
		}
	}
	t := table.NewWriter()
	t.SetOutputMirror(c.Out)
	hdr := make(table.Row, len(cols))
	for i, h := range cols {
		hdr[i] = h
	}
	t.AppendHeader(hdr)
	for r := range cells {
		tr := make(table.Row, len(cells[r]))
		for i, s := range cells[r] {
			col := cols[i]
			if kv {
				col = cells[r][0]
			}
			if !kv || i == 1 {
				s = c.colorize(col, s)
			}
			tr[i] = s
		}
		t.AppendRow(tr)
	}
	t.SetColumnConfigs(fitColumns(cols, cells, termWidth()))
	style := table.StyleRounded
	if c.app.color {
		style.Color.Header = text.Colors{text.Bold, text.FgHiCyan}
		style.Color.Border = text.Colors{text.FgHiBlack}
		style.Color.Separator = text.Colors{text.FgHiBlack}
		if kv {
			style.Color.Header = text.Colors{text.Bold, text.FgHiCyan}
		}
	} else {
		style = table.StyleDefault
		style.Color = table.ColorOptions{}
	}
	style.Format.Header = text.FormatDefault
	t.SetStyle(style)
	if c.app.color && kv {
		t.SetColumnConfigs(append(fitColumns(cols, cells, termWidth()), table.ColumnConfig{Number: 1, Colors: text.Colors{text.FgCyan}}))
	}
	t.Render()
	return nil
}

// fitColumns caps the widest columns so the table fits the terminal.
func fitColumns(cols []string, cells [][]string, width int) []table.ColumnConfig {
	if width == 0 {
		return nil
	}
	w := make([]int, len(cols))
	for i, h := range cols {
		w[i] = text.StringWidthWithoutEscSequences(h)
	}
	for _, row := range cells {
		for i, s := range row {
			for _, line := range strings.Split(s, "\n") {
				w[i] = max(w[i], text.StringWidthWithoutEscSequences(line))
			}
		}
	}
	avail := width - 3*len(cols) - 1
	total := 0
	for _, x := range w {
		total += x
	}
	if total <= avail {
		return nil
	}
	for total > avail {
		big := 0
		for i := range w {
			if w[i] > w[big] {
				big = i
			}
		}
		if w[big] <= 10 {
			break
		}
		w[big]--
		total--
	}
	cfg := make([]table.ColumnConfig, len(cols))
	for i := range cols {
		cfg[i] = table.ColumnConfig{Number: i + 1, WidthMax: w[i], WidthMaxEnforcer: text.WrapSoft}
	}
	return cfg
}
