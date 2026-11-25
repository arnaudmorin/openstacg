// Package image implements the Image v2 (Glance) commands.
package image

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
	"gopenstackclient/internal/spec"
)

type M = app.M

const svc = "image"

var fImage = app.Finder{Svc: svc, Path: "/images", ListKey: "images", Resource: "Image", NameFilter: "name"}

var imageFields = map[string]bool{"status": true, "name": true, "container_format": true, "created_at": true, "size": true, "disk_format": true, "updated_at": true,
	"visibility": true, "min_disk": true, "protected": true, "id": true, "file": true, "checksum": true, "owner": true, "virtual_size": true, "min_ram": true,
	"schema": true, "is_hidden": true, "hash_algo": true, "hash_value": true}

// FormatImage mimics openstackclient.image.v2.image._format_image
// (to_dict(ignore_none=True, original_names=True): SDK attributes in
// declaration order, then unknown attributes stored as properties).
func FormatImage(raw M, human bool) map[string]any {
	info := map[string]any{}
	props := M{}
	var propOrder []string
	var keys []string
	known := map[string]bool{}
	for _, a := range spec.SDK("image.Image").Attrs {
		name, _ := a[1].(string)
		if !known[name] {
			known[name] = true
			keys = append(keys, name)
		}
	}
	for _, k := range output.KeysInOrder(raw) {
		if !known[k] && k != "self" {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		v, ok := raw[k]
		if !ok || v == nil {
			continue
		}
		switch {
		case imageFields[k]:
			info[k] = v
		case k == "tags":
		case k == "location":
		default:
			props[k] = v
			propOrder = append(propOrder, k)
		}
	}
	if human {
		info["size"] = output.FormatSize(raw["size"])
	}
	tags := raw["tags"]
	if tags == nil {
		tags = []any{}
	}
	info["tags"] = app.FList(tags)
	if len(props) > 0 {
		output.RegisterOrder(props, propOrder)
		info["properties"] = app.FDict(props)
	}
	return info
}

// pyQuote mimics urllib.parse.quote(s, safe=”) used by openstacksdk.
func pyQuote(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func findImage(c *app.Ctx, name string) (M, error) { return c.Find(fImage, name) }

func init() {
	r := app.Register
	r("image add project", imageAddProject)
	r("image create", imageCreate)
	r("image delete", imageDelete)
	r("image list", imageList)
	r("image member list", imageMemberList)
	r("image member get", imageMemberGet)
	r("image remove project", imageRemoveProject)
	r("image save", imageSave)
	r("image set", imageSet)
	r("image show", imageShow)
	r("image unset", imageUnset)
	r("image stage", imageStage)
	r("image import", imageImport)
	r("image import info", imageImportInfo)
	r("image stores list", imageStoresList)
	r("server image create", serverImageCreate)
	r("server backup create", serverBackupCreate)
}

func projectID(c *app.Ctx, name, domain string) (string, error) {
	q := url.Values{}
	if domain != "" {
		d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, domain)
		if err != nil {
			return "", err
		}
		q.Set("domain_id", app.Str(d["id"]))
	}
	p, err := c.Find(app.Finder{Svc: "identity", Path: "/projects", Key: "project", ListKey: "projects", Resource: "project", OSCStyle: true, NameFilter: "name", Query: q}, name)
	if err != nil {
		if he, ok := err.(*cloud.HTTPError); ok && he.Status == 403 {
			return name, nil
		}
		return "", err
	}
	return app.Str(p["id"]), nil
}

func memberShow(o M, imageID any) any {
	d := app.SDK("image.Member", o)
	d["image_id"] = imageID
	if d["member_id"] == nil {
		d["member_id"] = o["member_id"]
	}
	return app.SDKShow(d, map[string]string{"image_id": "image_id"}, []string{"id", "location", "name"}, nil)
}

func imageAddProject(c *app.Ctx) (any, error) {
	a := c.Args
	pid, err := projectID(c, a.Str("project"), a.Str("project_domain"))
	if err != nil {
		return nil, err
	}
	im, err := findImage(c, a.Str("image"))
	if err != nil {
		return nil, err
	}
	o, err := c.Post(svc, "/images/"+app.Str(im["id"])+"/members", M{"member": pid})
	if err != nil {
		return nil, err
	}
	if o["member_id"] == nil && o["member"] == nil {
		o["member"] = pid
	}
	return memberShow(o, im["id"]), nil
}

func readerFor(c *app.Ctx) (io.ReadCloser, int64, error) {
	if fn := c.Args.Str("filename"); fn != "" {
		f, err := os.Open(fn)
		if err != nil {
			return nil, 0, app.Errorf("'%s' is not a valid file", fn)
		}
		st, _ := f.Stat()
		return f, st.Size(), nil
	}
	if _, err := os.Stdin.Stat(); err == nil && !cloud.IsATTY(os.Stdin) {
		return os.Stdin, -1, nil
	}
	return nil, 0, nil
}

func upload(c *app.Ctx, path string, rd io.Reader, size int64) error {
	s := c.S()
	req := cloud.Req{Method: "PUT", URL: c.Endpoint(svc) + path, Body: rd, CT: "application/octet-stream"}
	if size > 0 {
		req.Length = size
	}
	_, err := s.Do(req)
	return err
}

func imageCreate(c *app.Ctx) (any, error) {
	a := c.Args
	for _, d := range []string{"size", "location", "copy_from", "checksum", "store"} {
		if a.Truthy(d) {
			return nil, app.Errorf("ERROR: --%s was given, which is an Image v1 option that is no longer supported in Image v2", strings.ReplaceAll(d, "_", "-"))
		}
	}
	if a.Truthy("volume") {
		return imageCreateFromVolume(c)
	}
	body := M{}
	for _, k := range []string{"name", "id", "container_format", "disk_format", "min_disk", "min_ram", "tags", "visibility"} {
		if a.Truthy(k) {
			body[k] = a.Raw(k)
		}
	}
	for k, v := range a.Dict("properties") {
		body[k] = app.Str(v)
	}
	if a.IsSet("is_protected") {
		body["protected"] = a.Bool("is_protected")
	}
	if a.IsSet("visibility") {
		body["visibility"] = a.Str("visibility")
	}
	if a.Truthy("project") {
		id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		body["owner"] = id
	}
	rd, size, err := readerFor(c)
	if err != nil {
		return nil, err
	}
	if rd != nil && a.Truthy("volume") {
		return nil, app.Errorf("Uploading data and using container are not allowed at the same time")
	}
	if len(a.List("sign_key_path")) > 0 || len(a.List("sign_cert_id")) > 0 {
		return nil, app.Errorf("Image signing is not supported by this client")
	}
	md5s, sha := "", ""
	if fn := a.Str("filename"); fn != "" && !(a.Bool("progress") && size > 0) {
		md5s, sha = fileHashes(fn)
	}
	body["owner_specified.openstack.md5"] = md5s
	body["owner_specified.openstack.sha256"] = sha
	body["owner_specified.openstack.object"] = "images/" + a.Str("name")
	o, err := c.Post(svc, "/images", body)
	if err != nil {
		return nil, err
	}
	id := app.Str(o["id"])
	if rd != nil {
		defer rd.Close()
		var r io.Reader = rd
		if a.Bool("progress") && size > 0 {
			r = &progressReader{r: rd, total: size, out: c.App.Stderr}
		}
		if a.Bool("use_import") {
			if err := upload(c, "/images/"+id+"/stage", r, size); err != nil {
				return nil, err
			}
			if _, err := c.Request(svc, "POST", "/images/"+id+"/import", M{"method": M{"name": "glance-direct"}}, nil, nil); err != nil {
				return nil, err
			}
		} else if err := upload(c, "/images/"+id+"/file", r, size); err != nil {
			return nil, err
		}
	}
	im, err := c.Get(svc, "/images/"+id, nil)
	if err != nil {
		return nil, err
	}
	return app.ShowMap(FormatImage(im, false)), nil
}

func fileHashes(fn string) (string, string) {
	f, err := os.Open(fn)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	m, h := md5.New(), sha256.New()
	io.Copy(io.MultiWriter(m, h), f)
	return hex.EncodeToString(m.Sum(nil)), hex.EncodeToString(h.Sum(nil))
}

type progressReader struct {
	r     io.Reader
	total int64
	done  int64
	out   io.Writer
	last  int
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	pct := int(p.done * 100 / p.total)
	if pct != p.last {
		p.last = pct
		fmt.Fprintf(p.out, "\r[%-50s] %d%%", strings.Repeat("=", pct/2), pct)
	}
	return n, err
}

func imageCreateFromVolume(c *app.Ctx) (any, error) {
	a := c.Args
	for _, opt := range []string{"id", "min_disk", "min_ram", "filename", "force", "progress", "sign_key_path", "sign_cert_id", "properties", "tags", "project", "use_import"} {
		if a.Truthy(opt) {
			name := opt
			if opt == "use_import" {
				name = "import"
			}
			if opt == "filename" {
				name = "file"
			}
			c.Warn("'--%s' was given, which is not supported when creating an image from a volume. This will be an error in a future version.", name)
		}
	}
	v, err := c.Find(app.Finder{Svc: "volume", Path: "/volumes", ListPath: "/volumes/detail", Key: "volume", ListKey: "volumes", Resource: "Volume", NameFilter: "name"}, a.Str("volume"))
	if err != nil {
		return nil, err
	}
	body := M{"image_name": a.Str("name"), "force": a.Bool("force"), "disk_format": a.Str("disk_format"), "container_format": a.Str("container_format")}
	if !c.SupportsMV("volume", "3.1") {
		if a.Truthy("visibility") || a.IsSet("is_protected") {
			return nil, app.Errorf("--os-volume-api-version 3.1 or greater is required to support the --public, --private, --community, --shared or --protected option.")
		}
	} else {
		vis := a.Str("visibility")
		if vis == "" {
			vis = "private"
		}
		body["visibility"] = vis
		body["protected"] = a.Bool("is_protected")
	}
	r, err := c.Post("volume", "/volumes/"+app.Str(v["id"])+"/action", M{"os-volume_upload_image": body})
	if err != nil {
		return nil, err
	}
	info := map[string]any{}
	resp, _ := r["os-volume_upload_image"].(M)
	for k, x := range resp {
		info[k] = x
	}
	if vt, ok := info["volume_type"].(M); ok {
		info["volume_type"] = vt["name"]
	} else {
		info["volume_type"] = nil
	}
	return app.ShowMap(info), nil
}

func imageDelete(c *app.Ctx) (any, error) {
	a := c.Args
	items := a.List("images")
	failed := 0
	for _, n := range items {
		im, err := findImage(c, n)
		if err == nil {
			hdr := map[string]string{}
			path := "/images/" + app.Str(im["id"])
			if a.Truthy("store") {
				path = "/stores/" + a.Str("store") + "/" + app.Str(im["id"])
			}
			_, err = c.Request(svc, "DELETE", path, nil, nil, hdr)
			if err != nil && a.Truthy("store") && cloud.IsNotFound(err) {
				return nil, app.Errorf("Multi Backend support not enabled.")
			}
		}
		if err != nil {
			failed++
			c.Error("Failed to delete image with name or ID '%s': %s", n, err)
		}
	}
	if failed > 0 {
		return nil, app.Errorf("Failed to delete %d of %d images.", failed, len(items))
	}
	return nil, nil
}

func imageList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.IsSet("visibility") {
		q.Set("visibility", a.Str("visibility"))
	}
	if a.Truthy("limit") {
		q.Set("limit", a.Str("limit"))
	}
	if a.Truthy("marker") {
		im, err := findImage(c, a.Str("marker"))
		if err != nil {
			return nil, err
		}
		q.Set("marker", app.Str(im["id"]))
	}
	for _, k := range []string{"name", "status", "member_status"} {
		if a.Truthy(k) {
			q.Set(k, a.Str(k))
		}
	}
	for _, t := range a.List("tag") {
		q.Add("tag", t)
	}
	if a.Truthy("project") {
		id, err := projectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		q.Set("owner", id)
	}
	if a.Bool("is_hidden") {
		q.Set("os_hidden", "True")
	}
	var raw []M
	var err error
	if a.Truthy("limit") {
		raw, err = c.ListPage(svc, "/images", "images", q)
	} else {
		raw, err = c.List(svc, "/images", "images", q)
	}
	if err != nil {
		return nil, err
	}
	data := app.SDKList("image.Image", raw)
	for i, d := range data {
		props := M{}
		for k, v := range raw[i] {
			if _, known := d[k]; !known {
				props[k] = v
			}
		}
		d["properties"] = props
	}
	if p := a.Dict("property"); len(p) > 0 {
		var out []M
		for _, d := range data {
			ok := true
			for k, v := range p {
				val, has := d[k]
				if !has {
					val, has = app.ToMapAny(d["properties"])[k]
				}
				if !has || app.Str(val) != app.Str(v) {
					ok = false
				}
			}
			if ok {
				out = append(out, d)
			}
		}
		data = out
	}
	if s := a.Str("sort"); s != "" {
		keys := strings.Split(s, ",")
		for i := len(keys) - 1; i >= 0; i-- {
			k, dir, _ := strings.Cut(keys[i], ":")
			if dir != "" && dir != "asc" && dir != "desc" {
				return nil, app.Errorf("Specify sort direction: asc or desc. Got %s", dir)
			}
			sort.SliceStable(data, func(x, y int) bool {
				av, bv := output.PyStr(data[x][k]), output.PyStr(data[y][k])
				if dir == "desc" {
					return av > bv
				}
				return av < bv
			})
		}
	}
	var cols []app.Col
	if a.Bool("long") {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Disk Format", Key: "disk_format"}, {Header: "Container Format", Key: "container_format"},
			{Header: "Size", Key: "size"}, {Header: "Checksum", Key: "checksum"}, {Header: "Status", Key: "status"}, {Header: "Visibility", Key: "visibility"},
			{Header: "Protected", Key: "is_protected"}, {Header: "Project", Key: "owner_id"}, {Header: "Hash Algorithm", Key: "hash_algo"}, {Header: "Hash Value", Key: "hash_value"},
			{Header: "Tags", Key: "tags", Fmt: app.FList}}
	} else {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "Status", Key: "status"}}
	}
	if data == nil {
		data = []M{}
	}
	return app.MakeListNone(data, cols), nil
}

