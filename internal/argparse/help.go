package argparse

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"

	"gopenstackclient/internal/spec"
)

const suppress = "==SUPPRESS=="

func metavarOf(a *spec.Action) string {
	switch m := a.Metavar.(type) {
	case string:
		if m != "" {
			return m
		}
	case []any:
		var s []string
		for _, x := range m {
			s = append(s, fmt.Sprint(x))
		}
		return strings.Join(s, " ")
	}
	if len(a.Choices) > 0 {
		var s []string
		for _, c := range a.Choices {
			s = append(s, fmt.Sprint(c))
		}
		return "{" + strings.Join(s, ",") + "}"
	}
	if len(a.Opts) == 0 {
		return a.Dest
	}
	return strings.ToUpper(a.Dest)
}

func formatArgs(a *spec.Action) string {
	m := metavarOf(a)
	switch n := nargsOf(a).(type) {
	case nil:
		return m
	case int:
		if n == 0 {
			return ""
		}
		return strings.TrimSpace(strings.Repeat(m+" ", n))
	case string:
		switch n {
		case "?":
			return "[" + m + "]"
		case "*":
			return "[" + m + " ...]"
		case "+":
			return m + " [" + m + " ...]"
		}
	}
	return m
}

// Width returns the formatting width used by argparse.
func Width() int {
	if c, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && c > 0 {
		return c - 2
	}
	if w := TermWidth(); w > 0 {
		return w - 2
	}
	return 78
}

func isWordPunct(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || strings.ContainsRune("!\"'&.,?", r)
}

// chunkWord splits a word like textwrap.TextWrapper.wordsep_re.
func chunkWord(w string) []string {
	r := []rune(w)
	var out []string
	start := 0
	at := func(i int) rune {
		if i < 0 || i >= len(r) {
			return 0
		}
		return r[i]
	}
	L := func(i int) bool { c := at(i); return c != 0 && unicode.IsLetter(c) }
	for i := 1; i < len(r); i++ {
		brk := false
		if r[i-1] == '-' && i-1 > start {
			// (?<=lt{2}-) or (?<=lt-lt-) and (?= lt -? lt)
			before := (L(i-3) && L(i-2)) || (L(i-4) && at(i-3) == '-' && L(i-2))
			after := L(i) && (L(i+1) || (at(i+1) == '-' && L(i+2)))
			brk = before && after
		}
		if !brk && isWordPunct(r[i-1]) && at(i) == '-' && at(i+1) == '-' && i+2 < len(r) && (unicode.IsLetter(at(i+2)) || unicode.IsDigit(at(i+2)) || at(i+2) == '_') {
			brk = true
		}
		if brk {
			out = append(out, string(r[start:i]))
			start = i
			// em-dash chunk: (?<=wp)-{2,}(?=\w)
			if at(i) == '-' && at(i+1) == '-' {
				j := i
				for j < len(r) && r[j] == '-' {
					j++
				}
				if j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_') {
					out = append(out, string(r[i:j]))
					start = j
					i = j
				}
			}
		}
	}
	out = append(out, string(r[start:]))
	return out
}

// wrapLine mimics textwrap.wrap(text, width).
func wrapLine(text string, width int) []string {
	var chunks []string
	for i, w := range strings.Fields(text) {
		if i > 0 {
			chunks = append(chunks, " ")
		}
		chunks = append(chunks, chunkWord(w)...)
	}
	var lines []string
	for len(chunks) > 0 {
		var cur []string
		curLen := 0
		if chunks[0] == " " && len(lines) > 0 {
			chunks = chunks[1:]
		}
		for len(chunks) > 0 {
			l := len([]rune(chunks[0]))
			if curLen+l <= width {
				cur = append(cur, chunks[0])
				curLen += l
				chunks = chunks[1:]
			} else {
				break
			}
		}
		if len(chunks) > 0 && len([]rune(chunks[0])) > width {
			// break long word
			spaceLeft := width - curLen
			if spaceLeft < 1 {
				spaceLeft = 1
			}
			r := []rune(chunks[0])
			end := spaceLeft
			// break on hyphens (python 3.13)
			if hy := strings.LastIndex(string(r[:spaceLeft]), "-"); hy > 0 {
				if strings.ContainsFunc(string(r[:hy]), func(c rune) bool { return c != '-' }) {
					end = len([]rune(string(r[:spaceLeft])[:hy])) + 1
				}
			}
			if curLen == 0 || true {
				cur = append(cur, string(r[:end]))
				chunks[0] = string(r[end:])
			}
		}
		if len(cur) > 0 && cur[len(cur)-1] == " " {
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 0 {
			lines = append(lines, strings.Join(cur, ""))
		}
	}
	return lines
}

func wrap(text string, width int) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if strings.TrimSpace(para) == "" {
			continue
		}
		lines = append(lines, wrapLine(para, width)...)
	}
	return lines
}

