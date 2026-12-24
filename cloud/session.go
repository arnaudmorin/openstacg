package cloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Session struct {
	Cfg    *Config
	HTTP   *http.Client
	Debug  bool
	Timing []Timing
	Cache  bool
	// KeyringOnly disables the cache when there is no usable keyring, instead
	// of writing the token to a file.
	KeyringOnly bool
	// PluginStderr receives the messages of the auth plugins, os.Stderr if nil.
	PluginStderr io.Writer

	token     string
	tok       map[string]any
	catalog   []any
	expires   time.Time
	cached    bool
	authURL   string
	endpoints map[string]string
	versions  map[string]string
	// authHeaders are sent with the token, as an auth plugin asks.
	authHeaders map[string]string

	mu     sync.RWMutex // token state, maps and Timing: the web UI shares a session
	authMu sync.Mutex
}

type Timing struct {
	Method string
	URL    string
	Status int
	Dur    time.Duration
}

type HTTPError struct {
	Status    int
	Method    string
	URL       string
	Message   string
	RequestID string
}

func (e *HTTPError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	s := fmt.Sprintf("%s (HTTP %d)", msg, e.Status)
	if e.RequestID != "" {
		s += " (Request-ID: " + e.RequestID + ")"
	}
	return s
}

// AuthError tells that no token could be obtained, whatever the request was.
type AuthError struct{ Err error }

func (e *AuthError) Error() string { return e.Err.Error() }
func (e *AuthError) Unwrap() error { return e.Err }

func IsStatus(err error, codes ...int) bool {
	var e *HTTPError
	if errors.As(err, &e) {
		for _, c := range codes {
			if e.Status == c {
				return true
			}
		}
	}
	return false
}

func IsNotFound(err error) bool { return IsStatus(err, 404) }

func NewSession(cfg *Config, debug, cache bool) (*Session, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tc := &tls.Config{InsecureSkipVerify: !cfg.Verify}
	if cfg.CACert != "" {
		pem, err := os.ReadFile(cfg.CACert)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		tc.RootCAs = pool
	}
	if cfg.Cert != "" {
		key := cfg.Key
		if key == "" {
			key = cfg.Cert
		}
		cert, err := tls.LoadX509KeyPair(cfg.Cert, key)
		if err != nil {
			return nil, err
		}
		tc.Certificates = []tls.Certificate{cert}
	}
	tr.TLSClientConfig = tc
	tr.MaxIdleConnsPerHost = 32
	return &Session{
		Cfg:       cfg,
		HTTP:      &http.Client{Transport: tr},
		Debug:     debug,
		Cache:     cache,
		endpoints: map[string]string{},
	}, nil
}

// WithRegion returns a session on another region with the same token.
func (s *Session) WithRegion(region string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := *s.Cfg
	cfg.RegionName = region
	cfg.Auth = maps.Clone(cfg.Auth) // a prompted password is written there
	return &Session{
		Cfg: &cfg, HTTP: s.HTTP, Debug: s.Debug, Cache: s.Cache, KeyringOnly: s.KeyringOnly, PluginStderr: s.PluginStderr,
		token: s.token, tok: s.tok, catalog: s.catalog, expires: s.expires, cached: s.cached, authURL: s.authURL,
		authHeaders: s.authHeaders, endpoints: map[string]string{},
	}
}

type Req struct {
	Method  string
	URL     string
	Body    any // JSON-encoded unless []byte or io.Reader
	Query   url.Values
	Headers map[string]string
	CT      string
	Length  int64
	NoAuth  bool
	OK      []int // accepted statuses, default 2xx
	Stream  bool  // leave the body open in Resp.HTTP
}

type Resp struct {
	Status int
	Header http.Header
	Body   []byte
	HTTP   *http.Response
}

// Decode parses a JSON body, keeping numbers as json.Number.
func Decode(b []byte) (any, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

func (r *Resp) JSON() (map[string]any, error) {
	v, err := Decode(r.Body)
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func (s *Session) Do(rq Req) (*Resp, error) { return s.DoContext(context.Background(), rq) }

// DoContext is Do with a context, that also covers reading a Stream body.
func (s *Session) DoContext(ctx context.Context, rq Req) (*Resp, error) {
	s.mu.RLock()
	used, cached := s.token, s.cached
	s.mu.RUnlock()
	r, err := s.do(ctx, rq)
	if IsStatus(err, 401) && cached && !rq.NoAuth {
		if _, replayable := rq.Body.(io.Reader); !replayable {
			if err := s.reauth(ctx, used); err != nil {
				return nil, err
			}
			return s.do(ctx, rq)
		}
	}
	return r, err
}

// reauth authenticates again unless another request already replaced the
// rejected token.
func (s *Session) reauth(ctx context.Context, rejected string) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.Token() != rejected {
		return nil
	}
	s.removeCache()
	return s.authenticate(ctx, false)
}

// Refresh authenticates again when the token expires within 5 minutes.
func (s *Session) Refresh() error { return s.RefreshContext(context.Background()) }

func (s *Session) RefreshContext(ctx context.Context) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	exp := s.TokenExpires()
	if exp.IsZero() || time.Until(exp) > 5*time.Minute {
		return nil
	}
	return s.authenticate(ctx, false)
}

const maxTiming = 500

// Timings returns a copy of the recorded API calls.
func (s *Session) Timings() []Timing {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Timing(nil), s.Timing...)
}

