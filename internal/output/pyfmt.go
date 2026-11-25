// Package output reproduces cliff's output formatters (table, value, json,
// yaml, csv, shell) and osc_lib's column formatters.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Cell is the equivalent of cliff's FormattableColumn.
type Cell interface {
	Human() string
	Machine() any
}

// PyStr renders a value like Python's str().
func PyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case Cell:
		return PyStr(t.Machine())
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case json.Number:
		return t.String()
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return pyFloat(t)
	default:
		return PyRepr(v)
	}
}

func pyFloat(f float64) string {
	if math.IsInf(f, 1) {
		return "inf"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e16 {
		return strconv.FormatFloat(f, 'f', 1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// PyRepr renders a value like Python's repr().
func PyRepr(v any) string {
	switch t := v.(type) {
	case string:
		return pyReprStr(t)
	case []any:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = PyRepr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = pyReprStr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := KeysInOrder(t)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = pyReprStr(k) + ": " + PyRepr(t[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *OrderedMap:
		parts := make([]string, len(t.Keys))
		for i, k := range t.Keys {
			parts[i] = pyReprStr(k) + ": " + PyRepr(t.Values[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case Cell:
		return PyRepr(t.Machine())
	default:
		return PyStr(v)
	}
}

func pyReprStr(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		q = "\""
	}
	var b strings.Builder
	b.WriteString(q)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case string(r) == q:
			b.WriteString(`\` + q)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString(q)
	return b.String()
}

func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// OrderedMap keeps key insertion order for JSON/YAML output.
type OrderedMap struct {
	Keys   []string
	Values map[string]any
}

func NewOrderedMap() *OrderedMap { return &OrderedMap{Values: map[string]any{}} }

func (o *OrderedMap) Set(k string, v any) {
	if _, ok := o.Values[k]; !ok {
		o.Keys = append(o.Keys, k)
	}
	o.Values[k] = v
}

// MarshalPyJSON renders like Python's json.dumps(v, indent=indent).
// indent < 0 means no indentation (Python separators ", " and ": ").
func MarshalPyJSON(v any, indent int) string {
	var b strings.Builder
	writeJSON(&b, v, indent, 0)
	return b.String()
}

func jsonStr(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 || r > 0x7e {
				if r > 0xffff {
					r -= 0x10000
					fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
				} else {
					fmt.Fprintf(&b, `\u%04x`, r)
				}
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func writeJSON(b *strings.Builder, v any, indent, level int) {
	nl := func(l int) {
		if indent >= 0 {
			b.WriteString("\n" + strings.Repeat(" ", indent*l))
		}
	}
	sep := ", "
	if indent >= 0 {
		sep = ","
	}
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case Cell:
		writeJSON(b, t.Machine(), indent, level)
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		b.WriteString(jsonStr(t))
	case json.Number:
		b.WriteString(t.String())
	case int:
		b.WriteString(strconv.Itoa(t))
	case int64:
		b.WriteString(strconv.FormatInt(t, 10))
	case float64:
		if math.IsInf(t, 1) {
			b.WriteString("Infinity")
		} else {
			b.WriteString(pyFloat(t))
		}
	case []string:
		a := make([]any, len(t))
		for i, x := range t {
			a[i] = x
		}
		writeJSON(b, a, indent, level)
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, x := range t {
			if i > 0 {
				b.WriteString(sep)
			}
			nl(level + 1)
			writeJSON(b, x, indent, level+1)
		}
		nl(level)
		b.WriteString("]")
	case []map[string]any:
		a := make([]any, len(t))
		for i, x := range t {
			a[i] = x
		}
		writeJSON(b, a, indent, level)
	case map[string]any:
		om := &OrderedMap{Keys: KeysInOrder(t), Values: t}
		writeJSON(b, om, indent, level)
	case map[string]string:
		m := map[string]any{}
		for k, x := range t {
			m[k] = x
		}
		writeJSON(b, m, indent, level)
	case *OrderedMap:
		if len(t.Keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, k := range t.Keys {
			if i > 0 {
				b.WriteString(sep)
			}
			nl(level + 1)
			b.WriteString(jsonStr(k) + ": ")
			writeJSON(b, t.Values[k], indent, level+1)
		}
		nl(level)
		b.WriteString("}")
	default:
		data, err := json.Marshal(t)
		if err != nil {
			b.WriteString(jsonStr(fmt.Sprint(t)))
			return
		}
		var x any
		d := json.NewDecoder(bytes.NewReader(data))
		d.UseNumber()
		if d.Decode(&x) == nil {
			writeJSON(b, x, indent, level)
		} else {
			b.Write(data)
		}
	}
}

func displayWidth(s string) int { return utf8.RuneCountInString(s) }
