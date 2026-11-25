// Package image implements the Image API v2 commands
// (https://docs.openstack.org/api-ref/image/v2/).
package image

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "image"

var (
	resImage  = cli.Res{Svc: svc, Path: "/images", ListKey: "images", Name: "image"}
	resVolume = cli.Res{Svc: "volume", Path: "/volumes", Key: "volume", ListKey: "volumes", Name: "volume", ListPath: "/volumes/detail"}
)

var (
	containerFormats = []string{"ami", "ari", "aki", "bare", "docker", "ova", "ovf"}
	diskFormats      = []string{"ami", "ari", "aki", "vhd", "vmdk", "raw", "qcow2", "vhdx", "vdi", "iso", "ploop"}
	visFlags         = []string{"public", "private", "community", "shared"}
)

func imageFlags() []cli.Flag {
	return []cli.Flag{
		cli.Int("min-disk", "Minimum disk size needed to boot the image, in GiB"),
		cli.Int("min-ram", "Minimum RAM size needed to boot the image, in MiB"),
		cli.Bool("protected", "Prevent the image from being deleted"),
		cli.Bool("unprotected", "Allow the image to be deleted"),
		cli.Bool("public", "Image is visible to all users"),
		cli.Bool("private", "Image is only visible to the owner"),
		cli.Bool("community", "Image is usable by all users but only listed for the owner"),
		cli.Bool("shared", "Image is visible to the owner and image members"),
		cli.KV("property", "Set a property on the image"),
		cli.List("tag", "Set a tag on the image"),
		cli.Str("project", "Owner project (name or ID)"),
		cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
	}
}

var imageExcl = [][]string{{"protected", "unprotected"}, visFlags}

