package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cloud"
)

// M is a decoded JSON object.
type M = map[string]any

type Ctx struct {
	Cmd     *Cmd
	Out     io.Writer
	app     *App
	p       *parsed
	headers map[string]map[string]string
}

// SetHeaders adds headers to every request this command sends to svc.
func (c *Ctx) SetHeaders(svc string, h map[string]string) {
	if c.headers == nil {
		c.headers = map[string]map[string]string{}
	}
	c.headers[svc] = h
}

func (c *Ctx) Str(name string) string {
	if v := c.p.vals[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func (c *Ctx) Bool(name string) bool { return c.p.set[name] }

// Has reports whether a flag was given on the command line.
func (c *Ctx) Has(name string) bool { return c.p.set[name] }

func (c *Ctx) Int(name string) int {
	n, _ := strconv.Atoi(c.Str(name))
	return n
}

func (c *Ctx) List(name string) []string { return c.p.vals[name] }

func (c *Ctx) KV(name string) map[string]string {
	v := c.p.vals[name]
	if len(v) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, kv := range v {
		k, val, _ := strings.Cut(kv, "=")
		out[k] = val
	}
	return out
}

// KVAny is KV as a JSON-ready map.
func (c *Ctx) KVAny(name string) M {
	kv := c.KV(name)
	if kv == nil {
		return nil
	}
	out := M{}
	for k, v := range kv {
		out[k] = v
	}
	return out
}

func (c *Ctx) Arg(name string) string {
	if v := c.p.args[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func (c *Ctx) Args(name string) []string { return c.p.args[name] }

// Ordered returns the given flags as {name, value} pairs in command line order.
func (c *Ctx) Ordered(names ...string) [][2]string {
	var out [][2]string
	for _, o := range c.p.order {
		if contains(names, o[0]) {
			out = append(out, o)
		}
	}
	return out
}

func (c *Ctx) Stderr() io.Writer { return c.app.Stderr }

// StderrTTY reports whether progress output can be drawn on stderr.
func (c *Ctx) StderrTTY() bool { return isTTY(os.Stderr) }

// Progress tells how far a long command is, replacing the previous message.
func (c *Ctx) Progress(msg string) {
	if c.app.progress != nil {
		c.app.progress(msg)
	} else if c.StderrTTY() {
		fmt.Fprintf(c.app.Stderr, "\r%s\r", msg)
	}
}

// Prompt asks a question on the terminal.
var Prompt = func(question string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", err
	}
	defer tty.Close()
	fmt.Fprint(tty, question)
	answer, err := bufio.NewReader(tty).ReadString('\n')
	return strings.TrimSpace(answer), err
}

// Confirm asks to go on, unless the command got --yes.
func (c *Ctx) Confirm(question string) error {
	if c.Bool("yes") {
		return nil
	}
	if c.app.progress != nil {
		return fmt.Errorf("confirmation needed, use --yes")
	}
	answer, err := Prompt(question + " [y/N] ")
	if err != nil {
		return fmt.Errorf("confirmation needed, use --yes: %v", err)
	}
	if a := strings.ToLower(answer); a != "y" && a != "yes" {
		return fmt.Errorf("aborted")
	}
	return nil
}

func (c *Ctx) Verbose() bool { return c.p.set["verbose"] }

func (c *Ctx) Info(format string, a ...any) {
	if c.Verbose() {
		fmt.Fprintf(c.app.Stderr, format+"\n", a...)
	}
}

func (c *Ctx) Warn(format string, a ...any) {
	fmt.Fprintf(c.app.Stderr, "%s %s\n", c.app.paintErr(yellow, "Warning:"), fmt.Sprintf(format, a...))
}

func (c *Ctx) Errorf(format string, a ...any) {
	fmt.Fprintf(c.app.Stderr, "%s %s\n", c.app.paintErr(red, "Error:"), fmt.Sprintf(format, a...))
}

func (c *Ctx) Session() (*cloud.Session, error) { return c.app.Session() }

// Config returns the resolved cloud configuration without authenticating.
func (c *Ctx) Config() (*cloud.Config, error) { return c.app.config() }

func Errorf(format string, a ...any) error { return fmt.Errorf(format, a...) }

// ReadFile reads a file, "-" meaning stdin.
func ReadFile(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

// ---- API calls ----

func (c *Ctx) Endpoint(svc string) (string, error) {
	s, err := c.Session()
	if err != nil {
		return "", err
	}
	return s.Endpoint(svc)
}

// Do sends a request to a service; r.URL is relative to the service endpoint.
func (c *Ctx) Do(svc string, r cloud.Req) (*cloud.Resp, error) {
	s, err := c.Session()
	if err != nil {
		return nil, err
	}
	ep, err := s.Endpoint(svc)
	if err != nil {
		return nil, err
	}
	r.URL = cloud.JoinURL(ep, r.URL)
	hdrs, err := s.VersionHeaders(svc)
	if err != nil {
		return nil, err
	}
	for k, v := range c.headers[svc] {
		if hdrs == nil {
			hdrs = map[string]string{}
		}
		hdrs[k] = v
	}
	for k, v := range hdrs {
		if r.Headers == nil {
			r.Headers = map[string]string{}
		}
		if _, set := r.Headers[k]; !set {
			r.Headers[k] = v
		}
	}
	return s.Do(r)
}

func (c *Ctx) call(svc, method, path string, body any, q url.Values) (M, error) {
	r, err := c.Do(svc, cloud.Req{Method: method, URL: path, Body: body, Query: q})
	if err != nil {
		return nil, err
	}
	return r.JSON()
}

func (c *Ctx) Get(svc, path string, q url.Values) (M, error) { return c.call(svc, "GET", path, nil, q) }
func (c *Ctx) Post(svc, path string, body any) (M, error) {
	return c.call(svc, "POST", path, body, nil)
}
func (c *Ctx) Put(svc, path string, body any) (M, error) { return c.call(svc, "PUT", path, body, nil) }
func (c *Ctx) Patch(svc, path string, body any) (M, error) {
	return c.call(svc, "PATCH", path, body, nil)
}
func (c *Ctx) Delete(svc, path string) error { return c.DeleteQ(svc, path, nil) }

func (c *Ctx) DeleteQ(svc, path string, q url.Values) error {
	_, err := c.Do(svc, cloud.Req{Method: "DELETE", URL: path, Query: q})
	return err
}

// CurrentProjectID is the token's project.
func (c *Ctx) CurrentProjectID() (string, error) {
	s, err := c.Session()
	if err != nil {
		return "", err
	}
	return s.ProjectID(), nil
}

// GetAll lists a collection, following pagination links.
func (c *Ctx) GetAll(svc, path, key string, q url.Values) ([]M, error) {
	return c.list(svc, path, key, q, true)
}

// GetPage returns a single page of a collection.
func (c *Ctx) GetPage(svc, path, key string, q url.Values) ([]M, error) {
	return c.list(svc, path, key, q, false)
}

var reImageRoot = regexp.MustCompile(`/v2(\.\d+)?/?$`)

func (c *Ctx) list(svc, path, key string, q url.Values, all bool) ([]M, error) {
	out := []M{}
	next := path
	for page := 0; next != ""; page++ {
		var m M
		var err error
		if page == 0 {
			m, err = c.Get(svc, next, q)
		} else {
			m, err = c.Get(svc, next, nil)
		}
		if err != nil {
			return nil, err
		}
		items := Maps(m[key])
		out = append(out, items...)
		next = ""
		if !all || len(items) == 0 {
			break
		}
		for k, v := range m {
			// Octavia names some of them differently (e.g. flavorprofile_links for flavorprofiles).
			if !strings.HasSuffix(k, "_links") {
				continue
			}
			for _, l := range Maps(v) {
				if l["rel"] == "next" {
					next = S(l["href"])
				}
			}
		}
		switch lm := m["links"].(type) {
		case M:
			if next == "" {
				next = S(lm["next"])
			}
		case []any:
			for _, l := range Maps(lm) {
				if l["rel"] == "next" && next == "" {
					next = S(l["href"])
				}
			}
		}
		if n := S(m["next"]); strings.HasPrefix(n, "http") && next == "" {
			next = n
		} else if n != "" && next == "" {
			ep, _ := c.Endpoint(svc)
			next = strings.TrimRight(reImageRoot.ReplaceAllString(ep, ""), "/") + n
		}
	}
	return out, nil
}

// ---- value helpers ----

func Maps(v any) []M {
	s, _ := v.([]any)
	out := make([]M, 0, len(s))
	for _, x := range s {
		if m, ok := x.(M); ok {
			out = append(out, m)
		}
	}
	return out
}

// Sub returns m[key] as an object (empty if missing).
func Sub(m M, key string) M {
	if o, ok := m[key].(M); ok {
		return o
	}
	return M{}
}

func S(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func Dig(m M, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(M)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

// Size formats a number of bytes, e.g. 1.5G.
func Size(v any) string {
	n, _ := strconv.ParseFloat(S(v), 64)
	units := []string{"", "K", "M", "G", "T", "P"}
	i := 0
	for n >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", n), ".0") + units[i]
}

func Truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != "" && !strings.EqualFold(t, "false")
	case json.Number:
		return t.String() != "0"
	case []any:
		return len(t) > 0
	case M:
		return len(t) > 0
	}
	return true
}

func ParseBool(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "1", "t", "true", "on", "y", "yes":
		return true, nil
	case "0", "f", "false", "off", "n", "no":
		return false, nil
	}
	return false, fmt.Errorf("invalid boolean %q", s)
}

// ---- resource lookup ----

var reID = regexp.MustCompile(`^(?i:[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12})$`)

// IsID reports whether ref looks like a UUID or a keystone hex ID.
func IsID(ref string) bool { return reID.MatchString(ref) }

// Res describes how to look up a resource by name or ID.
type Res struct {
	Svc      string
	Path     string // collection path, e.g. "/networks"
	Key      string // singular body key ("" if the body is the object)
	ListKey  string // plural body key
	Name     string // human name, e.g. "network"
	NameKey  string // default "name"
	ListPath string // list path if different, e.g. "/servers/detail"
	Query    url.Values
	AnyID    bool // IDs are free-form (flavors, domains...): always try GET first
	NoFilter bool // the API has no name filter: list all and match
}

func (r Res) nameKey() string {
	if r.NameKey != "" {
		return r.NameKey
	}
	return "name"
}

type NotFoundError struct{ What, Ref string }

func (e *NotFoundError) Error() string { return fmt.Sprintf("no %s found for %q", e.What, e.Ref) }

// Get fetches a resource by ID.
func (c *Ctx) GetRes(r Res, id string) (M, error) {
	m, err := c.Get(r.Svc, r.Path+"/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	if r.Key == "" {
		return m, nil
	}
	return Sub(m, r.Key), nil
}

// Find resolves a name or ID to a resource. IDs are fetched directly; names
// are looked up with a single filtered list call.
func (c *Ctx) Find(r Res, ref string) (M, error) {
	if ref == "" {
		return nil, fmt.Errorf("empty %s name or ID", r.Name)
	}
	listFirst := r.AnyID && !IsID(ref) && r.ListKey != ""
	if listFirst {
		if o, err := c.findByName(r, ref); err == nil || !isNotFound(err) {
			return o, err
		}
	}
	if IsID(ref) || r.AnyID {
		o, err := c.GetRes(r, ref)
		if err == nil {
			return o, nil
		}
		if !cloud.IsStatus(err, 404, 400) || !r.AnyID {
			if cloud.IsNotFound(err) {
				return nil, &NotFoundError{r.Name, ref}
			}
			return nil, err
		}
	}
	if listFirst {
		return nil, &NotFoundError{r.Name, ref}
	}
	return c.findByName(r, ref)
}

func isNotFound(err error) bool {
	_, ok := err.(*NotFoundError)
	return ok
}

func (c *Ctx) findByName(r Res, ref string) (M, error) {
	q := url.Values{}
	for k, v := range r.Query {
		q[k] = v
	}
	if !r.NoFilter {
		q.Set(r.nameKey(), ref)
	}
	lp := r.ListPath
	if lp == "" {
		lp = r.Path
	}
	items, err := c.GetAll(r.Svc, lp, r.ListKey, q)
	if err != nil {
		return nil, err
	}
	var found []M
	for _, it := range items {
		if S(it["id"]) == ref || S(it[r.nameKey()]) == ref {
			found = append(found, it)
		}
	}
	switch len(found) {
	case 0:
		return nil, &NotFoundError{r.Name, ref}
	case 1:
		return found[0], nil
	}
	ids := make([]string, len(found))
	for i, f := range found {
		ids[i] = S(f["id"])
	}
	return nil, fmt.Errorf("%d %ss are named %q, use an ID: %s", len(found), r.Name, ref, strings.Join(ids, ", "))
}

// FindID resolves a name or ID to an ID; an ID is returned without any call.
func (c *Ctx) FindID(r Res, ref string) (string, error) {
	if IsID(ref) && !r.AnyID {
		return ref, nil
	}
	o, err := c.Find(r, ref)
	if err != nil {
		return "", err
	}
	return S(o["id"]), nil
}

// Each runs fn on every ref, reports failures and returns a summary error.
func (c *Ctx) Each(refs []string, what string, fn func(ref string) error) error {
	failed := 0
	for _, ref := range refs {
		if err := fn(ref); err != nil {
			failed++
			c.Errorf("%s %s: %v", what, ref, err)
		}
	}
	if failed > 0 {
		return &ExitError{Code: 1, Msg: fmt.Sprintf("%d of %d %s operations failed", failed, len(refs), what)}
	}
	return nil
}

// DeleteAll deletes resources by name or ID (IDs need a single DELETE).
func (c *Ctx) DeleteAll(r Res, refs []string) error {
	return c.Each(refs, r.Name, func(ref string) error {
		id, err := c.FindID(r, ref)
		if err != nil {
			return err
		}
		err = c.Delete(r.Svc, r.Path+"/"+url.PathEscape(id))
		if cloud.IsNotFound(err) {
			return &NotFoundError{r.Name, ref}
		}
		return err
	})
}

// ---- identity shortcuts (resolved from the token when possible) ----

var (
	ResDomain  = Res{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Name: "domain", AnyID: true}
	ResProject = Res{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Name: "project"}
	ResUser    = Res{Svc: "identity", Path: "/users", Key: "user", ListKey: "users", Name: "user"}
)

// DomainID resolves a domain name or ID; the token's domains need no call.
func (c *Ctx) DomainID(ref string) (string, error) {
	if ref == "" || IsID(ref) {
		return ref, nil
	}
	if s, err := c.Session(); err == nil {
		for _, d := range [][2]string{first(s.ProjectDomain()), first(s.UserDomain())} {
			if d[0] != "" && (ref == d[0] || ref == d[1]) {
				return d[0], nil
			}
		}
	}
	return c.FindID(ResDomain, ref)
}

func first(a, b string) [2]string { return [2]string{a, b} }

// ProjectID resolves a project name or ID, optionally within a domain.
// An ID or the token's own project need no API call.
func (c *Ctx) ProjectID(ref, domain string) (string, error) {
	if ref == "" || IsID(ref) {
		return ref, nil
	}
	s, err := c.Session()
	if err != nil {
		return "", err
	}
	if ref == s.ProjectName() || ref == s.ProjectID() {
		did, dname := s.ProjectDomain()
		if domain == "" || domain == did || domain == dname {
			return s.ProjectID(), nil
		}
	}
	r := ResProject
	if domain != "" {
		did, err := c.DomainID(domain)
		if err != nil {
			return "", err
		}
		r.Query = url.Values{"domain_id": {did}}
	}
	id, err := c.FindID(r, ref)
	if cloud.IsStatus(err, 403) {
		// non-admin users can still see their own projects
		r.Path, r.ListPath = "/auth/projects", "/auth/projects"
		r.NoFilter = true
		return c.FindID(r, ref)
	}
	return id, err
}

// UserID resolves a user name or ID, optionally within a domain.
func (c *Ctx) UserID(ref, domain string) (string, error) {
	if ref == "" || IsID(ref) {
		return ref, nil
	}
	s, err := c.Session()
	if err != nil {
		return "", err
	}
	if ref == s.UserName() || ref == s.UserID() {
		did, dname := s.UserDomain()
		if domain == "" || domain == did || domain == dname {
			return s.UserID(), nil
		}
	}
	r := ResUser
	if domain != "" {
		did, err := c.DomainID(domain)
		if err != nil {
			return "", err
		}
		r.Query = url.Values{"domain_id": {did}}
	}
	return c.FindID(r, ref)
}

// ProjectFlag resolves --<name> (with --<name>-domain when present).
func (c *Ctx) ProjectFlag(name string) (string, error) {
	return c.ProjectID(c.Str(name), c.Str(name+"-domain"))
}
