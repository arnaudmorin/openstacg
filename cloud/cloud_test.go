package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeCloud(t *testing.T, auths *int32) *httptest.Server {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v3/auth/tokens", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(auths, 1)
		w.Header().Set("X-Subject-Token", "tok")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"token": map[string]any{
			"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"project":    map[string]any{"id": "p1", "name": "demo", "domain": map[string]any{"id": "default", "name": "Default"}},
			"catalog": []any{map[string]any{"type": "compute", "endpoints": []any{
				map[string]any{"interface": "public", "region_id": "R1", "url": srv.URL + "/compute/v2.1"}}}},
		}})
	})
	srv = httptest.NewServer(mux)
	return srv
}

func TestTokenCache(t *testing.T) {
	t.Run("keyring", func(t *testing.T) {
		if err := keyringSave("openstacg-test", []byte("x"), time.Minute); err != nil {
			t.Skip("no usable keyring: ", err)
		}
		keyringDelete("openstacg-test")
		testTokenCache(t, false)
	})
	t.Run("file", func(t *testing.T) {
		saveKey = func(string, []byte, time.Duration) error { return errors.New("no keyring") }
		defer func() { saveKey = keyringSave }()
		testTokenCache(t, true)
	})
}

func testTokenCache(t *testing.T, tokenInFile bool) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	defer ForgetAll()
	var auths int32
	srv := fakeCloud(t, &auths)
	defer srv.Close()

	prompts := 0
	defer func(f func(string) (string, error)) { PromptPassword = f }(PromptPassword)
	PromptPassword = func(string) (string, error) { prompts++; return "p", nil }

	// open authenticates with a password, prompted for if empty.
	open := func(password string, wantCached bool) *Session {
		t.Helper()
		cfg := &Config{AuthType: "password", Interface: "public", RegionName: "R1", Verify: true,
			Auth:      map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "project_name": "demo"},
			Endpoints: map[string]string{}}
		if password != "" {
			cfg.Auth["password"] = password
		}
		s, err := NewSession(cfg, false, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Authenticate(); err != nil {
			t.Fatal(err)
		}
		if s.FromCache() != wantCached || s.Token() != "tok" || s.ProjectID() != "p1" {
			t.Fatalf("cached=%v token=%q project=%q", s.FromCache(), s.Token(), s.ProjectID())
		}
		return s
	}

	open("", false)
	open("", true)
	open("p", true)
	if prompts != 1 || auths != 1 {
		t.Fatalf("%d prompts, %d auths", prompts, auths)
	}

	files, _ := filepath.Glob(filepath.Join(cacheDir(), "*"))
	if len(files) != 1 {
		t.Fatalf("files: %q", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Contains(string(data), `"tok"`); got != tokenInFile {
		t.Fatalf("token in the file: %v", got)
	}
	if st, _ := os.Stat(files[0]); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}

	open("other", false) // a different password must not reuse the cached token
	open("other", true).Forget()
	open("other", false)
	if err := ForgetAll(); err != nil {
		t.Fatal(err)
	}
	open("other", false)
}

func TestErrorMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"faultcode": "Client", "faultstring": "Action not found\nTraceback (most recent call last):\n x"}`:            "Action not found",
		`{"NeutronError": {"message": "Network x not found."}}`:                                                         "Network x not found.",
		`{"errors": [{"status": 400, "detail": "The server could not comply.\n\n Badly formatted name parameter.  "}]}`: "Badly formatted name parameter.",
		`{"error_message": "{\"faultstring\": \"Node n could not be found.\", \"debuginfo\": null}"}`:                   "Node n could not be found.",
		`{"message": "<h1>Bad</h1> request"}`:                                                                           "Bad request",
	} {
		if got := errorMessage([]byte(body)); got != want {
			t.Errorf("%s: got %q", body, got)
		}
	}
}

func TestPublicClouds(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("OS_CLIENT_CONFIG_FILE", "")
	t.Setenv("OS_CLIENT_SECURE_FILE", "")
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("clouds-public.yaml", `public-clouds:
  rackspace:
    auth:
      auth_url: https://identity.example.com/v3
      user_domain_name: Default
    region_name: DFW
  other:
    region_name: OTHER
`)
	write("clouds.yaml", `clouds:
  infra:
    cloud: rackspace
    auth:
      username: openstack
      user_domain_name: Custom
  prof:
    profile: other
    cloud: rackspace
