package app

import (
	"regexp"
	"strings"
	"sync"

	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/spec"
)

type mvRes struct {
	re    *regexp.Regexp
	plen  int
	maxMV string
}

var (
	mvOnce sync.Once
	mvIdx  map[string][]mvRes
)

func buildMVIndex() {
	mvIdx = map[string][]mvRes{}
	ph := regexp.MustCompile(`%\([^)]*\)s`)
	for name, r := range spec.SDKAll() {
		svc, _, _ := strings.Cut(name, ".")
		bp, _, _ := strings.Cut(r.BasePath, "?")
		if bp == "" {
			continue
		}
		mv, _ := r.MaxMV.(string)
		pat := "^" + ph.ReplaceAllString(regexp.QuoteMeta(bp), "[^/]+")
		pat = strings.ReplaceAll(pat, `%\(`, "%(")
		re, err := regexp.Compile(ph.ReplaceAllString(pat, "[^/]+") + `(/[^/]+)?$`)
		if err != nil {
			continue
		}
		mvIdx[svc] = append(mvIdx[svc], mvRes{re: re, plen: len(bp), maxMV: mv})
	}
}

// resourceMaxMV returns the _max_microversion of the SDK resource handling path.
func resourceMaxMV(svc, path string) (string, bool) {
	mvOnce.Do(buildMVIndex)
	path, _, _ = strings.Cut(path, "?")
	best := -1
	mv := ""
	for _, r := range mvIdx[svc] {
		if r.re.MatchString(path) && r.plen > best {
			best, mv = r.plen, r.maxMV
		}
	}
	return mv, best >= 0
}

// requestMV computes the microversion header like openstacksdk.
func (c *Ctx) requestMV(svc, path string) string {
	if v, ok := c.mvOver[svc]; ok {
		return v
	}
	s := c.S()
	if v := s.Cfg.APIVersions[svc]; strings.Contains(v, ".") && v != "latest" {
		return v
	}
	if c.legacy[svc] {
		return s.Microversion(svc, true)
	}
	max, found := resourceMaxMV(svc, path)
	if !found {
		return s.Microversion(svc, false)
	}
	if max == "" {
		return ""
	}
	srv := s.ServerMaxVersion(svc)
	if srv != "" && !cloud.VersionGE(srv, max) {
		return srv
	}
	if srv == "" {
		return ""
	}
	return max
}

// serverMV is used for supports_microversion checks.
func (c *Ctx) serverMV(svc string) string {
	s := c.S()
	if v, ok := c.mvOver[svc]; ok {
		return v
	}
	if v := s.Cfg.APIVersions[svc]; strings.Contains(v, ".") && v != "latest" {
		return v
	}
	if c.legacy[svc] {
		return s.Microversion(svc, true)
	}
	if v := s.ServerMaxVersion(svc); v != "" {
		return v
	}
	return s.Microversion(svc, false)
}
