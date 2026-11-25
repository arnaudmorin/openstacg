// Package object implements the Object Store v1 (Swift) commands.
package object

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
)

type M = app.M

const svc = "object"

func quote(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(string("0123456789abcdef"[c>>4])+string("0123456789abcdef"[c&15])))
		}
	}
	return b.String()
}

func do(c *app.Ctx, method, path string, body io.Reader, hdr map[string]string, q url.Values) (*cloud.Resp, error) {
	ep := c.Endpoint(svc)
	u := ep
	if path != "" {
		u = strings.TrimRight(ep, "/") + "/" + path
	}
	return c.S().Do(cloud.Req{Method: method, URL: u, Body: body, Headers: hdr, Query: q})
}

func accountID(c *app.Ctx) string {
	u, _ := url.Parse(c.Endpoint(svc))
	parts := strings.Split(u.Path, "/")
	return parts[len(parts)-1]
}

func setProps(c *app.Ctx, tag string) map[string]string {
	h := map[string]string{}
	for k, v := range c.Args.Dict("property") {
		ks, vs := k, app.Str(v)
		if !isASCII(ks) || !isASCII(vs) {
			c.Error("Cannot set property %s to non-ascii value", k)
			continue
		}
		h[strings.Replace(tag, "%s", ks, 1)] = vs
	}
	return h
}