func (p *Parser) mutexOf(a *spec.Action) int {
	for i, m := range p.Mutex {
		if contains(m.Dests, a.Dest) {
			return i
		}
	}
	return -1
}

func (p *Parser) usageParts() (opts, pos []string) {
	if !p.NoAutoHelp {
		opts = append(opts, "[-h]")
	}
	var optionals []*spec.Action
	for i := range p.Actions {
		a := &p.Actions[i]
		if a.Help == suppress {
			continue
		}
		if len(a.Opts) == 0 {
			pos = append(pos, formatArgs(a))
			continue
		}
		optionals = append(optionals, a)
	}
	one := func(a *spec.Action) string {
		s := a.Opts[0]
		if f := formatArgs(a); f != "" {
			s += " " + f
		}
		return s
	}
	groupable := func(g int) bool {
		first, last, n := -1, -1, 0
		for k := range p.Actions {
			if contains(p.Mutex[g].Dests, p.Actions[k].Dest) {
				if len(p.Actions[k].Opts) == 0 {
					return false
				}
				if first < 0 {
					first = k
				}
				last = k
				n++
			}
		}
		return n > 0 && last-first+1 == n
	}
	for i := 0; i < len(optionals); {
		a := optionals[i]
		if g := p.mutexOf(a); g >= 0 && groupable(g) {
			j := i
			for j < len(optionals) && p.mutexOf(optionals[j]) == g {
				j++
			}
			if j-i > 1 {
				open, close := "[", "]"
				if p.Mutex[g].Required {
					open, close = "(", ")"
				}
				for k, m := range optionals[i:j] {
					s := one(m)
					if k == 0 {
						s = open + s
					}
					if k == j-i-1 {
						s += close
					} else {
						s += " |"
					}
					opts = append(opts, s)
				}
				i = j
				continue
			}
		}
		s := one(a)
		if !a.Required {
			s = "[" + s + "]"
		}
		opts = append(opts, s)
		i++
	}
	return
}

func getLines(parts []string, indent string, prefix string, hasPrefix bool, textWidth int) []string {
	var lines []string
	var line []string
	lineLen := len(indent) - 1
	if hasPrefix {
		lineLen = len(prefix) - 1
	}
	for _, part := range parts {
		if lineLen+1+len(part) > textWidth && len(line) > 0 {
			lines = append(lines, indent+strings.Join(line, " "))
			line = nil
			lineLen = len(indent) - 1
		}
		line = append(line, part)
		lineLen += len(part) + 1
	}
	if len(line) > 0 {
		lines = append(lines, indent+strings.Join(line, " "))
	}
	if hasPrefix && len(lines) > 0 {
		lines[0] = lines[0][len(indent):]
	}
	return lines
}

