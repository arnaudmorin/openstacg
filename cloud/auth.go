package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/term"
)

// PromptPassword asks for a missing password. Programs without a terminal of
// their own to share replace it; its error is wrapped in an AuthError.
var PromptPassword = func(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("no terminal available")
	}
	defer tty.Close()
	fmt.Fprint(tty, prompt)
	pw, err := term.ReadPassword(int(tty.Fd()))
	fmt.Fprintln(tty)
	return string(pw), err
}

func (s *Session) Authenticate() error { return s.AuthenticateContext(context.Background()) }

func (s *Session) AuthenticateContext(ctx context.Context) error { return s.authenticate(ctx, s.Cache) }

func (s *Session) authenticate(ctx context.Context, useCache bool) error {
	if err := s.getToken(ctx, useCache); err != nil {
		return &AuthError{err}
	}
	return nil
}

func (s *Session) getToken(ctx context.Context, useCache bool) error {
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
	if !builtinAuth(s.Cfg.AuthType) {
		return s.authPlugin(ctx)
	}
	base, err := s.identityBase(ctx, a["auth_url"])
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.authURL = base
	s.mu.Unlock()
	var identity map[string]any
	switch s.Cfg.AuthType {
	case "password", "v3password":
		if a["password"] == "" {
			pw, err := PromptPassword("Password: ")
			if err != nil {
				return fmt.Errorf("missing password: %w", err)
			}
			if pw == "" {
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
	}
	auth := map[string]any{"identity": identity}
	if sc := s.scope(); sc != nil && s.Cfg.AuthType != "v3applicationcredential" {
		auth["scope"] = sc
	}
	r, err := s.do(ctx, Req{Method: "POST", URL: base + "/auth/tokens", Body: map[string]any{"auth": auth}, NoAuth: true})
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
	s.mu.Lock()
	s.cached = false
	s.mu.Unlock()
	s.saveCache()
	return nil
}

func builtinAuth(t string) bool {
	switch t {
	case "none", "noauth", "admin_token", "token_endpoint", "password", "v3password", "token", "v3token", "v3applicationcredential", "v3totp":
		return true
	}
	return false
}

func (s *Session) setToken(tok string, body any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = tok
	s.tok, _ = body.(map[string]any)
	s.catalog, _ = s.tok["catalog"].([]any)
	s.expires, _ = time.Parse(time.RFC3339, str(s.tok["expires_at"]))
}

func (s *Session) identityBase(ctx context.Context, authURL string) (string, error) {
	u := strings.TrimRight(authURL, "/")
	if strings.HasSuffix(u, "/v3") || strings.HasSuffix(u, "/v2.0") {
		return v3URL(u), nil
	}
	r, err := s.do(ctx, Req{Method: "GET", URL: u + "/", NoAuth: true, OK: []int{200, 300}})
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

func (s *Session) Token() string             { s.mu.RLock(); defer s.mu.RUnlock(); return s.token }
func (s *Session) TokenBody() map[string]any { s.mu.RLock(); defer s.mu.RUnlock(); return s.tok }
func (s *Session) TokenExpires() time.Time   { s.mu.RLock(); defer s.mu.RUnlock(); return s.expires }
func (s *Session) Catalog() []any            { s.mu.RLock(); defer s.mu.RUnlock(); return s.catalog }
func (s *Session) AuthURL() string           { s.mu.RLock(); defer s.mu.RUnlock(); return s.authURL }
func (s *Session) FromCache() bool           { s.mu.RLock(); defer s.mu.RUnlock(); return s.cached }
func (s *Session) tokField(k ...string) string {
	return str(dig(s.TokenBody(), k...))
}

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
	return s.tokField("project", "domain", "id"), s.tokField("project", "domain", "name")
}

func (s *Session) UserDomain() (string, string) {
	return s.tokField("user", "domain", "id"), s.tokField("user", "domain", "name")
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

// cacheEntry is the file part of the cache. The token and the plugin headers
// are in the kernel keyring, or here when there is no usable one.
type cacheEntry struct {
	Token   string         `json:"token,omitempty"`
	Check   string         `json:"check"`
	AuthURL string         `json:"auth_url"`
	Body    map[string]any `json:"body"`
	// Versions are the maximum microversions of the services without "latest".
	Versions map[string]string `json:"versions,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Expires  time.Time         `json:"expires,omitzero"`
}

// saveKey and loadKey use the keyring; tests replace them.
var saveKey, loadKey = keyringSave, keyringLoad

func cacheDir() string {
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "openstacg")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "openstacg")
}

// cacheName identifies the user and scope. It must not depend on a password,
// which could be guessed from it.
func (s *Session) cacheName() string {
	keys := make([]string, 0, len(s.Cfg.Auth))
	for k := range s.Cfg.Auth {
		if !secretKey(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00", s.Cfg.AuthType)
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s\x00", k, s.Cfg.Auth[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// secretKey tells the auth keys kept out of the cache name.
func secretKey(k string) bool {
	switch k {
	case "passcode", "password", "application_credential_secret":
		return true
	case "token":
		return false
	}
	for _, w := range []string{"secret", "password", "passcode", "token", "_key"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

func cacheFile(name string) string { return filepath.Join(cacheDir(), name+".json") }
func keyName(name string) string   { return "openstacg:" + name }

// secretCheck ties a cached token to the secret it was obtained with. It is
// keyed by the token, so that it tells nothing to who doesn't have it.
func (s *Session) secretCheck(token string) string {
	h := hmac.New(sha256.New, []byte(token))
	fmt.Fprintf(h, "%s\x00%s", s.Cfg.Auth["password"], s.Cfg.Auth["application_credential_secret"])
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Session) loadCache() bool {
	name := s.cacheName()
	data, err := os.ReadFile(cacheFile(name))
	if err != nil {
		return false
	}
	var e cacheEntry
	if json.Unmarshal(data, &e) != nil {
		return false
	}
	if e.Token == "" {
		val, err := loadKey(keyName(name))
		if err != nil || len(val) == 0 {
			return false
		}
		tok, hdrs, _ := strings.Cut(string(val), "\n")
		e.Token = tok
		if hdrs != "" && json.Unmarshal([]byte(hdrs), &e.Headers) != nil {
			return false
		}
	}
	// Without a secret it would be prompted for: the token spares that.
	given := s.Cfg.Auth["password"] != "" || s.Cfg.Auth["application_credential_secret"] != ""
	if given && !hmac.Equal([]byte(e.Check), []byte(s.secretCheck(e.Token))) {
		return false
	}
	s.setToken(e.Token, e.Body)
	if !e.Expires.IsZero() {
		s.expires = e.Expires
	}
	if time.Until(s.expires) < 2*time.Minute {
		s.token, s.tok, s.catalog = "", nil, nil
		return false
	}
	s.authURL = e.AuthURL
	s.versions = e.Versions
	s.authHeaders = e.Headers
	s.cached = true
	return true
}

func (s *Session) saveCache() {
	s.mu.RLock()
	token, expires, headers := s.token, s.expires, s.authHeaders
	e := cacheEntry{AuthURL: s.authURL, Body: s.tok, Versions: maps.Clone(s.versions), Expires: expires}
	s.mu.RUnlock()
	if !s.Cache || token == "" {
		return
	}
	name := s.cacheName()
	e.Check = s.secretCheck(token)
	val := token
	if len(headers) > 0 {
		h, _ := json.Marshal(headers)
		val += "\n" + string(h)
	}
	if saveKey(keyName(name), []byte(val), time.Until(expires)) != nil {
		if s.KeyringOnly {
			return
		}
		e.Token, e.Headers = token, headers
	}
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	if os.MkdirAll(cacheDir(), 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(cacheDir(), ".tok-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	if tmp.Close() != nil || werr != nil || os.Rename(tmp.Name(), cacheFile(name)) != nil {
		os.Remove(tmp.Name())
	}
}

func (s *Session) dropCache() {
	s.removeCache()
	s.mu.Lock()
	s.cached = false
	s.mu.Unlock()
}

func (s *Session) removeCache() {
	name := s.cacheName()
	keyringDelete(keyName(name))
	os.Remove(cacheFile(name))
}

// ForgetAll removes the cached tokens of all the clouds.
func ForgetAll() error {
	files, err := filepath.Glob(filepath.Join(cacheDir(), "*.json"))
	for _, f := range files {
		keyringDelete(keyName(strings.TrimSuffix(filepath.Base(f), ".json")))
		err = errors.Join(err, os.Remove(f))
	}
	return err
}

// Forget removes the cached token (after "token revoke").
func (s *Session) Forget() { s.dropCache() }
