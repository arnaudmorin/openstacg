package compute

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

func init() {
	project := []cli.Flag{
		cli.Str("project", "Project to grant/revoke access to the private flavor (name or ID)"),
		cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
	}
	user := []cli.Flag{
		cli.Str("user", "Owner of the keypair (admin only, name or ID)"),
		cli.Str("user-domain", "Domain the user belongs to (name or ID)"),
	}
	flavorArg := []cli.Arg{cli.Pos("flavor", "Flavor (name or ID)")}
	aggArg := []cli.Arg{cli.Pos("aggregate", "Aggregate (name or ID)")}
	cli.Register("compute",
		cli.Cmd{
			Name: "flavor create", Help: "Create a flavor", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New flavor name")},
			Flags: append([]cli.Flag{
				cli.Str("id", "Flavor ID (default: generated UUID)"),
				cli.Int("ram", "Memory size in MiB").Def("256"),
				cli.Int("disk", "Disk size in GiB"),
				cli.Int("ephemeral", "Ephemeral disk size in GiB"),
				cli.Int("swap", "Swap size in MiB"),
				cli.Int("vcpus", "Number of vCPUs").Def("1"),
				cli.Str("rxtx-factor", "RX/TX factor"),
				cli.Bool("public", "Flavor is available to all projects (default)"),
				cli.Bool("private", "Flavor is only available to granted projects"),
				cli.KV("property", "Extra spec to set (repeatable)"),
				cli.Str("description", "Flavor description (microversion 2.55)"),
			}, project...),
			Excl: [][]string{{"public", "private"}},
			Run:  flvCreate,
		},
		cli.Cmd{Name: "flavor delete", Help: "Delete flavors", Args: []cli.Arg{cli.PosMany("flavor", "Flavor (name or ID)")}, Run: flvDelete},
		cli.Cmd{
			Name: "flavor list", Help: "List flavors", Out: cli.OutList,
			Flags: []cli.Flag{
				cli.Bool("public", "List only public flavors (default)"),
				cli.Bool("private", "List only private flavors"),
				cli.Bool("all", "List public and private flavors"),
				cli.Int("min-disk", "Minimum disk size in GiB"),
				cli.Int("min-ram", "Minimum memory size in MiB"),
				cli.Bool("long", "List more fields"),
				cli.Int("limit", "Maximum number of flavors to return"),
				cli.Str("marker", "Last flavor ID of the previous page"),
			},
			Excl: [][]string{{"public", "private", "all"}},
			Run:  flvList,
		},
		cli.Cmd{
			Name: "flavor set", Help: "Set flavor properties", Args: flavorArg,
			Flags: append([]cli.Flag{
				cli.KV("property", "Extra spec to add or modify (repeatable)"),
				cli.Bool("no-property", "Remove all extra specs (with --property: replace them)"),
				cli.Str("description", "Flavor description (microversion 2.55)"),
			}, project...),
			Run: flvSet,
		},
		cli.Cmd{Name: "flavor show", Help: "Show flavor details", Out: cli.OutShow, Args: flavorArg, Run: flvShow},
		cli.Cmd{
			Name: "flavor unset", Help: "Unset flavor properties", Args: flavorArg,
			Flags: append([]cli.Flag{cli.List("property", "Extra spec to remove (repeatable)")}, project...),
			Run:   flvUnset,
		},

		cli.Cmd{
			Name: "keypair create", Help: "Create a keypair (generates an ssh-ed25519 key without --public-key)", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("name", "New keypair name")},
			Flags: append([]cli.Flag{
				cli.Str("public-key", "Public key file to import"),
				cli.Str("private-key", "File to save the generated private key to (default: print it)"),
				cli.Str("type", "Keypair type (microversion 2.2)").OneOf("ssh", "x509"),
			}, user...),
			Excl: [][]string{{"public-key", "private-key"}},
			Run:  kpCreate,
		},
		cli.Cmd{Name: "keypair delete", Help: "Delete keypairs", Args: []cli.Arg{cli.PosMany("name", "Keypair name")}, Flags: user, Run: kpDelete},
		cli.Cmd{
			Name: "keypair list", Help: "List keypairs", Out: cli.OutList,
			Flags: append([]cli.Flag{
				cli.Str("project", "List keypairs of all users of this project (admin only, name or ID)"),
				cli.Str("project-domain", "Domain the project belongs to (name or ID)"),
				cli.Int("limit", "Maximum number of keypairs to return (microversion 2.35)"),
				cli.Str("marker", "Last keypair name of the previous page (microversion 2.35)"),
			}, user...),
			Excl: [][]string{{"user", "project"}, {"project", "marker"}},
			Run:  kpList,
		},
		cli.Cmd{
			Name: "keypair show", Help: "Show keypair details", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "Keypair name")},
			Flags: append([]cli.Flag{cli.Bool("public-key", "Print only the public key")}, user...),
			Run:   kpShow,
		},

		cli.Cmd{Name: "aggregate add host", Help: "Add a host to an aggregate", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("aggregate", "Aggregate (name or ID)"), cli.Pos("host", "Host to add")}, Run: aggHost("add_host")},
		cli.Cmd{Name: "aggregate remove host", Help: "Remove a host from an aggregate", Out: cli.OutShow,
			Args: []cli.Arg{cli.Pos("aggregate", "Aggregate (name or ID)"), cli.Pos("host", "Host to remove")}, Run: aggHost("remove_host")},
		cli.Cmd{
			Name: "aggregate cache image", Help: "Request image caching on the aggregate hosts (microversion 2.81)",
			Args: []cli.Arg{cli.Pos("aggregate", "Aggregate (name or ID)"), cli.PosMany("image", "Image (name or ID)")},
			Run:  aggCacheImage,
		},
		cli.Cmd{
			Name: "aggregate create", Help: "Create an aggregate", Out: cli.OutShow,
			Args:  []cli.Arg{cli.Pos("name", "New aggregate name")},
			Flags: []cli.Flag{cli.Str("zone", "Availability zone name"), cli.KV("property", "Metadata to set (repeatable)")},
			Run:   aggCreate,
		},
		cli.Cmd{Name: "aggregate delete", Help: "Delete aggregates", Args: []cli.Arg{cli.PosMany("aggregate", "Aggregate (name or ID)")}, Run: aggDelete},
		cli.Cmd{Name: "aggregate list", Help: "List aggregates", Out: cli.OutList, Flags: []cli.Flag{cli.Bool("long", "List more fields")}, Run: aggList},
		cli.Cmd{
			Name: "aggregate set", Help: "Set aggregate properties", Args: aggArg,
			Flags: []cli.Flag{
				cli.Str("name", "New name"),
				cli.Str("zone", "Availability zone name"),
				cli.KV("property", "Metadata to set (repeatable)"),
				cli.Bool("no-property", "Remove all metadata (with --property: replace them)"),
			},
			Run: aggSet,
		},
		cli.Cmd{Name: "aggregate show", Help: "Show aggregate details", Out: cli.OutShow, Args: aggArg, Run: func(c *cli.Ctx) error {
			o, err := aggFind(c, c.Arg("aggregate"))
			if err != nil {
				return err
			}
			return c.PrintObj(o)
		}},
		cli.Cmd{
			Name: "aggregate unset", Help: "Unset aggregate properties", Args: aggArg,
			Flags: []cli.Flag{cli.List("property", "Metadata key to remove (repeatable)")},
			Run:   aggUnset,
		},
	)
}

