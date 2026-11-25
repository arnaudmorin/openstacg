package identity

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
)

type M = cli.M

const svc = "identity"

func res(path, key, plural, name string) cli.Res {
	return cli.Res{Svc: svc, Path: path, Key: key, ListKey: plural, Name: name}
}

var (
	resDomain     = cli.ResDomain
	resProject    = cli.ResProject
	resUser       = cli.ResUser
	resGroup      = res("/groups", "group", "groups", "group")
	resRole       = res("/roles", "role", "roles", "role")
	resService    = res("/services", "service", "services", "service")
	resEndpoint   = res("/endpoints", "endpoint", "endpoints", "endpoint")
	resRegion     = res("/regions", "region", "regions", "region")
	resPolicy     = res("/policies", "policy", "policies", "policy")
	resCredential = res("/credentials", "credential", "credentials", "credential")
	resLimit      = res("/limits", "limit", "limits", "limit")
	resEPGroup    = res("/OS-EP-FILTER/endpoint_groups", "endpoint_group", "endpoint_groups", "endpoint group")
)

func inDomain(c *cli.Ctx, r cli.Res, domain string) (cli.Res, error) {
	if domain == "" {
		return r, nil
	}
	did, err := c.DomainID(domain)
	if err != nil {
		return r, err
	}
	r.Query = url.Values{"domain_id": {did}}
	return r, nil
}

func findIn(c *cli.Ctx, r cli.Res, ref, domain string) (M, error) {
	r, err := inDomain(c, r, domain)
	if err != nil {
		return nil, err
	}
	return c.Find(r, ref)
}

func idIn(c *cli.Ctx, r cli.Res, ref, domain string) (string, error) {
	if cli.IsID(ref) {
		return ref, nil
	}
	r, err := inDomain(c, r, domain)
	if err != nil {
		return "", err
	}
	return c.FindID(r, ref)
}

func session(c *cli.Ctx) *cloud.Session {
	s, _ := c.Session()
	return s
}

func own(ref, domain, id, name, did, dname string) bool {
	return id != "" && (ref == id || ref == name) && (domain == "" || domain == did || domain == dname)
}

func ownProject(c *cli.Ctx, ref, domain string) bool {
	s := session(c)
	if s == nil {
		return false
	}
	did, dname := s.ProjectDomain()
	return own(ref, domain, s.ProjectID(), s.ProjectName(), did, dname)
}

func ownUser(c *cli.Ctx, ref, domain string) bool {
	s := session(c)
	if s == nil {
		return false
	}
	did, dname := s.UserDomain()
	return own(ref, domain, s.UserID(), s.UserName(), did, dname)
}

func ownDomain(c *cli.Ctx, ref string) string {
	s := session(c)
	if s == nil {
		return ""
	}
	for _, d := range [][2]string{pair(s.ProjectDomain()), pair(s.UserDomain())} {
		if d[0] != "" && (ref == d[0] || ref == d[1]) {
			return d[0]
		}
	}
	return ""
}

func pair(a, b string) [2]string { return [2]string{a, b} }

func findDomain(c *cli.Ctx, ref string) (M, error) {
	if id := ownDomain(c, ref); id != "" {
		return c.GetRes(resDomain, id)
	}
	return c.Find(resDomain, ref)
}

func findProject(c *cli.Ctx, ref, domain string) (M, error) {
	if !cli.IsID(ref) && !ownProject(c, ref, domain) {
		o, err := findIn(c, resProject, ref, domain)
		if !cloud.IsStatus(err, 403) {
			return o, err
		}
	}
	id, err := c.ProjectID(ref, domain)
	if err != nil {
		return nil, err
	}
	return c.GetRes(resProject, id)
}

func findUser(c *cli.Ctx, ref, domain string) (M, error) {
	if cli.IsID(ref) || ownUser(c, ref, domain) {
		id, err := c.UserID(ref, domain)
		if err != nil {
			return nil, err
		}
		return c.GetRes(resUser, id)
	}
	return findIn(c, resUser, ref, domain)
}

// findService matches an ID, then a name, then a type.
func findService(c *cli.Ctx, ref string) (M, error) {
	if cli.IsID(ref) {
		return c.Find(resService, ref)
	}
	for _, key := range []string{"name", "type"} {
		items, err := c.GetAll(svc, "/services", "services", url.Values{key: {ref}})
		if err != nil {
			return nil, err
		}
		switch len(items) {
		case 0:
			continue
		case 1:
			return items[0], nil
		}
		return nil, cli.Errorf("several services match %q, use an ID", ref)
	}
	return nil, &cli.NotFoundError{What: "service", Ref: ref}
}

