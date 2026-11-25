// Package cloud resolves cloud configuration (clouds.yaml, environment,
// command line), authenticates against Keystone and performs API requests.
package cloud

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the resolved configuration of a cloud (like openstacksdk's
// CloudRegion config dict).
type Config struct {
	Name        string
	AuthType    string
	Auth        map[string]string
	RegionName  string
	Interface   string
	Verify      bool
	CACert      string
	Cert        string
	Key         string
	APIVersions map[string]string // service -> version
	Endpoints   map[string]string // service -> endpoint override
	Extra       map[string]any
	DefaultDom  string
}

// auth option names (as used in clouds.yaml "auth" section)
var authKeys = []string{
	"auth_url", "username", "user_id", "password", "project_name", "project_id",
	"user_domain_name", "user_domain_id", "project_domain_name", "project_domain_id",
	"domain_name", "domain_id", "token", "endpoint", "system_scope", "trust_id",
	"application_credential_id", "application_credential_name", "application_credential_secret",
	"default_domain_id", "default_domain_name", "passcode", "auth_methods", "identity_provider",
	"protocol", "client_id", "client_secret", "openid_scope", "access_token_endpoint",
	"discovery_endpoint", "access_token_type", "access_token", "redirect_uri", "code",
	"oauth2_endpoint", "oauth2_client_id", "oauth2_client_secret", "idp_otp_key",
}

var services = []string{"compute", "identity", "image", "network", "object", "volume"}

func configDirs() []string {
	var dirs []string
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	home, _ := os.UserHomeDir()
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, filepath.Join(x, "openstack"))
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".config", "openstack"))
	}
	dirs = append(dirs, "/etc/openstack")
	return dirs
}

func loadYAML(names []string, env string) (map[string]any, string) {
	var paths []string
	if p := os.Getenv(env); p != "" {
		paths = append(paths, p)
	}
	for _, d := range configDirs() {
		for _, n := range names {
			paths = append(paths, filepath.Join(d, n))
		}
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var m map[string]any
		if err := yaml.Unmarshal(data, &m); err != nil {
			continue
		}
		return m, p
	}
	return nil, ""
}

func merge(dst, src map[string]any) map[string]any {
	if dst == nil {
		dst = map[string]any{}
	}
	for k, v := range src {
		if sv, ok := v.(map[string]any); ok {
			if dv, ok := dst[k].(map[string]any); ok {
				dst[k] = merge(dv, sv)
				continue
			}
			dst[k] = merge(nil, sv)
			continue
		}
		dst[k] = v
	}
	return dst
}

func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(t)
	}
}

// envAuth maps environment variables to auth keys.
func envOS() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "OS_") && v != "" {
			out[strings.ToLower(strings.TrimPrefix(k, "OS_"))] = v
		}
	}
	// legacy aliases
	alias := map[string]string{"tenant_name": "project_name", "tenant_id": "project_id", "endpoint_type": "interface", "url": "endpoint"}
	for a, k := range alias {
		if v, ok := out[a]; ok {
			if _, has := out[k]; !has {
				out[k] = v
			}
		}
	}
	return out
}

// Options are the global command line options relevant to configuration.
type Options map[string]any

func (o Options) s(k string) string { return str(o[k]) }

