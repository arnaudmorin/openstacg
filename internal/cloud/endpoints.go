package cloud

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Catalog types accepted for each service (service-types-authority aliases).
var serviceTypes = map[string][]string{
	"compute":            {"compute"},
	"identity":           {"identity"},
	"image":              {"image"},
	"network":            {"network"},
	"volume":             {"block-storage", "volumev3", "volume", "block-store"},
	"placement":          {"placement"},
	"workflow":           {"workflowv2", "workflow"},
	"load-balancer":      {"load-balancer"},
	"key-manager":        {"key-manager"},
	"baremetal":          {"baremetal"},
	"shared-file-system": {"shared-file-system", "sharev2", "share"},
	"dns":                {"dns"},
	"object-store":       {"object-store"},
	"s3":                 {"s3", "object-store-s3-standard", "object-store-s3", "object-store-s3-tape"}, // object-store-s3*: OVHcloud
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
	var others []string
	var parent, parentURL string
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
					id := str(epm["region_id"])
					others = append(others, id)
					if id != "" && strings.HasPrefix(region, id) && len(id) > len(parent) {
						parent, parentURL = id, str(epm["url"])
					}
					continue
				}
				return str(epm["url"]), nil
			}
		}
	}
	// OVHcloud has one object storage region (SBG) for several compute ones (SBG5, SBG7).
	if parent != "" && (svc == "object-store" || svc == "s3") {
		return parentURL, nil
	}
	where := ""
	if region != "" {
		where = " in region " + region
	}
	if len(others) > 0 {
		slices.Sort(others)
		where += " (available in " + strings.Join(slices.Compact(others), ", ") + ")"
	}
	return "", fmt.Errorf("no %s endpoint for service %s%s", s.Cfg.Interface, types[0], where)
}

// Regions returns the regions in the catalog exposing svc.
func (s *Session) Regions(svc string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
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
	reShare    = regexp.MustCompile(`/v2(/[^/]+)?$`)
)

// Endpoint returns the versioned base URL of a service.
func (s *Session) Endpoint(svc string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
		u = v3URL(u)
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
	case "workflow", "load-balancer", "dns":
		if !strings.HasSuffix(u, "/v2") {
			u += "/v2"
		}
	case "key-manager", "baremetal":
		if !strings.HasSuffix(u, "/v1") {
			u += "/v1"
		}
	case "shared-file-system":
		if !reShare.MatchString(u) {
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

// MicroversionHeaders asks the microversioned services for their latest microversion.
func MicroversionHeaders(svc string) map[string]string {
	switch svc {
	case "compute":
		return map[string]string{"OpenStack-API-Version": "compute latest", "X-OpenStack-Nova-API-Version": "latest"}
	case "volume":
		return map[string]string{"OpenStack-API-Version": "volume latest"}
	case "placement":
		return map[string]string{"OpenStack-API-Version": "placement latest"}
	case "key-manager":
		return map[string]string{"OpenStack-API-Version": "key-manager latest"}
	case "baremetal":
		return map[string]string{"OpenStack-API-Version": "baremetal latest", "X-OpenStack-Ironic-API-Version": "latest"}
	}
	return nil
}

// VersionHeaders returns the microversion headers of svc. Manila takes no
// "latest": its maximum is read once and kept with the cached token.
func (s *Session) VersionHeaders(svc string) (map[string]string, error) {
	if svc != "shared-file-system" {
		return MicroversionHeaders(svc), nil
	}
	v, err := s.maxVersion(svc)
	if err != nil {
		return nil, err
	}
	return map[string]string{"X-OpenStack-Manila-API-Version": v, "X-OpenStack-Manila-API-Experimental": "True"}, nil
}

func (s *Session) maxVersion(svc string) (string, error) {
	s.mu.RLock()
	v := s.versions[svc]
	s.mu.RUnlock()
	if v != "" {
		return v, nil
	}
	ep, err := s.Endpoint(svc)
	if err != nil {
		return "", err
	}
	r, err := s.Do(Req{Method: "GET", URL: reShare.ReplaceAllString(ep, "/v2/")})
	if err != nil {
		return "", fmt.Errorf("%s version discovery: %w", svc, err)
	}
	var doc struct {
		Version  map[string]any   `json:"version"`
		Versions []map[string]any `json:"versions"`
	}
	if err := json.Unmarshal(r.Body, &doc); err != nil {
		return "", fmt.Errorf("%s version discovery: %w", svc, err)
	}
	v = str(doc.Version["version"])
	for _, d := range doc.Versions {
		if strings.HasPrefix(str(d["id"]), "v2") {
			v = str(d["version"])
		}
	}
	if v == "" {
		return "", fmt.Errorf("%s version discovery: no maximum version in %s", svc, r.Body)
	}
	s.mu.Lock()
	if s.versions == nil {
		s.versions = map[string]string{}
	}
	s.versions[svc] = v
	s.mu.Unlock()
	s.saveCache()
	return v, nil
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
