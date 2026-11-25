package console

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func vgaTestFont(t *testing.T) *Font {
	t.Helper()
	f, err := ParsePSF("vga", vgaFont)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestUpdateMatchesFullRecognition(t *testing.T) {
	f := vgaTestFont(t)
	fb := NewFramebuffer(80*8, 25*16)
	drawText(fb, f, 8, []string{"login: root", "", "hello"}, 0xaaaaaa, 0)
	rec := NewRecognizer([]*Font{f})
	rec.Update(fb, nil, true)

	drawText(fb, f, 8, []string{"login: root", "Password:", "hello"}, 0xaaaaaa, 0)
	got := append([][]Cell(nil), rec.Update(fb, []Rect{{0, 16, 9 * 8, 16}}, false)...)
	want := NewRecognizer([]*Font{f}).Recognize(fb)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("incremental:\n%s\nfull:\n%s", GridText(got), GridText(want))
	}

	drawText(fb, f, 8, []string{"changed", "Password:", "hello"}, 0xaaaaaa, 0)
	got = rec.Update(fb, []Rect{{0, 16, 8, 16}}, false)
	if !strings.HasPrefix(GridText(got), "login: root\n") {
		t.Fatalf("undamaged row was recognized again:\n%s", GridText(got))
	}
}

var reMove = regexp.MustCompile(`\x1b\[(\d+);1H([^\x1b]*)`)

func TestRendererViewportAndCursorBlink(t *testing.T) {
	grid := make([][]Cell, 50)
	for y := range grid {
		grid[y] = make([]Cell, 160)
		for x := range grid[y] {
			grid[y][x] = Cell{R: rune('a' + (x+y)%26), FG: 7}
		}
	}
	grid[45][150].Cursor = true
	var out bytes.Buffer
	r := &Renderer{out: &out, status: "s", size: func() (int, int) { return 100, 31 }}
	r.Draw(grid)

	lines := reMove.FindAllStringSubmatch(out.String(), -1)
	if len(lines) != 30 {
		t.Fatalf("%d rows drawn, want 30", len(lines))
	}
	for _, l := range lines {
		if len([]rune(l[2])) > 100 {
			t.Fatalf("row %s is %d wide", l[1], len([]rune(l[2])))
		}
	}
	if r.vx != 51 || r.vy != 16 {
		t.Fatalf("viewport at %d,%d, want 51,16 (just enough to show the cursor)", r.vx, r.vy)
	}

	blink := append([][]Cell(nil), grid...)
	blink[45] = append([]Cell(nil), grid[45]...)
	blink[45][150].Cursor = false
	out.Reset()
	r.Draw(blink)
	if reMove.MatchString(out.String()) {
		t.Fatalf("cursor blink rewrote a row: %q", out.String())
	}
}