func xtraMV(c *cli.Ctx, v string, flags ...string) error {
	for _, f := range flags {
		if c.Has(f) {
			return c.RequireMV(svc, v, "--"+f)
		}
	}
	return nil
}

func flvPath(id string, sub ...string) string {
	return "/flavors/" + url.PathEscape(id) + strings.Join(sub, "")
}

func flvSpecs(c *cli.Ctx, f M) (M, error) {
	if c.MVAtLeast(svc, "2.61") {
		return cli.Sub(f, "extra_specs"), nil
	}
	m, err := c.Get(svc, flvPath(cli.S(f["id"]), "/os-extra_specs"), nil)
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, "extra_specs"), nil
}

func flvAccess(c *cli.Ctx, f M, action string) error {
	if !c.Has("project") {
		return nil
	}
	if cli.Truthy(f["os-flavor-access:is_public"]) {
		return cli.Errorf("cannot change project access of a public flavor")
	}
	pid, err := c.ProjectFlag("project")
	if err != nil {
		return err
	}
	_, err = c.Post(svc, flvPath(cli.S(f["id"]), "/action"), M{action: M{"tenant": pid}})
	return err
}

func flvCreate(c *cli.Ctx) error {
	if c.Has("project") && !c.Bool("private") {
		return cli.Errorf("--project requires --private")
	}
	body := M{"name": c.Arg("name"), "ram": c.Int("ram"), "vcpus": c.Int("vcpus"), "disk": c.Int("disk"),
		"os-flavor-access:is_public": !c.Bool("private")}
	if id := c.Str("id"); id != "" && id != "auto" {
		body["id"] = id
	}
	if c.Has("ephemeral") {
		body["OS-FLV-EXT-DATA:ephemeral"] = c.Int("ephemeral")
	}
	if c.Has("swap") {
		body["swap"] = c.Int("swap")
	}
	if c.Has("rxtx-factor") {
		f, err := strconv.ParseFloat(c.Str("rxtx-factor"), 64)
		if err != nil {
			return cli.Errorf("invalid --rxtx-factor %q", c.Str("rxtx-factor"))
		}
		body["rxtx_factor"] = f
	}
	if c.Has("description") {
		if err := c.RequireMV(svc, "2.55", "--description"); err != nil {
			return err
		}
		body["description"] = c.Str("description")
	}
	m, err := c.Post(svc, "/flavors", M{"flavor": body})
	if err != nil {
		return err
	}
	f := cli.Sub(m, "flavor")
	if err := flvAccess(c, f, "addTenantAccess"); err != nil {
		c.Errorf("failed to grant project access: %v", err)
	}
	if p := c.KVAny("property"); p != nil {
		r, err := c.Post(svc, flvPath(cli.S(f["id"]), "/os-extra_specs"), M{"extra_specs": p})
		if err != nil {
			c.Errorf("failed to set extra specs: %v", err)
		} else {
			f["extra_specs"] = r["extra_specs"]
		}
	}
	delete(f, "links")
	return c.PrintObj(f)
}

