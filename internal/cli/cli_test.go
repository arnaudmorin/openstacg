package cli

import (
	"bytes"
	"strings"
	"testing"
)

var testFlags = []Flag{
	Str("name", ""), Bool("long", ""), Int("limit", ""), List("tag", ""), KV("property", ""),
	Str("format", "").Sh("f").OneOf("table", "json"),
}

func TestParse(t *testing.T) {
	p, err := parse([]string{"--name=a", "x", "--long", "--tag", "t1", "--tag=t2", "--property", "k=v=w", "-f", "json", "--limit", "-1", "y"},
		testFlags, []Arg{PosMany("items", "")})
	if err != nil {
		t.Fatal(err)
	}
	c := &Ctx{p: p}
	if c.Str("name") != "a" || !c.Bool("long") || c.Int("limit") != -1 || c.Str("format") != "json" {
		t.Fatalf("bad values: %#v", p.vals)
	}
	if got := strings.Join(c.List("tag"), ","); got != "t1,t2" {
		t.Fatalf("tags %q", got)
	}
	if c.KV("property")["k"] != "v=w" {
		t.Fatalf("kv %v", c.KV("property"))
	}
	if got := strings.Join(c.Args("items"), ","); got != "x,y" {
		t.Fatalf("args %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, argv := range [][]string{
		{"--nme", "a", "x"},
		{"--limit", "abc", "x"},
		{"--property", "novalue", "x"},
		{"-f", "xml", "x"},
		{"--name"},
		{},
	} {
		if _, err := parse(argv, testFlags, []Arg{Pos("item", "")}); err == nil {
			t.Errorf("%v: expected an error", argv)
		}
	}
	_, err := parse([]string{"--nme", "a", "x"}, testFlags, []Arg{Pos("item", "")})
	if !strings.Contains(err.Error(), "did you mean --name") {
		t.Errorf("no suggestion: %v", err)
	}
}

func TestParsePrefix(t *testing.T) {
	fs := []Flag{List("network", ""), Str("keypair", ""), Str("key-name", "").AliasOf("keypair"), Str("nic", ""), Bool("no-keypair", "")}
	p, err := parse([]string{"--net", "n1", "--key=k", "--nic", "x", "--no-k", "s"}, fs, []Arg{Pos("name", "")})
	if err != nil {
		t.Fatal(err)
	}
	c := &Ctx{p: p}
	if c.List("network")[0] != "n1" || c.Str("keypair") != "k" || c.Str("nic") != "x" || !c.Bool("no-keypair") {
		t.Fatalf("bad values: %#v", p.vals)
	}
	_, err = parse([]string{"--n", "a", "s"}, fs, []Arg{Pos("name", "")})
	if err == nil || !strings.Contains(err.Error(), "ambiguous flag --n") {
		t.Fatalf("got %v", err)
	}
}

func TestParseImplicit(t *testing.T) {
	fs := []Flag{Int("watch", "").Opt("1")}
	for _, tc := range []struct {
		argv       []string
		watch, arg string
	}{
		{[]string{"--watch", "z"}, "1", "z"},
		{[]string{"--watch", "5", "z"}, "5", "z"},
		{[]string{"--watch=7", "z"}, "7", "z"},
		{[]string{"z", "--watch"}, "1", "z"},
	} {
		p, err := parse(tc.argv, fs, []Arg{Pos("name", "")})
		if err != nil {
			t.Fatal(err)
		}
		c := &Ctx{p: p}
		if c.Str("watch") != tc.watch || c.Arg("name") != tc.arg {
			t.Errorf("%v: watch %q name %q", tc.argv, c.Str("watch"), c.Arg("name"))
		}
	}
}

func TestPositionalLayout(t *testing.T) {
	p, err := parse([]string{"a", "b", "c"}, nil, []Arg{PosMany("many", ""), Pos("last", "")})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.args["many"], ",") != "a,b" || p.args["last"][0] != "c" {
		t.Fatalf("%v", p.args)
	}
	if _, err := parse(nil, nil, []Arg{PosOpt("opt", "")}); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	saved, savedNames := registry, names
	defer func() { registry, names = saved, savedNames }()
	registry, names = map[string]*Cmd{}, nil
	Register("t", Cmd{Name: "server list"}, Cmd{Name: "server show"}, Cmd{Name: "service list"})
	for in, want := range map[string]string{"server list": "server list", "server li": "server list", "serv l": "", "servi l": "service list"} {
		c, _ := find(strings.Fields(in))
		got := ""
		if c != nil {
			got = c.Name
		}
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestIsID(t *testing.T) {
	for s, want := range map[string]bool{
		"3291f1ad-96a3-4fbf-9b0b-c4bc4044fa4a": true,
		"db4b7f043f9e463e9ec4ee8bb8aff448":     true,
		"default":                              false,
		"my-network":                           false,
	} {
		if IsID(s) != want {
			t.Errorf("IsID(%q) != %v", s, want)
		}
	}
}

func TestOutput(t *testing.T) {
	var buf bytes.Buffer
	p, _ := parse([]string{"-f", "value"}, append(outputFlags, listFlags...), nil)
	c := &Ctx{p: p, Out: &buf, app: &App{}}
	items := []M{{"id": "1", "name": "b", "tags": []any{"x", "y"}}, {"id": "2", "name": "a"}}
	cols := Cols("ID", "id", "Name", "name", "Tags", "tags")
	if err := c.PrintList(items, cols); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "1 b x, y\n2 a \n" {
		t.Fatalf("got %q", buf.String())
	}
	buf.Reset()
	p, _ = parse([]string{"-f", "json", "-c", "name", "--sort-column", "Name"}, append(outputFlags, listFlags...), nil)
	c.p = p
	if err := c.PrintList(items, cols); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(buf.String()), ""); got != `[{"Name":"a"},{"Name":"b"}]` {
		t.Fatalf("got %s", got)
	}
}

func TestColorize(t *testing.T) {
	c := &Ctx{app: &App{color: true}}
	for _, tc := range []struct{ col, val, want string }{
		{"power_state", "power on", green},
		{"provision_state", "clean wait", cyan},
		{"provision_state", "deploy failed", red + bold},
		{"maintenance", "true", yellow},
		{"maintenance", "false", ""},
		{"name", "active", ""},
	} {
		want := tc.val
		if tc.want != "" {
			want = tc.want + tc.val + reset
		}
		if got := c.colorize(tc.col, tc.val); got != want {
			t.Errorf("%s=%s: got %q", tc.col, tc.val, got)
		}
	}
}
