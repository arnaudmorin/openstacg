package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
)

func init() {
	r := app.Register
	r("consumer create", consumerCreate)
	r("consumer delete", consumerDelete)
	r("consumer list", consumerList)
	r("consumer set", consumerSet)
	r("consumer show", consumerShow)
	r("endpoint group add project", func(c *app.Ctx) (any, error) { return epGroupProject(c, true) })
	r("endpoint group remove project", func(c *app.Ctx) (any, error) { return epGroupProject(c, false) })
	r("endpoint group create", epGroupCreate)
	r("endpoint group delete", epGroupDelete)
	r("endpoint group list", epGroupList)
	r("endpoint group set", epGroupSet)
	r("endpoint group show", epGroupShow)
	r("federation domain list", fedDomainList)
	r("federation project list", fedProjectList)
	r("federation protocol create", protocolCreate)
	r("federation protocol delete", protocolDelete)
	r("federation protocol list", protocolList)
	r("federation protocol set", protocolSet)
	r("federation protocol show", protocolShow)
	r("identity provider create", idpCreate)
	r("identity provider delete", idpDelete)
	r("identity provider list", idpList)
	r("identity provider set", idpSet)
	r("identity provider show", idpShow)
	r("mapping create", mappingCreate)
	r("mapping delete", mappingDelete)
	r("mapping list", mappingList)
	r("mapping set", mappingSet)
	r("mapping show", mappingShow)
	r("policy create", policyCreate)
	r("policy delete", policyDelete)
	r("policy list", policyList)
	r("policy set", policySet)
	r("policy show", policyShow)
	r("limit create", limitCreate)
	r("limit delete", limitDelete)
	r("limit list", limitList)
	r("limit set", limitSet)
	r("limit show", limitShow)
	r("registered limit create", regLimitCreate)
	r("registered limit delete", regLimitDelete)
	r("registered limit list", regLimitList)
	r("registered limit set", regLimitSet)
	r("registered limit show", regLimitShow)
	r("service provider create", spCreate)
	r("service provider delete", spDelete)
	r("service provider list", spList)
	r("service provider set", spSet)
	r("service provider show", spShow)
	r("token issue", tokenIssue)
	r("token revoke", tokenRevoke)
	r("trust create", trustCreate)
	r("trust delete", trustDelete)
	r("trust list", trustList)
	r("trust show", trustShow)
	r("request token create", requestTokenCreate)
	r("request token authorize", requestTokenAuthorize)
	r("access token create", accessTokenCreate)
}

// deleteLoop runs a delete loop with an OSC style error summary.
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

func readBlob(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", app.Errorf("Error occurred trying to read file: %s", path)
	}
	return string(data), nil
}

func readJSONFile(path, what string) (any, error) {
	blob, err := readBlob(path)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal([]byte(blob), &v); err != nil {
		return nil, app.Errorf("An error occurred when reading %s from file %s: %s", what, path, err)
	}
	return v, nil
}

// ---------------- consumers ----------------

func consumerCreate(c *app.Ctx) (any, error) {
	o, err := c.PostKey(svc, "/OS-OAUTH1/consumers", "consumer", M{"consumer": dropNil(M{"description": c.Args.Raw("description")})})
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

func consumerDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("consumer"), "Failed to delete consumer with name or ID '%s': %s", "%d of %d consumers failed to delete.", func(i string) error {
		o, err := oscFind(c, fConsumer, i, "")
		if err != nil {
			return err
		}
		return c.Delete(svc, "/OS-OAUTH1/consumers/"+app.Str(o["id"]))
	})
}

func consumerList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/OS-OAUTH1/consumers", "consumers", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Description"}}), nil
}

func consumerSet(c *app.Ctx) (any, error) {
	o, err := oscFind(c, fConsumer, c.Args.Str("consumer"), "")
	if err != nil {
		return nil, err
	}
	body := M{}
	if c.Args.Truthy("description") {
		body["description"] = c.Args.Str("description")
	}
	_, err = c.Patch(svc, "/OS-OAUTH1/consumers/"+app.Str(o["id"]), M{"consumer": body})
	return nil, err
}