func init() {
	imgArg := func(help string) []cli.Arg { return []cli.Arg{cli.Pos("image", help)} }
	cli.Register("image",
		cli.Cmd{
			Name: "image create", Help: "Create an image, optionally uploading data", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New image name")},
			Flags: append(imageFlags(),
				cli.Str("id", "Image ID to reserve"),
				cli.Str("container-format", "Container format").OneOf(containerFormats...).Def("bare"),
				cli.Str("disk-format", "Disk format").OneOf(diskFormats...).Def("raw"),
				cli.Str("file", "Upload image data from this local file (default: stdin when piped)"),
				cli.Str("volume", "Create the image from a volume (name or ID)"),
				cli.Bool("force", "Upload the volume even if it is in use (with --volume)"),
				cli.Bool("progress", "Show upload progress"),
				cli.Bool("import", "Upload with the image import workflow (glance-direct)"),
				cli.Str("store", "Store to upload the image data to"),
			),
			Excl: append(imageExcl, []string{"file", "volume"}, []string{"store", "volume"}),
			Run:  imageCreate,
		},
		cli.Cmd{
			Name: "image delete", Help: "Delete images",
			Args:  []cli.Arg{cli.PosMany("image", "Image (name or ID)")},
			Flags: []cli.Flag{cli.Str("store", "Only delete the image data from this store")},
			Run:   imageDelete,
		},
		cli.Cmd{
			Name: "image list", Help: "List images", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("public", "List only public images"),
				cli.Bool("private", "List only private images"),
				cli.Bool("community", "List only community images"),
				cli.Bool("shared", "List only shared images"),
				cli.Bool("all", "List images of all visibilities"),
				cli.KV("property", "Filter on a property"),
				cli.Str("name", "Filter by name"),
				cli.Str("status", "Filter by status"),
				cli.Str("member-status", "Filter by member status").OneOf("accepted", "pending", "rejected", "all"),
				cli.Str("project", "Filter by owner project (name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.List("tag", "Filter by tag"),
				cli.Bool("hidden", "List hidden images"),
				cli.Bool("protected", "List only protected images"),
				cli.Bool("unprotected", "List only unprotected images"),
				cli.Int("size-min", "Filter by minimum size, in bytes"),
				cli.Int("size-max", "Filter by maximum size, in bytes"),
				cli.Str("created-at", "Filter by creation time, e.g. gte:2024-01-01T00:00:00Z").Meta("<op:time>"),
				cli.Str("updated-at", "Filter by update time, e.g. lt:2024-01-01T00:00:00Z").Meta("<op:time>"),
				cli.Bool("long", "List more fields"),
				cli.Str("sort", "Sort keys and directions, e.g. name:asc,size:desc").Def("name:asc"),
				cli.Int("limit", "Maximum number of images to return"),
				cli.Str("marker", "List images after this one (name or ID)"),
			},
			Excl: [][]string{append(visFlags, "all"), {"protected", "unprotected"}},
			Run:  imageList,
		},
		cli.Cmd{
			Name: "image show", Help: "Show image details", Out: cli.OutShow,
			Args:  imgArg("Image (name or ID)"),
			Flags: []cli.Flag{cli.Bool("human-readable", "Print the size in a human-friendly format")},
			Run:   imageShow,
		},
		cli.Cmd{
			Name: "image set", Help: "Set image properties",
			Args: imgArg("Image (name or ID)"),
			Flags: append(imageFlags(),
				cli.Str("name", "New image name"),
				cli.Str("container-format", "Container format").OneOf(containerFormats...),
				cli.Str("disk-format", "Disk format").OneOf(diskFormats...),
				cli.Str("architecture", "Operating system architecture"),
				cli.Str("instance-id", "ID of the server used to create this image"),
				cli.Str("kernel-id", "ID of the kernel image used to boot this image"),
				cli.Str("ramdisk-id", "ID of the ramdisk image used to boot this image"),
				cli.Str("os-distro", "Operating system distribution name"),
				cli.Str("os-version", "Operating system distribution version"),
				cli.Bool("deactivate", "Deactivate the image"),
				cli.Bool("activate", "Reactivate the image"),
				cli.Bool("accept", "Accept the membership of --project (default: current project)"),
				cli.Bool("reject", "Reject the membership of --project (default: current project)"),
				cli.Bool("pending", "Reset the membership of --project (default: current project) to pending"),
				cli.Bool("hidden", "Hide the image from default listings"),
				cli.Bool("unhidden", "Unhide the image"),
			),
			Excl: append(imageExcl, []string{"deactivate", "activate"}, []string{"accept", "reject", "pending"}, []string{"hidden", "unhidden"}),
			Run:  imageSet,
		},
		cli.Cmd{
			Name: "image unset", Help: "Unset image tags and properties",
			Args: imgArg("Image (name or ID)"),
			Flags: []cli.Flag{
				cli.List("tag", "Tag to remove"),
				cli.List("property", "Property to remove").Meta("<key>"),
			},
			Run: imageUnset,
		},
		cli.Cmd{
			Name: "image save", Help: "Download image data",
			Args: imgArg("Image (name or ID)"),
			Flags: []cli.Flag{
				cli.Str("file", "Output file (default: stdout)"),
				cli.Int("chunk-size", "Copy buffer size in bytes").Def("65536"),
				cli.Str("range", "Only download this byte range, e.g. 0-1023").Meta("<first-last>"),
			},
			Run: imageSave,
		},
		cli.Cmd{
			Name: "image stage", Help: "Upload image data to the staging area",
			Args: imgArg("Image (name or ID)"),
			Flags: []cli.Flag{
				cli.Str("file", "Local file to upload (default: stdin when piped)"),
				cli.Bool("progress", "Show upload progress"),
			},
			Run: imageStage,
		},
		cli.Cmd{
			Name: "image import", Help: "Start the import of an image", Out: cli.OutShow,
			Args: imgArg("Image (name or ID)"),
			Flags: []cli.Flag{
				cli.Str("method", "Import method").OneOf("glance-direct", "web-download", "glance-download", "copy-image").Def("glance-direct"),
				cli.Str("uri", "URI to download the image from (web-download)"),
				cli.Str("remote-image", "Remote image ID (glance-download)"),
				cli.Str("remote-region", "Remote region (glance-download)"),
				cli.Str("remote-service-interface", "Remote glance interface (glance-download)"),
				cli.List("store", "Store to import the image to"),
				cli.Bool("all-stores", "Import the image to all stores"),
				cli.Bool("allow-failure", "Keep going if a store fails (default)"),
				cli.Bool("disallow-failure", "Revert the import if a store fails"),
				cli.Bool("wait", "Wait for the import to complete"),
			},
			Excl: [][]string{{"store", "all-stores"}, {"allow-failure", "disallow-failure"}},
			Run:  imageImport,
		},
		cli.Cmd{
			Name: "image import info", Help: "Show the available import methods", Out: cli.OutShow,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/info/import", nil)
				if err != nil {
					return err
				}
				return c.PrintPairs("import-methods", cli.Dig(m, "import-methods", "value"))
			},
		},
		cli.Cmd{
			Name: "image stores list", Help: "List the image stores", Out: cli.OutList,
			Flags: []cli.Flag{cli.Bool("detail", "Show store details (admin only)")},
			Run:   storesList,
		},
	)
	registerExtra()
}

