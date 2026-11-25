package cloud

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopenstackclient/internal/output"
)

// Session holds authentication state and performs HTTP requests.
type Session struct {
	Cfg       *Config
	HTTP      *http.Client
	Token     string
	TokenBody map[string]any // the "token" object returned by keystone
	Catalog   []any
	Debug     bool
	Timing    []Timing
	UserAgent string

	endpoints     map[string]string
	microversions map[string]string
	authURL       string
}

type Timing struct {
	Method string
	URL    string
	Dur    time.Duration
}

// HTTPError is an error returned by an API.
type HTTPError struct {
	Status  int
	Method  string
	URL     string
	Body    []byte
	Message string
	Header  http.Header
}

func (e *HTTPError) Error() string {
	reason := http.StatusText(e.Status)
	kind := "Client"
	if e.Status >= 500 {
		kind = "Server"
	}
	msg := e.Message
	if msg == "" {
		msg = strings.TrimSpace(string(e.Body))
	}
	return fmt.Sprintf("%s: %d: %s Error for url: %s, %s", errName(e.Status), e.Status, kind, e.URL, msgOr(msg, reason))
}

func msgOr(m, d string) string {
	if m == "" {
		return d
	}
	return m
}

func errName(code int) string {
	switch code {
	case 404:
		return "NotFoundException"
	case 409:
		return "ConflictException"
	case 400:
		return "BadRequestException"
	case 403:
		return "ForbiddenException"
	case 401:
		return "Unauthorized"
	}
	return "HttpException"
}

func IsNotFound(err error) bool {
	if e, ok := err.(*HTTPError); ok {
		return e.Status == 404
	}
	return false
}

func NewSession(cfg *Config, debug bool) (*Session, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tc := &tls.Config{}
	if !cfg.Verify {
		tc.InsecureSkipVerify = true
	}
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
	return &Session{
		Cfg:           cfg,
		HTTP:          &http.Client{Transport: tr, Timeout: 0},
		Debug:         debug,
		UserAgent:     "openstacksdk/4.0.0 keystoneauth1/5.0.0 python-requests/2.32 CPython/3.13 gopenstackclient",
		endpoints:     map[string]string{},
		microversions: map[string]string{},
	}, nil
}

var secretRe = regexp.MustCompile(`("(?:password|secret|token|passcode|admin_pass|adminPass|client_secret)"\s*:\s*)"[^"]*"`)

func maskBody(b []byte) string {
	return secretRe.ReplaceAllString(string(b), `$1"***"`)
}

func (s *Session) debugReq(req *http.Request, body []byte) {
	if !s.Debug {
		return
	}
	parts := []string{"curl", "-g", "-i"}
	if !s.Cfg.Verify {
		parts = append(parts, "--insecure")
	}
	parts = append(parts, "-X", req.Method, req.URL.String())
	keys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := req.Header.Get(k)
		if strings.EqualFold(k, "X-Auth-Token") || strings.EqualFold(k, "X-Subject-Token") {
			v = "{SHA256}" + "***"
		}
		parts = append(parts, "-H", fmt.Sprintf("\"%s: %s\"", k, v))
	}
	if len(body) > 0 && len(body) < 1<<16 {
		parts = append(parts, "-d", "'"+maskBody(body)+"'")
	}
	fmt.Fprintln(os.Stderr, "REQ: "+strings.Join(parts, " "))
}

func (s *Session) debugResp(resp *http.Response, body []byte) {
	if !s.Debug {
		return
	}
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var hs []string
	for _, k := range keys {
		v := resp.Header.Get(k)
		if strings.EqualFold(k, "X-Subject-Token") {
			v = "{SHA256}***"
		}
		hs = append(hs, fmt.Sprintf("%s: %s", k, v))
	}
	fmt.Fprintf(os.Stderr, "RESP: [%d] %s\n", resp.StatusCode, strings.Join(hs, " "))
	ct := resp.Header.Get("Content-Type")
	if strings.Contains(ct, "json") && len(body) < 1<<16 {
		fmt.Fprintf(os.Stderr, "RESP BODY: %s\n", maskBody(body))
	} else if len(body) > 0 {
		fmt.Fprintln(os.Stderr, "RESP BODY: Omitted, Content-Type is set to "+ct+". Only application/json responses have their bodies logged.")
	}
}

