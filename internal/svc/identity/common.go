// Package identity implements the Identity v3 commands.
package identity

import (
	"net/url"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/cloud"
)

type M = app.M

const svc = "identity"

func finder(path, key, list, res string) app.Finder {
	return app.Finder{Svc: svc, Path: path, Key: key, ListKey: list, Resource: res, NameFilter: "name"}
}

var (
	fDomain     = finder("/domains", "domain", "domains", "Domain")
	fProject    = finder("/projects", "project", "projects", "Project")
	fUser       = finder("/users", "user", "users", "User")
	fGroup      = finder("/groups", "group", "groups", "Group")
	fRole       = finder("/roles", "role", "roles", "Role")
	fRegion     = finder("/regions", "region", "regions", "Region")
	fService    = finder("/services", "service", "services", "Service")
	fEndpoint   = finder("/endpoints", "endpoint", "endpoints", "Endpoint")
	fCredential = finder("/credentials", "credential", "credentials", "Credential")
	fPolicy     = finder("/policies", "policy", "policies", "Policy")
	fIdP        = finder("/OS-FEDERATION/identity_providers", "identity_provider", "identity_providers", "IdentityProvider")
	fMapping    = finder("/OS-FEDERATION/mappings", "mapping", "mappings", "Mapping")
	fSP         = finder("/OS-FEDERATION/service_providers", "service_provider", "service_providers", "ServiceProvider")
	fEPGroup    = finder("/OS-EP-FILTER/endpoint_groups", "endpoint_group", "endpoint_groups", "EndpointGroup")
	fTrust      = finder("/OS-TRUST/trusts", "trust", "trusts", "Trust")
	fConsumer   = finder("/OS-OAUTH1/consumers", "consumer", "consumers", "Consumer")
)

func withDomain(f app.Finder, domainID string) app.Finder {
	if domainID != "" {
		f.Query = url.Values{"domain_id": {domainID}}
	}
	return f
}

// sdkFind mimics identity_client.find_xxx(name_or_id, ignore_missing=False, domain_id=...)
func sdkFind(c *app.Ctx, f app.Finder, nameOrID, domainID string) (M, error) {
	return c.Find(withDomain(f, domainID), nameOrID)
}

func isForbidden(err error) bool {
	he, ok := err.(*cloud.HTTPError)
	return ok && he.Status == 403
}

// sdkID mimics common._find_sdk_id.
func sdkID(c *app.Ctx, f app.Finder, nameOrID, domainID string, validate bool) (string, error) {
	m, err := sdkFind(c, f, nameOrID, domainID)
	if err != nil {
		if isForbidden(err) {
			return nameOrID, nil
		}
		if _, ok := err.(*app.CommandError); ok && !validate {
			return nameOrID, nil
		}
		return "", err
	}
	return app.Str(m["id"]), nil
}

// oscFind mimics osc_lib utils.find_resource with keystoneclient managers.
func oscFind(c *app.Ctx, f app.Finder, nameOrID, domainID string) (M, error) {
	f.OSCStyle = true
	f.Resource = map[string]string{"Domain": "domain", "Project": "project", "User": "user", "Group": "group", "Role": "role"}[f.Resource] + ""
	if f.Resource == "" {
		f.Resource = "resource"
	}
	return c.Find(withDomain(f, domainID), nameOrID)
}

// identityResource mimics common._find_identity_resource (stub on 403).
func identityResource(c *app.Ctx, f app.Finder, nameOrID, domainID string) (M, error) {
	m, err := oscFind(c, f, nameOrID, domainID)
	if err != nil && isForbidden(err) {
		return M{"id": nameOrID, "name": nameOrID}, nil
	}
	return m, err
}

// findDomainOSC is common.find_domain.
func findDomainOSC(c *app.Ctx, nameOrID string) (M, error) {
	return identityResource(c, fDomain, nameOrID, "")
}

func domainIDOSC(c *app.Ctx, nameOrID string) (string, error) {
	if nameOrID == "" {
		return "", nil
	}
	d, err := findDomainOSC(c, nameOrID)
	if err != nil {
		return "", err
	}
	return app.Str(d["id"]), nil
}