func imageAttrs(c *cli.Ctx, attrs M) error {
	for flag, key := range map[string]string{"name": "name", "container-format": "container_format", "disk-format": "disk_format",
		"architecture": "architecture", "instance-id": "instance_id", "kernel-id": "kernel_id", "ramdisk-id": "ramdisk_id",
		"os-distro": "os_distro", "os-version": "os_version", "id": "id"} {
		if c.Has(flag) {
			attrs[key] = c.Str(flag)
		}
	}
	for flag, key := range map[string]string{"min-disk": "min_disk", "min-ram": "min_ram"} {
		if c.Has(flag) {
			attrs[key] = c.Int(flag)
		}
	}
	for k, v := range c.KV("property") {
		attrs[k] = v
	}
	for _, v := range visFlags {
		if c.Bool(v) {
			attrs["visibility"] = v
		}
	}
	if c.Bool("protected") || c.Bool("unprotected") {
		attrs["protected"] = c.Bool("protected")
	}
	if c.Bool("hidden") || c.Bool("unhidden") {
		attrs["os_hidden"] = c.Bool("hidden")
	}
	if c.Has("project") && !(c.Bool("accept") || c.Bool("reject") || c.Bool("pending")) {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		attrs["owner"] = id
	}
	return nil
}

func imageCreate(c *cli.Ctx) error {
	if c.Has("volume") {
		return createFromVolume(c)
	}
	attrs := M{"name": c.Arg("name"), "container_format": c.Str("container-format"), "disk_format": c.Str("disk-format")}
	if err := imageAttrs(c, attrs); err != nil {
		return err
	}
	if tags := c.List("tag"); tags != nil {
		attrs["tags"] = tags
	}
	rd, size, err := source(c)
	if err != nil {
		return err
	}
	if rd == nil && c.Has("store") {
		return cli.Errorf("--store needs image data")
	}
	im, err := c.Post(svc, "/images", attrs)
	if err != nil {
		if rd != nil {
			rd.Close()
		}
		return err
	}
	if rd == nil {
		return c.PrintObj(im)
	}
	defer rd.Close()
	id := cli.S(im["id"])
	if c.Bool("import") {
		if err := upload(c, "/images/"+id+"/stage", rd, size, nil); err != nil {
			return err
		}
		body := M{"method": M{"name": "glance-direct"}}
		if st := c.Str("store"); st != "" {
			body["stores"] = []string{st}
		}
		if _, err := c.Post(svc, "/images/"+id+"/import", body); err != nil {
			return err
		}
	} else if err := upload(c, "/images/"+id+"/file", rd, size, storeHeader(c)); err != nil {
		return err
	}
	if im, err = c.Get(svc, "/images/"+id, nil); err != nil {
		return err
	}
	return c.PrintObj(im)
}

