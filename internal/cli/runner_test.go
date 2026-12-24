package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRunner(t *testing.T) {
	saved, savedNames := registry, names
	defer func() { registry, names = saved, savedNames }()
	registry, names = map[string]*Cmd{}, nil
	Register("t",
		Cmd{Name: "zz echo", Out: OutShow, Args: []Arg{Pos("x", "")}, Flags: []Flag{Str("file", "")},
			Run: func(c *Ctx) error { return c.PrintPairs("x", c.Arg("x"), "file", c.Str("file")) }},
		Cmd{Name: "zz fail", Run: func(c *Ctx) error { return Errorf("boom") }},
		Cmd{Name: "console connect", Run: func(c *Ctx) error { return nil }},
	)
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); strings.HasPrefix(k, "OS_") {
			t.Setenv(k, "")
		}
	}
	t.Setenv("HOME", t.TempDir())
	r, err := NewRunner([]string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	out, _, code := r.Exec([]string{"zz", "ech", "hi"}, nil)
	var got map[string]any
	if code != 0 || json.Unmarshal(out, &got) != nil || got["x"] != "hi" {
		t.Fatalf("code %d out %s", code, out)
	}
	if _, errOut, code := r.Exec([]string{"zz", "fail"}, nil); code != 1 || !strings.Contains(string(errOut), "boom") {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
	for _, argv := range [][]string{{"console", "connect", "s"}, {"zz", "echo", "--file", "-", "x"}, {"zz", "echo", "x", "--watch"}, {"nope"}} {
		if _, _, code := r.Exec(argv, nil); code != 2 {
			t.Errorf("%v: code %d, want 2", argv, code)
		}
	}
	spec := Spec()
	if len(spec) != 2 || spec[0].Name != "zz echo" || spec[0].Out != "show" || spec[0].Flags[0].Kind != "str" {
		t.Fatalf("spec %+v", spec)
	}
}