// findProjectOSC is common.find_project(client, name, domain).
func findProjectOSC(c *app.Ctx, nameOrID, domain string) (M, error) {
	did, err := domainIDOSC(c, domain)
	if err != nil {
		return nil, err
	}
	return identityResource(c, fProject, nameOrID, did)
}

func findUserOSC(c *app.Ctx, nameOrID, domain string) (M, error) {
	did, err := domainIDOSC(c, domain)
	if err != nil {
		return nil, err
	}
	return identityResource(c, fUser, nameOrID, did)
}

func findGroupOSC(c *app.Ctx, nameOrID, domain string) (M, error) {
	did, err := domainIDOSC(c, domain)
	if err != nil {
		return nil, err
	}
	return identityResource(c, fGroup, nameOrID, did)
}

// domainIDSDK is common.find_domain_id_sdk
func domainIDSDK(c *app.Ctx, nameOrID string, validate bool) (string, error) {
	return sdkID(c, fDomain, nameOrID, "", validate)
}

func userIDSDK(c *app.Ctx, nameOrID, domain string, validate bool) (string, error) {
	did := ""
	if domain != "" {
		var err error
		if did, err = domainIDSDK(c, domain, validate); err != nil {
			return "", err
		}
	}
	return sdkID(c, fUser, nameOrID, did, validate)
}

func groupIDSDK(c *app.Ctx, nameOrID, domain string, validate bool) (string, error) {
	did := ""
	if domain != "" {
		var err error
		if did, err = domainIDSDK(c, domain, validate); err != nil {
			return "", err
		}
	}
	return sdkID(c, fGroup, nameOrID, did, validate)
}

func projectIDSDK(c *app.Ctx, nameOrID, domain string, validate bool) (string, error) {
	did := ""
	if domain != "" {
		var err error
		if did, err = domainIDSDK(c, domain, validate); err != nil {
			return "", err
		}
	}
	return sdkID(c, fProject, nameOrID, did, validate)
}

// tokenResource mimics common._get_token_resource.
func tokenResource(c *app.Ctx, resource, name, domain string) string {
	s := c.S()
	r, err := s.Do(cloud.Req{Method: "GET", URL: c.Endpoint(svc) + "/auth/tokens", Headers: map[string]string{"X-Subject-Token": s.Token}})
	if err != nil {
		return name
	}
	body, err := r.JSON()
	if err != nil {
		return name
	}
	tb, _ := body["token"].(M)
	if tb == nil {
		return name
	}
	obj, ok := tb[resource].(M)
	if resource == "domain" {
		p, _ := tb["project"].(M)
		obj, ok = p["domain"].(M)
	}
	if !ok {
		return name
	}
	if domain != "" {
		d, _ := obj["domain"].(M)
		if app.Str(d["id"]) != domain && app.Str(d["name"]) != domain {
			return name
		}
	}
	if app.Str(obj["name"]) == name {
		return app.Str(obj["id"])
	}
	return name
}

// showKS renders a keystoneclient resource: sorted keys without links.
func showKS(o M) any {
	return app.MakeShow(o, app.Show{Hide: []string{"links"}})
}

// cols renders fixed columns (SDK get_item_properties).
func cols(o M, names []string, keys []string) any {
	kv := []any{}
	for i, n := range names {
		kv = append(kv, n, o[keys[i]])
	}
	return app.ShowPairs(kv...)
}

func tagArgs(c *app.Ctx, q url.Values) {
	for dest, key := range map[string]string{"tags": "tags", "tags_any": "tags-any", "not_tags": "not-tags", "not_tags_any": "not-tags-any"} {
		if l := c.Args.List(dest); len(l) > 0 {
			q.Set(key, join(l, ","))
		}
	}
}

func join(l []string, sep string) string {
	out := ""
	for i, s := range l {
		if i > 0 {
			out += sep
		}
		out += s
	}
	return out
}

func multi(c *app.Ctx, items []string, what string, fn func(string) error) error {
	return c.MultiDelete(items, what, fn)
}

func isConflict(err error) bool {
	he, ok := err.(*cloud.HTTPError)
	return ok && he.Status == 409
}

// dropNil mimics keystoneclient's _filter_kwargs (None values are not sent).
func dropNil(m M) M {
	for k, v := range m {
		if v == nil {
			delete(m, k)
		}
	}
	return m
}