func createFromVolume(c *cli.Ctx) error {
	for _, f := range []string{"id", "min-disk", "min-ram", "file", "progress", "property", "tag", "project", "import"} {
		if c.Has(f) {
			return cli.Errorf("--%s cannot be used with --volume", f)
		}
	}
	vid, err := c.FindID(resVolume, c.Str("volume"))
	if err != nil {
		return err
	}
	body := M{"image_name": c.Arg("name"), "force": c.Bool("force"), "disk_format": c.Str("disk-format"), "container_format": c.Str("container-format")}
	attrs := M{}
	if err := imageAttrs(c, attrs); err != nil {
		return err
	}
	if v, ok := attrs["visibility"]; ok {
		body["visibility"] = v
	}
	if v, ok := attrs["protected"]; ok {
		body["protected"] = v
	}
	m, err := c.Post("volume", "/volumes/"+vid+"/action", M{"os-volume_upload_image": body})
	if err != nil {
		return err
	}
	return c.PrintObj(cli.Sub(m, "os-volume_upload_image"))
}

func imageDelete(c *cli.Ctx) error {
	store := c.Str("store")
	if store == "" {
		return c.DeleteAll(resImage, c.Args("image"))
	}
	return c.Each(c.Args("image"), "image", func(ref string) error {
		id, err := c.FindID(resImage, ref)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/stores/"+url.PathEscape(store)+"/"+id)
	})
}

func imageList(c *cli.Ctx) error {
	q := url.Values{}
	for _, v := range append(visFlags, "all") {
		if c.Bool(v) {
			q.Set("visibility", v)
		}
	}
	for flag, key := range map[string]string{"name": "name", "status": "status", "member-status": "member_status", "sort": "sort",
		"size-min": "size_min", "size-max": "size_max", "created-at": "created_at", "updated-at": "updated_at"} {
		if v := c.Str(flag); v != "" {
			q.Set(key, v)
		}
	}
	for k, v := range c.KV("property") {
		q.Set(k, v)
	}
	for _, t := range c.List("tag") {
		q.Add("tag", t)
	}
	if c.Bool("hidden") {
		q.Set("os_hidden", "true")
	}
	if c.Bool("protected") || c.Bool("unprotected") {
		q.Set("protected", fmt.Sprint(c.Bool("protected")))
	}
	if c.Has("project") {
		id, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		q.Set("owner", id)
	}
	if c.Has("marker") {
		id, err := c.FindID(resImage, c.Str("marker"))
		if err != nil {
			return err
		}
		q.Set("marker", id)
	}
	get := c.GetAll
	if c.Has("limit") {
		q.Set("limit", c.Str("limit"))
		get = c.GetPage
	}
	items, err := get(svc, "/images", "images", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Name", "name", "Status", "status")
	if c.Bool("long") {
		cols = cli.Cols("ID", "id", "Name", "name", "Disk Format", "disk_format", "Container Format", "container_format",
			"Size", "size", "Checksum", "checksum", "Status", "status", "Visibility", "visibility", "Protected", "protected",
			"Project", "owner", "Hash Algorithm", "os_hash_algo", "Hash Value", "os_hash_value", "Tags", "tags")
	}
	return c.PrintList(items, cols)
}

func imageShow(c *cli.Ctx) error {
	im, err := c.Find(resImage, c.Arg("image"))
	if err != nil {
		return err
	}
	if c.Bool("human-readable") && im["size"] != nil {
		im["size"] = humanSize(im["size"])
	}
	return c.PrintObj(im)
}

func humanSize(v any) string {
	var n float64
	fmt.Sscan(cli.S(v), &n)
	units := []string{"", "K", "M", "G", "T", "P"}
	i := 0
	for n >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	s := strings.TrimSuffix(fmt.Sprintf("%.1f", n), ".0")
	return s + units[i]
}

var ptrEscape = strings.NewReplacer("~", "~0", "/", "~1")

func op(im M, key string, v any) M {
	o := "add"
	if _, ok := im[key]; ok {
		o = "replace"
	}
	return M{"op": o, "path": "/" + ptrEscape.Replace(key), "value": v}
}

func patch(c *cli.Ctx, id string, ops []M) error {
	if len(ops) == 0 {
		return nil
	}
	b, err := json.Marshal(ops)
	if err != nil {
		return err
	}
	_, err = c.Do(svc, cloud.Req{Method: "PATCH", URL: "/images/" + id, Body: b, CT: "application/openstack-images-v2.1-json-patch"})
	return err
}

func strs(v any) []string {
	l, _ := v.([]any)
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = cli.S(x)
	}
	return out
}

