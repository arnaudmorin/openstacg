package web

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
	"github.com/arnaudmorin/openstacg/internal/cloud"
	"github.com/arnaudmorin/openstacg/internal/svc/objectstore"
)

//go:embed static
var staticFS embed.FS

// Services the UI may use; whoami reports those with an endpoint.
var services = []string{"compute", "network", "image", "volume", "identity", "load-balancer", "dns",
	"key-manager", "placement", "baremetal", "shared-file-system", "workflow", "object-store"}

type Server struct {
	r      *cli.Runner
	token  string
	port   int
	cookie string
	mux    *http.ServeMux

	mu   sync.Mutex
	runs []*runEntry
	s3   objectstore.Store
}

type runEntry struct {
	Time time.Time `json:"time"`
	Argv []string  `json:"argv"`
	Code int       `json:"code"`
	Dur  float64   `json:"dur"`

	ID       string `json:"id,omitempty"`
	Running  bool   `json:"running,omitempty"`
	Progress string `json:"progress,omitempty"`
}

// New returns the UI handler for a server listening on 127.0.0.1:port.
func New(r *cli.Runner, port int) *Server {
	s := &Server{r: r, token: newToken(), port: port, cookie: "openstacg-" + strconv.Itoa(port), mux: http.NewServeMux()}
	static, _ := fs.Sub(staticFS, "static")
	files := http.FileServerFS(static)
	s.mux.HandleFunc("GET /{$}", s.index)
	s.mux.Handle("GET /static/", http.StripPrefix("/static", files))
	s.mux.HandleFunc("GET /api/whoami", s.whoami)
	s.mux.HandleFunc("GET /api/spec", s.spec)
	s.mux.HandleFunc("POST /api/run", s.run)
	s.mux.HandleFunc("GET /api/activity", s.activity)
	s.mux.HandleFunc("/api/os/{svc}/{path...}", s.proxy)
	s.mux.HandleFunc("GET /api/objects/{store}", s.objects(containers))
	s.mux.HandleFunc("GET /api/objects/{store}/list", s.objects(listObjects))
	s.mux.HandleFunc("GET /api/objects/{store}/count", s.objects(countObjects))
	s.mux.HandleFunc("PUT /api/objects/{store}/upload", s.objects(upload))
	s.mux.HandleFunc("GET /api/objects/{store}/download", s.objects(download))
	return s
}

func (s *Server) URL() string {
	return "http://127.0.0.1:" + strconv.Itoa(s.port) + "/?token=" + s.token
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	p := strconv.Itoa(s.port)
	if r.Host != "127.0.0.1:"+p && r.Host != "localhost:"+p {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if t := r.URL.Query().Get("token"); t != "" && r.URL.Path == "/" {
		if !s.valid(t) {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	c, err := r.Cookie(s.cookie)
	if err != nil || !s.valid(c.Value) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "Open the link printed by openstacg web.\n")
		return
	}
	// A download is a plain link, which cannot set the header.
	link := r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/download") && r.Header.Get("Sec-Fetch-Site") == "same-origin"
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Openstacg") != "1" && !link {
		http.Error(w, "missing X-Openstacg header", http.StatusForbidden)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) valid(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	b, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg, reqID string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg, "status": status, "requestId": reqID}})
}

func writeAPIErr(w http.ResponseWriter, err error) {
	var he *cloud.HTTPError
	var nf *cli.NotFoundError
	switch {
	case errors.As(err, &he):
		writeErr(w, he.Status, he.Message, he.RequestID)
	case errors.As(err, &nf):
		writeErr(w, http.StatusNotFound, err.Error(), "")
	default:
		writeErr(w, http.StatusBadGateway, err.Error(), "")
	}
}

func (s *Server) whoami(w http.ResponseWriter, r *http.Request) {
	sess := s.r.Session()
	cfg := s.r.Config()
	var avail []string
	for _, svc := range services {
		if _, err := sess.Endpoint(svc); err == nil {
			avail = append(avail, svc)
		}
	}
	if objectstore.HasS3(sess) {
		avail = append(avail, "s3")
	}
	pdid, pdname := sess.ProjectDomain()
	var roles []string
	for _, ro := range cli.Maps(cli.Dig(sess.TokenBody(), "roles")) {
		roles = append(roles, cli.S(ro["name"]))
	}
	writeJSON(w, 200, map[string]any{
		"cloud": cfg.Name, "region": cfg.RegionName, "regions": sess.Regions("compute"),
		"user": sess.UserName(), "userId": sess.UserID(), "userDescription": s.description("users", sess.UserID()),
		"project": sess.ProjectName(), "projectId": sess.ProjectID(), "projectDescription": s.description("projects", sess.ProjectID()),
		"domain": pdname, "domainId": pdid, "roles": roles,
		"expires": sess.TokenExpires(), "services": avail, "version": cli.Version,
	})
}

