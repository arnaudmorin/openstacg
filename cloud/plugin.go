package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var pluginName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

const pluginPrefix = "openstacg-auth-"

type pluginInput struct {
	AuthType   string            `json:"auth_type"`
	Auth       map[string]string `json:"auth"`
	RegionName string            `json:"region_name,omitempty"`
	Interface  string            `json:"interface,omitempty"`
	Verify     bool              `json:"verify"`
	CACert     string            `json:"cacert,omitempty"`
	Cert       string            `json:"cert,omitempty"`
	Key        string            `json:"key,omitempty"`
}

type pluginOutput struct {
	Token     string            `json:"token"`
	Body      map[string]any    `json:"body"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt string            `json:"expires_at"`
}

// authPlugin gets a token from the openstacg-auth-<type> program found in PATH.
// It reads the configuration as JSON on stdin and prints a pluginOutput.
func (s *Session) authPlugin(ctx context.Context) error {
	if !pluginName.MatchString(s.Cfg.AuthType) {
		return fmt.Errorf("auth type %q is not supported", s.Cfg.AuthType)
	}
	name := pluginPrefix + s.Cfg.AuthType
	path, err := exec.LookPath(name)
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("auth type %q is not supported (no %s program in PATH)", s.Cfg.AuthType, name)
	} else if err != nil {
		return err
	}
	c := s.Cfg
	in, _ := json.Marshal(pluginInput{c.AuthType, c.Auth, c.RegionName, c.Interface, c.Verify, c.CACert, c.Cert, c.Key})
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, os.Stderr
	if s.PluginStderr != nil {
		cmd.Stderr = s.PluginStderr
	}
	// A browser started by the plugin may keep its outputs open.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); ctx.Err() != nil {
		return fmt.Errorf("%s: %w", name, ctx.Err())
	} else if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return fmt.Errorf("%s: %v", name, err)
	}
	var o pluginOutput
	if err := json.Unmarshal(out.Bytes(), &o); err != nil || o.Token == "" {
		return fmt.Errorf("%s: no token in its output", name)
	}
	if t, ok := o.Body["token"].(map[string]any); ok {
		o.Body = t
	}
	s.setToken(o.Token, o.Body)
	s.mu.Lock()
	if t, err := time.Parse(time.RFC3339, o.ExpiresAt); err == nil && (s.expires.IsZero() || t.Before(s.expires)) {
		s.expires = t
	}
	s.authHeaders = o.Headers
	s.authURL = v3URL(c.Auth["auth_url"])
	s.cached = false
	s.mu.Unlock()
	s.saveCache()
	return nil
}

// v3URL turns a Keystone URL into its v3 endpoint, without version discovery.
func v3URL(u string) string {
	u = strings.TrimRight(u, "/")
	if strings.HasSuffix(u, "/v3") {
		return u
	}
	return strings.TrimSuffix(u, "/v2.0") + "/v3"
}