func imageSet(c *cli.Ctx) error {
	attrs := M{}
	if err := imageAttrs(c, attrs); err != nil {
		return err
	}
	var im M
	var id string
	var err error
	if len(attrs) > 0 {
		if im, err = c.Find(resImage, c.Arg("image")); err != nil {
			return err
		}
		id = cli.S(im["id"])
	} else if id, err = c.FindID(resImage, c.Arg("image")); err != nil {
		return err
	}
	if c.Bool("deactivate") {
		if _, err := c.Post(svc, "/images/"+id+"/actions/deactivate", nil); err != nil {
			return err
		}
	}
	if c.Bool("activate") {
		if _, err := c.Post(svc, "/images/"+id+"/actions/reactivate", nil); err != nil {
			return err
		}
	}
	for _, st := range []string{"accept", "reject", "pending"} {
		if !c.Bool(st) {
			continue
		}
		member, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		if member == "" {
			s, err := c.Session()
			if err != nil {
				return err
			}
			member = s.ProjectID()
		}
		status := map[string]string{"accept": "accepted", "reject": "rejected", "pending": "pending"}[st]
		if _, err := c.Put(svc, "/images/"+id+"/members/"+member, M{"status": status}); err != nil {
			return err
		}
	}
	var ops []M
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ops = append(ops, op(im, k, attrs[k]))
	}
	if err := patch(c, id, ops); err != nil {
		return err
	}
	for _, t := range c.List("tag") {
		if _, err := c.Do(svc, cloud.Req{Method: "PUT", URL: "/images/" + id + "/tags/" + url.PathEscape(t)}); err != nil {
			return err
		}
	}
	return nil
}

func imageUnset(c *cli.Ctx) error {
	var im M
	var id string
	var err error
	if c.Has("property") {
		if im, err = c.Find(resImage, c.Arg("image")); err != nil {
			return err
		}
		id = cli.S(im["id"])
	} else if id, err = c.FindID(resImage, c.Arg("image")); err != nil {
		return err
	}
	var ops []M
	var missing []string
	for _, k := range c.List("property") {
		if _, ok := im[k]; ok {
			ops = append(ops, M{"op": "remove", "path": "/" + ptrEscape.Replace(k)})
		} else {
			missing = append(missing, "property "+k)
		}
	}
	if err := patch(c, id, ops); err != nil {
		return err
	}
	for _, t := range c.List("tag") {
		_, err := c.Do(svc, cloud.Req{Method: "DELETE", URL: "/images/" + id + "/tags/" + url.PathEscape(t)})
		if cloud.IsNotFound(err) {
			missing = append(missing, "tag "+t)
		} else if err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		return cli.Errorf("image %s has no %s", c.Arg("image"), strings.Join(missing, ", "))
	}
	return nil
}