`)
	c, err := Load(map[string]string{"cloud": "infra"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Auth["auth_url"] != "https://identity.example.com/v3" || c.Auth["username"] != "openstack" ||
		c.Auth["user_domain_name"] != "Custom" || c.RegionName != "DFW" {
		t.Fatalf("got %+v", c)
	}
	if c, err = Load(map[string]string{"cloud": "prof"}); err != nil || c.RegionName != "OTHER" {
		t.Fatalf("profile should win over cloud: %+v %v", c, err)
	}
	if got := Clouds(); !slices.Equal(got, []string{"infra", "prof"}) {
		t.Fatalf("clouds %q", got)
	}
}

func TestPublicCloudsInline(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("OS_CLIENT_CONFIG_FILE", "")
	t.Setenv("OS_CLIENT_SECURE_FILE", "")
	data := `clouds:
  OVH_BHS:
    profile: OVH
    region_name: BHS5
public-clouds:
  OVH:
    auth_url: "https://auth.example.net/v3"
    identity_api_version: 3
    auth:
      user_domain_name: "Default"
      tenant_id: "91ba0d840b5a4ffaade856fbe4372398"
      tenant_name: "9447394353246462"
      username: "user"
      password: "pw"
`
	if err := os.WriteFile(filepath.Join(dir, "clouds.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(map[string]string{"cloud": "OVH_BHS"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Auth["auth_url"] != "https://auth.example.net/v3" || c.Auth["project_id"] != "91ba0d840b5a4ffaade856fbe4372398" ||
		c.Auth["username"] != "user" || c.RegionName != "BHS5" || c.AuthType != "password" {
		t.Fatalf("got %+v", c)
	}
}

func TestManilaVersionCached(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	saveKey = func(string, []byte, time.Duration) error { return errors.New("no keyring") }
	defer func() { saveKey = keyringSave }()
	var srv *httptest.Server
	var discoveries int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v3/auth/tokens", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Subject-Token", "tok")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"token": map[string]any{
			"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"project":    map[string]any{"id": "p1", "name": "demo", "domain": map[string]any{"id": "default"}},
			"catalog": []any{map[string]any{"type": "sharev2", "endpoints": []any{
				map[string]any{"interface": "public", "region_id": "R1", "url": srv.URL + "/share/v2/p1"}}}},
		}})
	})
	mux.HandleFunc("GET /share/v2/", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&discoveries, 1)
		w.Write([]byte(`{"versions":[{"id":"v2.0","version":"2.87"}]}`))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	for i := 0; i < 2; i++ {
		cfg := &Config{AuthType: "password", Interface: "public", RegionName: "R1", Verify: true,
			Auth:      map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "password": "p", "project_name": "demo"},
			Endpoints: map[string]string{}}
		s, err := NewSession(cfg, false, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Authenticate(); err != nil {
			t.Fatal(err)
		}
		h, err := s.VersionHeaders("shared-file-system")
		if err != nil || h["X-OpenStack-Manila-API-Version"] != "2.87" {
			t.Fatalf("headers %v, %v", h, err)
		}
	}
	if discoveries != 1 {
		t.Fatalf("%d version discoveries", discoveries)
	}
}

func TestAuthPlugin(t *testing.T) {
	for _, keyring := range []bool{true, false} {
		t.Run(fmt.Sprint("keyring=", keyring), func(t *testing.T) { testAuthPlugin(t, keyring) })
	}
}

// fakePlugin installs openstacg-auth-<name> printing out; it records its runs and input.
func fakePlugin(t *testing.T, name, out string) string {
	dir := t.TempDir()
	plugin := filepath.Join(dir, "openstacg-auth-"+name)
	os.WriteFile(plugin, []byte("#!/bin/sh\ncat > \"$0.in\"\necho run >> \"$0.runs\"\necho '"+out+"'\n"), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return plugin
}

func testAuthPlugin(t *testing.T, keyring bool) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	keys := map[string][]byte{}
	saveKey = func(k string, v []byte, _ time.Duration) error {
		if !keyring {
			return errors.New("no keyring")
		}
		keys[k] = v
		return nil
	}
	loadKey = func(k string) ([]byte, error) { return keys[k], nil }
	defer func() { saveKey, loadKey = keyringSave, keyringLoad }()
	var gotTok, gotBearer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTok, gotBearer = r.Header.Get("X-Auth-Token"), r.Header.Get("Authorization")
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	exp := time.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339)
	plugin := fakePlugin(t, "test-sso", `{"token":"ptok","headers":{"Authorization":"Bearer at"},"expires_at":"`+exp+
		`","body":{"token":{"expires_at":"2999-01-01T00:00:00Z","project":{"id":"p1"}}}}`)
	open := func(authType string) (*Session, error) {
		cfg := &Config{AuthType: authType, Verify: true, Endpoints: map[string]string{},
			Auth: map[string]string{"auth_url": srv.URL, "sso_url": "https://sso", "client_secret": "cs"}}
		s, err := NewSession(cfg, false, true)
		if err != nil {
			t.Fatal(err)
		}
		return s, s.Authenticate()
	}
	if _, err := open("test-sso"); err != nil {
		t.Fatal(err)
	}
	s, err := open("test-sso")
	if err != nil {
		t.Fatal(err)
	}
	if !s.FromCache() || s.ProjectID() != "p1" || s.TokenExpires().Format(time.RFC3339) != exp {
		t.Fatalf("cached=%v project=%q expires=%v", s.FromCache(), s.ProjectID(), s.TokenExpires())
	}
	if _, err := s.Do(Req{Method: "GET", URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	if gotTok != "ptok" || gotBearer != "Bearer at" {
		t.Fatalf("headers %q %q", gotTok, gotBearer)
	}
	runs, _ := os.ReadFile(plugin + ".runs")
	in, _ := os.ReadFile(plugin + ".in")
	if strings.Count(string(runs), "run") != 1 || !strings.Contains(string(in), `"sso_url":"https://sso"`) {
		t.Fatalf("runs %q input %s", runs, in)
	}
	files, _ := filepath.Glob(filepath.Join(cacheDir(), "*.json"))
	data, _ := os.ReadFile(files[0])
	if strings.Contains(string(data), "Bearer") == keyring {
		t.Fatalf("keyring=%v, cache file: %s", keyring, data)
	}
	if strings.Contains(s.cacheName(), "cs") || s.cacheName() != (&Session{Cfg: &Config{AuthType: "test-sso",
		Auth: map[string]string{"auth_url": srv.URL, "sso_url": "https://sso", "client_secret": "other"}}}).cacheName() {
		t.Fatal("client_secret is part of the cache name")
	}

	fakePlugin(t, "no-headers", `{"token":"t2","expires_at":"`+exp+`","body":{"expires_at":"2999-01-01T00:00:00Z"}}`)
	open("no-headers")
	if s, _ := open("no-headers"); !s.FromCache() || s.TokenExpires().Format(time.RFC3339) != exp {
		t.Fatalf("cached=%v expires=%v", s.FromCache(), s.TokenExpires())
	}

	if _, err := open("missing"); err == nil || !strings.Contains(err.Error(), "openstacg-auth-missing program in PATH") {
		t.Fatalf("got %v", err)
	}
	if _, err := open("x/../../tmp/foo"); err == nil || strings.Contains(err.Error(), "PATH") {
		t.Fatalf("got %v", err)
	}
}

func TestDebugHidesAuthHeaders(t *testing.T) {
	s := &Session{Cfg: &Config{Verify: true}, Debug: true, authHeaders: map[string]string{"X-Sso-Token": "s3cr3t"}}
	req, _ := http.NewRequest("GET", "http://x", nil)
	req.Header.Set("X-Sso-Token", "s3cr3t")
	r, w, _ := os.Pipe()
	stderr := os.Stderr
	os.Stderr = w
	s.debugReq(req, nil)
	os.Stderr = stderr
	w.Close()
	out, _ := io.ReadAll(r)
	if strings.Contains(string(out), "s3cr3t") {
		t.Fatalf("leaked: %s", out)
	}
}

func TestConcurrentReauth(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var auths int32
	srv := fakeCloud(t, &auths)
	defer srv.Close()
	srv.Config.Handler.(*http.ServeMux).HandleFunc("GET /compute/v2.1/x", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "tok" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{}`))
	})
	cfg := &Config{AuthType: "password", Interface: "public", RegionName: "R1", Verify: true,
		Auth:      map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "project_name": "demo", "password": "p"},
		Endpoints: map[string]string{}}
	s, err := NewSession(cfg, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Authenticate(); err != nil {
		t.Fatal(err)
	}
	s.token, s.cached = "revoked", true
	ep, err := s.Endpoint("compute")
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 20)
	for range 20 {
		go func() {
			_, err := s.Do(Req{Method: "GET", URL: ep + "/x"})
			errs <- err
		}()
	}
	for range 20 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if auths != 2 {
		t.Fatalf("%d auths, want 2", auths)
	}
	s.expires = time.Now().Add(time.Minute)
	if err := s.Refresh(); err != nil || auths != 3 || time.Until(s.TokenExpires()) < 30*time.Minute {
		t.Fatalf("refresh: err=%v auths=%d expires=%v", err, auths, s.TokenExpires())
	}
	if err := s.Refresh(); err != nil || auths != 3 {
		t.Fatalf("second refresh: err=%v auths=%d", err, auths)
	}
}

func TestWithRegion(t *testing.T) {
	eps := []any{}
	for _, r := range []string{"R1", "R2"} {
		eps = append(eps, map[string]any{"interface": "public", "region_id": r, "url": "http://" + r + "/v2.1"})
	}
	s := &Session{Cfg: &Config{Interface: "public", RegionName: "R1", Auth: map[string]string{}}, token: "tok",
		catalog: []any{map[string]any{"type": "compute", "endpoints": eps}}, endpoints: map[string]string{}}
	other := s.WithRegion("R2")
	for s, want := range map[*Session]string{s: "http://R1/v2.1", other: "http://R2/v2.1"} {
		if u, err := s.Endpoint("compute"); u != want || err != nil || s.Token() != "tok" {
			t.Errorf("got %q %v, want %q", u, err, want)
		}
	}
}

func TestParentRegion(t *testing.T) {
	endpoints := func(regions ...string) (out []any) {
		for _, r := range regions {
			out = append(out, map[string]any{"interface": "public", "region_id": r, "url": "http://" + r})
		}
		return
	}
	s := &Session{Cfg: &Config{Interface: "public", RegionName: "SBG5"}, catalog: []any{
		map[string]any{"type": "object-store", "endpoints": endpoints("S", "SBG", "SBG7", "GRA")},
		map[string]any{"type": "compute", "endpoints": endpoints("SBG")}}}
	if u, err := s.catalogURL("object-store"); u != "http://SBG" {
		t.Errorf("object-store: %q %v", u, err)
	}
	if u, err := s.catalogURL("compute"); err == nil {
		t.Errorf("compute: %q", u)
	}
}

func TestCancel(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	plugin := fakePlugin(t, "slow", "")
	os.WriteFile(plugin, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755)
	s, err := NewSession(&Config{AuthType: "slow", Verify: true, Auth: map[string]string{"auth_url": srv.URL}}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(context.Context) error{
		"request": func(ctx context.Context) error {
			_, err := s.DoContext(ctx, Req{Method: "GET", URL: srv.URL})
			return err
		},
		"plugin": s.AuthenticateContext,
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		start := time.Now()
		if err := f(ctx); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
			t.Errorf("%s: %v after %v", name, err, time.Since(start))
		}
		cancel()
	}
}

func TestKeyringOnly(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	saveKey = func(string, []byte, time.Duration) error { return errors.New("no keyring") }
	defer func() { saveKey = keyringSave }()
	var auths int32
	srv := fakeCloud(t, &auths)
	defer srv.Close()
	s, err := NewSession(&Config{AuthType: "password", Verify: true,
		Auth: map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "password": "p"}}, false, true)
	if err != nil {
		t.Fatal(err)
	}
	s.KeyringOnly = true
	if err := s.Authenticate(); err != nil {
		t.Fatal(err)
	}
	if files, _ := filepath.Glob(filepath.Join(cacheDir(), "*")); len(files) != 0 {
		t.Fatalf("files: %q", files)
	}
}

func TestAuthError(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	open := func(authType string, stderr io.Writer) error {
		s, err := NewSession(&Config{AuthType: authType, Verify: true,
			Auth: map[string]string{"auth_url": "http://127.0.0.1:1/v3", "username": "u"}}, false, false)
		if err != nil {
			t.Fatal(err)
		}
		s.PluginStderr = stderr
		return s.Authenticate()
	}
	var ae *AuthError
	noPassword := errors.New("no password")
	defer func(f func(string) (string, error)) { PromptPassword = f }(PromptPassword)
	PromptPassword = func(string) (string, error) { return "", noPassword }
	if err := open("password", nil); !errors.As(err, &ae) || !errors.Is(err, noPassword) {
		t.Errorf("got %v", err)
	}
	plugin := fakePlugin(t, "fails", "")
	os.WriteFile(plugin, []byte("#!/bin/sh\necho open this page >&2\nexit 1\n"), 0o755)
	var msg strings.Builder
	if err := open("fails", &msg); !errors.As(err, &ae) || msg.String() != "open this page\n" {
		t.Errorf("got %v, message %q", err, msg.String())
	}
}
