package cloud

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var PromptPassword = func(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("no terminal available")
	}
	defer tty.Close()
	fmt.Fprint(tty, prompt)
	restore := disableEcho(tty)
	line, err := bufio.NewReader(tty).ReadString('\n')
	restore()
	fmt.Fprintln(tty)
	return strings.TrimRight(line, "\r\n"), err
}

func (s *Session) Authenticate() error { return s.authenticate(s.Cache) }

func (s *Session) authenticate(useCache bool) error {
	a := s.Cfg.Auth
	switch s.Cfg.AuthType {
	case "none", "noauth":
		return nil
	case "admin_token", "token_endpoint":
		s.token = a["token"]
		return nil
	}
	if useCache && s.loadCache() {
		return nil
	}
	if a["auth_url"] == "" {
		return fmt.Errorf("missing auth URL (set OS_AUTH_URL, --os-auth-url or use --os-cloud)")
	}
	base, err := s.identityBase(a["auth_url"])
	if err != nil {
		return err
	}
	s.authURL = base
	var identity map[string]any
	switch s.Cfg.AuthType {
	case "password", "v3password":
		if a["password"] == "" {
			pw, err := PromptPassword("Password: ")
			if err != nil || pw == "" {
				return fmt.Errorf("missing password")
			}
			a["password"] = pw
		}
		u := s.userIdentity()
		u["password"] = a["password"]
		identity = map[string]any{"methods": []string{"password"}, "password": map[string]any{"user": u}}
	case "token", "v3token":
		identity = map[string]any{"methods": []string{"token"}, "token": map[string]any{"id": a["token"]}}
	case "v3applicationcredential":
		ac := map[string]any{"secret": a["application_credential_secret"]}
		if a["application_credential_id"] != "" {
			ac["id"] = a["application_credential_id"]
		} else {
			ac["name"] = a["application_credential_name"]
			ac["user"] = s.userIdentity()
		}
		identity = map[string]any{"methods": []string{"application_credential"}, "application_credential": ac}
	case "v3totp":
		u := s.userIdentity()
		u["passcode"] = a["passcode"]
		identity = map[string]any{"methods": []string{"totp"}, "totp": map[string]any{"user": u}}
	default:
		return fmt.Errorf("auth type %q is not supported", s.Cfg.AuthType)
	}
	auth := map[string]any{"identity": identity}
	if sc := s.scope(); sc != nil && s.Cfg.AuthType != "v3applicationcredential" {
		auth["scope"] = sc
	}
	r, err := s.do(Req{Method: "POST", URL: base + "/auth/tokens", Body: map[string]any{"auth": auth}, NoAuth: true})
	if err != nil {
		if he, ok := err.(*HTTPError); ok && he.Status == 401 {
			he.Message = "authentication failed: " + he.Message
		}
		return err
	}
	m, err := r.JSON()
	if err != nil {
		return err
	}
	s.setToken(r.Header.Get("X-Subject-Token"), m["token"])
	s.cached = false
	s.saveCache()
	return nil
}

func (s *Session) setToken(tok string, body any) {
	s.token = tok
	s.tok, _ = body.(map[string]any)
	s.catalog, _ = s.tok["catalog"].([]any)
	s.expires, _ = time.Parse(time.RFC3339, str(s.tok["expires_at"]))
}

func (s *Session) identityBase(authURL string) (string, error) {
	u := strings.TrimRight(authURL, "/")
	if strings.HasSuffix(u, "/v3") {
		return u, nil
	}
	if b, ok := strings.CutSuffix(u, "/v2.0"); ok {
		return b + "/v3", nil
	}
	r, err := s.do(Req{Method: "GET", URL: u + "/", NoAuth: true, OK: []int{200, 300}})
	if err == nil {
		m, _ := r.JSON()
		var vals []any
		switch vs := m["versions"].(type) {
		case map[string]any:
			vals, _ = vs["values"].([]any)
		case []any:
			vals = vs
		}
		for _, v := range vals {
			vm, _ := v.(map[string]any)
			if !strings.HasPrefix(str(vm["id"]), "v3") {
				continue
			}
			links, _ := vm["links"].([]any)
			for _, l := range links {
				lm, _ := l.(map[string]any)
				if lm["rel"] == "self" {
					return strings.TrimRight(str(lm["href"]), "/"), nil
				}
			}
		}
	}
	return u + "/v3", nil
}