func flvDelete(c *cli.Ctx) error {
	byName := resFlavor
	byName.AnyID = false
	return c.Each(c.Args("flavor"), "flavor", func(ref string) error {
		err := c.Delete(svc, flvPath(ref))
		if !cloud.IsNotFound(err) {
			return err
		}
		f, err := c.Find(byName, ref)
		if err != nil {
			return err
		}
		return c.Delete(svc, flvPath(cli.S(f["id"])))
	})
}

func flvList(c *cli.Ctx) error {
	q := url.Values{"is_public": {"true"}}
	switch {
	case c.Bool("all"):
		q.Set("is_public", "None")
	case c.Bool("private"):
		q.Set("is_public", "false")
	}
	for flag, key := range map[string]string{"min-disk": "minDisk", "min-ram": "minRam", "limit": "limit", "marker": "marker"} {
		if c.Has(flag) {
			q.Set(key, c.Str(flag))
		}
	}
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	items, err := get(svc, "/flavors/detail", "flavors", q)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id", "Name", "name", "RAM", "ram", "Disk", "disk", "Ephemeral", "OS-FLV-EXT-DATA:ephemeral",
		"VCPUs", "vcpus", "Is Public", "os-flavor-access:is_public")
	if c.Bool("long") {
		cols = append(cols, cli.Cols("Swap", "swap", "RXTX Factor", "rxtx_factor", "Properties", "extra_specs")...)
		if !c.MVAtLeast(svc, "2.61") {
			for _, f := range items {
				if f["extra_specs"], err = flvSpecs(c, f); err != nil {
					return err
				}
			}
		}
	}
	return c.PrintList(items, cols)
}

func flvSet(c *cli.Ctx) error {
	f, err := c.Find(resFlavor, c.Arg("flavor"))
	if err != nil {
		return err
	}
	id := cli.S(f["id"])
	if c.Has("description") {
		if err := c.RequireMV(svc, "2.55", "--description"); err != nil {
			return err
		}
		if _, err := c.Put(svc, flvPath(id), M{"flavor": M{"description": c.Str("description")}}); err != nil {
			return err
		}
	}
	failed := 0
	props := c.KVAny("property")
	if c.Bool("no-property") {
		specs, err := flvSpecs(c, f)
		if err != nil {
			return err
		}
		for k := range specs {
			if _, keep := props[k]; keep {
				continue
			}
			if err := c.Delete(svc, flvPath(id, "/os-extra_specs/", url.PathEscape(k))); err != nil {
				c.Errorf("failed to remove extra spec %s: %v", k, err)
				failed++
			}
		}
	}
	if props != nil {
		if _, err := c.Post(svc, flvPath(id, "/os-extra_specs"), M{"extra_specs": props}); err != nil {
			c.Errorf("failed to set extra specs: %v", err)
			failed++
		}
	}
	if err := flvAccess(c, f, "addTenantAccess"); err != nil {
		c.Errorf("failed to grant project access: %v", err)
		failed++
	}
	if failed > 0 {
		return &cli.ExitError{Code: 1, Msg: "one or more operations failed"}
	}
	return nil
}

