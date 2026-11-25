package output

import (
	"strings"

	"gopenstackclient/internal/argparse"
)

// table is a minimal port of prettytable as used by cliff.
type table struct {
	fields     []string
	rows       [][]string
	align      []byte
	maxWidth   []int
	printEmpty bool
}

func newTable(fields []string, printEmpty bool) *table {
	t := &table{fields: fields, printEmpty: printEmpty}
	t.align = make([]byte, len(fields))
	t.maxWidth = make([]int, len(fields))
	for i := range t.align {
		t.align[i] = 'l'
	}
	return t
}

func (t *table) addRow(r []string) { t.rows = append(t.rows, r) }

func wrapCell(s string, width int) string {
	if width <= 0 {
		return s
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if displayWidth(line) <= width {
			out = append(out, line)
			continue
		}
		// textwrap.fill semantic: break on whitespace, split long words
		words := strings.Fields(line)
		cur := ""
		for _, w := range words {
			for displayWidth(w) > width {
				if cur != "" {
					room := width - displayWidth(cur) - 1
					if room > 0 {
						r := []rune(w)
						cur += " " + string(r[:room])
						w = string(r[room:])
					}
					out = append(out, cur)
					cur = ""
					continue
				}
				r := []rune(w)
				out = append(out, string(r[:width]))
				w = string(r[width:])
			}
			if cur == "" {
				cur = w
			} else if displayWidth(cur)+1+displayWidth(w) <= width {
				cur += " " + w
			} else {
				out = append(out, cur)
				cur = w
			}
		}
		out = append(out, cur)
	}
	return strings.Join(out, "\n")
}

func (t *table) cells() ([]string, [][]string) {
	hdr := make([]string, len(t.fields))
	for i, f := range t.fields {
		hdr[i] = wrapCell(f, t.maxWidth[i])
	}
	rows := make([][]string, len(t.rows))
	for i, r := range t.rows {
		rows[i] = make([]string, len(t.fields))
		for j := range t.fields {
			v := ""
			if j < len(r) {
				v = r[j]
			}
			rows[i][j] = wrapCell(v, t.maxWidth[j])
		}
	}
	return hdr, rows
}

func (t *table) String() string {
	if len(t.rows) == 0 && !t.printEmpty {
		return ""
	}
	hdr, rows := t.cells()
	widths := make([]int, len(t.fields))
	measure := func(s string, i int) {
		for _, l := range strings.Split(s, "\n") {
			if w := displayWidth(l); w > widths[i] {
				widths[i] = w
			}
		}
	}
	for i, h := range hdr {
		measure(h, i)
	}
	for _, r := range rows {
		for i, c := range r {
			measure(c, i)
		}
	}
	var b strings.Builder
	sep := "+"
	for _, w := range widths {
		sep += strings.Repeat("-", w+2) + "+"
	}
	writeRow := func(cells []string) {
		lines := make([][]string, len(cells))
		n := 1
		for i, c := range cells {
			lines[i] = strings.Split(c, "\n")
			if len(lines[i]) > n {
				n = len(lines[i])
			}
		}
		for k := 0; k < n; k++ {
			b.WriteString("|")
			for i := range cells {
				s := ""
				if k < len(lines[i]) {
					s = lines[i][k]
				}
				padN := widths[i] - displayWidth(s)
				switch t.align[i] {
				case 'r':
					b.WriteString(" " + strings.Repeat(" ", padN) + s + " |")
				case 'c':
					l := padN / 2
					b.WriteString(" " + strings.Repeat(" ", l) + s + strings.Repeat(" ", padN-l) + " |")
				default:
					b.WriteString(" " + s + strings.Repeat(" ", padN) + " |")
				}
			}
			b.WriteString("\n")
		}
	}
	b.WriteString(sep + "\n")
	writeRow(hdr)
	b.WriteString(sep + "\n")
	for _, r := range rows {
		writeRow(r)
	}
	b.WriteString(sep)
	return b.String()
}

func (t *table) assignMaxWidths(maxWidth, minWidth int, fit bool) {
	termWidth := 0
	if maxWidth > 0 {
		termWidth = maxWidth
	} else if !(argparse.IsTTY() || fit) {
		return
	} else {
		termWidth = argparse.TermWidth()
		if termWidth == 0 {
			return
		}
	}
	s := t.String()
	if s == "" {
		return
	}
	first := strings.SplitN(s, "\n", 2)[0]
	if displayWidth(first) <= termWidth {
		return
	}
	n := len(t.fields)
	usable := termWidth - 1 - 3*n
	if usable < 0 {
		usable = 0
	}
	optimal := 0
	if n > 0 {
		optimal = usable / n
	}
	parts := strings.Split(first, "+")
	parts = parts[1 : len(parts)-1]
	fw := make([]int, n)
	for i := range fw {
		fw[i] = len(parts[i]) - 2
		if fw[i] < 0 {
			fw[i] = 0
		}
	}
	var shrink []int
	remaining := usable
	for i := range t.fields {
		if fw[i] <= optimal {
			remaining -= fw[i]
		} else {
			shrink = append(shrink, i)
		}
	}
	if len(shrink) == 0 {
		return
	}
	to := remaining / len(shrink)
	for _, i := range shrink[:len(shrink)-1] {
		t.maxWidth[i] = max(minWidth, to)
		remaining -= to
	}
	t.maxWidth[shrink[len(shrink)-1]] = max(minWidth, remaining)
}