func imageMemberList(c *app.Ctx) (any, error) {
	im, err := findImage(c, c.Args.Str("image"))
	if err != nil {
		return nil, err
	}
	data, err := c.List(svc, "/images/"+app.Str(im["id"])+"/members", "members", nil)
	if err != nil {
		return nil, err
	}
	members := app.SDKList("image.Member", data)
	for i, m := range members {
		m["image_id"] = im["id"]
		if m["member_id"] == nil {
			m["member_id"] = data[i]["member_id"]
		}
	}
	return app.MakeListNone(members, []app.Col{{Header: "Image ID", Key: "image_id"}, {Header: "Member ID", Key: "member_id"}, {Header: "Status", Key: "status"}}), nil
}

func imageMemberGet(c *app.Ctx) (any, error) {
	im, err := findImage(c, c.Args.Str("image"))
	if err != nil {
		return nil, err
	}
	o, err := c.Get(svc, "/images/"+app.Str(im["id"])+"/members/"+c.Args.Str("member"), nil)
	if err != nil {
		return nil, err
	}
	return memberShow(o, im["id"]), nil
}

func imageRemoveProject(c *app.Ctx) (any, error) {
	a := c.Args
	pid, err := projectID(c, a.Str("project"), a.Str("project_domain"))
	if err != nil {
		return nil, err
	}
	im, err := findImage(c, a.Str("image"))
	if err != nil {
		return nil, err
	}
	return nil, c.Delete(svc, "/images/"+app.Str(im["id"])+"/members/"+pid)
}