func flvShow(c *cli.Ctx) error {
	f, err := c.Find(resFlavor, c.Arg("flavor"))
	if err != nil {
		return err
	}
	if !c.MVAtLeast(svc, "2.61") {
		if f["extra_specs"], err = flvSpecs(c, f); err != nil {
			return err
		}
	}
	if !cli.Truthy(f["os-flavor-access:is_public"]) {
		m, err := c.Get(svc, flvPath(cli.S(f["id"]), "/os-flavor-access"), nil)
		if err != nil {
			c.Warn("cannot list flavor access: %v", err)
		} else {
			ids := []any{}
			for _, a := range cli.Maps(m["flavor_access"]) {
				ids = append(ids, a["tenant_id"])
			}
			f["access_project_ids"] = ids
		}
	}
	delete(f, "links")
	return c.PrintObj(f)
}

func flvUnset(c *cli.Ctx) error {
	f, err := c.Find(resFlavor, c.Arg("flavor"))
	if err != nil {
		return err
	}
	failed := 0
	for _, k := range c.List("property") {
		if err := c.Delete(svc, flvPath(cli.S(f["id"]), "/os-extra_specs/", url.PathEscape(k))); err != nil {
			c.Errorf("failed to remove extra spec %s: %v", k, err)
			failed++
		}
	}
	if err := flvAccess(c, f, "removeTenantAccess"); err != nil {
		c.Errorf("failed to revoke project access: %v", err)
		failed++
	}
	if failed > 0 {
		return &cli.ExitError{Code: 1, Msg: "one or more operations failed"}
	}
	return nil
}

func kpUserQuery(c *cli.Ctx) (url.Values, error) {
	if !c.Has("user") {
		return nil, nil
	}
	if err := c.RequireMV(svc, "2.10", "--user"); err != nil {
		return nil, err
	}
	uid, err := c.UserID(c.Str("user"), c.Str("user-domain"))
	if err != nil {
		return nil, err
	}
	return url.Values{"user_id": {uid}}, nil
}

func kpPath(name string) string { return "/os-keypairs/" + url.PathEscape(name) }

func kpExpand(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func kpSSHString(b []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)
}

func kpGenerate() (priv, pub string) {
	pk, sk, _ := ed25519.GenerateKey(rand.Reader)
	blob := append(kpSSHString([]byte("ssh-ed25519")), kpSSHString(pk)...)
	check := make([]byte, 4)
	rand.Read(check)
	body := append(append(check, check...), blob...)
	body = append(body, kpSSHString(sk)...)
	body = append(body, kpSSHString(nil)...)
	for i := byte(1); len(body)%8 != 0; i++ {
		body = append(body, i)
	}
	key := []byte("openssh-key-v1\x00")
	key = append(key, kpSSHString([]byte("none"))...)
	key = append(key, kpSSHString([]byte("none"))...)
	key = append(key, kpSSHString(nil)...)
	key = append(key, 0, 0, 0, 1)
	key = append(key, kpSSHString(blob)...)
	key = append(key, kpSSHString(body)...)
	return string(pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: key})),
		"ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob)
}