func imageSave(c *cli.Ctx) error {
	id, err := c.FindID(resImage, c.Arg("image"))
	if err != nil {
		return err
	}
	h := map[string]string{"Accept": "application/octet-stream"}
	if rg := c.Str("range"); rg != "" {
		h["Range"] = "bytes=" + rg
	}
	r, err := c.Do(svc, cloud.Req{Method: "GET", URL: "/images/" + id + "/file", Stream: true, Headers: h})
	if err != nil {
		return err
	}
	defer r.HTTP.Body.Close()
	if r.Status == 204 {
		return cli.Errorf("image %s has no data", c.Arg("image"))
	}
	w := c.Out
	if fn := c.Str("file"); fn != "" {
		f, err := os.Create(fn)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	_, err = io.CopyBuffer(w, r.HTTP.Body, make([]byte, max(c.Int("chunk-size"), 4096)))
	return err
}

func imageStage(c *cli.Ctx) error {
	id, err := c.FindID(resImage, c.Arg("image"))
	if err != nil {
		return err
	}
	rd, size, err := source(c)
	if err != nil {
		return err
	}
	if rd == nil {
		return cli.Errorf("no data: use --file or pipe the data on stdin")
	}
	defer rd.Close()
	return upload(c, "/images/"+id+"/stage", rd, size, nil)
}

func source(c *cli.Ctx) (io.ReadCloser, int64, error) {
	if fn := c.Str("file"); fn != "" {
		f, err := os.Open(fn)
		if err != nil {
			return nil, 0, err
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, 0, err
		}
		return f, st.Size(), nil
	}
	st, err := os.Stdin.Stat()
	switch {
	case err != nil:
	case st.Mode().IsRegular() && st.Size() > 0:
		return os.Stdin, st.Size(), nil
	case st.Mode()&os.ModeNamedPipe != 0:
		return os.Stdin, -1, nil
	}
	return nil, 0, nil
}

func storeHeader(c *cli.Ctx) map[string]string {
	if st := c.Str("store"); st != "" {
		return map[string]string{"X-Image-Meta-Store": st}
	}
	return nil
}

func upload(c *cli.Ctx, path string, rd io.Reader, size int64, h map[string]string) error {
	if c.Bool("progress") && size > 0 {
		p := &progress{r: rd, total: size, last: -1}
		rd = p
		defer fmt.Fprintln(os.Stderr)
	}
	_, err := c.Do(svc, cloud.Req{Method: "PUT", URL: path, Body: rd, CT: "application/octet-stream", Length: max(size, 0), Headers: h})
	return err
}

type progress struct {
	r           io.Reader
	total, done int64
	last        int
}

func (p *progress) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if pct := int(p.done * 100 / p.total); pct != p.last {
		p.last = pct
		fmt.Fprintf(os.Stderr, "\r[%-50s] %d%%", strings.Repeat("=", pct/2), pct)
	}
	return n, err
}

func imageImport(c *cli.Ctx) error {
	method := c.Str("method")
	only := map[string][]string{"web-download": {"uri"}, "glance-download": {"remote-image", "remote-region", "remote-service-interface"}}
	for m, flags := range only {
		for _, f := range flags {
			if c.Has(f) && m != method {
				return cli.Errorf("--%s is only valid with --method %s", f, m)
			}
		}
	}
	switch {
	case method == "web-download" && !c.Has("uri"):
		return cli.Errorf("--uri is required with --method web-download")
	case method == "glance-download" && !(c.Has("remote-image") && c.Has("remote-region")):
		return cli.Errorf("--remote-image and --remote-region are required with --method glance-download")
	case method == "copy-image" && !(c.Has("store") || c.Bool("all-stores")):
		return cli.Errorf("--store or --all-stores is required with --method copy-image")
	}
	id, err := c.FindID(resImage, c.Arg("image"))
	if err != nil {
		return err
	}
	m := M{"name": method}
	for flag, key := range map[string]string{"uri": "uri", "remote-image": "glance_image_id", "remote-region": "glance_region",
		"remote-service-interface": "glance_service_interface"} {
		if c.Has(flag) {
			m[key] = c.Str(flag)
		}
	}
	body := M{"method": m}
	if s := c.List("store"); s != nil {
		body["stores"] = s
	}
	if c.Bool("all-stores") {
		body["all_stores"] = true
	}
	if body["stores"] != nil || c.Bool("all-stores") {
		body["all_stores_must_succeed"] = c.Bool("disallow-failure")
	}
	if _, err := c.Post(svc, "/images/"+id+"/import", body); err != nil {
		return err
	}
	get := c.GetRes
	if c.Bool("wait") {
		get = func(_ cli.Res, id string) (M, error) { return waitImport(c, id) }
	}
	im, err := get(resImage, id)
	if err != nil {
		return err
	}
	return c.PrintObj(im)
}

func storesList(c *cli.Ctx) error {
	path := "/info/stores"
	cols := cli.Cols("ID", "id", "Description", "description", "Default", "default")
	if c.Bool("detail") {
		path += "/detail"
		cols = append(cols, cli.Col{Title: "Properties", Key: "properties"})
	}
	m, err := c.Get(svc, path, nil)
	if err != nil {
		if cloud.IsNotFound(err) {
			return cli.Errorf("multi-store support is not enabled")
		}
		return err
	}
	return c.PrintList(cli.Maps(m["stores"]), cols)
}