func (s *Session) do(ctx context.Context, rq Req) (*Resp, error) {
	var body io.Reader
	var raw []byte
	ct := rq.CT
	switch b := rq.Body.(type) {
	case nil:
	case []byte:
		raw, body = b, bytes.NewReader(b)
	case io.Reader:
		body = b
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		raw, body = data, bytes.NewReader(data)
		if ct == "" {
			ct = "application/json"
		}
	}
	u := rq.URL
	if q := rq.Query.Encode(); q != "" {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + q
	}
	req, err := http.NewRequestWithContext(ctx, rq.Method, u, body)
	if err != nil {
		return nil, err
	}
	if rq.Length > 0 {
		req.ContentLength = rq.Length
	}
	req.Header.Set("User-Agent", "openstacg")
	req.Header.Set("Accept", "application/json")
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	s.mu.RLock()
	tok, hdrs := s.token, s.authHeaders
	s.mu.RUnlock()
	if !rq.NoAuth && tok != "" {
		req.Header.Set("X-Auth-Token", tok)
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
	}
	for k, v := range rq.Headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	s.debugReq(req, raw)
	start := time.Now()
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %w", req.URL.Host, err)
	}
	s.mu.Lock()
	s.Timing = append(s.Timing, Timing{Method: rq.Method, URL: u, Status: resp.StatusCode, Dur: time.Since(start)})
	if len(s.Timing) > maxTiming {
		s.Timing = s.Timing[len(s.Timing)-maxTiming:]
	}
	s.mu.Unlock()
	r := &Resp{Status: resp.StatusCode, Header: resp.Header, HTTP: resp}
	ok := resp.StatusCode < 300
	if len(rq.OK) > 0 {
		ok = false
		for _, c := range rq.OK {
			ok = ok || c == resp.StatusCode
		}
	}
	if rq.Stream && ok {
		s.debugResp(resp, nil)
		return r, nil
	}
	defer resp.Body.Close()
	if r.Body, err = io.ReadAll(resp.Body); err != nil {
		return nil, err
	}
	s.debugResp(resp, r.Body)
	if !ok {
		return r, &HTTPError{Status: resp.StatusCode, Method: rq.Method, URL: u, Message: errorMessage(r.Body),
			RequestID: resp.Header.Get("X-Openstack-Request-Id")}
	}
	return r, nil
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// errorMessage extracts the message of the usual OpenStack error bodies:
// {"message"}, {"<fault>": {"message"}}, {"NeutronError": {"message"}}, {"error": {"message"}}, {"description"}, {"errors": [{"detail"}]}, {"faultstring"}, {"error_message": "<one of them>"}.
func errorMessage(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return strings.Join(strings.Fields(tagRe.ReplaceAllString(string(body), " ")), " ")
	}
	if msg, ok := m["message"].(string); ok {
		return strings.Join(strings.Fields(tagRe.ReplaceAllString(msg, " ")), " ")
	}
	if msg, ok := m["description"].(string); ok {
		return msg
	}
	if errs, ok := m["errors"].([]any); ok && len(errs) > 0 {
		if e, ok := errs[0].(map[string]any); ok {
			if d, ok := e["detail"].(string); ok {
				// Placement prefixes the useful part with a generic webob paragraph.
				parts := strings.Split(strings.TrimSpace(d), "\n\n")
				return strings.TrimSpace(parts[len(parts)-1])
			}
		}
	}
	if msg, ok := m["error_message"].(string); ok {
		return errorMessage([]byte(msg))
	}
	if msg, ok := m["faultstring"].(string); ok {
		return strings.TrimSpace(strings.SplitN(msg, "\nTraceback", 2)[0])
	}
	for _, v := range m {
		if sub, ok := v.(map[string]any); ok {
			if msg, ok := sub["message"].(string); ok {
				return msg
			}
		}
		if s, ok := v.(string); ok && len(m) == 1 {
			return s
		}
	}
	return strings.TrimSpace(string(body))
}

var secretRe = regexp.MustCompile(`("(?:password|secret|token|passcode|adminPass|admin_pass|original_password|rescue_password|payload|pass_phrase)"\s*:\s*)"[^"]*"`)

func (s *Session) debugReq(req *http.Request, body []byte) {
	if !s.Debug {
		return
	}
	parts := []string{"curl -g -i"}
	if !s.Cfg.Verify {
		parts = append(parts, "--insecure")
	}
	parts = append(parts, "-X", req.Method, "'"+req.URL.String()+"'")
	for _, k := range sortedHeaderKeys(req.Header) {
		v := req.Header.Get(k)
		if strings.EqualFold(k, "X-Auth-Token") || strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "X-Amz-Security-Token") || s.isAuthHeader(k) {
			v = "***"
		}
		parts = append(parts, fmt.Sprintf("-H '%s: %s'", k, v))
	}
	if len(body) > 0 && len(body) < 1<<16 {
		parts = append(parts, "-d '"+secretRe.ReplaceAllString(string(body), `$1"***"`)+"'")
	}
	fmt.Fprintln(os.Stderr, "REQ: "+strings.Join(parts, " "))
}

func (s *Session) isAuthHeader(k string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for h := range s.authHeaders {
		if strings.EqualFold(h, k) {
			return true
		}
	}
	return false
}

func (s *Session) debugResp(resp *http.Response, body []byte) {
	if !s.Debug {
		return
	}
	var hs []string
	for _, k := range sortedHeaderKeys(resp.Header) {
		v := resp.Header.Get(k)
		if strings.EqualFold(k, "X-Subject-Token") {
			v = "***"
		}
		hs = append(hs, k+": "+v)
	}
	fmt.Fprintf(os.Stderr, "RESP: [%d] %s\n", resp.StatusCode, strings.Join(hs, " "))
	if strings.Contains(resp.Header.Get("Content-Type"), "json") && len(body) < 1<<16 {
		fmt.Fprintf(os.Stderr, "RESP BODY: %s\n", secretRe.ReplaceAllString(string(body), `$1"***"`))
	}
}

func sortedHeaderKeys(h http.Header) []string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
