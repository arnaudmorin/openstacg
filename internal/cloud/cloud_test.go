package cloud

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
