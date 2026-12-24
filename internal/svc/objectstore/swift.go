package objectstore

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

const svc = "object-store"

const workers = 32

func init() {
	container := cli.Pos("container", "Container")
	pageFlags := []cli.Flag{
		cli.Str("prefix", "Only list the names starting with this"),
		cli.Int("limit", "Maximum number of entries to return"),
		cli.Str("marker", "List the names after this one"),
		cli.Bool("long", "List more fields"),
	}
	cli.Register(svc,
		cli.Cmd{
			Name: "container list", Help: "List containers", Out: cli.OutList, Flags: pageFlags,
			Run: func(c *cli.Ctx) error {
				items, err := list(c, "", nil)
				if err != nil {
					return err
				}
				cols := cli.Cols("Name", "name")
				if c.Bool("long") {
					cols = cli.Cols("Name", "name", "Bytes", "bytes", "Count", "count", "Last Modified", "last_modified")
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "container create", Help: "Create containers",
			Args: []cli.Arg{cli.PosMany("container", "New container name")},
			Run: func(c *cli.Ctx) error {
				return c.Each(c.Args("container"), "container", func(name string) error {
					if name == "" || strings.Contains(name, "/") {
						return cli.Errorf("invalid name")
					}
					_, err := c.Do(svc, cloud.Req{Method: "PUT", URL: path(name, "")})
					return err
				})
			},
		},
		cli.Cmd{
			Name: "container show", Help: "Show container details", Out: cli.OutShow, Args: []cli.Arg{container},
			Run: func(c *cli.Ctx) error {
				h, err := head(c, c.Arg("container"), "")
				if err != nil {
					return err
				}
				return c.PrintPairs("container", c.Arg("container"), "object_count", h.Get("X-Container-Object-Count"),
					"bytes_used", h.Get("X-Container-Bytes-Used"), "storage_policy", h.Get("X-Storage-Policy"),
					"read_acl", h.Get("X-Container-Read"), "write_acl", h.Get("X-Container-Write"),
					"versions_enabled", h.Get("X-Versions-Enabled"), "versions_location", h.Get("X-Versions-Location"),
					"properties", meta(h, "X-Container-Meta-"))
			},
		},
		cli.Cmd{
			Name: "container delete", Help: "Delete containers",
			Args:  []cli.Arg{cli.PosMany("container", "Container")},
			Flags: recurseFlags("Delete the objects of the containers first, with all their versions"),
			Run:   containerDelete,
		},
		cli.Cmd{
			Name: "object list", Help: "List the objects of a container", Out: cli.OutList, Args: []cli.Arg{container},
			Flags: append([]cli.Flag{cli.Str("delimiter", "Group the names up to this character, e.g. /")}, pageFlags...),
			Run: func(c *cli.Ctx) error {
				items, err := list(c, c.Arg("container"), cloud.Q("delimiter", c.Str("delimiter")))
				if err != nil {
					return err
				}
				for _, o := range items {
					if o["name"] == nil {
						o["name"] = o["subdir"]
					}
				}
				cols := cli.Cols("Name", "name")
				if c.Bool("long") {
					cols = cli.Cols("Name", "name", "Bytes", "bytes", "Hash", "hash", "Content Type", "content_type", "Last Modified", "last_modified")
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "object create", Help: "Upload files to a container", Out: cli.OutList,
			Args:  []cli.Arg{container, cli.PosMany("filename", "File to upload")},
			Flags: []cli.Flag{cli.Str("name", "Object name, for a single file (default: the file path)")},
			Run:   objectCreate,
		},
		cli.Cmd{
			Name: "object show", Help: "Show object details", Out: cli.OutShow,
			Args: []cli.Arg{container, cli.Pos("object", "Object")},
			Run: func(c *cli.Ctx) error {
				h, err := head(c, c.Arg("container"), c.Arg("object"))
				if err != nil {
					return err
				}
				return c.PrintPairs("container", c.Arg("container"), "object", c.Arg("object"), "content_length", h.Get("Content-Length"),
					"content_type", h.Get("Content-Type"), "etag", h.Get("Etag"), "last_modified", h.Get("Last-Modified"),
					"static_large_object", h.Get("X-Static-Large-Object"), "object_manifest", h.Get("X-Object-Manifest"),
					"delete_at", h.Get("X-Delete-At"), "properties", meta(h, "X-Object-Meta-"))
			},
		},
		cli.Cmd{
			Name: "object save", Help: "Download objects",
			Args:  []cli.Arg{container, cli.PosMany("object", "Object")},
			Flags: []cli.Flag{cli.Str("file", "Destination file, - for stdout (default: the object name)")},
			Run: func(c *cli.Ctx) error {
				return save(c, func(name string) (io.ReadCloser, error) {
					r, err := get(c, c.Arg("container"), name)
					if err != nil {
						return nil, err
					}
					return r.HTTP.Body, nil
				})
			},
		},
		cli.Cmd{
			Name: "object delete", Help: "Delete objects",
			Args:  []cli.Arg{container, cli.PosAny("object", "Object, or name prefix with --recursive (default: all the objects)")},
			Flags: recurseFlags("Delete all the objects whose name starts with the given prefixes, with all their versions"),
			Run:   objectDelete,
		},
	)
}

func path(container, object string) string {
	p := "/" + escape(container)
	if object != "" {
		p += "/" + escape(object)
	}
	return p
}

func notFound(err error, what, ref string) error {
	if cloud.IsNotFound(err) {
		return &cli.NotFoundError{What: what, Ref: ref}
	}
	return err
}

func head(c *cli.Ctx, container, object string) (http.Header, error) {
	r, err := c.Do(svc, cloud.Req{Method: "HEAD", URL: path(container, object)})
	if err != nil {
		if object != "" {
			return nil, notFound(err, "object", object)
		}
		return nil, notFound(err, "container", container)
	}
	return r.Header, nil
}

func get(c *cli.Ctx, container, name string) (*cloud.Resp, error) {
	// Go would otherwise decompress the objects stored with a gzip encoding.
	r, err := c.Do(svc, cloud.Req{Method: "GET", URL: path(container, name), Stream: true,
		Headers: map[string]string{"Accept": "*/*", "Accept-Encoding": "identity"}})
	return r, notFound(err, "object", name)
}

func meta(h http.Header, prefix string) M {
	out := M{}
	for k := range h {
		if name, ok := strings.CutPrefix(k, prefix); ok {
			out[strings.ToLower(name)] = h.Get(k)
		}
	}
	return out
}

func page(c *cli.Ctx, container string, q url.Values) ([]M, error) {
	p := ""
	if container != "" {
		p = path(container, "")
	}
	q.Set("format", "json")
	r, err := c.Do(svc, cloud.Req{Method: "GET", URL: p, Query: q})
	if err != nil {
		return nil, notFound(err, "container", container)
	}
	v, err := cloud.Decode(r.Body)
	return cli.Maps(v), err
}

func list(c *cli.Ctx, container string, q url.Values) ([]M, error) {
	if q == nil {
		q = url.Values{}
	}
	for _, k := range []string{"prefix", "limit", "marker"} {
		if c.Has(k) {
			q.Set(k, c.Str(k))
		}
	}
	all := []M{}
	for {
		items, err := page(c, container, q)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) == 0 || c.Has("limit") {
			return all, nil
		}
		last := items[len(items)-1]
		q.Set("marker", cli.S(last["name"])+cli.S(last["subdir"]))
	}
}

func objectCreate(c *cli.Ctx) error {
	fs, err := files(c)
	if err != nil {
		return err
	}
	name := c.Arg("container")
	if _, err := head(c, name, ""); err != nil {
		return err
	}
	rows := []M{}
	for _, f := range fs {
		rq := cloud.Req{Method: "PUT", URL: path(name, f.name), Body: []byte{}, Length: f.size}
		if f.size > 0 {
			fd, err := os.Open(f.path)
			if err != nil {
				return err
			}
			rq.Body = fd
		}
		r, err := c.Do(svc, rq)
		if err != nil {
			return cli.Errorf("%s: %v", f.path, err)
		}
		rows = append(rows, M{"object": f.name, "container": name, "etag": r.Header.Get("Etag")})
	}
	return c.PrintList(rows, cli.Cols("object", "object", "container", "container", "etag", "etag"))
}

func containerDelete(c *cli.Ctx) error {
	names := c.Args("container")
	del := func(name string) error {
		return notFound(c.Delete(svc, path(name, "")), "container", name)
	}
	if !c.Bool("recursive") {
		return c.Each(names, "container", func(name string) error {
			err := del(name)
			if cloud.IsStatus(err, 409) {
				return cli.Errorf("not empty, use --recursive to delete its objects too")
			}
			return err
		})
	}
	var ts []target
	for _, name := range names {
		t, err := containerTarget(c, name, "")
		if err != nil {
			return err
		}
		t.finish = func() error { return del(name) }
		ts = append(ts, t)
	}
	if err := purge(c, ts, "Delete these containers and all their objects? This cannot be undone."); err != nil {
		return err
	}
	for _, name := range names {
		warnSegments(c, name)
	}
	return nil
}

func objectDelete(c *cli.Ctx) error {
	name, objects := c.Arg("container"), c.Args("object")
	if !c.Bool("recursive") {
		if len(objects) == 0 {
			return cli.Errorf("give the objects to delete, or --recursive to delete them all")
		}
		return c.Each(objects, "object", func(o string) error {
			return notFound(c.Delete(svc, path(name, o)), "object", o)
		})
	}
	if len(objects) == 0 {
		objects = []string{""}
	}
	var ts []target
	for _, prefix := range objects {
		t, err := containerTarget(c, name, prefix)
		if err != nil {
			return err
		}
		ts = append(ts, t)
	}
	if err := purge(c, ts, "Delete these objects? This cannot be undone."); err != nil {
		return err
	}
	warnSegments(c, name)
	return nil
}

// warnSegments tells about the segments of large objects, which are kept in
// another container by the usual clients.
func warnSegments(c *cli.Ctx, name string) {
	if h, err := head(c, name+"_segments", ""); err == nil && h.Get("X-Container-Object-Count") != "0" {
		c.Warn("container %s_segments still has %s objects", name, h.Get("X-Container-Object-Count"))
	}
}

func containerTarget(c *cli.Ctx, name, prefix string) (target, error) {
	t := target{label: name + "/" + prefix}
	h, err := head(c, name, "")
	if err != nil {
		return t, err
	}
	sess, err := c.Session()
	if err != nil {
		return t, err
	}
	base := cloud.Q("prefix", prefix)
	if h.Get("X-Versions-Enabled") != "" {
		base.Set("versions", "true")
	}
	t.page = func(q url.Values) ([]item, url.Values, error) {
		if err := sess.Refresh(); err != nil {
			return nil, nil, err
		}
		for k, v := range base {
			q[k] = v
		}
		objs, err := page(c, name, q)
		if err != nil || len(objs) == 0 {
			return nil, nil, err
		}
		items := make([]item, len(objs))
		for i, o := range objs {
			items[i] = item{cli.S(o["name"]), cli.S(o["version_id"]), integer(o["bytes"])}
		}
		last := items[len(items)-1]
		return items, cloud.Q("marker", last.name, "version_marker", last.version), nil
	}
	t.del = func(items []item) (int, error) {
		return each(items, func(it item) error {
			return c.DeleteQ(svc, path(name, it.name), cloud.Q("version-id", it.version))
		})
	}
	return t, nil
}

// each runs del on the items in parallel. Already deleted ones are not counted.
func each(items []item, del func(item) error) (int, error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	n := 0
	ch := make(chan item)
	for range min(workers, len(items)) {
		wg.Go(func() {
			for it := range ch {
				err := del(it)
				mu.Lock()
				if err == nil {
					n++
				} else if !cloud.IsNotFound(err) {
					failed = cli.Errorf("%s: %v", it.name, err)
				}
				mu.Unlock()
			}
		})
	}
	for _, it := range items {
		ch <- it
	}
	close(ch)
	wg.Wait()
	return n, failed
}
