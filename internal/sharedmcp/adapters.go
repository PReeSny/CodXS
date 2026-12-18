package sharedmcp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

// Deliberately narrow portable subset. Unknown fields never disappear on import.
var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,127}$`)
var secret = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY|(?:sk-|gh[pousr]_|github_pat_|xox[baprs]-)[a-z0-9_-]{8,}|eyJ[a-z0-9_-]{8,}\.|bearer\s+\S+|(?:token|password|passwd|secret|api[-_]?key|authorization|cookie|credential)[\s"'=:]+[^\s,]+|--(?:token|password|secret|api[-_]?key|header|auth)(?:\b|=)|[a-z][a-z0-9+.-]*://[^\s/]+@|https?://[^\s]*[?#]|[a-z0-9_=-]{48,})`)

func sensitive(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsRune(s, 0) || secret.MatchString(s)
}
func safeName(n string) bool {
	return len(n) <= 96 && serverName.MatchString(n) && filepath.IsLocal(n) && !strings.HasSuffix(n, ".") && !sensitive(n)
}
func reference(v any) bool {
	s, ok := v.(string)
	if !ok || !envName.MatchString(s) {
		return false
	}
	for _, prefix := range []string{"OPENAI_", "CODEX_", "CODXS_", "ANTIGRAVITY_", "CHATGPT_"} {
		if strings.HasPrefix(s, prefix) {
			return false
		}
	}
	return true
}
func foreignCommand(command, platform string) bool {
	if platform == "windows" {
		return strings.HasPrefix(command, "/")
	}
	lower := strings.ToLower(command)
	return len(command) > 2 && command[1] == ':' && (command[2] == '/' || command[2] == '\\') ||
		strings.HasPrefix(command, `\\`) || strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat")
}

var privateFlag = regexp.MustCompile(`(?i)^--?([a-z0-9]+[-_])*(key|token|password|secret|authorization|cookie|credentials?)(=|$)`)

func checkServer(value any) error {
	s, ok := value.(map[string]any)
	if !ok {
		return ErrFormat
	}
	_, http := s["url"]
	if _, cmd := s["command"]; cmd == http {
		return ErrFormat
	}
	for k, v := range s {
		switch k {
		case "url":
			raw, ok := v.(string)
			u, e := url.Parse(raw)
			if !ok || e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
				return ErrFormat
			}
			if u.User != nil || u.RawQuery != "" || u.Fragment != "" || sensitive(raw) {
				return ErrUnsafe
			}
		case "command":
			t, ok := v.(string)
			if !ok || strings.TrimSpace(t) == "" || sensitive(t) {
				return ErrUnsafe
			}
			if foreignCommand(t, runtime.GOOS) {
				return ErrPlatform
			}
		case "env_vars", "args":
			if http {
				return ErrFormat
			}
			b, _ := json.Marshal(v)
			var values []string
			if json.Unmarshal(b, &values) != nil || values == nil {
				return ErrFormat
			}
			for _, a := range values {
				if k == "env_vars" && !reference(a) || k == "args" && (sensitive(a) || privateFlag.MatchString(a)) {
					return ErrUnsafe
				}
			}
		case "bearer_token_env_var":
			if !http || !reference(v) {
				return ErrUnsafe
			}
		case "env_http_headers":
			headers, ok := v.(map[string]any)
			if !http || !ok {
				return ErrFormat
			}
			for key, ref := range headers {
				if !safeName(key) || !reference(ref) {
					return ErrUnsafe
				}
			}
		case "env", "http_headers", "token", "apiKey", "password":
			return ErrUnsafe
		case "enabled", "required":
			if _, ok := v.(bool); !ok {
				return ErrFormat
			}
		case "startup_timeout_sec", "tool_timeout_sec":
			switch n := v.(type) {
			case int64:
				if n <= 0 {
					return ErrFormat
				}
			case float64:
				if !(n > 0 && n < 1e9) {
					return ErrFormat
				}
			default:
				return ErrFormat
			}
		default:
			return ErrFormat
		}
	}
	return nil
}
func importServer(path, name string) (any, error) {
	b, err := regular(path)
	if err != nil {
		return nil, ErrStorage
	}
	var doc map[string]any
	var tableName string
	switch strings.ToLower(filepath.Ext(path)) {
	case ".toml":
		doc, err = parseDocument(b, "source")
		tableName = "mcp_servers"
	case ".json":
		err = json.Unmarshal(b, &doc)
		tableName = "mcpServers"
	default:
		return nil, ErrFormat
	}
	if err != nil {
		return nil, ErrFormat
	}
	servers := table(doc, tableName)
	if servers == nil {
		return nil, ErrFormat
	}
	server, ok := servers[name]
	if !ok {
		return nil, ErrMissing
	}
	if tableName == "mcpServers" {
		if err := adaptJSON(server); err != nil {
			return nil, err
		}
	}
	return server, checkServer(server)
}

// Convert portable JSON placeholders into names, never expand the environment.
func adaptJSON(raw any) error {
	d, ok := raw.(map[string]any)
	if !ok {
		return ErrFormat
	}
	if typ, ok := d["type"]; ok {
		if !(typ == "stdio" && d["command"] != nil || (typ == "http" || typ == "streamable-http") && d["url"] != nil) {
			return ErrFormat
		}
		delete(d, "type")
	}
	for _, k := range []string{"env", "headers"} {
		value, exists := d[k]
		if !exists {
			continue
		}
		fields, ok := value.(map[string]any)
		if !ok {
			return ErrFormat
		}
		vars := []string{}
		refs := map[string]any{}
		for name, v := range fields {
			s, ok := v.(string)
			if !ok || !strings.HasPrefix(s, "${") || !strings.HasSuffix(s, "}") || !reference(s[2:len(s)-1]) {
				return ErrUnsafe
			}
			ref := s[2 : len(s)-1]
			if k == "env" {
				if ref != name {
					return ErrFormat
				}
				vars = append(vars, name)
			} else {
				refs[name] = ref
			}
		}
		if k == "env" {
			if d["env_vars"] != nil {
				return ErrFormat
			}
			slices.Sort(vars)
			d["env_vars"] = vars
		} else {
			if d["env_http_headers"] != nil {
				return ErrFormat
			}
			d["env_http_headers"] = refs
		}
		delete(d, k)
	}
	return nil
}