func serviceID(c *cli.Ctx, ref string) (string, error) {
	if cli.IsID(ref) {
		return ref, nil
	}
	s, err := findService(c, ref)
	if err != nil {
		return "", err
	}
	return cli.S(s["id"]), nil
}

func printObj(c *cli.Ctx, o M) error {
	delete(o, "links")
	return c.PrintObj(o)
}

func show(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.Find(r, c.Arg(arg))
		if err != nil {
			return err
		}
		return printObj(c, o)
	}
}

func get(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		o, err := c.GetRes(r, c.Arg(arg))
		if cloud.IsNotFound(err) {
			return &cli.NotFoundError{What: r.Name, Ref: c.Arg(arg)}
		}
		if err != nil {
			return err
		}
		return printObj(c, o)
	}
}

func del(r cli.Res, arg string) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error { return c.DeleteAll(r, c.Args(arg)) }
}

func delIn(r cli.Res, arg, domainFlag string, resolve func(c *cli.Ctx, ref, domain string) (string, error)) func(*cli.Ctx) error {
	return func(c *cli.Ctx) error {
		return c.Each(c.Args(arg), r.Name, func(ref string) error {
			id, err := resolve(c, ref, c.Str(domainFlag))
			if err != nil {
				return err
			}
			err = c.Delete(svc, r.Path+"/"+url.PathEscape(id))
			if cloud.IsNotFound(err) {
				return &cli.NotFoundError{What: r.Name, Ref: ref}
			}
			return err
		})
	}
}

func create(c *cli.Ctx, r cli.Res, attrs M) (M, error) {
	m, err := c.Post(svc, r.Path, M{r.Key: attrs})
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, r.Key), nil
}

func patch(c *cli.Ctx, r cli.Res, id string, attrs M) (M, error) {
	m, err := c.Patch(svc, r.Path+"/"+url.PathEscape(id), M{r.Key: attrs})
	if err != nil {
		return nil, err
	}
	return cli.Sub(m, r.Key), nil
}

func orShow(c *cli.Ctx, err error, find func() (M, error)) (M, error) {
	if !c.Bool("or-show") || !cloud.IsStatus(err, 409) {
		return nil, err
	}
	return find()
}

func setStr(c *cli.Ctx, attrs M, flag, key string) {
	if c.Has(flag) {
		attrs[key] = c.Str(flag)
	}
}

func setBool(c *cli.Ctx, attrs M, on, off, key string) {
	if c.Bool(on) {
		attrs[key] = true
	} else if c.Bool(off) {
		attrs[key] = false
	}
}

func setImmutable(c *cli.Ctx, attrs M) {
	o := M{}
	setBool(c, o, "immutable", "no-immutable", "immutable")
	if len(o) > 0 {
		attrs["options"] = o
	}
}

func setQuery(c *cli.Ctx, q url.Values, flag, key string) {
	if v := c.Str(flag); v != "" {
		q.Set(key, v)
	}
}

func enabledQuery(c *cli.Ctx, q url.Values) {
	if c.Bool("enabled") {
		q.Set("enabled", "true")
	} else if c.Bool("disabled") {
		q.Set("enabled", "false")
	}
}

func readJSON(s string) (any, error) {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v, nil
	}
	data, err := cli.ReadFile(s)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, cli.Errorf("%q is neither valid JSON nor a readable file", s)
		}
		return nil, err
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, cli.Errorf("%s: %v", s, err)
	}
	return v, nil
}

func immutableFlags() []cli.Flag {
	return []cli.Flag{
		cli.Bool("immutable", "Make the resource immutable (it cannot be deleted or modified except to remove the immutable flag)"),
		cli.Bool("no-immutable", "Make the resource mutable (default)"),
	}
}

func join(s ...[]cli.Flag) []cli.Flag {
	var out []cli.Flag
	for _, x := range s {
		out = append(out, x...)
	}
	return out
}

// check prints yes when path exists and fails with exit code 1 on a 404.
func check(c *cli.Ctx, path, method, yes, no string) error {
	r, err := c.Do(svc, cloud.Req{Method: method, URL: path, OK: []int{200, 204, 404}})
	if err != nil {
		return err
	}
	if r.Status == 404 {
		return &cli.ExitError{Code: 1, Msg: no}
	}
	fmt.Fprintln(c.Out, yes)
	return nil
}

func putOrDelete(c *cli.Ctx, path string, put bool) error {
	if put {
		_, err := c.Put(svc, path, nil)
		return err
	}
	return c.Delete(svc, path)
}
