package image

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

var resServer = cli.Res{Svc: "compute", Path: "/servers", Key: "server", ListKey: "servers", Name: "server", ListPath: "/servers/detail"}

func registerExtra() {
	memberArgs := []cli.Arg{cli.Pos("image", "Image (name or ID)"), cli.Pos("project", "Project (name or ID)")}
	domain := []cli.Flag{cli.Str("project-domain", "Domain the project belongs to (name or ID)")}
	cli.Register("image",
		cli.Cmd{
			Name: "image add project", Help: "Share an image with a project", Out: cli.OutShow,
			Args: memberArgs, Flags: domain,
			Run: func(c *cli.Ctx) error {
				id, pid, err := imageMember(c)
				if err != nil {
					return err
				}
				m, err := c.Post(svc, "/images/"+id+"/members", M{"member": pid})
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			},
		},
		cli.Cmd{
			Name: "image remove project", Help: "Unshare an image with a project",
			Args: memberArgs, Flags: domain,
			Run: func(c *cli.Ctx) error {
				id, pid, err := imageMember(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, "/images/"+id+"/members/"+pid)
			},
		},
		cli.Cmd{
			Name: "image member list", Help: "List the projects an image is shared with", Out: cli.OutList,
			Args: []cli.Arg{cli.Pos("image", "Image (name or ID)")},
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resImage, c.Arg("image"))
				if err != nil {
					return err
				}
				items, err := c.GetAll(svc, "/images/"+id+"/members", "members", nil)
				if err != nil {
					return err
				}
				return c.PrintList(items, cli.Cols("Image ID", "image_id", "Member ID", "member_id", "Status", "status"))
			},
		},
		cli.Cmd{
			Name: "image member get", Help: "Show the membership of a project to an image", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("image", "Image (name or ID)"), cli.Pos("member", "Project (name or ID)")},
			Flags: domain,
			Run: func(c *cli.Ctx) error {
				id, err := c.FindID(resImage, c.Arg("image"))
				if err != nil {
					return err
				}
				pid, err := c.ProjectID(c.Arg("member"), c.Str("project-domain"))
				if err != nil {
					return err
				}
				m, err := c.Get(svc, "/images/"+id+"/members/"+pid, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			},
		},
		cli.Cmd{
			Name: "image task list", Help: "List image tasks", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Str("sort-key", "Sort by: created_at, expires_at, id, status, type, updated_at"),
				cli.Str("sort-dir", "Sort direction").OneOf("asc", "desc"),
				cli.Int("limit", "Maximum number of tasks to return"),
				cli.Str("marker", "List tasks after this one (ID)"),
				cli.Str("type", "Filter by type, e.g. import or api_image_import"),
				cli.Str("status", "Filter by status").OneOf("pending", "processing", "success", "failure"),
				cli.Str("image", "Only list the tasks of this image (name or ID)"),
			},
			Run: func(c *cli.Ctx) error {
				cols := cli.Cols("ID", "id", "Type", "type", "Status", "status", "Owner", "owner")
				if c.Has("image") {
					return imageTasks(c, cols)
				}
				q := url.Values{}
				for _, k := range []string{"sort-key", "sort-dir", "marker", "type", "status"} {
					if v := c.Str(k); v != "" {
						q.Set(strings.ReplaceAll(k, "-", "_"), v)
					}
				}
				get := c.GetAll
				if c.Has("limit") {
					q.Set("limit", c.Str("limit"))
					get = c.GetPage
				}
				items, err := get(svc, "/tasks", "tasks", q)
				if err != nil {
					return err
				}
				return c.PrintList(items, cols)
			},
		},
		cli.Cmd{
			Name: "image task create", Help: "Create an image task (admin only by default)", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("type", "Task type, e.g. import").Req(),
				cli.Str("input", "Task input as a JSON object, or @file").Meta("<json>").Req(),
			},
			Run: taskCreate,
		},
		cli.Cmd{
			Name: "image task show", Help: "Show task details", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("task", "Task ID")},
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/tasks/"+url.PathEscape(c.Arg("task")), nil)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			},
		},
		cli.Cmd{
			Name: "cached image list", Help: "List cached and queued images", Out: cli.OutList,
			Run: cacheList,
		},
		cli.Cmd{
			Name: "cached image queue", Help: "Queue images for caching",
			Args: []cli.Arg{cli.PosMany("image", "Image (name or ID)")},
			Run:  cacheEach("PUT"),
		},
		cli.Cmd{
			Name: "cached image delete", Help: "Delete images from the cache",
			Args: []cli.Arg{cli.PosMany("image", "Image (name or ID)")},
			Run:  cacheEach("DELETE"),
		},
		cli.Cmd{
			Name: "cached image clear", Help: "Clear the image cache and queue",
			Flags: []cli.Flag{
				cli.Bool("cache", "Only clear the cached images"),
				cli.Bool("queue", "Only clear the queued images"),
			},
			Excl: [][]string{{"cache", "queue"}},
			Run: func(c *cli.Ctx) error {
				h := map[string]string{}
				for _, t := range []string{"cache", "queue"} {
					if c.Bool(t) {
						h["x-image-cache-clear-target"] = t
					}
				}
				_, err := c.Do(svc, cloud.Req{Method: "DELETE", URL: "/cache", Headers: h})
				return err
			},
		},
	)
	cli.Register("compute",
		cli.Cmd{
			Name: "server image create", Help: "Create an image from a server", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("server", "Server (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "Image name (default: server name)"),
				cli.KV("property", "Set a property on the image"),
				cli.Bool("wait", "Wait for the image to become active"),
			},
			Run: serverImageCreate,
		},
		cli.Cmd{
			Name: "server backup create", Help: "Create a server backup image", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("server", "Server (name or ID)")},
			Flags: []cli.Flag{
				cli.Str("name", "Image name (default: server name)"),
				cli.Str("type", "Backup type, e.g. daily or weekly"),
				cli.Int("rotate", "Number of backups to keep").Def("1"),
				cli.Bool("wait", "Wait for the image to become active"),
			},
			Run: serverBackupCreate,
		},
	)
}

