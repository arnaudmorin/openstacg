package objectstore

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); strings.HasPrefix(k, "OS_") || strings.HasPrefix(k, "AWS_") {
			t.Setenv(k, "")
		}
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
}

func runCLI(endpoint string, argv ...string) int {
	return cli.Main(append([]string{"--no-cache", "--os-auth-type", "none", "--os-endpoint", endpoint}, argv...))
}

// fakeSwift serves a versioned container "c" two objects at a time. The first
// DELETE of an object fails, and so does the first one of the empty container.
func fakeSwift(t *testing.T, names ...string) (string, func() []string) {
	var mu sync.Mutex
	failObject, failContainer := true, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		object, isObject := strings.CutPrefix(r.URL.Path, "/c/")
		q := r.URL.Query()
		switch {
		case r.URL.Path != "/c" && !isObject:
			w.WriteHeader(404)
		case r.Method == "HEAD":
			w.Header().Set("X-Versions-Enabled", "True")
		case r.Method == "GET":
			out := []M{}
			for _, n := range names {
				if n > q.Get("marker") && strings.HasPrefix(n, q.Get("prefix")) && len(out) < 2 {
					out = append(out, M{"name": n, "version_id": "v-" + n, "bytes": 1})
				}
			}
			if q.Get("versions") != "true" {
				t.Errorf("versions not listed: %s", r.URL)
			}
			json.NewEncoder(w).Encode(out)
		case isObject && failObject:
			failObject = false
			w.WriteHeader(503)
		case isObject:
			if q.Get("version-id") != "v-"+object {
				t.Errorf("wrong version: %s", r.URL)
			}
			names = slices.DeleteFunc(names, func(n string) bool { return n == object })
			w.WriteHeader(204)
		case len(names) > 0 || failContainer:
			failContainer = failContainer && len(names) > 0
			w.WriteHeader(409)
		default:
			names = []string{"container deleted"}
			w.WriteHeader(204)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(names) }
}

func TestRecursiveDelete(t *testing.T) {
	retryDelay = 0
	clearEnv(t)
	defer func(p func(string) (string, error)) { cli.Prompt = p }(cli.Prompt)
	all := []string{"a?b c", "d/1", "d/2", "d/3", "z"}
	for _, tc := range []struct {
		answer string
		argv   []string
		code   int
		want   []string
	}{
		{"n", []string{"container", "delete", "-r", "c"}, 1, all},
		{"", []string{"object", "delete", "-r", "c"}, 1, all},
		{"", []string{"object", "delete", "c"}, 1, all},
		{"", []string{"container", "delete", "-r", "c", "missing", "--yes"}, 1, all},
		{"y", []string{"container", "delete", "-r", "c"}, 0, []string{"container deleted"}},
		{"y", []string{"object", "delete", "-r", "c", "d/"}, 0, []string{"a?b c", "z"}},
		{"", []string{"object", "delete", "-r", "c", "--yes"}, 0, nil},
	} {
		cli.Prompt = func(string) (string, error) { return tc.answer, nil }
		url, left := fakeSwift(t, slices.Clone(all)...)
		if code := runCLI(url, tc.argv...); code != tc.code {
			t.Errorf("%q: exit %d", tc.argv, code)
		}
		if got := left(); !slices.Equal(got, tc.want) {
			t.Errorf("%q: left %q, want %q", tc.argv, got, tc.want)
		}
	}
}

func TestSaveStaysInDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, ok := range map[string]bool{"a/b": true, "../x": false, "/x": false} {
		f, err := create("", name)
		if (err == nil) != ok {
			t.Errorf("%s: %v", name, err)
		}
		if f != nil {
			f.Close()
		}
	}
}