// Request options.
type Req struct {
	Method   string
	URL      string
	Body     any // marshalled as JSON unless []byte or io.Reader
	Headers  map[string]string
	NoAuth   bool
	OK       []int // acceptable statuses (default 2xx)
	Raw      bool  // don't read the body (caller must close)
	Query    url.Values
	CT       string
	Length   int64
	Redirect bool
}

type Resp struct {
	Status int
	Header http.Header
	Body   []byte
	HTTP   *http.Response
}

// JSON decodes the response body preserving numbers.
func (r *Resp) JSON() (map[string]any, error) {
	if len(bytes.TrimSpace(r.Body)) == 0 {
		return map[string]any{}, nil
	}
	v, err := output.DecodeOrdered(r.Body)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unexpected JSON response")
	}
	return m, nil
}

func (r *Resp) JSONAny() (any, error) {
	return output.DecodeOrdered(r.Body)
}

func (s *Session) Do(rq Req) (*Resp, error) {
	var body io.Reader
	var raw []byte
	ct := rq.CT
	switch b := rq.Body.(type) {
	case nil:
	case []byte:
		raw = b
		body = bytes.NewReader(b)
	case io.Reader:
		body = b
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		raw = data
		body = bytes.NewReader(data)
		if ct == "" {
			ct = "application/json"
		}
	}
	u := rq.URL
	if len(rq.Query) > 0 {
		if strings.Contains(u, "?") {
			u += "&" + rq.Query.Encode()
		} else {
			u += "?" + rq.Query.Encode()
		}
	}
	req, err := http.NewRequest(rq.Method, u, body)
	if err != nil {
		return nil, err
	}
	if rq.Length > 0 {
		req.ContentLength = rq.Length
	}
	req.Header.Set("User-Agent", s.UserAgent)
	req.Header.Set("Accept", "application/json")
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if !rq.NoAuth && s.Token != "" {
		req.Header.Set("X-Auth-Token", s.Token)
	}
	if !rq.NoAuth && s.Cfg.AuthType == "http_basic" {
		req.SetBasicAuth(s.Cfg.Auth["username"], s.Cfg.Auth["password"])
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
		return nil, fmt.Errorf("Failed to connect to %s: %v", req.URL.Host, err)
	}
	s.Timing = append(s.Timing, Timing{Method: rq.Method, URL: u, Dur: time.Since(start)})
	r := &Resp{Status: resp.StatusCode, Header: resp.Header, HTTP: resp}
	ok := resp.StatusCode < 300
	if len(rq.OK) > 0 {
		ok = false
		for _, c := range rq.OK {
			if c == resp.StatusCode {
				ok = true
			}
		}
	}
	if rq.Raw && ok {
		if s.Debug {
			fmt.Fprintf(os.Stderr, "RESP: [%d] (streamed body)\n", resp.StatusCode)
		}
		return r, nil
	}
	defer resp.Body.Close()
	r.Body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	s.debugResp(resp, r.Body)
	if !ok {
		return r, &HTTPError{Status: resp.StatusCode, Method: rq.Method, URL: u, Body: r.Body, Message: extractMessage(r.Body), Header: resp.Header}
	}
	return r, nil
}