func imageSave(c *app.Ctx) (any, error) {
	im, err := findImage(c, c.Args.Str("image"))
	if err != nil {
		return nil, err
	}
	s := c.S()
	r, err := s.Do(cloud.Req{Method: "GET", URL: c.Endpoint(svc) + "/images/" + app.Str(im["id"]) + "/file", Raw: true})
	if err != nil {
		return nil, err
	}
	defer r.HTTP.Body.Close()
	var w io.Writer = c.Out
	if fn := c.Args.Str("filename"); fn != "" {
		f, err := os.Create(fn)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		w = f
	}
	chunk := c.Args.Int("chunk_size")
	if chunk <= 0 {
		chunk = 1024
	}
	_, err = io.CopyBuffer(w, r.HTTP.Body, make([]byte, chunk))
	return nil, err
}

// patchImage sends a JSON-patch like openstacksdk's Image.commit.
func patchImage(c *app.Ctx, id string, ops []any) error {
	if len(ops) == 0 {
		return nil
	}
	_, err := c.S().Do(cloud.Req{Method: "PATCH", URL: c.Endpoint(svc) + "/images/" + id, Body: mustJSON(ops), CT: "application/openstack-images-v2.1-json-patch"})
	return err
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// sdkImageKey maps SDK attribute names used by OSC to Glance names.
var sdkImageKey = map[string]string{"is_protected": "protected", "owner_id": "owner", "is_hidden": "os_hidden"}

func imageSet(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("dead_visibility") {
		return nil, app.Errorf("ERROR: --visibility was given, which is an Image v1 option that is no longer supported in Image v2")
	}
	im, err := findImage(c, a.Str("image"))
	if err != nil {
		return nil, err
	}
	id := app.Str(im["id"])
	pid := ""
	if a.Truthy("project") {
		if pid, err = projectID(c, a.Str("project"), a.Str("project_domain")); err != nil {
			return nil, err
		}
	}
	status := ""
	if a.Bool("deactivate") {
		if _, err := c.Request(svc, "POST", "/images/"+id+"/actions/deactivate", nil, nil, nil); err != nil {
			return nil, err
		}
		status = "deactivated"
	}
	if a.Bool("activate") {
		if _, err := c.Request(svc, "POST", "/images/"+id+"/actions/reactivate", nil, nil, nil); err != nil {
			return nil, err
		}
		status = "activated"
	}
	if a.Truthy("membership") {
		member := pid
		if member == "" {
			member = c.S().ProjectID()
		}
		if _, err := c.Put(svc, "/images/"+id+"/members/"+member, M{"status": a.Str("membership")}); err != nil {
			return nil, err
		}
	}
	kwargs := M{}
	for _, k := range []string{"architecture", "container_format", "disk_format", "file", "instance_id", "kernel_id", "locations", "min_disk", "min_ram", "name", "os_distro", "os_version", "prefix", "progress", "ramdisk_id", "tags", "visibility"} {
		if a.IsSet(k) {
			kwargs[k] = a.Raw(k)
		}
	}
	for k, v := range a.Dict("properties") {
		kwargs[k] = app.Str(v)
	}
	if a.IsSet("is_protected") {
		kwargs["is_protected"] = a.Bool("is_protected")
	}
	if a.IsSet("visibility") {
		kwargs["visibility"] = a.Str("visibility")
	}
	if a.Truthy("project") {
		kwargs["owner_id"] = pid
	}
	if tags := a.List("tags"); len(tags) > 0 {
		set := map[string]bool{}
		for _, t := range app.Slice(im["tags"]) {
			set[app.Str(t)] = true
		}
		for _, t := range tags {
			set[t] = true
		}
		l := []any{}
		for _, t := range output.SortedKeys(set) {
			l = append(l, t)
		}
		kwargs["tags"] = l
	}
	if a.IsSet("is_hidden") {
		kwargs["is_hidden"] = a.Bool("is_hidden")
	}
	var ops []any
	for _, k := range output.SortedKeys(kwargs) {
		name := k
		if n, ok := sdkImageKey[k]; ok {
			name = n
		}
		ops = append(ops, M{"op": "add", "path": "/" + name, "value": kwargs[k]})
	}
	if err := patchImage(c, id, ops); err != nil {
		if status != "" {
			c.Info("Image %s was %s.", id, status)
		}
		return nil, err
	}
	return nil, nil
}

func imageShow(c *app.Ctx) (any, error) {
	im, err := findImage(c, c.Args.Str("image"))
	if err != nil {
		return nil, err
	}
	return app.ShowMap(FormatImage(im, c.Args.Bool("human_readable"))), nil
}

var customNames = map[string]string{"os_hidden": "is_hidden", "protected": "is_protected", "os_hash_algo": "hash_algo", "os_hash_value": "hash_value",
	"img_config_drive": "needs_config_drive", "os_secure_boot": "needs_secure_boot", "hw_vif_multiqueue_enabled": "is_hw_vif_multiqueue_enabled",
	"hw_boot_menu": "is_hw_boot_menu_enabled", "auto_disk_config": "has_auto_disk_config"}

func imageUnset(c *app.Ctx) (any, error) {
	a := c.Args
	im, err := findImage(c, a.Str("image"))
	if err != nil {
		return nil, err
	}
	id := app.Str(im["id"])
	tagret, propret := 0, 0
	for _, t := range a.List("tags") {
		if err := c.Delete(svc, "/images/"+id+"/tags/"+t); err != nil {
			c.Error("tag unset failed, '%s' is a nonexistent tag ", t)
			tagret++
		}
	}
	props := a.List("properties")
	if len(props) > 0 {
		var ops []any
		for _, k := range props {
			if _, ok := im[k]; ok {
				ops = append(ops, M{"op": "remove", "path": "/" + k})
			} else {
				c.Error("property unset failed, '%s' is a nonexistent property ", k)
				propret++
			}
		}
		if err := patchImage(c, id, ops); err != nil {
			return nil, err
		}
	}
	tt, pt := len(a.List("tags")), len(props)
	switch {
	case tagret > 0 && propret > 0:
		return nil, app.Errorf("Failed to unset %d of %d tags,Failed to unset %d of %d properties.", tagret, tt, propret, pt)
	case tagret > 0:
		return nil, app.Errorf("Failed to unset %d of %d tags.", tagret, tt)
	case propret > 0:
		return nil, app.Errorf("Failed to unset %d of %d properties.", propret, pt)
	}
	return nil, nil
}

func imageStage(c *app.Ctx) (any, error) {
	im, err := findImage(c, c.Args.Str("image"))
	if err != nil {
		return nil, err
	}
	rd, size, err := readerFor(c)
	if err != nil {
		return nil, err
	}
	if rd == nil {
		rd = io.NopCloser(strings.NewReader(""))
	}
	defer rd.Close()
	var r io.Reader = rd
	if c.Args.Bool("progress") && size > 0 {
		r = &progressReader{r: rd, total: size, out: c.App.Stderr}
	}
	return nil, upload(c, "/images/"+app.Str(im["id"])+"/stage", r, size)
}

func importInfo(c *app.Ctx) (M, error) {
	r, err := c.Get(svc, "/info/import", nil)
	if err != nil {
		if cloud.IsNotFound(err) {
			return nil, app.Errorf("The Image Import feature is not supported by this deployment")
		}
		return nil, err
	}
	return r, nil
}

func imageImport(c *app.Ctx) (any, error) {
	a := c.Args
	info, err := importInfo(c)
	if err != nil {
		return nil, err
	}
	var methods []string
	for _, m := range app.Slice(app.ToMapAny(info["import-methods"])["value"]) {
		methods = append(methods, app.Str(m))
	}
	method := a.Str("import_method")
	found := false
	for _, m := range methods {
		if m == method {
			found = true
		}
	}
	if !found {
		return nil, app.Errorf("The '%s' import method is not supported by this deployment. Supported: %s", method, strings.Join(methods, ", "))
	}
	if method == "web-download" {
		if !a.Truthy("uri") {
			return nil, app.Errorf("The '--uri' option is required when using '--method=web-download'")
		}
		u, err := url.Parse(a.Str("uri"))
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, app.Errorf("'%s' is not a valid url", a.Str("uri"))
		}
	} else if a.Truthy("uri") {
		return nil, app.Errorf("The '--uri' option is only supported when using '--method=web-download'")
	}
	if method == "glance-download" {
		if !(a.Truthy("remote_region") && a.Truthy("remote_image")) {
			return nil, app.Errorf("The '--remote-region' and '--remote-image' options are required when using '--method=web-download'")
		}
	} else {
		for _, x := range [][2]string{{"remote_region", "--remote-region"}, {"remote_image", "--remote-image"}, {"remote_service_interface", "--remote-service-interface"}} {
			if a.Truthy(x[0]) {
				return nil, app.Errorf("The '%s' option is only supported when using '--method=glance-download'", x[1])
			}
		}
	}
	if method == "copy-image" && !(a.Truthy("stores") || a.Truthy("all_stores")) {
		return nil, app.Errorf("The '--stores' or '--all-stores' options are required when using '--method=copy-image'")
	}
	im, err := findImage(c, a.Str("image"))
	if err != nil {
		return nil, err
	}
	if !app.Truthy(im["container_format"]) && !app.Truthy(im["disk_format"]) {
		return nil, app.Errorf("The 'container_format' and 'disk_format' properties must be set on an image before it can be imported")
	}
	st := app.Str(im["status"])
	switch method {
	case "glance-direct":
		if st != "uploading" {
			return nil, app.Errorf("The 'glance-direct' import method can only be used with an image in status 'uploading'")
		}
	case "web-download":
		if st != "queued" {
			return nil, app.Errorf("The 'web-download' import method can only be used with an image in status 'queued'")
		}
	case "copy-image":
		if st != "active" {
			return nil, app.Errorf("The 'copy-image' import method can only be used with an image in status 'active'")
		}
	}
	m := M{"name": method}
	if a.Truthy("uri") {
		m["uri"] = a.Str("uri")
	}
	if a.Truthy("remote_region") {
		m["glance_region"] = a.Str("remote_region")
	}
	if a.Truthy("remote_image") {
		m["glance_image_id"] = a.Str("remote_image")
	}
	if a.Truthy("remote_service_interface") {
		m["glance_service_interface"] = a.Str("remote_service_interface")
	}
	body := M{"method": m}
	if stores := a.List("stores"); len(stores) > 0 {
		var l []any
		for _, s := range stores {
			l = append(l, s)
		}
		body["stores"] = l
	}
	if a.IsSet("all_stores") {
		body["all_stores"] = a.Raw("all_stores")
	}
	body["all_stores_must_succeed"] = !a.Bool("allow_failure")
	if _, err := c.Request(svc, "POST", "/images/"+app.Str(im["id"])+"/import", body, nil, nil); err != nil {
		return nil, err
	}
	return app.ShowMap(FormatImage(im, false)), nil
}