func consumerShow(c *app.Ctx) (any, error) {
	o, err := oscFind(c, fConsumer, c.Args.Str("consumer"), "")
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

// ---------------- endpoint groups ----------------

func epGroupProject(c *app.Ctx, add bool) (any, error) {
	a := c.Args
	g, err := oscFind(c, fEPGroup, a.Str("endpointgroup"), "")
	if err != nil {
		return nil, err
	}
	p, err := findProjectOSC(c, a.Str("project"), a.Str("project_domain"))
	if err != nil {
		return nil, err
	}
	path := "/OS-EP-FILTER/endpoint_groups/" + app.Str(g["id"]) + "/projects/" + app.Str(p["id"])
	if add {
		_, err = c.Request(svc, "PUT", path, nil, nil, nil)
	} else {
		err = c.Delete(svc, path)
	}
	return nil, err
}

func epGroupCreate(c *app.Ctx) (any, error) {
	a := c.Args
	var filters any
	if a.Truthy("filters") {
		var err error
		if filters, err = readJSONFile(a.Str("filters"), "filters"); err != nil {
			return nil, err
		}
	}
	o, err := c.PostKey(svc, "/OS-EP-FILTER/endpoint_groups", "endpoint_group", M{"endpoint_group": dropNil(M{"name": a.Str("name"), "filters": filters, "description": a.Raw("description")})})
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

func epGroupDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("endpointgroup"), "Failed to delete endpoint group with ID '%s': %s", "%d of %d endpointgroups failed to delete.", func(i string) error {
		o, err := oscFind(c, fEPGroup, i, "")
		if err != nil {
			return err
		}
		return c.Delete(svc, "/OS-EP-FILTER/endpoint_groups/"+app.Str(o["id"]))
	})
}

func epGroupList(c *app.Ctx) (any, error) {
	a := c.Args
	cols := []app.Col{{Header: "ID"}, {Header: "Name"}, {Header: "Description"}}
	var data []M
	var err error
	switch {
	case a.Truthy("endpointgroup"):
		g, err := oscFind(c, fEPGroup, a.Str("endpointgroup"), "")
		if err != nil {
			return nil, err
		}
		data, err = c.List(svc, "/OS-EP-FILTER/endpoint_groups/"+app.Str(g["id"])+"/projects", "projects", nil)
		if err != nil {
			return nil, err
		}
	case a.Truthy("project"):
		p, err := findProjectOSC(c, a.Str("project"), a.Str("domain"))
		if err != nil {
			return nil, err
		}
		data, err = c.List(svc, "/OS-EP-FILTER/projects/"+app.Str(p["id"])+"/endpoint_groups", "endpoint_groups", nil)
		if err != nil {
			return nil, err
		}
	default:
		data, err = c.List(svc, "/OS-EP-FILTER/endpoint_groups", "endpoint_groups", nil)
		if err != nil {
			return nil, err
		}
	}
	return app.MakeList(data, cols), nil
}

func epGroupSet(c *app.Ctx) (any, error) {
	a := c.Args
	g, err := oscFind(c, fEPGroup, a.Str("endpointgroup"), "")
	if err != nil {
		return nil, err
	}
	var filters any
	if a.Truthy("filters") {
		if filters, err = readJSONFile(a.Str("filters"), "filters"); err != nil {
			return nil, err
		}
	}
	body := dropNil(M{"name": a.Raw("name"), "filters": filters, "description": a.Raw("description")})
	_, err = c.Patch(svc, "/OS-EP-FILTER/endpoint_groups/"+app.Str(g["id"]), M{"endpoint_group": body})
	return nil, err
}

func epGroupShow(c *app.Ctx) (any, error) {
	g, err := oscFind(c, fEPGroup, c.Args.Str("endpointgroup"), "")
	if err != nil {
		return nil, err
	}
	return showKS(g), nil
}

// ---------------- federation ----------------

func fedDomainList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/auth/domains", "domains", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Enabled"}, {Header: "Name"}, {Header: "Description"}}), nil
}

func fedProjectList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/auth/projects", "projects", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Domain ID"}, {Header: "Enabled"}, {Header: "Name"}}), nil
}

func protoPath(idp, proto string) string {
	return "/OS-FEDERATION/identity_providers/" + idp + "/protocols" + func() string {
		if proto != "" {
			return "/" + proto
		}
		return ""
	}()
}

func protocolInfo(o M, idp string, popLinks bool) any {
	info := map[string]any{}
	for k, v := range o {
		info[k] = v
	}
	if idp != "" {
		info["identity_provider"] = idp
	}
	info["mapping"] = info["mapping_id"]
	delete(info, "mapping_id")
	if popLinks {
		delete(info, "links")
	}
	return app.ShowMap(info)
}

func protocolCreate(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.PutKey(svc, protoPath(a.Str("identity_provider"), a.Str("federation_protocol")), "protocol", M{"protocol": M{"mapping_id": a.Str("mapping")}})
	if err != nil {
		return nil, err
	}
	return protocolInfo(o, a.Str("identity_provider"), true), nil
}

func protocolDelete(c *app.Ctx) (any, error) {
	a := c.Args
	return nil, deleteLoop(c, a.List("federation_protocol"), "Failed to delete federation protocol with name or ID '%s': %s", "%d of %d federation protocols failed to delete.", func(i string) error {
		return c.Delete(svc, protoPath(a.Str("identity_provider"), i))
	})
}

