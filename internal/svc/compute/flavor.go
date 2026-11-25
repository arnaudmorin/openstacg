// Package compute implements the Compute v2 commands.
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
	"strings"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

type M = app.M

const svc = "compute"

var (
	fFlavor    = app.Finder{Svc: svc, Path: "/flavors", ListPath: "/flavors/detail", Key: "flavor", ListKey: "flavors", Resource: "Flavor", NameFilter: "name", Query: url.Values{"is_public": {"None"}}}
	fAggregate = app.Finder{Svc: svc, Path: "/os-aggregates", Key: "aggregate", ListKey: "aggregates", Resource: "Aggregate", NoNameFilter: true}
)

func init() {
	r := app.Register
	r("flavor create", flavorCreate)
	r("flavor delete", flavorDelete)
	r("flavor list", flavorList)
	r("flavor set", flavorSet)
	r("flavor show", flavorShow)
	r("flavor unset", flavorUnset)
	r("keypair create", keypairCreate)
	r("keypair delete", keypairDelete)
	r("keypair list", keypairList)
	r("keypair show", keypairShow)
	r("aggregate add host", func(c *app.Ctx) (any, error) { return aggregateHost(c, "add_host") })
	r("aggregate remove host", func(c *app.Ctx) (any, error) { return aggregateHost(c, "remove_host") })
	r("aggregate cache image", aggregateCacheImage)
	r("aggregate create", aggregateCreate)
	r("aggregate delete", aggregateDelete)
	r("aggregate list", aggregateList)
	r("aggregate set", aggregateSet)
	r("aggregate show", aggregateShow)
	r("aggregate unset", aggregateUnset)
}

func deleteLoop(c *app.Ctx, items []string, logMsg, summary string, fn func(string) error) error {
	failed := 0
	for _, i := range items {
		if err := fn(i); err != nil {
			failed++
			c.Error(logMsg, i, err)
		}
	}
	if failed > 0 {
		return app.Errorf(summary, failed, len(items))
	}
	return nil
}