// Load resolves the configuration like openstacksdk + osc_lib do.
func Load(opts Options) (*Config, error) {
	env := envOS()
	cloudName := opts.s("cloud")
	if cloudName == "" {
		cloudName = env["cloud"]
	}
	clouds, _ := loadYAML([]string{"clouds.yaml", "clouds.yml"}, "OS_CLIENT_CONFIG_FILE")
	secure, _ := loadYAML([]string{"secure.yaml", "secure.yml"}, "OS_CLIENT_SECURE_FILE")
	public, _ := loadYAML([]string{"clouds-public.yaml", "clouds-public.yml"}, "")

	cfg := map[string]any{}
	if cloudName != "" {
		cs, _ := clouds["clouds"].(map[string]any)
		c, ok := cs[cloudName].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Cloud %s was not found.", cloudName)
		}
		if prof := str(c["profile"]); prof != "" {
			ps, _ := public["public-clouds"].(map[string]any)
			if p, ok := ps[prof].(map[string]any); ok {
				cfg = merge(cfg, p)
			}
		}
		cfg = merge(cfg, c)
		if ss, ok := secure["clouds"].(map[string]any); ok {
			if s, ok := ss[cloudName].(map[string]any); ok {
				cfg = merge(cfg, s)
			}
		}
	}
	auth, _ := cfg["auth"].(map[string]any)
	if auth == nil {
		auth = map[string]any{}
	}
	c := &Config{Name: cloudName, Auth: map[string]string{}, APIVersions: map[string]string{}, Endpoints: map[string]string{}, Extra: cfg, Verify: true}
	for k, v := range auth {
		c.Auth[k] = str(v)
	}
	// env vars apply when not using a named cloud (envvars cloud) but also
	// fill in keys missing from clouds.yaml (like openstacksdk does for OS_*)
	if cloudName == "" {
		for _, k := range authKeys {
			if v, ok := env[k]; ok {
				c.Auth[k] = v
			}
		}
	}
	get := func(key string) string {
		if v := opts.s(key); v != "" {
			return v
		}
		if v := str(cfg[key]); v != "" {
			return v
		}
		if cloudName == "" || key == "region_name" {
			return env[key]
		}
		return ""
	}
	c.AuthType = get("auth_type")
	c.RegionName = get("region_name")
	c.Interface = get("interface")
	if c.Interface == "" {
		c.Interface = "public"
	}
	c.CACert = get("cacert")
	c.Cert = get("cert")
	c.Key = get("key")
	if v := str(cfg["verify"]); v == "false" || v == "False" {
		c.Verify = false
	}
	if strings.EqualFold(env["insecure"], "true") || env["insecure"] == "1" {
		c.Verify = false
	}
	if b, _ := opts["insecure"].(bool); b {
		c.Verify = false
	}
	if b, _ := opts["verify"].(bool); b {
		c.Verify = true
	}
	for _, svc := range services {
		key := svc + "_api_version"
		if v := opts.s("os_" + key); v != "" {
			c.APIVersions[svc] = v
		} else if v := str(cfg[key]); v != "" {
			c.APIVersions[svc] = v
		} else if v := env[key]; v != "" {
			c.APIVersions[svc] = v
		}
	}
	for k, v := range cfg {
		if strings.HasSuffix(k, "_endpoint_override") {
			c.Endpoints[strings.TrimSuffix(k, "_endpoint_override")] = str(v)
		}
	}
	for k, v := range env {
		if strings.HasSuffix(k, "_endpoint_override") {
			c.Endpoints[strings.TrimSuffix(k, "_endpoint_override")] = v
		}
	}
	// command line auth options win
	for _, k := range authKeys {
		if v := opts.s(k); v != "" {
			c.Auth[k] = v
		}
	}
	if v := opts.s("os_project_name"); v != "" && c.Auth["project_name"] == "" {
		c.Auth["project_name"] = v
	}
	if v := opts.s("os_project_id"); v != "" && c.Auth["project_id"] == "" {
		c.Auth["project_id"] = v
	}
	// legacy tenant names in clouds.yaml
	if v := c.Auth["tenant_name"]; v != "" && c.Auth["project_name"] == "" {
		c.Auth["project_name"] = v
	}
	if v := c.Auth["tenant_id"]; v != "" && c.Auth["project_id"] == "" {
		c.Auth["project_id"] = v
	}
	// select default plugin (osc_lib _auth_select_default_plugin)
	idv := c.APIVersions["identity"]
	if idv == "" {
		idv = "3"
	}
	if c.AuthType == "" {
		switch {
		case c.Auth["username"] != "":
			c.AuthType = "password"
		case c.Auth["token"] != "" && c.Auth["endpoint"] != "":
			c.AuthType = "admin_token"
		case c.Auth["token"] != "":
			c.AuthType = "token"
		case c.Auth["application_credential_id"] != "" || c.Auth["application_credential_secret"] != "":
			c.AuthType = "v3applicationcredential"
		default:
			c.AuthType = "password"
		}
	}
	// default domain (osc_lib _auth_default_domain)
	dd := opts.s("default_domain")
	if v := str(cfg["default_domain"]); v != "" && !optsSeen(opts, "default_domain") {
		dd = v
	}
	if dd == "" {
		dd = env["default_domain"]
	}
	if dd == "" {
		dd = "default"
	}
	c.DefaultDom = dd
	if idv == "3" && !strings.HasPrefix(c.AuthType, "v2") {
		switch c.AuthType {
		case "password", "v3password", "v3totp":
			if c.Auth["project_domain_id"] == "" && c.Auth["project_domain_name"] == "" {
				c.Auth["project_domain_id"] = dd
			}
			if c.Auth["user_domain_id"] == "" && c.Auth["user_domain_name"] == "" {
				c.Auth["user_domain_id"] = dd
			}
		}
	}
	return c, nil
}

func optsSeen(o Options, k string) bool {
	b, _ := o["__seen_"+k].(bool)
	return b
}