func protocolList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, protoPath(c.Args.Str("identity_provider"), ""), "protocols", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "id", Key: "id"}, {Header: "mapping", Key: "mapping_id"}}), nil
}

func protocolSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.Patch(svc, protoPath(a.Str("identity_provider"), a.Str("federation_protocol")), M{"protocol": dropNil(M{"mapping_id": a.Raw("mapping")})})
	if err != nil {
		return nil, err
	}
	p, _ := o["protocol"].(M)
	return protocolInfo(p, a.Str("identity_provider"), false), nil
}

func protocolShow(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.GetKey(svc, protoPath(a.Str("identity_provider"), a.Str("federation_protocol")), "protocol", nil)
	if err != nil {
		return nil, err
	}
	return protocolInfo(o, "", true), nil
}

func showIdP(o M) any {
	info := map[string]any{}
	for k, v := range o {
		if k != "links" {
			info[k] = v
		}
	}
	rids := o["remote_ids"]
	if rids == nil {
		rids = []any{}
	}
	info["remote_ids"] = output.ListColumn{V: rids}
	return app.ShowMap(info)
}

func remoteIDs(c *app.Ctx) (any, bool, error) {
	a := c.Args
	if a.Truthy("remote_id_file") {
		blob, err := readBlob(a.Str("remote_id_file"))
		if err != nil {
			return nil, false, err
		}
		var ids []any
		for _, l := range strings.Split(strings.TrimRight(blob, "\n"), "\n") {
			ids = append(ids, strings.TrimSpace(l))
		}
		return ids, true, nil
	}
	if a.Truthy("remote_id") {
		return app.Slice(a.Raw("remote_id")), true, nil
	}
	return nil, false, nil
}

func idpCreate(c *app.Ctx) (any, error) {
	a := c.Args
	rids, _, err := remoteIDs(c)
	if err != nil {
		return nil, err
	}
	var domain any
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		domain = d["id"]
	}
	body := M{"remote_ids": rids, "description": a.Raw("description"), "domain_id": domain, "enabled": a.Bool("enabled")}
	if a.IsSet("authorization_ttl") {
		if a.Int("authorization_ttl") < 0 {
			return nil, app.Errorf("authorization-ttl must be positive integer or zero.")
		}
		body["authorization_ttl"] = a.Int("authorization_ttl")
	}
	o, err := c.PutKey(svc, "/OS-FEDERATION/identity_providers/"+a.Str("identity_provider_id"), "identity_provider", M{"identity_provider": dropNil(body)})
	if err != nil {
		return nil, err
	}
	return showIdP(o), nil
}

func idpDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("identity_provider"), "Failed to delete identity providers with name or ID '%s': %s", "%d of %d identity providers failed to delete.", func(i string) error {
		return c.Delete(svc, "/OS-FEDERATION/identity_providers/"+i)
	})
}

func idpList(c *app.Ctx) (any, error) {
	q := url.Values{}
	if c.Args.Truthy("id") {
		q.Set("id", c.Args.Str("id"))
	}
	if c.Args.Bool("enabled") {
		q.Set("enabled", "True")
	}
	data, err := c.List(svc, "/OS-FEDERATION/identity_providers", "identity_providers", q)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Enabled"}, {Header: "Domain ID"}, {Header: "Description"}}), nil
}

func idpSet(c *app.Ctx) (any, error) {
	a := c.Args
	rids, has, err := remoteIDs(c)
	if err != nil {
		return nil, err
	}
	body := M{}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Bool("enable") {
		body["enabled"] = true
	}
	if a.Bool("disable") {
		body["enabled"] = false
	}
	if has {
		body["remote_ids"] = rids
	}
	if a.IsSet("authorization_ttl") {
		if a.Int("authorization_ttl") < 0 {
			return nil, app.Errorf("authorization-ttl must be positive integer or zero.")
		}
		body["authorization_ttl"] = a.Int("authorization_ttl")
	}
	_, err = c.Patch(svc, "/OS-FEDERATION/identity_providers/"+a.Str("identity_provider"), M{"identity_provider": body})
	return nil, err
}

func idpShow(c *app.Ctx) (any, error) {
	f := fIdP
	f.Query = url.Values{"id": {c.Args.Str("identity_provider")}}
	o, err := oscFind(c, f, c.Args.Str("identity_provider"), "")
	if err != nil {
		return nil, err
	}
	return showIdP(o), nil
}

// ---------------- mappings ----------------