// findProjectID mimics identity_common.find_project(...).id (keystoneclient).
func findProjectID(c *app.Ctx, name, domain string) (string, error) {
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

func findUserID(c *app.Ctx, name, domain string) (string, error) {
	q := url.Values{}
	if domain != "" {
		d, err := c.Find(app.Finder{Svc: "identity", Path: "/domains", Key: "domain", ListKey: "domains", Resource: "domain", OSCStyle: true, NameFilter: "name"}, domain)
		if err != nil {
			return "", err
		}
		q.Set("domain_id", app.Str(d["id"]))
	}
	u, err := c.Find(app.Finder{Svc: "identity", Path: "/users", Key: "user", ListKey: "users", Resource: "user", OSCStyle: true, NameFilter: "name", Query: q}, name)
	if err != nil {
		if he, ok := err.(*cloud.HTTPError); ok && he.Status == 403 {
			return name, nil
		}
		return "", err
	}
	return app.Str(u["id"]), nil
}

// ---------------- flavors ----------------

var flavorFmt = map[string]func(any) any{"extra_specs": app.FDict, "properties": app.FDict}

func flavorShowCols(d M) any {
	return app.SDKShow(d, map[string]string{"extra_specs": "properties", "ephemeral": "OS-FLV-EXT-DATA:ephemeral", "is_disabled": "OS-FLV-DISABLED:disabled", "is_public": "os-flavor-access:is_public"},
		[]string{"links", "location", "original_name"}, flavorFmt)
}

// findFlavor mimics compute.find_flavor(name_or_id, get_extra_specs=...)
func findFlavor(c *app.Ctx, name string, extraSpecs bool) (M, error) {
	f := fFlavor
	f.Path = "/flavors"
	o, err := c.Find(f, name)
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.Flavor", o)
	if extraSpecs && len(app.ToMapAny(d["extra_specs"])) == 0 {
		es, err := c.Get(svc, "/flavors/"+app.Str(d["id"])+"/os-extra_specs", nil)
		if err == nil {
			d["extra_specs"] = es["extra_specs"]
		}
	}
	return d, nil
}

func flavorCreate(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Truthy("project") && a.Bool("public") {
		return nil, app.Errorf("--project is only allowed with --private")
	}
	var id any = a.Raw("id")
	if a.Str("id") == "auto" {
		id = nil
		c.Warn("Passing '--id auto' is deprecated. Nova will automatically assign a UUID-like ID if no ID is provided. Omit the '--id' parameter instead.")
	}
	body := M{"name": a.Str("name"), "ram": a.Int("ram"), "vcpus": a.Int("vcpus"), "disk": a.Int("disk"), "id": id,
		"OS-FLV-EXT-DATA:ephemeral": a.Int("ephemeral"), "swap": a.Int("swap"), "rxtx_factor": a.Raw("rxtx_factor"), "os-flavor-access:is_public": a.Bool("public")}
	if a.Truthy("description") {
		if !c.SupportsMV(svc, "2.55") {
			return nil, app.Errorf("The --description parameter requires server support for API microversion 2.55")
		}
		body["description"] = a.Str("description")
	}
	o, err := c.PostKey(svc, "/flavors", "flavor", M{"flavor": body})
	if err != nil {
		return nil, err
	}
	d := app.SDK("compute.Flavor", o)
	if a.Truthy("project") {
		pid, err := findProjectID(c, a.Str("project"), a.Str("project_domain"))
		if err == nil {
			_, err = c.Action(svc, "/flavors/"+app.Str(d["id"])+"/action", M{"addTenantAccess": M{"tenant": pid}})
		}
		if err != nil {
			c.Error("Failed to add project %s access to flavor: %s", a.Str("project"), err)
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		es, err := c.Post(svc, "/flavors/"+app.Str(d["id"])+"/os-extra_specs", M{"extra_specs": p})
		if err != nil {
			c.Error("Failed to set flavor properties: %s", err)
		} else if es["extra_specs"] != nil {
			d["extra_specs"] = es["extra_specs"]
		} else {
			d["extra_specs"] = p
		}
	}
	return flavorShowCols(d), nil
}

func flavorDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("flavor"), "Failed to delete flavor with name or ID '%s': %s", "%d of %d flavors failed to delete.", func(n string) error {
		f, err := findFlavor(c, n, false)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/flavors/"+app.Str(f["id"]))
	})
}

func flavorList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if !a.Bool("all") {
		q.Set("is_public", app.PyBool(a.Bool("public")))
	} else {
		q.Set("is_public", "None")
	}
	if a.Truthy("marker") {
		q.Set("marker", a.Str("marker"))
	}
	if a.Truthy("limit") {
		q.Set("limit", a.Str("limit"))
	}
	if a.Truthy("min_disk") {
		q.Set("minDisk", a.Str("min_disk"))
	}
	if a.Truthy("min_ram") {
		q.Set("minRam", a.Str("min_ram"))
	}
	var data []M
	var err error
	if a.Truthy("limit") || a.Truthy("marker") {
		data, err = c.ListPage(svc, "/flavors/detail", "flavors", q)
	} else {
		data, err = c.List(svc, "/flavors/detail", "flavors", q)
	}
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.Flavor", data)
	for _, f := range data {
		if a.Bool("long") && len(app.ToMapAny(f["extra_specs"])) == 0 {
			es, err := c.Get(svc, "/flavors/"+app.Str(f["id"])+"/os-extra_specs", nil)
			if err != nil {
				return nil, err
			}
			f["extra_specs"] = es["extra_specs"]
		}
	}
	cols := []app.Col{{Header: "ID", Key: "id"}, {Header: "Name", Key: "name"}, {Header: "RAM", Key: "ram"}, {Header: "Disk", Key: "disk"},
		{Header: "Ephemeral", Key: "ephemeral"}, {Header: "VCPUs", Key: "vcpus"}, {Header: "Is Public", Key: "is_public"}}
	if a.Bool("long") {
		cols = append(cols, app.Col{Header: "Swap", Key: "swap"}, app.Col{Header: "RXTX Factor", Key: "rxtx_factor"}, app.Col{Header: "Properties", Key: "extra_specs", Fmt: app.FDict})
	}
	return app.MakeListNone(data, cols), nil
}

