package cloud

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	mux.HandleFunc("GET /compute/v2.1/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"version": map[string]any{"version": "2.96"}})
	})
	srv = httptest.NewServer(mux)
	return srv
}

func TestTokenCacheAndMicroversion(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var auths int32
	srv := fakeCloud(t, &auths)
	defer srv.Close()
	cfg := &Config{AuthType: "password", Interface: "public", RegionName: "R1", Verify: true,
		Auth:        map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "password": "p", "project_name": "demo"},
		APIVersions: map[string]string{}, Endpoints: map[string]string{}}

	s1, _ := NewSession(cfg, false, true)
	if err := s1.Authenticate(); err != nil {
		t.Fatal(err)
	}
	if mv := s1.Microversion("compute"); mv != "2.96" {
		t.Fatalf("microversion %q", mv)
	}
	s2, _ := NewSession(cfg, false, true)
	if err := s2.Authenticate(); err != nil {
		t.Fatal(err)
	}
	if !s2.FromCache() || auths != 1 {
		t.Fatalf("token not reused: cached=%v auths=%d", s2.FromCache(), auths)
	}
	n := len(s2.Timing)
	if mv := s2.Microversion("compute"); mv != "2.96" || len(s2.Timing) != n {
		t.Fatalf("version discovery not cached: %q, %d calls", mv, len(s2.Timing)-n)
	}
	if s2.ProjectID() != "p1" {
		t.Fatalf("project %q", s2.ProjectID())
	}

	other := *cfg
	other.Auth = map[string]string{"auth_url": srv.URL + "/v3", "username": "u", "password": "other", "project_name": "demo"}
	s3, _ := NewSession(&other, false, true)
	if err := s3.Authenticate(); err != nil {
		t.Fatal(err)
	}
	if s3.FromCache() {
		t.Fatal("a different password must not reuse the cached token")
	}
}

func TestVersionGE(t *testing.T) {
	if !VersionGE("2.100", "2.96") || VersionGE("2.9", "2.10") || !VersionGE("3.0", "2.100") {
		t.Fatal("bad comparison")
	}
}

func TestErrorMessage(t *testing.T) {
	for body, want := range map[string]string{
		`{"faultcode": "Client", "faultstring": "Action not found\nTraceback (most recent call last):\n x"}`: "Action not found",
		`{"NeutronError": {"message": "Network x not found."}}`:                                              "Network x not found.",
		`{"message": "<h1>Bad</h1> request"}`:                                                                "Bad request",
	} {
		if got := errorMessage([]byte(body)); got != want {
			t.Errorf("%s: got %q", body, got)
		}
	}
}