func mappingCreate(c *app.Ctx) (any, error) {
	a := c.Args
	rules, err := readJSONFile(a.Str("rules"), "rules")
	if err != nil {
		return nil, err
	}
	o, err := c.PutKey(svc, "/OS-FEDERATION/mappings/"+a.Str("mapping"), "mapping", M{"mapping": dropNil(M{"rules": rules, "schema_version": a.Raw("schema_version")})})
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

func mappingDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("mapping"), "Failed to delete mapping with name or ID '%s': %s", "%d of %d mappings failed to delete.", func(i string) error {
		return c.Delete(svc, "/OS-FEDERATION/mappings/"+i)
	})
}

func mappingList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/OS-FEDERATION/mappings", "mappings", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "schema_version", Key: "schema_version"}}), nil
}

func mappingSet(c *app.Ctx) (any, error) {
	a := c.Args
	rules, err := readJSONFile(a.Str("rules"), "rules")
	if err != nil {
		return nil, err
	}
	_, err = c.Patch(svc, "/OS-FEDERATION/mappings/"+a.Str("mapping"), M{"mapping": dropNil(M{"rules": rules, "schema_version": a.Raw("schema_version")})})
	return nil, err
}

func mappingShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/OS-FEDERATION/mappings/"+c.Args.Str("mapping"), "mapping", nil)
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

// ---------------- policies ----------------

func showPolicy(o M) any {
	info := map[string]any{}
	for k, v := range o {
		if k != "links" {
			info[k] = v
		}
	}
	info["rules"] = info["blob"]
	delete(info, "blob")
	return app.ShowMap(info)
}

func policyCreate(c *app.Ctx) (any, error) {
	blob, err := readBlob(c.Args.Str("rules"))
	if err != nil {
		return nil, err
	}
	o, err := c.PostKey(svc, "/policies", "policy", M{"policy": M{"blob": blob, "type": c.Args.Str("type")}})
	if err != nil {
		return nil, err
	}
	return showPolicy(o), nil
}

func policyDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("policy"), "Failed to delete policy with name or ID '%s': %s", "%d of %d policies failed to delete.", func(i string) error {
		return c.Delete(svc, "/policies/"+i)
	})
}

func policyList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/policies", "policies", nil)
	if err != nil {
		return nil, err
	}
	cs := []app.Col{{Header: "ID"}, {Header: "Type"}}
	if c.Args.Bool("long") {
		cs = append(cs, app.Col{Header: "Rules", Key: "blob"})
	}
	return app.MakeList(data, cs), nil
}

func policySet(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	if a.Truthy("rules") {
		blob, err := readBlob(a.Str("rules"))
		if err != nil {
			return nil, err
		}
		if blob != "" {
			body["blob"] = blob
		}
	}
	if a.Truthy("type") {
		body["type"] = a.Str("type")
	}
	_, err := c.Patch(svc, "/policies/"+a.Str("policy"), M{"policy": body})
	return nil, err
}

func policyShow(c *app.Ctx) (any, error) {
	o, err := oscFind(c, fPolicy, c.Args.Str("policy"), "")
	if err != nil {
		return nil, err
	}
	return showPolicy(o), nil
}

// ---------------- limits ----------------

// findServiceKS mimics common.find_service (keystoneclient).
func findServiceKS(c *app.Ctx, nameTypeOrID string) (M, error) {
	if r, err := c.GetKey(svc, "/services/"+url.PathEscape(nameTypeOrID), "service", nil); err == nil {
		return r, nil
	}
	for _, key := range []string{"name", "type"} {
		data, err := c.List(svc, "/services", "services", url.Values{key: {nameTypeOrID}})
		if err != nil {
			return nil, err
		}
		if len(data) == 1 {
			return data[0], nil
		}
		if len(data) > 1 {
			return nil, app.Errorf("Multiple service matches found for '%s', use an ID to be more specific.", nameTypeOrID)
		}
	}
	return nil, app.Errorf("No service with a type, name or ID of '%s' exists.", nameTypeOrID)
}

func getRegion(c *app.Ctx, dest string) (any, error) {
	if !c.Args.Truthy(dest) {
		return nil, nil
	}
	if strings.Contains(c.Args.Str(dest), "None") {
		c.Warn("Passing 'None' to indicate no region is deprecated. Instead, don't pass --region.")
		return nil, nil
	}
	r, err := c.GetKey(svc, "/regions/"+c.Args.Str(dest), "region", nil)
	if err != nil {
		return nil, app.Errorf("No resource with name or id of '%s' exists", c.Args.Str(dest))
	}
	return r["id"], nil
}