func kpCreate(c *cli.Ctx) error {
	body := M{"name": c.Arg("name")}
	var priv string
	if f := c.Str("public-key"); f != "" {
		data, err := os.ReadFile(kpExpand(f))
		if err != nil {
			return err
		}
		body["public_key"] = string(data)
	} else {
		var pub string
		priv, pub = kpGenerate()
		body["public_key"] = pub
	}
	if c.Has("type") {
		if err := c.RequireMV(svc, "2.2", "--type"); err != nil {
			return err
		}
		body["type"] = c.Str("type")
	}
	q, err := kpUserQuery(c)
	if err != nil {
		return err
	}
	if q != nil {
		body["user_id"] = q.Get("user_id")
	}
	m, err := c.Post(svc, "/os-keypairs", M{"keypair": body})
	if err != nil {
		return err
	}
	if f := c.Str("private-key"); f != "" {
		if err := os.WriteFile(kpExpand(f), []byte(priv), 0o600); err != nil {
			return err
		}
	} else if priv != "" {
		fmt.Fprint(c.Out, priv)
		return nil
	}
	kp := cli.Sub(m, "keypair")
	delete(kp, "public_key")
	delete(kp, "private_key")
	return c.PrintObj(kp)
}

func kpDelete(c *cli.Ctx) error {
	q, err := kpUserQuery(c)
	if err != nil {
		return err
	}
	return c.Each(c.Args("name"), "keypair", func(name string) error {
		_, err := c.Do(svc, cloud.Req{Method: "DELETE", URL: kpPath(name), Query: q})
		return err
	})
}

func kpList(c *cli.Ctx) error {
	if err := xtraMV(c, "2.35", "limit", "marker"); err != nil {
		return err
	}
	q, err := kpUserQuery(c)
	if err != nil {
		return err
	}
	if q == nil {
		q = url.Values{}
	}
	for _, k := range []string{"limit", "marker"} {
		if c.Has(k) {
			q.Set(k, c.Str(k))
		}
	}
	get := c.GetAll
	if c.Has("limit") {
		get = c.GetPage
	}
	users := []string{q.Get("user_id")}
	if c.Has("project") {
		if err := c.RequireMV(svc, "2.10", "--project"); err != nil {
			return err
		}
		pid, err := c.ProjectFlag("project")
		if err != nil {
			return err
		}
		ras, err := c.GetAll("identity", "/role_assignments", "role_assignments", url.Values{"scope.project.id": {pid}})
		if err != nil {
			return err
		}
		users = nil
		seen := map[string]bool{}
		for _, ra := range ras {
			if u := cli.S(cli.Dig(ra, "user", "id")); u != "" && !seen[u] {
				seen[u] = true
				users = append(users, u)
			}
		}
	}
	var items []M
	for _, u := range users {
		if u != "" {
			q.Set("user_id", u)
		}
		page, err := get(svc, "/os-keypairs", "keypairs", q)
		if err != nil {
			return err
		}
		for _, k := range page {
			items = append(items, cli.Sub(k, "keypair"))
		}
	}
	cols := cli.Cols("Name", "name", "Fingerprint", "fingerprint")
	if c.MVAtLeast(svc, "2.2") {
		cols = append(cols, cli.Cols("Type", "type")...)
	}
	return c.PrintList(items, cols)
}

func kpShow(c *cli.Ctx) error {
	q, err := kpUserQuery(c)
	if err != nil {
		return err
	}
	m, err := c.Get(svc, kpPath(c.Arg("name")), q)
	if err != nil {
		return err
	}
	kp := cli.Sub(m, "keypair")
	if c.Bool("public-key") {
		fmt.Fprintln(c.Out, strings.TrimRight(cli.S(kp["public_key"]), "\n"))
		return nil
	}
	delete(kp, "public_key")
	return c.PrintObj(kp)
}

func aggIsID(ref string) bool {
	_, err := strconv.ParseUint(ref, 10, 64)
	return err == nil
}

func aggFind(c *cli.Ctx, ref string) (M, error) {
	if aggIsID(ref) {
		return c.GetRes(resAggregate, ref)
	}
	items, err := c.GetAll(svc, "/os-aggregates", "aggregates", nil)
	if err != nil {
		return nil, err
	}
	var found []M
	for _, a := range items {
		if cli.S(a["name"]) == ref || cli.S(a["uuid"]) == ref {
			found = append(found, a)
		}
	}
	switch len(found) {
	case 0:
		return nil, &cli.NotFoundError{What: "aggregate", Ref: ref}
	case 1:
		return found[0], nil
	}
	return nil, cli.Errorf("%d aggregates are named %q, use an ID", len(found), ref)
}

func aggID(c *cli.Ctx, ref string) (string, error) {
	if aggIsID(ref) {
		return ref, nil
	}
	a, err := aggFind(c, ref)
	if err != nil {
		return "", err
	}
	return cli.S(a["id"]), nil
}

