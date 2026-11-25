package network

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

type gKind int

const (
	gStr gKind = iota
	gInt
	gBool  // flag sets true, off sets false
	gList  // repeatable string
	gRef   // name or ID resolved with res
	gRefs  // repeatable gRef
	gKV    // repeatable key=value, as an object
	gKVInt // gKV with integer values
)

const (
	gC = 1 << iota
	gU
	gCU = gC | gU
)

// gf maps a flag to an API attribute.
type gf struct {
	flag, key, help string
	kind            gKind
	off             string
	res             *cli.Res
	mode            int
	req             bool
	oneOf           []string
	meta            string
}

func (f gf) cliFlags(create bool) []cli.Flag {
	var fl cli.Flag
	switch f.kind {
	case gInt:
		fl = cli.Int(f.flag, f.help)
	case gBool:
		out := []cli.Flag{cli.Bool(f.flag, f.help)}
		if f.off != "" {
			out = append(out, cli.Bool(f.off, "Opposite of --"+f.flag))
		}
		return out
	case gList, gRefs:
		fl = cli.List(f.flag, f.help)
	case gKV, gKVInt:
		fl = cli.KV(f.flag, f.help)
	default:
		fl = cli.Str(f.flag, f.help)
	}
	if f.req && create {
		fl = fl.Req()
	}
	if f.meta != "" {
		fl = fl.Meta(f.meta)
	}
	if len(f.oneOf) > 0 {
		fl = fl.OneOf(f.oneOf...)
	}
	return []cli.Flag{fl}
}

func gFlags(fs []gf, mode int) ([]cli.Flag, [][]string) {
	var out []cli.Flag
	var excl [][]string
	for _, f := range fs {
		if f.mode&mode == 0 {
			continue
		}
		out = append(out, f.cliFlags(mode == gC)...)
		if f.kind == gBool && f.off != "" {
			excl = append(excl, []string{f.flag, f.off})
		}
	}
	return out, excl
}

func gAttrs(c *cli.Ctx, fs []gf, mode int) (M, error) {
	attrs := M{}
	for _, f := range fs {
		if f.mode&mode == 0 {
			continue
		}
		switch f.kind {
		case gBool:
			if f.off != "" {
				setBool(c, attrs, f.flag, f.off, f.key)
			} else if c.Bool(f.flag) {
				attrs[f.key] = true
			}
		case gList:
			if c.Has(f.flag) {
				attrs[f.key] = c.List(f.flag)
			}
		case gRef:
			if c.Has(f.flag) {
				id, err := c.FindID(*f.res, c.Str(f.flag))
				if err != nil {
					return nil, err
				}
				attrs[f.key] = id
			}
		case gRefs:
			if c.Has(f.flag) {
				ids, err := gIDs(c, *f.res, c.List(f.flag))
				if err != nil {
					return nil, err
				}
				attrs[f.key] = ids
			}
		case gKV:
			if c.Has(f.flag) {
				attrs[f.key] = gKVs(c, f.flag)
			}
		case gKVInt:
			if c.Has(f.flag) {
				m := gKVs(c, f.flag)
				for k, v := range m {
					n, err := strconv.Atoi(cli.S(v))
					if err != nil {
						return nil, cli.Errorf("--%s: %s=%q is not an integer", f.flag, k, v)
					}
					m[k] = n
				}
				attrs[f.key] = m
			}
		case gInt:
			setInt(c, attrs, f.flag, f.key)
		default:
			setStr(c, attrs, f.flag, f.key)
		}
	}
	return attrs, nil
}

// gKVs parses repeatable k=v[,k=v...] values; a part without "=" belongs
// to the previous value.
func gKVs(c *cli.Ctx, flag string) M {
	m := M{}
	for _, v := range c.List(flag) {
		last := ""
		for _, part := range strings.Split(v, ",") {
			if k, val, ok := strings.Cut(part, "="); ok {
				m[k], last = val, k
			} else if last != "" {
				m[last] = cli.S(m[last]) + "," + part
			}
		}
	}
	return m
}