func limitCreate(c *app.Ctx) (any, error) {
	a := c.Args
	p, err := findProjectOSC(c, a.Str("project"), "")
	if err != nil {
		return nil, err
	}
	s, err := findServiceKS(c, a.Str("service"))
	if err != nil {
		return nil, err
	}
	region, err := getRegion(c, "region")
	if err != nil {
		return nil, err
	}
	l := dropNil(M{"project_id": p["id"], "service_id": s["id"], "resource_name": a.Str("resource_name"), "resource_limit": a.Raw("resource_limit"), "description": a.Raw("description"), "region_id": region})
	o, err := c.Post(svc, "/limits", M{"limits": []any{l}})
	if err != nil {
		return nil, err
	}
	ls := app.ToMaps(o["limits"])
	if len(ls) == 0 {
		return showKS(M{}), nil
	}
	return showKS(ls[0]), nil
}

func limitDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("limit_id"), "Failed to delete limit with ID '%s': %s", "%d of %d limits failed to delete.", func(i string) error {
		return c.Delete(svc, "/limits/"+i)
	})
}

func limitList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("service") {
		s, err := findServiceKS(c, a.Str("service"))
		if err != nil {
			return nil, err
		}
		q.Set("service_id", app.Str(s["id"]))
	}
	region, err := getRegion(c, "region")
	if err != nil {
		return nil, err
	}
	if region != nil {
		q.Set("region_id", app.Str(region))
	}
	if a.Truthy("project") {
		p, err := oscFind(c, fProject, a.Str("project"), "")
		if err != nil {
			return nil, err
		}
		q.Set("project_id", app.Str(p["id"]))
	}
	if a.Truthy("resource_name") {
		q.Set("resource_name", a.Str("resource_name"))
	}
	data, err := c.List(svc, "/limits", "limits", q)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Project ID"}, {Header: "Service ID"}, {Header: "Resource Name"}, {Header: "Resource Limit"}, {Header: "Description"}, {Header: "Region ID"}}), nil
}

func limitSet(c *app.Ctx) (any, error) {
	a := c.Args
	o, err := c.Patch(svc, "/limits/"+a.Str("limit_id"), M{"limit": dropNil(M{"description": a.Raw("description"), "resource_limit": a.Raw("resource_limit")})})
	if err != nil {
		return nil, err
	}
	l, _ := o["limit"].(M)
	return showKS(l), nil
}

func limitShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/limits/"+c.Args.Str("limit_id"), "limit", nil)
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

func regLimitCreate(c *app.Ctx) (any, error) {
	a := c.Args
	s, err := oscFind(c, fService, a.Str("service"), "")
	if err != nil {
		return nil, err
	}
	region, err := getRegion(c, "region")
	if err != nil {
		return nil, err
	}
	l := dropNil(M{"service_id": s["id"], "resource_name": a.Str("resource_name"), "default_limit": a.Raw("default_limit"), "description": a.Raw("description"), "region_id": region})
	o, err := c.Post(svc, "/registered_limits", M{"registered_limits": []any{l}})
	if err != nil {
		return nil, err
	}
	ls := app.ToMaps(o["registered_limits"])
	if len(ls) == 0 {
		return showKS(M{}), nil
	}
	return showKS(ls[0]), nil
}

func regLimitDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("registered_limit_id"), "Failed to delete registered limit with ID '%s': %s", "%d of %d registered limits failed to delete.", func(i string) error {
		return c.Delete(svc, "/registered_limits/"+i)
	})
}

func regLimitList(c *app.Ctx) (any, error) {
	a := c.Args
	q := url.Values{}
	if a.Truthy("service") {
		s, err := findServiceKS(c, a.Str("service"))
		if err != nil {
			return nil, err
		}
		q.Set("service_id", app.Str(s["id"]))
	}
	region, err := getRegion(c, "region")
	if err != nil {
		return nil, err
	}
	if region != nil {
		q.Set("region_id", app.Str(region))
	}
	if a.Truthy("resource_name") {
		q.Set("resource_name", a.Str("resource_name"))
	}
	data, err := c.List(svc, "/registered_limits", "registered_limits", q)
	if err != nil {
		return nil, err
	}
	return app.MakeList(data, []app.Col{{Header: "ID"}, {Header: "Service ID"}, {Header: "Resource Name"}, {Header: "Default Limit"}, {Header: "Description"}, {Header: "Region ID"}}), nil
}

