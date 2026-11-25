package console

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

var vgaToANSI = [8]int{0, 4, 2, 6, 1, 5, 3, 7}

func sgr(fg, bg uint8) string {
	// Light gray and black are the console default foreground and
	// background: use the local terminal defaults instead so that the
	// output looks native whatever the terminal theme.
	if fg == 7 && bg == 0 {
		return "\x1b[0m"
	}
	f := 39
	if fg != 7 {
		f = 30 + vgaToANSI[fg&7]
		if fg >= 8 {
			f += 60
		}
	}
	b := 49
	if bg != 0 {
		b = 40 + vgaToANSI[bg&7]
		if bg >= 8 {
			b += 60
		}
	}
	return fmt.Sprintf("\x1b[0;%d;%dm", f, b)
}

// Renderer mirrors the recognized remote screen below a status line. A
// remote screen larger than the terminal is shown through a viewport that
// follows the cursor.
type Renderer struct {
	out    io.Writer
	color  bool
	status string
	size   func() (int, int)

	prev           [][]Cell
	curX, curY     int
	hasCurs        bool
	vx, vy, vw, vh int
}

func NewRenderer(out io.Writer, color bool, status string) *Renderer {
	return &Renderer{out: out, color: color, status: status, size: termSize}
}

func termSize() (int, int) {
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 && h > 1 {
		return w, h
	}
	return 80, 24
}

// sameText ignores the cursor: its blinking would rewrite the row twice a second.
func sameText(a, b []Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].R != b[i].R || a[i].FG != b[i].FG || a[i].BG != b[i].BG {
			return false
		}
	}
	return true
}

func follow(pos, cur, view, total int) int {
	if cur < pos {
		pos = cur
	} else if cur >= pos+view {
		pos = cur - view + 1
	}
	return max(0, min(pos, total-view))
}

func (r *Renderer) Draw(grid [][]Cell) {
	if len(grid) == 0 {
		return
	}
	rows, cols := len(grid), len(grid[0])
	for y, row := range grid {
		for x, c := range row {
			if c.Cursor {
				r.curX, r.curY, r.hasCurs = x, y, true
			}
		}
	}
	tw, th := r.size()
	vw, vh := tw, th-1
	vx, vy := follow(r.vx, r.curX, vw, cols), follow(r.vy, r.curY, vh, rows)

	var buf bytes.Buffer
	full := len(r.prev) != rows || len(r.prev[0]) != cols || vx != r.vx || vy != r.vy || vw != r.vw || vh != r.vh
	if full {
		buf.WriteString("\x1b[0m\x1b[H\x1b[2J\x1b[7m " + r.status)
		if cols > vw || rows > vh {
			fmt.Fprintf(&buf, " | screen %dx%d, showing cols %d-%d rows %d-%d",
				cols, rows, vx+1, min(cols, vx+vw), vy+1, min(rows, vy+vh))
		}
		buf.WriteString(" \x1b[0m")
		r.prev = nil
	}
	r.vx, r.vy, r.vw, r.vh = vx, vy, vw, vh

	for y := vy; y < min(rows, vy+vh); y++ {
		row := grid[y]
		if !full && sameText(row, r.prev[y]) {
			continue
		}
		fmt.Fprintf(&buf, "\x1b[%d;1H", 2+y-vy)
		last := ""
		for _, c := range row[vx:min(cols, vx+vw)] {
			if r.color {
				if s := sgr(c.FG, c.BG); s != last {
					buf.WriteString(s)
					last = s
				}
			}
			buf.WriteRune(c.R)
		}
		buf.WriteString("\x1b[0m\x1b[K")
	}

	if r.hasCurs && r.curX >= vx && r.curX < vx+vw && r.curY >= vy && r.curY < vy+vh {
		fmt.Fprintf(&buf, "\x1b[%d;%dH\x1b[?25h", 2+r.curY-vy, r.curX-vx+1)
	} else {
		buf.WriteString("\x1b[?25l")
	}
	r.prev = append([][]Cell(nil), grid...)
	r.out.Write(buf.Bytes())
}

func GridText(grid [][]Cell) string {
	lines := make([]string, len(grid))
	for y, row := range grid {
		var sb strings.Builder
		for _, c := range row {
			sb.WriteRune(c.R)
		}
		lines[y] = strings.TrimRight(sb.String(), " ")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n") + "\n"
}