func extractMessage(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		s := strings.TrimSpace(string(body))
		// strip html
		s = regexp.MustCompile(`<[^>]*>`).ReplaceAllString(s, " ")
		return strings.Join(strings.Fields(s), " ")
	}
	// {"itemNotFound": {"message": ..}}, {"NeutronError": {"message"}}, {"error": {"message"}}, {"message": ..}
	if msg, ok := m["message"].(string); ok {
		return msg
	}
	if msg, ok := m["faultstring"].(string); ok {
		return msg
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

// ---------- authentication ----------

func (s *Session) identityBase(authURL string) (string, error) {
	u := strings.TrimRight(authURL, "/")
	if regexp.MustCompile(`/v3$`).MatchString(u) {
		return u, nil
	}
	if regexp.MustCompile(`/v2\.0$`).MatchString(u) {
		return strings.TrimSuffix(u, "/v2.0") + "/v3", nil
	}
	// version discovery
	r, err := s.Do(Req{Method: "GET", URL: u + "/", NoAuth: true, OK: []int{200, 300}})
	if err == nil {
		m, _ := r.JSON()
		var vals []any
		if vs, ok := m["versions"].(map[string]any); ok {
			vals, _ = vs["values"].([]any)
		} else if vs, ok := m["versions"].([]any); ok {
			vals = vs
		} else if v, ok := m["version"].(map[string]any); ok {
			vals = []any{v}
		}
		for _, v := range vals {
			vm, _ := v.(map[string]any)
			id, _ := vm["id"].(string)
			if strings.HasPrefix(id, "v3") {
				for _, l := range asSlice(vm["links"]) {
					lm, _ := l.(map[string]any)
					if lm["rel"] == "self" {
						return strings.TrimRight(lm["href"].(string), "/"), nil
					}
				}
			}
		}
	}
	return u + "/v3", nil
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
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
	u := map[string]any{}
	if a["user_id"] != "" {
		u["id"] = a["user_id"]
	} else {
		u["name"] = a["username"]
		if a["user_domain_id"] != "" {
			u["domain"] = map[string]any{"id": a["user_domain_id"]}
		} else if a["user_domain_name"] != "" {
			u["domain"] = map[string]any{"name": a["user_domain_name"]}
		}
	}
	return u
}

// PromptPassword asks for a password on the terminal.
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

// Authenticate obtains a token (or sets up token-less auth).
func (s *Session) Authenticate() error {
	a := s.Cfg.Auth
	at := s.Cfg.AuthType
	switch at {
	case "none", "noauth":
		return nil
	case "admin_token", "token_endpoint":
		s.Token = a["token"]
		return nil
	case "http_basic":
		return nil
	}
	if a["auth_url"] == "" {
		return fmt.Errorf("Missing value auth-url required for auth plugin %s", at)
	}
	base, err := s.identityBase(a["auth_url"])
	if err != nil {
		return err
	}
	s.authURL = base
	identity := map[string]any{}
	switch at {
	case "password", "v3password", "v2password":
		if a["password"] == "" {
			pw, err := PromptPassword("Password: ")
			if err != nil || pw == "" {
				return fmt.Errorf("Missing value password required for auth plugin %s", at)
			}
			a["password"] = pw
		}
		u := s.userIdentity()
		u["password"] = a["password"]
		identity = map[string]any{"methods": []string{"password"}, "password": map[string]any{"user": u}}
	case "token", "v3token", "v2token":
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
	case "v3multifactor":
		methods := strings.Split(a["auth_methods"], ",")
		identity["methods"] = methods
		for _, m := range methods {
			switch strings.TrimSpace(m) {
			case "v3password", "password":
				u := s.userIdentity()
				u["password"] = a["password"]
				identity["password"] = map[string]any{"user": u}
			case "v3totp", "totp":
				u := s.userIdentity()
				u["passcode"] = a["passcode"]
				identity["totp"] = map[string]any{"user": u}
			}
		}
		var ms []string
		for _, m := range methods {
			ms = append(ms, strings.TrimPrefix(strings.TrimSpace(m), "v3"))
		}
		identity["methods"] = ms
	case "v3oidcaccesstoken", "v3oidcpassword", "v3oidcclientcredentials":
		return s.authOIDC(base)
	default:
		return fmt.Errorf("Authentication plugin %s is not supported by this client", at)
	}
	body := map[string]any{"auth": map[string]any{"identity": identity}}
	if sc := s.scope(); sc != nil {
		body["auth"].(map[string]any)["scope"] = sc
	}
	return s.issue(base+"/auth/tokens", body, nil)
}

func (s *Session) issue(u string, body any, hdr map[string]string) error {
	r, err := s.Do(Req{Method: "POST", URL: u, Body: body, NoAuth: true, Headers: hdr})
	if err != nil {
		if he, ok := err.(*HTTPError); ok && he.Status == 401 {
			return fmt.Errorf("The request you have made requires authentication. (HTTP 401) (Request-ID: %s)", he.Header.Get("X-Openstack-Request-Id"))
		}
		return err
	}
	s.Token = r.Header.Get("X-Subject-Token")
	m, err := r.JSON()
	if err != nil {
		return err
	}
	s.TokenBody, _ = m["token"].(map[string]any)
	s.Catalog = asSlice(s.TokenBody["catalog"])
	return nil
}

func (s *Session) authOIDC(base string) error {
	a := s.Cfg.Auth
	access := a["access_token"]
	if s.Cfg.AuthType != "v3oidcaccesstoken" {
		tokenEP := a["access_token_endpoint"]
		if tokenEP == "" && a["discovery_endpoint"] != "" {
			r, err := s.Do(Req{Method: "GET", URL: a["discovery_endpoint"], NoAuth: true})
			if err != nil {
				return err
			}
			m, _ := r.JSON()
			tokenEP, _ = m["token_endpoint"].(string)
		}
		form := url.Values{}
		scope := a["openid_scope"]
		if scope == "" {
			scope = "openid profile"
		}
		form.Set("scope", scope)
		if s.Cfg.AuthType == "v3oidcpassword" {
			form.Set("grant_type", "password")
			form.Set("username", a["username"])
			form.Set("password", a["password"])
		} else {
			form.Set("grant_type", "client_credentials")
		}
		basic := base64.StdEncoding.EncodeToString([]byte(a["client_id"] + ":" + a["client_secret"]))
		r, err := s.Do(Req{Method: "POST", URL: tokenEP, Body: []byte(form.Encode()), CT: "application/x-www-form-urlencoded", NoAuth: true, Headers: map[string]string{"Authorization": "Basic " + basic}})
		if err != nil {
			return err
		}
		m, _ := r.JSON()
		tt := a["access_token_type"]
		if tt == "" {
			tt = "access_token"
		}
		access, _ = m[tt].(string)
	}
	u := fmt.Sprintf("%s/OS-FEDERATION/identity_providers/%s/protocols/%s/auth", base, a["identity_provider"], a["protocol"])
	r, err := s.Do(Req{Method: "POST", URL: u, NoAuth: true, Headers: map[string]string{"Authorization": "Bearer " + access}})
	if err != nil {
		return err
	}
	unscoped := r.Header.Get("X-Subject-Token")
	body := map[string]any{"auth": map[string]any{"identity": map[string]any{"methods": []string{"token"}, "token": map[string]any{"id": unscoped}}}}
	if sc := s.scope(); sc != nil {
		body["auth"].(map[string]any)["scope"] = sc
	}
	return s.issue(base+"/auth/tokens", body, nil)
}

// AuthURL returns the versioned identity URL used for authentication.
func (s *Session) AuthURL() string { return s.authURL }

// ProjectID returns the scoped project id.
func (s *Session) ProjectID() string {
	if p, ok := s.TokenBody["project"].(map[string]any); ok {
		return fmt.Sprint(p["id"])
	}
	return s.Cfg.Auth["project_id"]
}

func (s *Session) UserID() string {
	if u, ok := s.TokenBody["user"].(map[string]any); ok {
		return fmt.Sprint(u["id"])
	}
	return s.Cfg.Auth["user_id"]
}