func flavorSet(c *app.Ctx) (any, error) {
	a := c.Args
	f, err := findFlavor(c, a.Str("flavor"), true)
	if err != nil {
		return nil, err
	}
	id := app.Str(f["id"])
	if a.Truthy("description") {
		if !c.SupportsMV(svc, "2.55") {
			return nil, app.Errorf("The --description parameter requires server support for API microversion 2.55")
		}
		if _, err := c.Put(svc, "/flavors/"+id, M{"flavor": M{"description": a.Str("description")}}); err != nil {
			return nil, err
		}
	}
	result := 0
	if a.Bool("no_property") {
		for _, k := range output.SortedKeys(app.ToMapAny(f["extra_specs"])) {
			if err := c.Delete(svc, "/flavors/"+id+"/os-extra_specs/"+k); err != nil {
				c.Error("Failed to clear flavor properties: %s", err)
				result++
				break
			}
		}
	}
	if p := a.Dict("properties"); len(p) > 0 {
		if _, err := c.Post(svc, "/flavors/"+id+"/os-extra_specs", M{"extra_specs": p}); err != nil {
			c.Error("Failed to set flavor properties: %s", err)
			result++
		}
	}
	if a.Truthy("project") {
		var err error
		if b, _ := f["is_public"].(bool); b {
			err = app.Errorf("Cannot set access for a public flavor")
		} else {
			var pid string
			if pid, err = findProjectID(c, a.Str("project"), a.Str("project_domain")); err == nil {
				_, err = c.Action(svc, "/flavors/"+id+"/action", M{"addTenantAccess": M{"tenant": pid}})
			}
		}
		if err != nil {
			c.Error("Failed to set flavor access to project: %s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("Command Failed: One or more of the operations failed")
	}
	return nil, nil
}

func flavorShow(c *app.Ctx) (any, error) {
	f, err := findFlavor(c, c.Args.Str("flavor"), true)
	if err != nil {
		return nil, err
	}
	var access any
	if b, _ := f["is_public"].(bool); !b {
		r, err := c.GetNoMV(svc, "/flavors/"+app.Str(f["id"])+"/os-flavor-access")
		if err != nil {
			c.Error("Failed to get access projects list for flavor '%s': %s", c.Args.Str("flavor"), err)
		} else {
			l := []any{}
			for _, x := range app.ToMaps(r["flavor_access"]) {
				l = append(l, x["tenant_id"])
			}
			access = l
		}
	}
	f["access_project_ids"] = access
	return flavorShowCols(f), nil
}

func flavorUnset(c *app.Ctx) (any, error) {
	a := c.Args
	f, err := findFlavor(c, a.Str("flavor"), true)
	if err != nil {
		return nil, err
	}
	id := app.Str(f["id"])
	result := 0
	for _, k := range a.List("properties") {
		if err := c.Delete(svc, "/flavors/"+id+"/os-extra_specs/"+k); err != nil {
			c.Error("Failed to unset flavor property: %s", err)
			result++
		}
	}
	if a.Truthy("project") {
		var err error
		if b, _ := f["is_public"].(bool); b {
			err = app.Errorf("Cannot remove access for a public flavor")
		} else {
			var pid string
			if pid, err = findProjectID(c, a.Str("project"), a.Str("project_domain")); err == nil {
				_, err = c.Action(svc, "/flavors/"+id+"/action", M{"removeTenantAccess": M{"tenant": pid}})
			}
		}
		if err != nil {
			c.Error("Failed to remove flavor access from project: %s", err)
			result++
		}
	}
	if result > 0 {
		return nil, app.Errorf("Command Failed: One or more of the operations failed")
	}
	return nil, nil
}

// ---------------- keypairs ----------------

func expandUser(p string) string {
	if strings.HasPrefix(p, "~") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}

func sshString(b []byte) []byte {
	out := make([]byte, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	copy(out[4:], b)
	return out
}

// generateKeypair creates an ed25519 key in OpenSSH formats.
func generateKeypair() (priv, pub string) {
	pk, sk, _ := ed25519.GenerateKey(rand.Reader)
	pubBlob := append(sshString([]byte("ssh-ed25519")), sshString(pk)...)
	pub = "ssh-ed25519 " + base64.StdEncoding.EncodeToString(pubBlob)
	var check [4]byte
	rand.Read(check[:])
	var body []byte
	body = append(body, check[:]...)
	body = append(body, check[:]...)
	body = append(body, sshString([]byte("ssh-ed25519"))...)
	body = append(body, sshString(pk)...)
	body = append(body, sshString(sk)...)
	body = append(body, sshString(nil)...) // comment
	for i := 1; len(body)%8 != 0; i++ {
		body = append(body, byte(i))
	}
	var blob []byte
	blob = append(blob, []byte("openssh-key-v1\x00")...)
	blob = append(blob, sshString([]byte("none"))...)
	blob = append(blob, sshString([]byte("none"))...)
	blob = append(blob, sshString(nil)...)
	blob = append(blob, 0, 0, 0, 1)
	blob = append(blob, sshString(pubBlob)...)
	blob = append(blob, sshString(body)...)
	priv = string(pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: blob}))
	return priv, pub
}

func keypairShowCols(d M, hidePub, hidePriv bool) any {
	hidden := []string{"links", "location"}
	if hidePub {
		hidden = append(hidden, "public_key")
	}
	if hidePriv {
		hidden = append(hidden, "private_key")
	}
	return app.SDKShow(d, nil, hidden, nil)
}

func keypairUser(c *app.Ctx) (string, error) {
	if !c.Args.Truthy("user") {
		return "", nil
	}
	if !c.SupportsMV(svc, "2.10") {
		return "", app.Errorf("--os-compute-api-version 2.10 or greater is required to support the --user option")
	}
	return findUserID(c, c.Args.Str("user"), c.Args.Str("user_domain"))
}

func keypairCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{"name": a.Str("name")}
	var generatedPriv string
	if a.Truthy("public_key") {
		data, err := os.ReadFile(expandUser(a.Str("public_key")))
		if err != nil {
			return nil, app.Errorf("Key file %s not found: %s", a.Str("public_key"), err)
		}
		body["public_key"] = string(data)
	} else {
		priv, pub := generateKeypair()
		body["public_key"] = pub
		generatedPriv = priv
		if a.Truthy("private_key") {
			if err := os.WriteFile(expandUser(a.Str("private_key")), []byte(priv), 0o600); err != nil {
				return nil, app.Errorf("Key file %s can not be saved: %s", a.Str("private_key"), err)
			}
		}
	}
	if a.Truthy("type") {
		if !c.SupportsMV(svc, "2.2") {
			return nil, app.Errorf("--os-compute-api-version 2.2 or greater is required to support the --type option")
		}
		body["type"] = a.Str("type")
	}
	uid, err := keypairUser(c)
	if err != nil {
		return nil, err
	}
	if uid != "" {
		body["user_id"] = uid
	}
	o, err := c.PostKey(svc, "/os-keypairs", "keypair", M{"keypair": body})
	if err != nil {
		return nil, err
	}
	if a.Truthy("public_key") || a.Truthy("private_key") {
		d := app.SDK("compute.Keypair", o)
		d["id"] = d["name"]
		return keypairShowCols(d, true, true), nil
	}
	fmt.Fprint(c.Out, generatedPriv)
	return &output.ShowOne{}, nil
}

