// Package cloud resolves cloud configuration (clouds.yaml, OS_* environment,
// command line), authenticates against Keystone and performs API requests.
package cloud

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Name       string
	AuthType   string
	Auth       map[string]string
	RegionName string
	Interface  string
	Verify     bool
	CACert     string
	Cert       string
	Key        string
	Endpoints  map[string]string
	DefaultDom string
}

// AuthKeys are the clouds.yaml "auth" keys, also accepted as OS_* and --os-*.
var AuthKeys = []string{
	"auth_url", "username", "user_id", "password", "project_name", "project_id",
	"user_domain_name", "user_domain_id", "project_domain_name", "project_domain_id",
	"domain_name", "domain_id", "token", "endpoint", "system_scope", "trust_id",
	"application_credential_id", "application_credential_name", "application_credential_secret",
	"passcode",
}

var nonAuthEnv = map[string]bool{
	"cloud": true, "auth_type": true, "region_name": true, "interface": true, "endpoint_type": true,
	"cacert": true, "cert": true, "key": true, "insecure": true, "default_domain": true,
	"client_config_file": true, "client_secure_file": true, "tenant_name": true, "tenant_id": true,
}

func configDirs() []string {
	var dirs []string
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, filepath.Join(x, "openstack"))
	} else if home, _ := os.UserHomeDir(); home != "" {
		dirs = append(dirs, filepath.Join(home, ".config", "openstack"))
	}
	return append(dirs, "/etc/openstack")
}

func loadYAML(names []string, env string) map[string]any {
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
		if yaml.Unmarshal(data, &m) == nil {
			return m
		}
	}
	return nil
}

func merge(dst, src map[string]any) map[string]any {
	if dst == nil {
		dst = map[string]any{}
	}
	for k, v := range src {
		if sv, ok := v.(map[string]any); ok {
			dv, _ := dst[k].(map[string]any)
			dst[k] = merge(dv, sv)
			continue
		}
		dst[k] = v
	}
	return dst
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func envOS() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "OS_") && v != "" {
			out[strings.ToLower(strings.TrimPrefix(k, "OS_"))] = v
		}
	}
	for a, k := range map[string]string{"tenant_name": "project_name", "tenant_id": "project_id", "endpoint_type": "interface"} {
		if v, ok := out[a]; ok && out[k] == "" {
			out[k] = v
		}
	}
	return out
}

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func cloudsYAML() map[string]any {
	return loadYAML([]string{"clouds.yaml", "clouds.yml"}, "OS_CLIENT_CONFIG_FILE")
}

// Clouds lists the names of the clouds of clouds.yaml.
func Clouds() []string {
	cs, _ := cloudsYAML()["clouds"].(map[string]any)
	return slices.Sorted(maps.Keys(cs))
}

// Load resolves the configuration. opts holds the global command line
// options (auth keys, "cloud", "region_name", ...).
func Load(opts map[string]string) (*Config, error) {
	env := envOS()
	cloudName := opts["cloud"]
	if cloudName == "" {
		cloudName = env["cloud"]
	}
	cfg := map[string]any{}
	if cloudName != "" {
		clouds := cloudsYAML()
		cs, _ := clouds["clouds"].(map[string]any)
		c, ok := cs[cloudName].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("cloud %q not found in clouds.yaml", cloudName)
		}
		prof := str(c["profile"])
		if prof == "" {
			prof = str(c["cloud"])
		}
		if prof != "" {
			public := loadYAML([]string{"clouds-public.yaml", "clouds-public.yml"}, "")
			for _, f := range []map[string]any{public, clouds} {
				ps, _ := f["public-clouds"].(map[string]any)
				if p, ok := ps[prof].(map[string]any); ok {
					cfg = merge(cfg, p)
				}
			}
		}
		cfg = merge(cfg, c)
		secure := loadYAML([]string{"secure.yaml", "secure.yml"}, "OS_CLIENT_SECURE_FILE")
		if ss, ok := secure["clouds"].(map[string]any); ok {
			if s, ok := ss[cloudName].(map[string]any); ok {
				cfg = merge(cfg, s)
			}
		}
	}
	c := &Config{Name: cloudName, Auth: map[string]string{}, Endpoints: map[string]string{}, Verify: true}
	for _, k := range append(AuthKeys, "tenant_name", "tenant_id") {
		if v := str(cfg[k]); v != "" {
			c.Auth[k] = v
		}
	}
	auth, _ := cfg["auth"].(map[string]any)
	for k, v := range auth {
		c.Auth[k] = str(v)
	}
	if cloudName == "" {
		for _, k := range AuthKeys {
			if v := env[k]; v != "" {
				c.Auth[k] = v
			}
		}
	}
	for _, k := range AuthKeys {
		if v := opts[k]; v != "" {
			c.Auth[k] = v
		}
	}
	if v := c.Auth["tenant_name"]; v != "" && c.Auth["project_name"] == "" {
		c.Auth["project_name"] = v
	}
	if v := c.Auth["tenant_id"]; v != "" && c.Auth["project_id"] == "" {
		c.Auth["project_id"] = v
	}
	get := func(key string) string {
		if v := opts[key]; v != "" {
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
	c.Interface = strings.TrimSuffix(strings.ToLower(get("interface")), "url")
	if c.Interface == "" {
		c.Interface = "public"
	}
	c.CACert = get("cacert")
	c.Cert = get("cert")
	c.Key = get("key")
	if v := str(cfg["verify"]); strings.EqualFold(v, "false") || truthy(env["insecure"]) || truthy(opts["insecure"]) {
		c.Verify = false
	}
	for k, v := range cfg {
		if s, ok := strings.CutSuffix(k, "_endpoint_override"); ok {
			c.Endpoints[s] = str(v)
		}
	}
	for k, v := range env {
		if s, ok := strings.CutSuffix(k, "_endpoint_override"); ok {
			c.Endpoints[s] = v
		}
	}
	if c.AuthType == "" {
		switch {
		case c.Auth["token"] != "" && c.Auth["endpoint"] != "":
			c.AuthType = "admin_token"
		case c.Auth["application_credential_id"] != "" || c.Auth["application_credential_secret"] != "":
			c.AuthType = "v3applicationcredential"
		case c.Auth["token"] != "" && c.Auth["username"] == "":
			c.AuthType = "token"
		default:
			c.AuthType = "password"
		}
	}
	if cloudName == "" && !builtinAuth(c.AuthType) {
		// Plugins may have their own options: pass them the other OS_* variables.
		for k, v := range env {
			if c.Auth[k] == "" && !nonAuthEnv[k] && !strings.HasSuffix(k, "_api_version") && !strings.HasSuffix(k, "_endpoint_override") {
				c.Auth[k] = v
			}
		}
	}
	c.DefaultDom = get("default_domain")
	if c.DefaultDom == "" {
		c.DefaultDom = "default"
	}
	switch c.AuthType {
	case "password", "v3password", "v3totp":
		if c.Auth["project_domain_id"] == "" && c.Auth["project_domain_name"] == "" {
			c.Auth["project_domain_id"] = c.DefaultDom
		}
		if c.Auth["user_domain_id"] == "" && c.Auth["user_domain_name"] == "" {
			c.Auth["user_domain_id"] = c.DefaultDom
		}
	}
	return c, nil
}