func unsetProps(c *app.Ctx, tag string) map[string]string {
	h := map[string]string{}
	for _, k := range c.Args.List("property") {
		h[strings.Replace(tag, "%s", k, 1)] = "x"
	}
	return h
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

func getProps(h map[string][]string, prefix string) map[string]any {
	p := map[string]any{}
	for k, v := range h {
		if strings.HasPrefix(strings.ToLower(k), prefix) {
			p[k[len(prefix):]] = strings.Join(v, ", ")
		}
	}
	return p
}

func hget(r *cloud.Resp, k string) any {
	if v := r.Header.Values(k); len(v) > 0 {
		return v[0]
	}
	return nil
}

func listing(c *app.Ctx, path string, all bool, delim string) ([]M, error) {
	a := c.Args
	base := url.Values{"format": {"json"}}
	var out []M
	marker := a.Str("marker")
	for {
		q := url.Values{}
		for k, v := range base {
			q[k] = v
		}
		if a.Truthy("limit") {
			q.Set("limit", a.Str("limit"))
		}
		if marker != "" {
			q.Set("marker", marker)
		}
		if a.Truthy("end_marker") {
			q.Set("end_marker", a.Str("end_marker"))
		}
		if a.Truthy("prefix") {
			q.Set("prefix", a.Str("prefix"))
		}
		if delim != "" {
			q.Set("delimiter", delim)
		}
		r, err := do(c, "GET", path, nil, nil, q)
		if err != nil {
			return nil, err
		}
		v, _ := r.JSONAny()
		page := app.ToMaps(v)
		out = append(out, page...)
		if !all || len(page) == 0 {
			break
		}
		last := page[len(page)-1]
		if n, ok := last["name"]; ok {
			marker = app.Str(n)
		} else {
			marker = app.Str(last["subdir"])
		}
	}
	return out, nil
}

func init() {
	r := app.Register
	r("container create", func(c *app.Ctx) (any, error) {
		a := c.Args
		var rows []M
		for _, ct := range a.List("containers") {
			if len(ct) > 256 {
				c.Warn("Container name is %d characters long, the default limit is 256", len(ct))
			}
			h := map[string]string{}
			if a.Bool("public") {
				h["x-container-read"] = ".r:*,.rlistings"
			}
			if a.IsSet("storage_policy") {
				h["x-storage-policy"] = a.Str("storage_policy")
			}
			resp, err := do(c, "PUT", quote(ct), nil, h, nil)
			if err != nil {
				return nil, err
			}
			rows = append(rows, M{"account": accountID(c), "container": ct, "x-trans-id": hget(resp, "x-trans-id")})
		}
		return app.MakeList(rows, []app.Col{{Header: "account", Key: "account"}, {Header: "container", Key: "container"}, {Header: "x-trans-id", Key: "x-trans-id"}}), nil
	})
	r("container delete", func(c *app.Ctx) (any, error) {
		for _, ct := range c.Args.List("containers") {
			if c.Args.Bool("recursive") {
				objs, err := listing(c, quote(ct), false, "")
				if err != nil {
					return nil, err
				}
				for _, o := range objs {
					if _, err := do(c, "DELETE", quote(ct)+"/"+quote(app.Str(o["name"])), nil, nil, nil); err != nil {
						return nil, err
					}
				}
			}
			if _, err := do(c, "DELETE", quote(ct), nil, nil, nil); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	r("container list", func(c *app.Ctx) (any, error) {
		data, err := listing(c, "", c.Args.Bool("all"), "")
		if err != nil {
			return nil, err
		}
		cl := []app.Col{{Header: "Name"}}
		if c.Args.Bool("long") {
			cl = append(cl, app.Col{Header: "Bytes"}, app.Col{Header: "Count"})
		}
		return app.MakeList(data, cl), nil
	})
	r("container save", func(c *app.Ctx) (any, error) {
		ct := c.Args.Str("container")
		objs, err := listing(c, quote(ct), false, "")
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if err := saveObject(c, ct, app.Str(o["name"]), ""); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	r("container set", func(c *app.Ctx) (any, error) {
		if h := setProps(c, "X-Container-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", quote(c.Args.Str("container")), nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
	r("container show", func(c *app.Ctx) (any, error) {
		ct := c.Args.Str("container")
		resp, err := do(c, "HEAD", quote(ct), nil, nil, nil)
		if err != nil {
			return nil, err
		}
		data := map[string]any{"account": accountID(c), "container": ct, "object_count": hget(resp, "x-container-object-count"),
			"bytes_used": hget(resp, "x-container-bytes-used"), "storage_policy": hget(resp, "x-storage-policy")}
		for _, x := range [][2]string{{"x-container-read", "read_acl"}, {"x-container-write", "write_acl"}, {"x-container-sync-to", "sync_to"}, {"x-container-sync-key", "sync_key"}} {
			if v := hget(resp, x[0]); v != nil {
				data[x[1]] = v
			}
		}
		if p := getProps(resp.Header, "x-container-meta-"); len(p) > 0 {
			data["properties"] = app.FDict(p)
		}
		return app.ShowMap(data), nil
	})
	r("container unset", func(c *app.Ctx) (any, error) {
		if h := unsetProps(c, "X-Remove-Container-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", quote(c.Args.Str("container")), nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
	r("object create", func(c *app.Ctx) (any, error) {
		a := c.Args
		objs := a.List("objects")
		if a.Truthy("name") && len(objs) > 1 {
			return nil, app.Errorf("Attempting to upload multiple objects and using --name is not permitted")
		}
		ct := a.Str("container")
		var rows []M
		for _, o := range objs {
			if len(o) > 1024 {
				c.Warn("Object name is %d characters long, default limit is 1024", len(o))
			}
			name := o
			if a.Truthy("name") {
				name = a.Str("name")
			}
			f, err := os.Open(o)
			if err != nil {
				return nil, app.Errorf("[Errno 2] No such file or directory: '%s'", o)
			}
			resp, err := do(c, "PUT", quote(ct)+"/"+quote(name), f, nil, nil)
			f.Close()
			if err != nil {
				return nil, err
			}
			rows = append(rows, M{"object": name, "container": ct, "etag": hget(resp, "Etag")})
		}
		return app.MakeList(rows, []app.Col{{Header: "object", Key: "object"}, {Header: "container", Key: "container"}, {Header: "etag", Key: "etag"}}), nil
	})
	r("object delete", func(c *app.Ctx) (any, error) {
		for _, o := range c.Args.List("objects") {
			if _, err := do(c, "DELETE", quote(c.Args.Str("container"))+"/"+quote(o), nil, nil, nil); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	r("object list", func(c *app.Ctx) (any, error) {
		data, err := listing(c, quote(c.Args.Str("container")), c.Args.Bool("all"), c.Args.Str("delimiter"))
		if err != nil {
			return nil, err
		}
		cl := []app.Col{{Header: "Name"}}
		if c.Args.Bool("long") {
			cl = append(cl, app.Col{Header: "Bytes"}, app.Col{Header: "Hash"}, app.Col{Header: "Content Type"}, app.Col{Header: "Last Modified"})
		}
		return app.MakeList(data, cl), nil
	})
	r("object save", func(c *app.Ctx) (any, error) {
		return nil, saveObject(c, c.Args.Str("container"), c.Args.Str("object"), c.Args.Str("file"))
	})
	r("object set", func(c *app.Ctx) (any, error) {
		if h := setProps(c, "X-Object-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", quote(c.Args.Str("container"))+"/"+quote(c.Args.Str("object")), nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
	r("object show", func(c *app.Ctx) (any, error) {
		ct, ob := c.Args.Str("container"), c.Args.Str("object")
		resp, err := do(c, "HEAD", quote(ct)+"/"+quote(ob), nil, nil, nil)
		if err != nil {
			return nil, err
		}
		data := map[string]any{"account": accountID(c), "container": ct, "object": ob, "content-type": hget(resp, "content-type")}
		for _, k := range []string{"content-length", "last-modified", "etag", "x-object-manifest"} {
			if v := hget(resp, k); v != nil {
				data[k] = v
			}
		}
		if p := getProps(resp.Header, "x-object-meta-"); len(p) > 0 {
			data["properties"] = app.FDict(p)
		}
		return app.ShowMap(data), nil
	})
	r("object unset", func(c *app.Ctx) (any, error) {
		if h := unsetProps(c, "X-Remove-Object-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", quote(c.Args.Str("container"))+"/"+quote(c.Args.Str("object")), nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
	r("object store account set", func(c *app.Ctx) (any, error) {
		if h := setProps(c, "X-Account-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", "", nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
	r("object store account show", func(c *app.Ctx) (any, error) {
		resp, err := do(c, "HEAD", "", nil, nil, nil)
		if err != nil {
			return nil, err
		}
		data := map[string]any{}
		if p := getProps(resp.Header, "x-account-meta-"); len(p) > 0 {
			data["properties"] = app.FDict(p)
		}
		data["Containers"] = hget(resp, "x-account-container-count")
		data["Objects"] = hget(resp, "x-account-object-count")
		data["Bytes"] = hget(resp, "x-account-bytes-used")
		data["Account"] = accountID(c)
		return app.ShowMap(data), nil
	})
	r("object store account unset", func(c *app.Ctx) (any, error) {
		if h := unsetProps(c, "X-Remove-Account-Meta-%s"); len(h) > 0 {
			_, err := do(c, "POST", "", nil, h, nil)
			return nil, err
		}
		return nil, nil
	})
}

func saveObject(c *app.Ctx, ct, ob, file string) error {
	if file == "" {
		file = ob
	}
	ep := strings.TrimRight(c.Endpoint(svc), "/")
	resp, err := c.S().Do(cloud.Req{Method: "GET", URL: ep + "/" + quote(ct) + "/" + quote(ob), Raw: true})
	if err != nil {
		return err
	}
	defer resp.HTTP.Body.Close()
	if resp.Status != 200 {
		return nil
	}
	var w io.Writer
	if file == "-" {
		w = os.Stdout
	} else {
		if d := filepath.Dir(file); d != "." && d != "" {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return err
			}
		}
		f, err := os.Create(file)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	_, err = io.CopyBuffer(w, resp.HTTP.Body, make([]byte, 64*1024))
	return err
}