func imageImportInfo(c *app.Ctx) (any, error) {
	info, err := importInfo(c)
	if err != nil {
		return nil, err
	}
	m := app.ToMapAny(info["import-methods"])
	v := m["value"]
	if v == nil {
		v = []any{}
	}
	return app.ShowPairs("import-methods", app.FList(v)), nil
}

func imageStoresList(c *app.Ctx) (any, error) {
	path := "/info/stores"
	if c.Args.Bool("detail") {
		path += "/detail"
	}
	r, err := c.Get(svc, path, nil)
	if err != nil {
		if cloud.IsNotFound(err) {
			return nil, app.Errorf("Multi Backend support not enabled")
		}
		return nil, err
	}
	data := app.SDKList("image.Store", app.ToMaps(r["stores"]))
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Description", Key: "description"}, {Header: "Default", Key: "is_default"}}
	if c.Args.Bool("detail") {
		cols = append(cols, app.Col{Header: "Properties", Key: "properties"})
	}
	return app.MakeListNone(data, cols), nil
}

// ---------------- server image / backup (compute) ----------------

func waitImage(c *app.Ctx, id string) bool {
	for {
		im, err := c.Get(svc, "/images/"+id, nil)
		if err != nil {
			return false
		}
		st := strings.ToLower(app.Str(im["status"]))
		if st == "active" {
			return true
		}
		if st == "error" || st == "killed" || st == "deleted" {
			return false
		}
		time.Sleep(5 * time.Second)
	}
}