func keypairDelete(c *app.Ctx) (any, error) {
	uid, err := keypairUser(c)
	if err != nil {
		return nil, err
	}
	q := cloud.Q("user_id", uid)
	return nil, deleteLoop(c, c.Args.List("name"), "Failed to delete key with name '%s': %s", "%d of %d keys failed to delete.", func(n string) error {
		_, err := c.Request(svc, "DELETE", "/os-keypairs/"+n, nil, q, nil)
		return err
	})
}

func keypairList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	for _, k := range []string{"marker", "limit"} {
		if a.Truthy(k) {
			if !c.SupportsMV(svc, "2.35") {
				return nil, app.Errorf("--os-compute-api-version 2.35 or greater is required to support the --%s option", k)
			}
			q.Set(k, a.Str(k))
		}
	}
	var data []M
	switch {
	case a.Truthy("project"):
		if !c.SupportsMV(svc, "2.10") {
			return nil, app.Errorf("--os-compute-api-version 2.10 or greater is required to support the --project option")
		}
		if a.Truthy("marker") {
			return nil, app.Errorf("--project is not compatible with --marker")
		}
		pid, err := findProjectID(c, a.Str("project"), a.Str("project_domain"))
		if err != nil {
			return nil, err
		}
		ras, err := c.List("identity", "/role_assignments", "role_assignments", url.Values{"scope.project.id": {pid}})
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, ra := range ras {
			u, ok := ra["user"].(M)
			if !ok || seen[app.Str(u["id"])] {
				continue
			}
			seen[app.Str(u["id"])] = true
			q.Set("user_id", app.Str(u["id"]))
			d, err := c.List(svc, "/os-keypairs", "keypairs", q)
			if err != nil {
				return nil, err
			}
			data = append(data, d...)
		}
	default:
		uid, err := keypairUser(c)
		if err != nil {
			return nil, err
		}
		if uid != "" {
			q.Set("user_id", uid)
		}
		if data, err = c.List(svc, "/os-keypairs", "keypairs", q); err != nil {
			return nil, err
		}
	}
	var objs []M
	for _, k := range data {
		if kp, ok := k["keypair"].(M); ok {
			objs = append(objs, app.SDK("compute.Keypair", kp))
		} else {
			objs = append(objs, app.SDK("compute.Keypair", k))
		}
	}
	cols := []app.Col{{Header: "Name", Key: "name"}, {Header: "Fingerprint", Key: "fingerprint"}}
	if c.SupportsMV(svc, "2.2") {
		cols = append(cols, app.Col{Header: "Type", Key: "type"})
	}
	return app.MakeListNone(objs, cols), nil
}