func (s *Server) description(kind, id string) string {
	if id == "" {
		return ""
	}
	resp, err := s.r.Call("identity", cloud.Req{Method: http.MethodGet, URL: "/" + kind + "/" + url.PathEscape(id)})
	if err != nil {
		return ""
	}
	var d map[string]struct {
		Description string `json:"description"`
	}
	if json.Unmarshal(resp.Body, &d) != nil {
		return ""
	}
	return strings.TrimSpace(d[strings.TrimSuffix(kind, "s")].Description)
}

func (s *Server) spec(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, cli.Spec())
}

// Files are keyed by the argument they replace in Argv, or by flag name.
type runReq struct {
	Argv  []string          `json:"argv"`
	Files map[string]string `json:"files"`
	ID    string            `json:"id"` // to follow it in the activity
}

func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	var rq runReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&rq); err != nil || len(rq.Argv) == 0 {
		writeErr(w, 400, "bad request", "")
		return
	}
	argv := append([]string{}, rq.Argv...)
	for key, content := range rq.Files {
		f, err := os.CreateTemp("", "openstacg-web-*")
		if err != nil {
			writeErr(w, 500, err.Error(), "")
			return
		}
		defer os.Remove(f.Name())
		_, werr := f.WriteString(content)
		if err := errors.Join(werr, f.Close()); err != nil {
			writeErr(w, 500, err.Error(), "")
			return
		}
		if i := slices.Index(argv, key); i >= 0 {
			argv[i] = f.Name()
		} else {
			argv = append(argv, "--"+strings.TrimLeft(key, "-"), f.Name())
		}
	}
	e := &runEntry{Time: time.Now(), Argv: rq.Argv, ID: rq.ID, Running: true}
	s.mu.Lock()
	s.runs = append(s.runs, e)
	if len(s.runs) > 200 {
		s.runs = s.runs[len(s.runs)-200:]
	}
	s.mu.Unlock()
	out, errOut, code := s.r.Exec(argv, func(msg string) {
		s.mu.Lock()
		e.Progress = msg
		s.mu.Unlock()
	})
	s.mu.Lock()
	e.Code, e.Dur, e.Running = code, time.Since(e.Time).Seconds(), false
	s.mu.Unlock()
	res := map[string]any{"code": code, "stderr": strings.TrimSpace(string(errOut))}
	if v, err := cloud.Decode(out); err == nil && v != nil {
		res["data"] = v
	} else {
		res["stdout"] = string(out)
	}
	writeJSON(w, 200, res)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	runs := make([]runEntry, len(s.runs))
	for i, e := range s.runs {
		runs[i] = *e
	}
	s.mu.Unlock()
	var calls []map[string]any
	for _, t := range s.r.Session().Timings() {
		calls = append(calls, map[string]any{"method": t.Method, "url": t.URL, "status": t.Status, "dur": t.Dur.Seconds()})
	}
	writeJSON(w, 200, map[string]any{"runs": runs, "calls": calls})
}

func (s *Server) proxy(w http.ResponseWriter, r *http.Request) {
	rq := cloud.Req{Method: r.Method, URL: "/" + r.PathValue("path"), Query: url.Values{}}
	for k, v := range r.URL.Query() {
		rq.Query[k] = v
	}
	if r.Body != nil && r.Method != http.MethodGet {
		b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			writeErr(w, 400, err.Error(), "")
			return
		}
		if len(bytes.TrimSpace(b)) > 0 {
			rq.Body, rq.CT = b, r.Header.Get("Content-Type")
		}
	}
	resp, err := s.r.Call(r.PathValue("svc"), rq)
	if err != nil {
		writeAPIErr(w, err)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.Status)
	w.Write(resp.Body)
}
