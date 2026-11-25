package cloud

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// service name -> catalog types (service-types-authority aliases)
var serviceTypes = map[string][]string{
	"compute":   {"compute"},
	"identity":  {"identity"},
	"image":     {"image"},
	"network":   {"network"},
	"volume":    {"block-storage", "volumev3", "volume", "block-store", "volumev2"},
	"object":    {"object-store"},
	"placement": {"placement"},
}

// Max microversions this client knows about (like openstacksdk caps).
var maxMicroversion = map[string]string{
	"compute": "2.100",
	"volume":  "3.71",
}

func (s *Session) catalogURL(svc string) (string, error) {
	types := serviceTypes[svc]
	iface := strings.TrimSuffix(strings.ToLower(s.Cfg.Interface), "url")
	region := s.Cfg.RegionName
	for _, t := range types {
		for _, e := range s.Catalog {
			em, _ := e.(map[string]any)
			if em["type"] != t {
				continue
			}
			for _, ep := range asSlice(em["endpoints"]) {
				epm, _ := ep.(map[string]any)
				if fmt.Sprint(epm["interface"]) != iface {
					continue
				}
				if region != "" && fmt.Sprint(epm["region_id"]) != region && fmt.Sprint(epm["region"]) != region {
					continue
				}
				return fmt.Sprint(epm["url"]), nil
			}
		}
	}
	return "", fmt.Errorf("%s endpoint for %s service%s not found", iface, types[0], regionMsg(region))
}

func regionMsg(r string) string {
	if r == "" {
		return ""
	}
	return " in " + r + " region"
}

var (
	reV3       = regexp.MustCompile(`/v3(/.*)?$`)
	reV2       = regexp.MustCompile(`/v2(\.0)?(/[^/]*)?$`)
	reCompute  = regexp.MustCompile(`/v2(\.1)?(/[^/]+)?/?$`)
	reNetwork  = regexp.MustCompile(`/v2\.0/?$`)
	reImage    = regexp.MustCompile(`/v2(\.\d+)?/?$`)
	reIdentity = regexp.MustCompile(`/v3/?$`)
)

// Endpoint returns the versioned base URL for a service.
func (s *Session) Endpoint(svc string) (string, error) {
	if u, ok := s.endpoints[svc]; ok {
		return u, nil
	}
	var u string
	if o := s.Cfg.Endpoints[svc]; o != "" {
		u = o
	} else if svc == "volume" && s.Cfg.Endpoints["block_storage"] != "" {
		u = s.Cfg.Endpoints["block_storage"]
	} else if svc == "object" && s.Cfg.Endpoints["object_store"] != "" {
		u = s.Cfg.Endpoints["object_store"]
	} else if (s.Cfg.AuthType == "admin_token" || s.Cfg.AuthType == "token_endpoint" || s.Cfg.AuthType == "none" || s.Cfg.AuthType == "noauth" || s.Cfg.AuthType == "http_basic") && s.Cfg.Auth["endpoint"] != "" {
		u = s.Cfg.Auth["endpoint"]
	} else {
		var err error
		u, err = s.catalogURL(svc)
		if err != nil {
			if svc == "identity" && s.authURL != "" {
				u = s.authURL
			} else {
				return "", err
			}
		}
	}
	u = strings.TrimRight(u, "/")
	switch svc {
	case "identity":
		if !reIdentity.MatchString(u) {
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
	case "volume":
		if !reV3.MatchString(u) {
			if m := regexp.MustCompile(`/v[12](/.*)?$`); m.MatchString(u) {
				u = m.ReplaceAllString(u, "/v3$1")
			} else {
				u += "/v3"
			}
		}
	}
	s.endpoints[svc] = u
	return u, nil
}

// ParseVersion parses "2.53" -> (2, 53).
func ParseVersion(v string) (int, int) {
	v = strings.TrimPrefix(strings.ToLower(v), "v")
	maj, min, _ := strings.Cut(v, ".")
	a, _ := strconv.Atoi(maj)
	b, _ := strconv.Atoi(min)
	return a, b
}

// VersionGE reports whether a >= b for microversion strings.
func VersionGE(a, b string) bool {
	if a == "latest" {
		return true
	}
	a1, a2 := ParseVersion(a)
	b1, b2 := ParseVersion(b)
	return a1 > b1 || (a1 == b1 && a2 >= b2)
}

// ServerMaxVersion discovers the maximum microversion supported by the
// service endpoint.
func (s *Session) ServerMaxVersion(svc string) string {
	key := "server:" + svc
	if v, ok := s.microversions[key]; ok {
		return v
	}
	ep, err := s.Endpoint(svc)
	if err != nil {
		return ""
	}
	root := ep
	if svc == "volume" {
		// strip project id after /v3
		if i := strings.Index(root, "/v3"); i >= 0 {
			root = root[:i+3]
		}
	}
	v := ""
	if r, err := s.Do(Req{Method: "GET", URL: root + "/", OK: []int{200, 300}}); err == nil {
		m, _ := r.JSON()
		if vv, ok := m["version"].(map[string]any); ok {
			v = fmt.Sprint(vv["version"])
		} else {
			for _, x := range asSlice(m["versions"]) {
				xm, _ := x.(map[string]any)
				id := fmt.Sprint(xm["id"])
				if (svc == "volume" && strings.HasPrefix(id, "v3")) || (svc == "compute" && id == "v2.1") {
					v = fmt.Sprint(xm["version"])
				}
			}
		}
	}
	if v == "<nil>" {
		v = ""
	}
	s.microversions[key] = v
	return v
}

// Microversion returns the microversion to use for a service.
// legacy=true mimics python-*client defaults (no negotiation).
func (s *Session) Microversion(svc string, legacy bool) string {
	if v := s.Cfg.APIVersions[svc]; v != "" && strings.Contains(v, ".") {
		if v == "latest" || strings.HasSuffix(v, ".latest") {
			return s.negotiate(svc)
		}
		return v
	}
	if legacy {
		switch svc {
		case "compute":
			return "2.1"
		case "volume":
			return "3.0"
		}
	}
	return s.negotiate(svc)
}

func (s *Session) negotiate(svc string) string {
	key := "neg:" + svc
	if v, ok := s.microversions[key]; ok {
		return v
	}
	srv := s.ServerMaxVersion(svc)
	v := maxMicroversion[svc]
	if srv != "" && !VersionGE(srv, v) {
		v = srv
	}
	if srv == "" {
		switch svc {
		case "compute":
			v = "2.1"
		case "volume":
			v = "3.0"
		}
	}
	s.microversions[key] = v
	return v
}

// MicroversionHeaders returns the headers for a microversion.
func MicroversionHeaders(svc, v string) map[string]string {
	switch svc {
	case "compute":
		return map[string]string{"OpenStack-API-Version": "compute " + v, "X-OpenStack-Nova-API-Version": v}
	case "volume":
		return map[string]string{"OpenStack-API-Version": "volume " + v}
	}
	return nil
}

// JoinURL joins base and path; path may already be absolute.
func JoinURL(base, path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if path == "" {
		return base
	}
	if !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "?") {
		path = "/" + path
	}
	return strings.TrimRight(base, "/") + path
}

// Q builds url.Values from pairs, skipping empty values.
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
			if t {
				v.Set(k, "True")
			} else {
				v.Set(k, "False")
			}
		default:
			v.Set(k, fmt.Sprint(t))
		}
	}
	return v
}