func regLimitSet(c *app.Ctx) (any, error) {
	a := c.Args
	var service any
	if a.Truthy("service") {
		s, err := findServiceKS(c, a.Str("service"))
		if err != nil {
			return nil, err
		}
		service = s["id"]
	}
	var region any
	if a.Truthy("region") {
		if strings.Contains(a.Str("region"), "None") {
			c.Warn("Passing 'None' to indicate no region is deprecated.")
		} else {
			r, err := c.GetKey(svc, "/regions/"+a.Str("region"), "region", nil)
			if err != nil {
				return nil, app.Errorf("No resource with name or id of '%s' exists", a.Str("region"))
			}
			region = r["id"]
		}
	}
	body := dropNil(M{"service_id": service, "resource_name": a.Raw("resource_name"), "default_limit": a.Raw("default_limit"), "description": a.Raw("description"), "region_id": region})
	o, err := c.Patch(svc, "/registered_limits/"+a.Str("registered_limit_id"), M{"registered_limit": body})
	if err != nil {
		return nil, err
	}
	l, _ := o["registered_limit"].(M)
	return showKS(l), nil
}

func regLimitShow(c *app.Ctx) (any, error) {
	o, err := c.GetKey(svc, "/registered_limits/"+c.Args.Str("registered_limit_id"), "registered_limit", nil)
	if err != nil {
		return nil, err
	}
	return showKS(o), nil
}

// ---------------- service providers ----------------

func formatSP(o M) any {
	return app.ShowPairs("id", o["id"], "enabled", o["enabled"], "description", o["description"], "auth_url", o["auth_url"], "sp_url", o["sp_url"], "relay_state_prefix", o["relay_state_prefix"])
}

func spBody(c *app.Ctx) M {
	a := c.Args
	body := M{}
	if a.IsSet("is_enabled") {
		body["enabled"] = a.Bool("is_enabled")
	}
	if a.Truthy("description") {
		body["description"] = a.Str("description")
	}
	if a.Truthy("auth_url") {
		body["auth_url"] = a.Str("auth_url")
	}
	if a.Truthy("service_provider_url") {
		body["sp_url"] = a.Str("service_provider_url")
	}
	return body
}

func spCreate(c *app.Ctx) (any, error) {
	o, err := c.PutKey(svc, "/OS-FEDERATION/service_providers/"+c.Args.Str("service_provider_id"), "service_provider", M{"service_provider": spBody(c)})
	if err != nil {
		return nil, err
	}
	return formatSP(o), nil
}

func spDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("service_provider"), "Failed to delete service provider with name or ID '%s': %s", "%d of %d service providers failed to delete.", func(i string) error {
		return c.Delete(svc, "/OS-FEDERATION/service_providers/"+i)
	})
}

func spList(c *app.Ctx) (any, error) {
	data, err := c.List(svc, "/OS-FEDERATION/service_providers", "service_providers", nil)
	if err != nil {
		return nil, err
	}
	return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Enabled", Key: "enabled"}, {Header: "Description", Key: "description"}, {Header: "Auth URL", Key: "auth_url"}, {Header: "Service Provider URL", Key: "sp_url"}, {Header: "Relay State Prefix", Key: "relay_state_prefix"}}), nil
}

func spSet(c *app.Ctx) (any, error) {
	o, err := c.Patch(svc, "/OS-FEDERATION/service_providers/"+c.Args.Str("service_provider"), M{"service_provider": spBody(c)})
	if err != nil {
		return nil, err
	}
	sp, _ := o["service_provider"].(M)
	return formatSP(sp), nil
}

func spShow(c *app.Ctx) (any, error) {
	o, err := c.Find(fSP, c.Args.Str("service_provider"))
	if err != nil {
		return nil, err
	}
	return formatSP(o), nil
}

// ---------------- tokens ----------------

func tokenIssue(c *app.Ctx) (any, error) {
	s := c.S()
	tb := s.TokenBody
	data := map[string]any{}
	if s.Token != "" {
		data["id"] = s.Token
	}
	if e := app.Str(tb["expires_at"]); e != "" {
		if t, err := time.Parse(time.RFC3339Nano, e); err == nil {
			data["expires"] = t.Format("2006-01-02T15:04:05-0700")
		}
	}
	if p, ok := tb["project"].(M); ok {
		data["project_id"] = p["id"]
	}
	if u, ok := tb["user"].(M); ok {
		data["user_id"] = u["id"]
	}
	if d, ok := tb["domain"].(M); ok {
		data["domain_id"] = d["id"]
	}
	if _, ok := tb["system"]; ok {
		data["system"] = "all"
	}
	return app.ShowMap(data), nil
}

func tokenRevoke(c *app.Ctx) (any, error) {
	_, err := c.Request(svc, "DELETE", "/auth/tokens", nil, nil, map[string]string{"X-Subject-Token": c.Args.Str("token")})
	return nil, err
}

// ---------------- trusts ----------------

func formatTrust(o M) any {
	o["is_impersonation"] = o["impersonation"]
	n := []string{"expires_at", "id", "is_impersonation", "project_id", "redelegated_trust_id", "redelegation_count", "remaining_uses", "roles", "trustee_user_id", "trustor_user_id"}
	return cols(o, n, n)
}

