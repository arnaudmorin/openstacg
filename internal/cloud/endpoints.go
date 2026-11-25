package cloud

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Catalog types accepted for each service (service-types-authority aliases).
var serviceTypes = map[string][]string{
	"compute":   {"compute"},
	"identity":  {"identity"},
	"image":     {"image"},
	"network":   {"network"},
	"volume":    {"block-storage", "volumev3", "volume", "block-store"},
	"placement": {"placement"},
	"workflow":  {"workflowv2", "workflow"},
}

// Highest microversion the client is written for; negotiated down to the server max.
var clientMaxMV = map[string]string{
	"compute": "2.100",
	"volume":  "3.71",
}

func typesOf(svc string) []string {
	if t := serviceTypes[svc]; t != nil {
		return t
	}
	return []string{svc}
}

func (s *Session) catalogURL(svc string) (string, error) {
	types := typesOf(svc)
	region := s.Cfg.RegionName
	for _, t := range types {
		for _, e := range s.catalog {
			em, _ := e.(map[string]any)
			if em["type"] != t {
				continue
			}
			eps, _ := em["endpoints"].([]any)
			for _, ep := range eps {
				epm, _ := ep.(map[string]any)
				if str(epm["interface"]) != s.Cfg.Interface {
					continue
				}
				if region != "" && str(epm["region_id"]) != region && str(epm["region"]) != region {
					continue
				}
				return str(epm["url"]), nil
			}
		}
	}
	where := ""
	if region != "" {
		where = " in region " + region
	}
	return "", fmt.Errorf("no %s endpoint for service %s%s", s.Cfg.Interface, types[0], where)
}

// Regions returns the regions in the catalog exposing svc.
func (s *Session) Regions(svc string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range s.catalog {
		em, _ := e.(map[string]any)
		ok := false
		for _, t := range typesOf(svc) {
			ok = ok || em["type"] == t
		}
		if !ok {
			continue
		}
		eps, _ := em["endpoints"].([]any)
		for _, ep := range eps {
			epm, _ := ep.(map[string]any)
			r := str(epm["region_id"])
			if r == "" {
				r = str(epm["region"])
			}
			if str(epm["interface"]) == s.Cfg.Interface && !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	return out
}

var (
	reCompute  = regexp.MustCompile(`/v2(\.1)?(/[^/]+)?$`)
	reNetwork  = regexp.MustCompile(`/v2\.0$`)
	reImage    = regexp.MustCompile(`/v2(\.\d+)?$`)
	reVolumeV3 = regexp.MustCompile(`/v3(/[^/]+)?$`)
	reVolumeV2 = regexp.MustCompile(`/v[12](/[^/]+)?$`)
)

// Endpoint returns the versioned base URL of a service.
func (s *Session) Endpoint(svc string) (string, error) {
	if u, ok := s.endpoints[svc]; ok {
		return u, nil
	}
	u := s.Cfg.Endpoints[svc]
	if u == "" && svc == "volume" {
		u = s.Cfg.Endpoints["block_storage"]
	}
	if u == "" && (s.Cfg.AuthType == "admin_token" || s.Cfg.AuthType == "none" || s.Cfg.AuthType == "noauth") {
		u = s.Cfg.Auth["endpoint"]
	}
	if u == "" {
		var err error
		if u, err = s.catalogURL(svc); err != nil {
			if svc != "identity" || s.authURL == "" {
				return "", err
			}
			u = s.authURL
		}
	}
	u = strings.TrimRight(u, "/")
	switch svc {
	case "identity":
		if !strings.HasSuffix(u, "/v3") {
			u = strings.TrimSuffix(u, "/v2.0") + "/v3"
		}
	case "compute":
		if !reCompute.MatchString(u) {
			u += "/v2.1"
		}
	case "network":
		if !reNetwork.MatchString(u) {
			u += "/v2.0"
		}
	case "image":
		if !reImage.MatchString(u) {
			u += "/v2"
		}
	case "workflow":
		if !strings.HasSuffix(u, "/v2") {
			u += "/v2"
		}
	case "volume":
		if !reVolumeV3.MatchString(u) {
			if reVolumeV2.MatchString(u) {
				u = reVolumeV2.ReplaceAllString(u, "/v3$1")
			} else {
				u += "/v3"
			}
		}
	}
	s.endpoints[svc] = u
	return u, nil
}

func ParseVersion(v string) (int, int) {
	maj, min, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(v), "v"), ".")
	a, _ := strconv.Atoi(maj)
	b, _ := strconv.Atoi(min)
	return a, b
}

// VersionGE reports whether microversion a >= b.
func VersionGE(a, b string) bool {
	a1, a2 := ParseVersion(a)
	b1, b2 := ParseVersion(b)
	return a1 > b1 || (a1 == b1 && a2 >= b2)
}

// ServerMaxVersion returns the max microversion of a service, from the
// token cache when possible, else by version discovery.
func (s *Session) ServerMaxVersion(svc string) string {
	ep, err := s.Endpoint(svc)
	if err != nil {
		return ""
	}
	key := svc + " " + ep
	if v, ok := s.versions[key]; ok {
		return v
	}
	root := ep
	if svc == "volume" {
		if i := strings.Index(root, "/v3"); i >= 0 {
			root = root[:i+3]
		}
	}
	v := ""
	if r, err := s.Do(Req{Method: "GET", URL: root + "/", OK: []int{200, 300}}); err == nil {
		m, _ := r.JSON()
		if vv, ok := m["version"].(map[string]any); ok {
			v = str(vv["version"])
		} else {
			vs, _ := m["versions"].([]any)
			for _, x := range vs {
				xm, _ := x.(map[string]any)
				id := str(xm["id"])
				if (svc == "volume" && strings.HasPrefix(id, "v3")) || (svc == "compute" && id == "v2.1") {
					v = str(xm["version"])
				}
			}
		}
	}
	s.versions[key] = v
	s.saveCache()
	return v
}

// Microversion returns the microversion sent to a service: the configured
// one, else min(client max, server max).
func (s *Session) Microversion(svc string) string {
	max, ok := clientMaxMV[svc]
	if !ok {
		return ""
	}
	if v := s.Cfg.APIVersions[svc]; strings.Contains(v, ".") && !strings.HasSuffix(v, "latest") {
		return v
	}
	srv := s.ServerMaxVersion(svc)
	if srv == "" {
		return map[string]string{"compute": "2.1", "volume": "3.0"}[svc]
	}
	if VersionGE(srv, max) {
		return max
	}
	return srv
}

func MicroversionHeaders(svc, v string) map[string]string {
	if v == "" {
		return nil
	}
	h := map[string]string{"OpenStack-API-Version": svc + " " + v}
	if svc == "compute" {
		h["X-OpenStack-Nova-API-Version"] = v
	}
	return h
}

// JoinURL joins base and path; an absolute path wins.
func JoinURL(base, path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if path != "" && !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "?") {
		path = "/" + path
	}
	return strings.TrimRight(base, "/") + path
}

// Q builds url.Values from pairs, skipping empty strings and nils.
func Q(kv ...any) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		k := fmt.Sprint(kv[i])
		switch t := kv[i+1].(type) {
		case nil:
		case string:
			if t != "" {
				v.Set(k, t)
			}
		case []string:
			for _, x := range t {
				v.Add(k, x)
			}
		case bool:
			v.Set(k, strconv.FormatBool(t))
		default:
			v.Set(k, fmt.Sprint(t))
		}
	}
	return v
}