func imageMember(c *cli.Ctx) (string, string, error) {
	id, err := c.FindID(resImage, c.Arg("image"))
	if err != nil {
		return "", "", err
	}
	pid, err := c.ProjectID(c.Arg("project"), c.Str("project-domain"))
	return id, pid, err
}

func imageTasks(c *cli.Ctx, cols []cli.Col) error {
	for _, f := range []string{"sort-key", "sort-dir", "limit", "marker", "type", "status"} {
		if c.Has(f) {
			return cli.Errorf("--%s cannot be used with --image", f)
		}
	}
	id, err := c.FindID(resImage, c.Str("image"))
	if err != nil {
		return err
	}
	m, err := c.Get(svc, "/images/"+id+"/tasks", nil)
	if err != nil {
		return err
	}
	return c.PrintList(cli.Maps(m["tasks"]), cols)
}

func taskCreate(c *cli.Ctx) error {
	raw := []byte(c.Str("input"))
	if fn, ok := strings.CutPrefix(c.Str("input"), "@"); ok {
		b, err := cli.ReadFile(fn)
		if err != nil {
			return err
		}
		raw = b
	}
	var input M
	if err := json.Unmarshal(raw, &input); err != nil {
		return cli.Errorf("--input: %v", err)
	}
	m, err := c.Post(svc, "/tasks", M{"type": c.Str("type"), "input": input})
	if err != nil {
		return err
	}
	return c.PrintObj(m)
}

func cacheEach(method string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args("image"), "image", func(ref string) error {
			id, err := c.FindID(resImage, ref)
			if err != nil {
				return err
			}
			_, err = c.Do(svc, cloud.Req{Method: method, URL: "/cache/" + id})
			return err
		})
	}
}

func epoch(v any, _ M) any {
	f, err := strconv.ParseFloat(cli.S(v), 64)
	if err != nil || f == 0 {
		return v
	}
	return time.Unix(int64(f), 0).UTC().Format("2006-01-02T15:04:05")
}

func cacheList(c *cli.Ctx) error {
	m, err := c.Get(svc, "/cache", nil)
	if err != nil {
		return err
	}
	var items []M
	for _, it := range cli.Maps(m["cached_images"]) {
		it["state"] = "cached"
		items = append(items, it)
	}
	for _, id := range strs(m["queued_images"]) {
		items = append(items, M{"image_id": id, "state": "queued"})
	}
	cols := cli.Cols("ID", "image_id", "State", "state", "Last Accessed (UTC)", "last_accessed", "Last Modified (UTC)", "last_modified", "Size", "size", "Hits", "hits")
	cols[2].Fmt, cols[3].Fmt = epoch, epoch
	return c.PrintList(items, cols)
}

func serverImageCreate(c *cli.Ctx) error {
	s, err := c.Find(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	name := c.Str("name")
	if name == "" {
		name = cli.S(s["name"])
	}
	body := M{"name": name}
	if p := c.KVAny("property"); p != nil {
		body["metadata"] = p
	}
	return snapshot(c, cli.S(s["id"]), M{"createImage": body})
}

func serverBackupCreate(c *cli.Ctx) error {
	s, err := c.Find(resServer, c.Arg("server"))
	if err != nil {
		return err
	}
	name := c.Str("name")
	if name == "" {
		name = cli.S(s["name"])
	}
	return snapshot(c, cli.S(s["id"]), M{"createBackup": M{"name": name, "backup_type": c.Str("type"), "rotation": c.Int("rotate")}})
}

func snapshot(c *cli.Ctx, server string, action M) error {
	r, err := c.Do("compute", cloud.Req{Method: "POST", URL: "/servers/" + server + "/action", Body: action})
	if err != nil {
		return err
	}
	m, _ := r.JSON()
	id := cli.S(m["image_id"])
	if id == "" {
		loc := r.Header.Get("Location")
		id = loc[strings.LastIndex(loc, "/")+1:]
	}
	if id == "" {
		return cli.Errorf("the compute service did not return the image ID")
	}
	im, err := c.GetRes(resImage, id)
	for err == nil && c.Bool("wait") && cli.S(im["status"]) != "active" {
		switch cli.S(im["status"]) {
		case "killed", "deleted", "error":
			return cli.Errorf("image %s is %s", id, im["status"])
		}
		time.Sleep(2 * time.Second)
		im, err = c.GetRes(resImage, id)
	}
	if err != nil {
		return err
	}
	return c.PrintObj(im)
}

func waitImport(c *cli.Ctx, id string) (M, error) {
	for {
		im, err := c.GetRes(resImage, id)
		if err != nil {
			return nil, err
		}
		st := cli.S(im["status"])
		if st == "killed" || st == "deleted" {
			return nil, cli.Errorf("image %s is %s", id, st)
		}
		if st == "active" && cli.S(im["os_glance_importing_to_stores"]) == "" {
			if f := cli.S(im["os_glance_failed_import"]); f != "" {
				c.Warn("import failed for stores: %s", f)
			}
			return im, nil
		}
		if tid := cli.S(im["os_glance_import_task"]); tid != "" {
			t, err := c.Get(svc, "/tasks/"+tid, nil)
			if err != nil {
				return nil, err
			}
			if cli.S(t["status"]) == "failure" {
				return nil, cli.Errorf("import of image %s failed: %s", id, cli.S(t["message"]))
			}
		}
		time.Sleep(2 * time.Second)
	}
}