func userOrForbidden(c *app.Ctx, user, domain string) (string, error) {
	did := ""
	if domain != "" {
		d, err := sdkFind(c, fDomain, domain, "")
		if err != nil {
			if isForbidden(err) {
				return user, nil
			}
			return "", err
		}
		did = app.Str(d["id"])
	}
	u, err := sdkFind(c, fUser, user, did)
	if err != nil {
		if isForbidden(err) {
			return user, nil
		}
		return "", err
	}
	return app.Str(u["id"]), nil
}

func trustCreate(c *app.Ctx) (any, error) {
	a := c.Args
	body := M{}
	var err error
	var tor, tee, proj string
	if tor, err = userOrForbidden(c, a.Str("trustor"), a.Str("trustor_domain")); err != nil {
		return nil, err
	}
	if tee, err = userOrForbidden(c, a.Str("trustee"), a.Str("trustee_domain")); err != nil {
		return nil, err
	}
	body["trustor_user_id"], body["trustee_user_id"] = tor, tee
	pdid := ""
	if a.Truthy("project_domain") {
		d, err := sdkFind(c, fDomain, a.Str("project_domain"), "")
		if err != nil && !isForbidden(err) {
			return nil, err
		}
		pdid = app.Str(d["id"])
	}
	if p, err := sdkFind(c, fProject, a.Str("project"), pdid); err == nil {
		proj = app.Str(p["id"])
	} else if isForbidden(err) {
		proj = a.Str("project")
	} else {
		return nil, err
	}
	body["project_id"] = proj
	roles := []any{}
	for _, r := range a.List("roles") {
		ro, err := sdkFind(c, fRole, r, "")
		id := r
		if err == nil {
			id = app.Str(ro["id"])
		} else if !isForbidden(err) {
			return nil, err
		}
		roles = append(roles, M{"id": id})
	}
	body["roles"] = roles
	if a.Truthy("expiration") {
		t, err := time.Parse("2006-01-02T15:04:05", a.Str("expiration"))
		if err != nil {
			return nil, app.Errorf("time data '%s' does not match format '%%Y-%%m-%%dT%%H:%%M:%%S'", a.Str("expiration"))
		}
		body["expires_at"] = t.Format("2006-01-02T15:04:05")
	}
	body["impersonation"] = a.Bool("is_impersonation")
	o, err := c.PostKey(svc, "/OS-TRUST/trusts", "trust", M{"trust": body})
	if err != nil {
		return nil, err
	}
	return formatTrust(o), nil
}

func trustDelete(c *app.Ctx) (any, error) {
	return nil, deleteLoop(c, c.Args.List("trust"), "Failed to delete trust with name or ID '%s': %s", "%d of %d trusts failed to delete.", func(i string) error {
		o, err := c.Find(fTrust, i)
		if err != nil {
			return err
		}
		return c.Delete(svc, "/OS-TRUST/trusts/"+app.Str(o["id"]))
	})
}

func trustList(c *app.Ctx) (any, error) {
	a := c.Args
	if a.Bool("authuser") && (a.Truthy("trustor") || a.Truthy("trustor_domain") || a.Truthy("trustee") || a.Truthy("trustee_domain")) {
		return nil, app.Errorf("--authuser cannot be used with --trustee or --trustor")
	}
	if a.Truthy("trustee_domain") && !a.Truthy("trustee") {
		return nil, app.Errorf("Using --trustee-domain mandates the use of --trustee")
	}
	if a.Truthy("trustor_domain") && !a.Truthy("trustor") {
		return nil, app.Errorf("Using --trustor-domain mandates the use of --trustor")
	}
	var data []M
	if a.Bool("authuser") {
		uid := c.S().UserID()
		d1, err := c.List(svc, "/OS-TRUST/trusts", "trusts", url.Values{"trustor_user_id": {uid}})
		if err != nil {
			return nil, err
		}
		d2, err := c.List(svc, "/OS-TRUST/trusts", "trusts", url.Values{"trustee_user_id": {uid}})
		if err != nil {
			return nil, err
		}
		seen := map[string]int{}
		for _, t := range append(d1, d2...) {
			id := app.Str(t["id"])
			if i, ok := seen[id]; ok {
				data[i] = t
				continue
			}
			seen[id] = len(data)
			data = append(data, t)
		}
	} else {
		q := url.Values{}
		if a.Truthy("trustor") {
			id, err := userOrForbidden(c, a.Str("trustor"), a.Str("trustor_domain"))
			if err != nil {
				return nil, err
			}
			q.Set("trustor_user_id", id)
		}
		if a.Truthy("trustee") {
			id, err := userOrForbidden(c, a.Str("trustee"), a.Str("trustee_domain"))
			if err != nil {
				return nil, err
			}
			q.Set("trustee_user_id", id)
		}
		var err error
		if data, err = c.List(svc, "/OS-TRUST/trusts", "trusts", q); err != nil {
			return nil, err
		}
	}
	return app.MakeListNone(data, []app.Col{{Header: "ID", Key: "id"}, {Header: "Expires At", Key: "expires_at"}, {Header: "Impersonation", Key: "impersonation"},
		{Header: "Project ID", Key: "project_id"}, {Header: "Trustee User ID", Key: "trustee_user_id"}, {Header: "Trustor User ID", Key: "trustor_user_id"}}), nil
}