func findServer(c *app.Ctx, name string) (M, error) {
	return c.Find(app.Finder{Svc: "compute", Path: "/servers", ListPath: "/servers/detail", Key: "server", ListKey: "servers", Resource: "Server", NameFilter: "name"}, name)
}

func serverImageCreate(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	name := a.Str("name")
	if name == "" {
		name = app.Str(s["name"])
	}
	body := M{"name": name}
	if p := a.Dict("properties"); len(p) > 0 {
		body["metadata"] = p
	} else {
		body["metadata"] = M{}
	}
	r, err := c.Request("compute", "POST", "/servers/"+app.Str(s["id"])+"/action", M{"createImage": body}, nil, nil)
	if err != nil {
		return nil, err
	}
	m, _ := r.JSON()
	id := app.Str(m["image_id"])
	if id == "" {
		loc := r.Header.Get("Location")
		id = loc[strings.LastIndex(loc, "/")+1:]
	}
	if a.Bool("wait") {
		if waitImage(c, id) {
			fmt.Fprint(c.Out, "\n")
		} else {
			c.Error("Error creating server image: %s", a.Str("server"))
			return nil, app.Errorf("")
		}
	}
	im, err := findImage(c, id)
	if err != nil {
		return nil, err
	}
	return app.ShowMap(FormatImage(im, false)), nil
}

func serverBackupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := findServer(c, a.Str("server"))
	if err != nil {
		return nil, err
	}
	name := app.Str(s["name"])
	if a.IsSet("name") {
		name = a.Str("name")
	}
	rot := 1
	if a.IsSet("rotate") {
		rot = a.Int("rotate")
	}
	body := M{"name": name, "backup_type": a.Str("type"), "rotation": rot}
	if _, err := c.Request("compute", "POST", "/servers/"+app.Str(s["id"])+"/action", M{"createBackup": body}, nil, nil); err != nil {
		return nil, err
	}
	im, err := findImage(c, name)
	if err != nil {
		return nil, err
	}
	if a.Bool("wait") {
		if waitImage(c, app.Str(im["id"])) {
			fmt.Fprint(c.Out, "\n")
		} else {
			return nil, app.Errorf("Error creating server backup: %s", a.Str("name"))
		}
	}
	return app.ShowMap(FormatImage(im, false)), nil
}