func (s *Session) scope() map[string]any {
	a := s.Cfg.Auth
	switch {
	case a["system_scope"] != "":
		return map[string]any{"system": map[string]any{a["system_scope"]: true}}
	case a["trust_id"] != "":
		return map[string]any{"OS-TRUST:trust": map[string]any{"id": a["trust_id"]}}
	case a["project_id"] != "":
		return map[string]any{"project": map[string]any{"id": a["project_id"]}}
	case a["project_name"] != "":
		p := map[string]any{"name": a["project_name"]}
		if a["project_domain_id"] != "" {
			p["domain"] = map[string]any{"id": a["project_domain_id"]}
		} else if a["project_domain_name"] != "" {
			p["domain"] = map[string]any{"name": a["project_domain_name"]}
		}
		return map[string]any{"project": p}
	case a["domain_id"] != "":
		return map[string]any{"domain": map[string]any{"id": a["domain_id"]}}
	case a["domain_name"] != "":
		return map[string]any{"domain": map[string]any{"name": a["domain_name"]}}
	}
	return nil
}

func (s *Session) userIdentity() map[string]any {
	a := s.Cfg.Auth
	if a["user_id"] != "" {
		return map[string]any{"id": a["user_id"]}
	}
	u := map[string]any{"name": a["username"]}
	if a["user_domain_id"] != "" {
		u["domain"] = map[string]any{"id": a["user_domain_id"]}
	} else if a["user_domain_name"] != "" {
		u["domain"] = map[string]any{"name": a["user_domain_name"]}
	}
	return u
}

func (s *Session) Token() string               { return s.token }
func (s *Session) TokenBody() map[string]any   { return s.tok }
func (s *Session) TokenExpires() time.Time     { return s.expires }
func (s *Session) Catalog() []any              { return s.catalog }
func (s *Session) AuthURL() string             { return s.authURL }
func (s *Session) FromCache() bool             { return s.cached }
func (s *Session) tokField(k, f string) string { return str(dig(s.tok, k, f)) }

func (s *Session) ProjectID() string {
	if v := s.tokField("project", "id"); v != "" {
		return v
	}
	return s.Cfg.Auth["project_id"]
}
func (s *Session) ProjectName() string { return s.tokField("project", "name") }
func (s *Session) UserID() string {
	if v := s.tokField("user", "id"); v != "" {
		return v
	}
	return s.Cfg.Auth["user_id"]
}
func (s *Session) UserName() string { return s.tokField("user", "name") }

// ProjectDomain returns the id and name of the scoped project's domain.
func (s *Session) ProjectDomain() (string, string) {
	return str(dig(s.tok, "project", "domain", "id")), str(dig(s.tok, "project", "domain", "name"))
}

func (s *Session) UserDomain() (string, string) {
	return str(dig(s.tok, "user", "domain", "id")), str(dig(s.tok, "user", "domain", "name"))
}

func dig(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

type cacheEntry struct {
	Token    string            `json:"token"`
	AuthURL  string            `json:"auth_url"`
	Body     map[string]any    `json:"body"`
	Versions map[string]string `json:"versions,omitempty"`
}

func cacheDir() string {
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "openstacg")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "openstacg")
}

func (s *Session) cacheFile() string {
	keys := make([]string, 0, len(s.Cfg.Auth))
	for k := range s.Cfg.Auth {
		if k != "passcode" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00", s.Cfg.AuthType)
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s\x00", k, s.Cfg.Auth[k])
	}
	return filepath.Join(cacheDir(), hex.EncodeToString(h.Sum(nil))[:32]+".json")
}

func (s *Session) loadCache() bool {
	data, err := os.ReadFile(s.cacheFile())
	if err != nil {
		return false
	}
	var e cacheEntry
	if json.Unmarshal(data, &e) != nil || e.Token == "" {
		return false
	}
	s.setToken(e.Token, e.Body)
	if time.Until(s.expires) < 2*time.Minute {
		s.token, s.tok, s.catalog = "", nil, nil
		return false
	}
	s.authURL = e.AuthURL
	for k, v := range e.Versions {
		s.versions[k] = v
	}
	s.cached = true
	return true
}

func (s *Session) saveCache() {
	if !s.Cache || s.token == "" {
		return
	}
	data, err := json.Marshal(cacheEntry{Token: s.token, AuthURL: s.authURL, Body: s.tok, Versions: s.versions})
	if err != nil {
		return
	}
	if os.MkdirAll(cacheDir(), 0o700) != nil {
		return
	}
	f := s.cacheFile()
	tmp, err := os.CreateTemp(cacheDir(), ".tok-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	if tmp.Close() != nil || werr != nil || os.Rename(tmp.Name(), f) != nil {
		os.Remove(tmp.Name())
	}
}

func (s *Session) dropCache() {
	os.Remove(s.cacheFile())
	s.cached = false
}

// Forget removes the cached token (after "token revoke").
func (s *Session) Forget() { s.dropCache() }