func trustShow(c *app.Ctx) (any, error) {
	o, err := c.Find(fTrust, c.Args.Str("trust"))
	if err != nil {
		return nil, err
	}
	return formatTrust(o), nil
}

// ---------------- OAuth1 ----------------

func pctEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func nonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// oauthHeader builds an OAuth1 HMAC-SHA1 Authorization header.
func oauthHeader(method, u string, params map[string]string, consumerSecret, tokenSecret string) string {
	p := map[string]string{
		"oauth_nonce":            nonce(),
		"oauth_timestamp":        fmt.Sprint(time.Now().Unix()),
		"oauth_version":          "1.0",
		"oauth_signature_method": "HMAC-SHA1",
	}
	for k, v := range params {
		p[k] = v
	}
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var pairs []string
	for _, k := range keys {
		pairs = append(pairs, pctEncode(k)+"="+pctEncode(p[k]))
	}
	base := method + "&" + pctEncode(u) + "&" + pctEncode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(pctEncode(consumerSecret)+"&"+pctEncode(tokenSecret)))
	mac.Write([]byte(base))
	p["oauth_signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	keys = append(keys, "oauth_signature")
	sort.Strings(keys)
	var hs []string
	for _, k := range keys {
		hs = append(hs, fmt.Sprintf(`%s="%s"`, k, pctEncode(p[k])))
	}
	return "OAuth " + strings.Join(hs, ", ")
}

func tokenFromBody(body []byte) map[string]any {
	v, _ := url.ParseQuery(string(body))
	t := map[string]any{"key": v.Get("oauth_token"), "id": v.Get("oauth_token"), "secret": v.Get("oauth_token_secret")}
	if e := v.Get("oauth_expires_at"); e != "" {
		t["expires"] = e
	}
	return t
}

func requestTokenCreate(c *app.Ctx) (any, error) {
	a := c.Args
	did := ""
	if a.Truthy("domain") {
		d, err := findDomainOSC(c, a.Str("domain"))
		if err != nil {
			return nil, err
		}
		did = app.Str(d["id"])
	}
	p, err := oscFind(c, fProject, a.Str("project"), did)
	if err != nil {
		return nil, err
	}
	u := c.Endpoint(svc) + "/OS-OAUTH1/request_token"
	hdr := oauthHeader("POST", u, map[string]string{"oauth_consumer_key": a.Str("consumer_key"), "oauth_callback": "oob"}, a.Str("consumer_secret"), "")
	r, err := c.S().Do(cloud.Req{Method: "POST", URL: u, NoAuth: true, Headers: map[string]string{"Authorization": hdr, "Requested-Project-Id": app.Str(p["id"])}})
	if err != nil {
		return nil, err
	}
	return app.ShowMap(tokenFromBody(r.Body)), nil
}

func requestTokenAuthorize(c *app.Ctx) (any, error) {
	a := c.Args
	roles := []any{}
	for _, r := range a.List("role") {
		ro, err := oscFind(c, fRole, r, "")
		if err != nil {
			return nil, err
		}
		roles = append(roles, M{"id": ro["id"]})
	}
	o, err := c.PutKey(svc, "/OS-OAUTH1/authorize/"+a.Str("request_key"), "token", M{"roles": roles})
	if err != nil {
		return nil, err
	}
	return app.ShowMap(o), nil
}

func accessTokenCreate(c *app.Ctx) (any, error) {
	a := c.Args
	u := c.Endpoint(svc) + "/OS-OAUTH1/access_token"
	hdr := oauthHeader("POST", u, map[string]string{"oauth_consumer_key": a.Str("consumer_key"), "oauth_token": a.Str("request_key"), "oauth_verifier": a.Str("verifier")}, a.Str("consumer_secret"), a.Str("request_secret"))
	r, err := c.S().Do(cloud.Req{Method: "POST", URL: u, NoAuth: true, Headers: map[string]string{"Authorization": hdr}})
	if err != nil {
		return nil, err
	}
	return app.ShowMap(tokenFromBody(r.Body)), nil
}