func (p *Parser) Usage() string {
	width := Width()
	opts, pos := p.usageParts()
	prefix := "usage: "
	prog := p.Prog
	all := append(append([]string{}, opts...), pos...)
	usage := prog + " " + strings.Join(all, " ")
	if len(prefix)+len(usage) <= width {
		return prefix + usage
	}
	var lines []string
	if float64(len(prefix)+len(prog)) <= 0.75*float64(width) {
		indent := strings.Repeat(" ", len(prefix)+len(prog)+1)
		if len(opts) > 0 {
			lines = getLines(append([]string{prog}, opts...), indent, prefix, true, width)
			lines = append(lines, getLines(pos, indent, "", false, width)...)
		} else if len(pos) > 0 {
			lines = getLines(append([]string{prog}, pos...), indent, prefix, true, width)
		} else {
			lines = []string{prog}
		}
	} else {
		indent := strings.Repeat(" ", len(prefix))
		lines = getLines(all, indent, "", false, width)
		if len(lines) > 1 {
			lines = append(getLines(opts, indent, "", false, width), getLines(pos, indent, "", false, width)...)
		}
		lines = append([]string{prog}, lines...)
	}
	return prefix + strings.Join(lines, "\n")
}

func invocation(a *spec.Action) string {
	if len(a.Opts) == 0 {
		return metavarOf(a)
	}
	s := strings.Join(a.Opts, ", ")
	if f := formatArgs(a); f != "" {
		s += " " + f
	}
	return s
}

// Help renders the full help text like argparse (python 3.13 style).
func (p *Parser) Help() string {
	width := Width()
	var b strings.Builder
	b.WriteString(p.Usage())
	b.WriteString("\n\n")
	if p.Description != "" {
		for _, l := range wrapLine(p.Description, width) {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	type grp struct {
		title string
		acts  []*spec.Action
	}
	help := &spec.Action{Opts: []string{"-h", "--help"}, Kind: "_HelpAction", Help: "show this help message and exit"}
	groups := []*grp{{title: "positional arguments"}, {title: "options", acts: []*spec.Action{help}}}
	if p.NoAutoHelp {
		groups[1].acts = nil
	}
	byTitle := map[string]*grp{}
	for i := range p.Actions {
		a := &p.Actions[i]
		if a.Help == suppress {
			continue
		}
		switch {
		case a.Group != "":
			g, ok := byTitle[a.Group]
			if !ok {
				g = &grp{title: a.Group}
				byTitle[a.Group] = g
				groups = append(groups, g)
			}
			g.acts = append(g.acts, a)
		case len(a.Opts) == 0:
			groups[0].acts = append(groups[0].acts, a)
		default:
			groups[1].acts = append(groups[1].acts, a)
		}
	}
	maxLen := 0
	for _, g := range groups {
		for _, a := range g.acts {
			if l := len(invocation(a)) + 2; l > maxLen {
				maxLen = l
			}
		}
	}
	helpPos := maxLen + 2
	if helpPos > 24 {
		helpPos = 24
	}
	textWidth := width - helpPos
	if textWidth < 11 {
		textWidth = 11
	}
	first := true
	for _, g := range groups {
		if len(g.acts) == 0 {
			continue
		}
		if !first {
			b.WriteString("\n")
		}
		first = false
		b.WriteString(g.title + ":\n")
		if d := groupDescriptions[g.title]; d != "" {
			b.WriteString("  " + d + "\n\n")
		}
		for _, a := range g.acts {
			inv := "  " + invocation(a)
			hl := []string{}
			if a.Help != "" {
				h := a.Help
				if strings.Contains(h, "%(default)s") {
					h = strings.ReplaceAll(h, "%(default)s", fmt.Sprint(a.Default))
				}
				h = strings.ReplaceAll(h, "%%", "%")
				hl = wrap(h, textWidth)
			}
			if len(hl) == 0 {
				b.WriteString(inv + "\n")
				continue
			}
			if len(inv) <= helpPos-2 {
				b.WriteString(inv + strings.Repeat(" ", helpPos-len(inv)) + hl[0] + "\n")
				hl = hl[1:]
			} else {
				b.WriteString(inv + "\n")
			}
			for _, l := range hl {
				if l == "" {
					b.WriteString("\n")
					continue
				}
				b.WriteString(strings.Repeat(" ", helpPos) + l + "\n")
			}
		}
	}
	return b.String()
}

var groupDescriptions = map[string]string{
	"output formatters": "output formatter options",
	"shell formatter":   `a format a UNIX shell can parse (variable="value")`,
}
