package output

import (
	"fmt"
	"strings"
)

// FormatDict mirrors osc_lib.utils.format_dict.
func FormatDict(data map[string]any, prefix string) string {
	if data == nil {
		return "None"
	}
	out := ""
	for _, k := range SortedKeys(data) {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch v := data[k].(type) {
		case map[string]any:
			out += FormatDict(v, key) + ", "
		case nil:
			out += key + "=, "
		default:
			out += key + "='" + PyStr(v) + "', "
		}
	}
	if len(out) >= 2 {
		return out[:len(out)-2]
	}
	return ""
}

// FormatList mirrors osc_lib.utils.format_list (sorted, joined).
func FormatList(data []any, sep string) string {
	s := make([]string, len(data))
	for i, x := range data {
		s[i] = PyStr(x)
	}
	sortStrings(s)
	return strings.Join(s, sep)
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func FormatListOfDicts(data []any) string {
	var parts []string
	for _, x := range data {
		if m, ok := x.(map[string]any); ok {
			parts = append(parts, FormatDict(m, ""))
		} else {
			parts = append(parts, PyStr(x))
		}
	}
	return strings.Join(parts, "\n")
}

func FormatDictOfList(data map[string]any, sep string) string {
	var out []string
	for _, k := range SortedKeys(data) {
		v := data[k]
		if v == nil {
			continue
		}
		l, _ := v.([]any)
		out = append(out, k+"="+FormatList(l, ", "))
	}
	return strings.Join(out, sep)
}

// FormatSize mirrors osc_lib.utils.format_size.
func FormatSize(v any) string {
	size := toFloat(v)
	suffix := []string{"", "K", "M", "G", "T", "P", "E", "Z"}
	i := 0
	for size >= 1000 && i < len(suffix)-1 {
		i++
		size /= 1000
	}
	s := fmt.Sprintf("%.1f", size)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + suffix[i]
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case fmt.Stringer:
		var f float64
		fmt.Sscan(t.String(), &f)
		return f
	case string:
		var f float64
		fmt.Sscan(t, &f)
		return f
	}
	return 0
}

func asList(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []string:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = x
		}
		return out
	case nil:
		return nil
	}
	return []any{v}
}

func asDict(v any) map[string]any {
	switch t := v.(type) {
	case map[string]any:
		return t
	case map[string]string:
		m := map[string]any{}
		for k, x := range t {
			m[k] = x
		}
		return m
	}
	return nil
}

// ListColumn == osc_lib.cli.format_columns.ListColumn
type ListColumn struct{ V any }

func (c ListColumn) Human() string { return FormatList(asList(c.V), ", ") }
func (c ListColumn) Machine() any {
	l := asList(c.V)
	if l == nil {
		return []any{}
	}
	return l
}

// DictColumn == osc_lib DictColumn
type DictColumn struct{ V any }

func (c DictColumn) Human() string {
	d := asDict(c.V)
	if d == nil {
		if c.V == nil {
			return "None"
		}
		return FormatDict(map[string]any{}, "")
	}
	return FormatDict(d, "")
}
func (c DictColumn) Machine() any {
	d := asDict(c.V)
	if d == nil {
		return map[string]any{}
	}
	return d
}

type ListDictColumn struct{ V any }

func (c ListDictColumn) Human() string { return FormatListOfDicts(asList(c.V)) }
func (c ListDictColumn) Machine() any {
	l := asList(c.V)
	if l == nil {
		return []any{}
	}
	return l
}

type DictListColumn struct{ V any }

func (c DictListColumn) Human() string { return FormatDictOfList(asDict(c.V), "; ") }
func (c DictListColumn) Machine() any {
	d := asDict(c.V)
	if d == nil {
		return map[string]any{}
	}
	return d
}

type SizeColumn struct{ V any }

func (c SizeColumn) Human() string { return FormatSize(c.V) }
func (c SizeColumn) Machine() any  { return c.V }

// FuncColumn is a generic formattable column.
type FuncColumn struct {
	V Any
	H func(any) string
	M func(any) any
}

type Any = any

func (c FuncColumn) Human() string { return c.H(c.V) }
func (c FuncColumn) Machine() any {
	if c.M != nil {
		return c.M(c.V)
	}
	return c.V
}

// Human returns a column whose human readable form is h and machine form is v.
func Human(v any, h string) Cell {
	return FuncColumn{V: v, H: func(any) string { return h }}
}

// BoolColumn mirrors the various "Yes/No" formatters... osc uses
// format_columns.BooleanColumn? (it is a custom one in some modules).
type YesNoColumn struct{ V any }

func (c YesNoColumn) Human() string {
	if b, ok := c.V.(bool); ok && b {
		return "Yes"
	}
	return "No"
}
func (c YesNoColumn) Machine() any { return c.V }

// AdminStateColumn: neutron admin_state_up -> UP/DOWN
type AdminStateColumn struct{ V any }

func (c AdminStateColumn) Human() string {
	if b, ok := c.V.(bool); ok && b {
		return "UP"
	}
	return "DOWN"
}
func (c AdminStateColumn) Machine() any { return c.V }