func aggAction(c *cli.Ctx, id, action string, arg M) (M, error) {
	m, err := c.Post(svc, "/os-aggregates/"+id+"/action", M{action: arg})
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, "aggregate"), nil
}

func aggHost(action string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		id, err := aggID(c, c.Arg("aggregate"))
		if err != nil {
			return err
		}
		o, err := aggAction(c, id, action, M{"host": c.Arg("host")})
		if err != nil {
			return err
		}
		return c.PrintObj(o)
	}
}

func aggCacheImage(c *cli.Ctx) error {
	if err := c.RequireMV(svc, "2.81", "aggregate cache image"); err != nil {
		return err
	}
	id, err := aggID(c, c.Arg("aggregate"))
	if err != nil {
		return err
	}
	var imgs []M
	for _, ref := range c.Args("image") {
		iid, err := c.FindID(resImage, ref)
		if err != nil {
			return err
		}
		imgs = append(imgs, M{"id": iid})
	}
	_, err = c.Post(svc, "/os-aggregates/"+id+"/images", M{"cache": imgs})
	return err
}

func aggCreate(c *cli.Ctx) error {
	body := M{"name": c.Arg("name")}
	if c.Has("zone") {
		body["availability_zone"] = c.Str("zone")
	}
	m, err := c.Post(svc, "/os-aggregates", M{"aggregate": body})
	if err != nil {
		return err
	}
	o := cli.Sub(m, "aggregate")
	if p := c.KVAny("property"); p != nil {
		if o, err = aggAction(c, cli.S(o["id"]), "set_metadata", M{"metadata": p}); err != nil {
			return err
		}
	}
	return c.PrintObj(o)
}

func aggDelete(c *cli.Ctx) error {
	return c.Each(c.Args("aggregate"), "aggregate", func(ref string) error {
		id, err := aggID(c, ref)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/os-aggregates/"+id)
	})
}

func aggList(c *cli.Ctx) error {
	items, err := c.GetAll(svc, "/os-aggregates", "aggregates", nil)
	if err != nil {
		return err
	}
	cols := cli.Cols("ID", "id")
	if c.MVAtLeast(svc, "2.41") {
		cols = append(cols, cli.Cols("UUID", "uuid")...)
	}
	cols = append(cols, cli.Cols("Name", "name", "Availability Zone", "availability_zone")...)
	if c.Bool("long") {
		props := cli.Col{Title: "Properties", Key: "metadata", Fmt: func(v any, _ M) any {
			m, _ := v.(M)
			out := M{}
			for k, x := range m {
				if k != "availability_zone" {
					out[k] = x
				}
			}
			return out
		}}
		cols = append(cols, props, cli.Col{Title: "Hosts", Key: "hosts"})
	}
	return c.PrintList(items, cols)
}

func aggSet(c *cli.Ctx) error {
	ref := c.Arg("aggregate")
	var agg M
	id := ref
	if c.Bool("no-property") || !aggIsID(ref) {
		var err error
		if agg, err = aggFind(c, ref); err != nil {
			return err
		}
		id = cli.S(agg["id"])
	}
	body := M{}
	if c.Has("name") {
		body["name"] = c.Str("name")
	}
	if c.Has("zone") {
		body["availability_zone"] = c.Str("zone")
	}
	if len(body) > 0 {
		if _, err := c.Put(svc, "/os-aggregates/"+id, M{"aggregate": body}); err != nil {
			return err
		}
	}
	meta := M{}
	if c.Bool("no-property") {
		for k := range cli.Sub(agg, "metadata") {
			if k != "availability_zone" {
				meta[k] = nil
			}
		}
	}
	for k, v := range c.KVAny("property") {
		meta[k] = v
	}
	if len(meta) == 0 {
		return nil
	}
	_, err := aggAction(c, id, "set_metadata", M{"metadata": meta})
	return err
}

func aggUnset(c *cli.Ctx) error {
	keys := c.List("property")
	if len(keys) == 0 {
		return nil
	}
	id, err := aggID(c, c.Arg("aggregate"))
	if err != nil {
		return err
	}
	meta := M{}
	for _, k := range keys {
		meta[k] = nil
	}
	_, err = aggAction(c, id, "set_metadata", M{"metadata": meta})
	return err
}