func keypairShow(c *app.Ctx) (any, error) {
	uid, err := keypairUser(c)
	if err != nil {
		return nil, err
	}
	f := app.Finder{Svc: svc, Path: "/os-keypairs", Key: "keypair", ListKey: "keypairs", Resource: "Keypair", NoNameFilter: true}
	if uid != "" {
		f.GetQuery = url.Values{"user_id": {uid}}
		f.Query = f.GetQuery
	}
	o, err := c.Find(f, c.Args.Str("name"))
	if err != nil {
		return nil, err
	}
	if kp, ok := o["keypair"].(M); ok {
		o = kp
	}
	d := app.SDK("compute.Keypair", o)
	d["id"] = d["name"]
	if c.Args.Bool("public_key") {
		fmt.Fprint(c.Out, app.Str(d["public_key"]))
		return &output.ShowOne{}, nil
	}
	return keypairShowCols(d, true, false), nil
}

// ---------------- aggregates ----------------

var aggFmt = map[string]func(any) any{"hosts": app.FList, "metadata": app.FDict, "Hosts": app.FList, "Metadata": app.FDict}

func aggregateShowCols(o M) any {
	return app.SDKShow(app.SDK("compute.Aggregate", o), map[string]string{"metadata": "properties"}, []string{"links", "location"}, aggFmt)
}

func findAggregate(c *app.Ctx, name string) (M, error) { return c.Find(fAggregate, name) }

func aggregateHost(c *app.Ctx, action string) (any, error) {
	ag, err := findAggregate(c, c.Args.Str("aggregate"))
	if err != nil {
		return nil, err
	}
	o, err := c.Action(svc, "/os-aggregates/"+app.Str(ag["id"])+"/action", M{action: M{"host": c.Args.Str("host")}})
	if err != nil {
		return nil, err
	}
	o, _ = o["aggregate"].(M)
	return aggregateShowCols(o), nil
}

func aggregateCacheImage(c *app.Ctx) (any, error) {
	if !c.SupportsMV(svc, "2.81") {
		return nil, app.Errorf("This operation requires server support for API microversion 2.81")
	}
	ag, err := findAggregate(c, c.Args.Str("aggregate"))
	if err != nil {
		return nil, err
	}
	var imgs []any
	for _, i := range c.Args.List("image") {
		im, err := c.Find(app.Finder{Svc: "image", Path: "/images", ListKey: "images", Resource: "Image"}, i)
		if err != nil {
			return nil, err
		}
		imgs = append(imgs, M{"id": im["id"]})
	}
	_, err = c.Action(svc, "/os-aggregates/"+app.Str(ag["id"])+"/images", M{"cache": imgs})
	return nil, err
}

func aggregateCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{"name": a.Str("name")}
	if a.Truthy("zone") {
		body["availability_zone"] = a.Str("zone")
	}
	o, err := c.PostKey(svc, "/os-aggregates", "aggregate", M{"aggregate": body})
	if err != nil {
		return nil, err
	}
	if p := a.Dict("properties"); len(p) > 0 {
		r, err := c.Action(svc, "/os-aggregates/"+app.Str(o["id"])+"/action", M{"set_metadata": M{"metadata": p}})
		if err != nil {
			return nil, err
		}
		o, _ = r["aggregate"].(M)
	}
	return aggregateShowCols(o), nil
}

func aggregateDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("aggregate"), "Failed to delete aggregate with name or ID '%s': %s", "%d of %d aggregates failed to delete.", func(n string) error {
		ag, err := findAggregate(c, n)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/os-aggregates/"+app.Str(ag["id"]))
	})
}

func aggregateList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/os-aggregates", "aggregates", nil)
	if err != nil {
		return nil, err
	}
	data = app.SDKList("compute.Aggregate", data)
	var cols []app.Col
	if c.SupportsMV(svc, "2.41") {
		cols = []app.Col{{Header: "ID", Key: "id"}, {Header: "UUID", Key: "uuid"}}
	} else {
		cols = []app.Col{{Header: "ID", Key: "id"}}
	}
	cols = append(cols, app.Col{Header: "Name", Key: "name"}, app.Col{Header: "Availability Zone", Key: "availability_zone"})
	if c.Args.Bool("long") {
		for _, ag := range data {
			if m, ok := ag["metadata"].(M); ok {
				delete(m, "availability_zone")
			}
		}
		cols = append(cols, app.Col{Header: "Properties", Key: "metadata", Fmt: app.FDict}, app.Col{Header: "Hosts", Key: "hosts", Fmt: app.FList})
	}
	return app.MakeListNone(data, cols), nil
}

func aggregateSet(c *app.Ctx) (any, error) {
	a := c.Args
	ag, err := findAggregate(c, a.Str("aggregate"))
	if err != nil {
		return nil, err
	}
	id := app.Str(ag["id"])
	body := M{}
	if a.Truthy("name") {
		body["name"] = a.Str("name")
	}
	if a.Truthy("zone") {
		body["availability_zone"] = a.Str("zone")
	}
	if len(body) > 0 {
		if _, err := c.Put(svc, "/os-aggregates/"+id, M{"aggregate": body}); err != nil {
			return nil, err
		}
	}
	props := M{}
	if a.Bool("no_property") {
		for k := range app.ToMapAny(ag["metadata"]) {
			if k != "availability_zone" {
				props[k] = nil
			}
		}
	}
	for k, v := range a.Dict("properties") {
		props[k] = v
	}
	if len(props) > 0 {
		_, err = c.Action(svc, "/os-aggregates/"+id+"/action", M{"set_metadata": M{"metadata": props}})
	}
	return nil, err
}

func aggregateShow(c *app.Ctx) (any, error) {
	ag, err := findAggregate(c, c.Args.Str("aggregate"))
	if err != nil {
		return nil, err
	}
	if m, ok := ag["metadata"].(M); ok {
		delete(m, "availability_zone")
	}
	return aggregateShowCols(ag), nil
}

func aggregateUnset(c *app.Ctx) (any, error) {
	ag, err := findAggregate(c, c.Args.Str("aggregate"))
	if err != nil {
		return nil, err
	}
	props := M{}
	for _, k := range c.Args.List("properties") {
		props[k] = nil
	}
	if len(props) == 0 {
		return nil, nil
	}
	_, err = c.Action(svc, "/os-aggregates/"+app.Str(ag["id"])+"/action", M{"set_metadata": M{"metadata": props}})
	return nil, err
}