func gIDs(c *cli.Ctx, r cli.Res, refs []string) ([]any, error) {
	ids := []any{}
	for _, ref := range refs {
		id, err := c.FindID(r, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// gspec describes a plain CRUD resource; parent makes it a sub-resource
// (<parent path>/<id>/<sub>) whose parent is the first positional argument.
type gspec struct {
	cmd, what, arg string
	r              cli.Res
	fields         []gf
	cols, long     []string
	named          bool
	project        bool
	update         string
	parent         *cli.Res
	parentArg      string
	parentLast     bool // the parent comes after the resource on show/set/delete (OSC bgpvpn association order)
	listQuery      func(*cli.Ctx, url.Values) error
	extraList      []cli.Flag
	preCreate      func(*cli.Ctx, M) error
	fixAttrs       func(c *cli.Ctx, attrs M) error
	preSet         func(c *cli.Ctx, o, attrs M) error
	setFlags       []cli.Flag
	setExcl        [][]string
}

func (s gspec) res(c *cli.Ctx) (cli.Res, error) {
	if s.parent == nil {
		return s.r, nil
	}
	pid, err := c.FindID(*s.parent, c.Arg(s.parentArg))
	if err != nil {
		return cli.Res{}, err
	}
	r := s.r
	r.Path = s.parent.Path + "/" + pid + s.r.Path
	return r, nil
}

func (s gspec) args(a ...cli.Arg) []cli.Arg {
	if s.parent == nil {
		return a
	}
	p := cli.Pos(s.parentArg, strings.ToUpper(s.parent.Name[:1])+s.parent.Name[1:]+" (name or ID)")
	if s.parentLast && len(a) > 0 {
		return append(a, p)
	}
	return append([]cli.Arg{p}, a...)
}

func (s gspec) cmds() []cli.Cmd {
	ref := cli.Pos(s.arg, s.title()+" (name or ID)")
	cflags, cexcl := gFlags(s.fields, gC)
	if s.project {
		cflags = append(cflags, projectFlags...)
	}
	var cargs []cli.Arg
	if s.named {
		cargs = []cli.Arg{cli.Pos("name", "New "+s.what+" name")}
	}
	uflags, uexcl := gFlags(s.fields, gU)
	uflags = append(uflags, s.setFlags...)
	uexcl = append(uexcl, s.setExcl...)
	lflags := append([]cli.Flag{}, s.extraList...)
	if len(s.long) > 0 {
		lflags = append(lflags, cli.Bool("long", "List more fields"))
	}
	if s.project {
		lflags = append(lflags, projectFlags...)
	}
	upd := s.update
	if upd == "" {
		upd = "set"
	}
	return []cli.Cmd{
		{Name: s.cmd + " create", Help: "Create a " + s.what, Out: cli.OutShow, Args: s.args(cargs...), Flags: cflags, Excl: cexcl, Run: s.create},
		{Name: s.cmd + " delete", Help: "Delete " + s.what + "s", Args: s.args(cli.PosMany(s.arg, s.title()+" (name or ID)")),
			Run: func(c *cli.Ctx) error {
				r, err := s.res(c)
				if err != nil {
					return err
				}
				return c.DeleteAll(r, c.Args(s.arg))
			}},
		{Name: s.cmd + " list", Help: "List " + s.what + "s", Out: cli.OutList, Args: s.args(), Flags: lflags, Run: s.list},
		{Name: s.cmd + " " + upd, Help: "Set " + s.what + " properties", Args: s.args(ref), Flags: uflags, Excl: uexcl, Run: s.set},
		{Name: s.cmd + " show", Help: "Show " + s.what + " details", Out: cli.OutShow, Args: s.args(ref),
			Run: func(c *cli.Ctx) error {
				r, err := s.res(c)
				if err != nil {
					return err
				}
				return show(r, s.arg)(c)
			}},
	}
}

func (s gspec) title() string { return strings.ToUpper(s.what[:1]) + s.what[1:] }

func (s gspec) create(c *cli.Ctx) error {
	attrs, err := s.attrs(c, gC)
	if err != nil {
		return err
	}
	if s.named {
		attrs["name"] = c.Arg("name")
	}
	if s.preCreate != nil {
		if err := s.preCreate(c, attrs); err != nil {
			return err
		}
	}
	r, err := s.res(c)
	if err != nil {
		return err
	}
	return qosCreate(c, r, attrs)
}

func (s gspec) list(c *cli.Ctx) error {
	r, err := s.res(c)
	if err != nil {
		return err
	}
	pairs := s.cols
	if c.Bool("long") {
		pairs = append(append([]string{}, s.cols...), s.long...)
	}
	q := url.Values{}
	if s.listQuery != nil {
		if err := s.listQuery(c, q); err != nil {
			return err
		}
	}
	return qosList(c, r, q, cli.Cols(pairs...))
}

func (s gspec) attrs(c *cli.Ctx, mode int) (M, error) {
	attrs, err := gAttrs(c, s.fields, mode)
	if err != nil || s.fixAttrs == nil {
		return attrs, err
	}
	return attrs, s.fixAttrs(c, attrs)
}

func (s gspec) set(c *cli.Ctx) error {
	attrs, err := s.attrs(c, gU)
	if err != nil {
		return err
	}
	r, err := s.res(c)
	if err != nil {
		return err
	}
	if s.preSet == nil {
		return qosSet(c, r, c.Arg(s.arg), attrs)
	}
	o, err := c.Find(r, c.Arg(s.arg))
	if err != nil {
		return err
	}
	if err := s.preSet(c, o, attrs); err != nil || len(attrs) == 0 {
		return err
	}
	_, err = update(c, r, cli.S(o["id"]), attrs)
	return err
}

// gMerge adds or removes refs (resolved to IDs) from the list o[key].
func gMerge(c *cli.Ctx, r cli.Res, o M, key string, refs []string, add, clear bool) ([]any, error) {
	ids, err := gIDs(c, r, refs)
	if err != nil {
		return nil, err
	}
	var cur []any
	if !clear {
		cur, _ = o[key].([]any)
	}
	out := []any{}
	if add {
		out = append(out, cur...)
		for _, id := range ids {
			if !gHas(out, id) {
				out = append(out, id)
			}
		}
		return out, nil
	}
	for _, x := range cur {
		if !gHas(ids, x) {
			out = append(out, x)
		}
	}
	return out, nil
}

func gHas(l []any, x any) bool {
	for _, y := range l {
		if cli.S(y) == cli.S(x) {
			return true
		}
	}
	return false
}

// gu is an unset flag: with list (refs resolved by res, or raw strings) it
// removes items from o[key] and all clears it; otherwise it sets key to val.
type gu struct {
	flag, key, help string
	val             any
	list            bool
	res             *cli.Res
	all             string
}

func (s gspec) unset(fs ...gu) cli.Cmd {
	var flags []cli.Flag
	for _, f := range fs {
		if !f.list {
			flags = append(flags, cli.Bool(f.flag, f.help))
			continue
		}
		flags = append(flags, cli.List(f.flag, f.help))
		if f.all != "" {
			flags = append(flags, cli.Bool(f.all, "Remove all of them"))
		}
	}
	return cli.Cmd{
		Name: s.cmd + " unset", Help: "Unset " + s.what + " properties", Args: s.args(cli.Pos(s.arg, s.title()+" (name or ID)")), Flags: flags,
		Run: func(c *cli.Ctx) error {
			r, err := s.res(c)
			if err != nil {
				return err
			}
			o, err := c.Find(r, c.Arg(s.arg))
			if err != nil {
				return err
			}
			attrs := M{}
			for _, f := range fs {
				switch {
				case !f.list && c.Bool(f.flag):
					attrs[f.key] = f.val
				case f.list && f.all != "" && c.Bool(f.all):
					attrs[f.key] = []any{}
				case f.list && c.Has(f.flag) && f.res != nil:
					if attrs[f.key], err = gMerge(c, *f.res, o, f.key, c.List(f.flag), false, false); err != nil {
						return err
					}
				case f.list && c.Has(f.flag):
					cur, _ := o[f.key].([]any)
					out := []any{}
					for _, x := range cur {
						if !gHas(gAny(c.List(f.flag)), x) {
							out = append(out, x)
						}
					}
					attrs[f.key] = out
				}
			}
			if len(attrs) == 0 {
				return nil
			}
			_, err = update(c, r, cli.S(o["id"]), attrs)
			return err
		},
	}
}

func gAny(l []string) []any {
	out := make([]any, len(l))
	for i, x := range l {
		out[i] = x
	}
	return out
}
