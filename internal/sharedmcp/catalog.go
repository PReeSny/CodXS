package sharedmcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

var serverName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)

// Endpoint edits never print a stored command, argument, header or URL.
func endpoint(spec string) (map[string]any, error) {
	var obj map[string]any
	if json.Unmarshal([]byte(spec), &obj) == nil && obj != nil {
		if err := checkServer(obj); err != nil {
			return nil, err
		}
		return obj, nil
	}
	var argv []string
	if json.Unmarshal([]byte(spec), &argv) == nil && len(argv) > 0 && strings.TrimSpace(argv[0]) != "" {
		return map[string]any{"command": argv[0], "args": argv[1:]}, nil
	}
	u, err := url.Parse(spec)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("expected an HTTP URL or a JSON argument array")
	}
	return map[string]any{"url": spec}, nil
}

// Rewrite only the selected table and its subtables, keeping other TOML
// byte-for-byte. Verify the parsed document before committing any change.
func changeTable(raw []byte, name string, next map[string]any) ([]byte, error) {
	var parser unstable.Parser
	parser.Reset(raw)
	start := 0
	skip := false
	var out bytes.Buffer
	for parser.NextExpression() {
		node := parser.Expression()
		if node.Kind != unstable.Table && node.Kind != unstable.ArrayTable {
			continue
		}
		keys := node.Key()
		if !keys.Next() {
			continue
		}
		first := keys.Node()
		offset := int(first.Raw.Offset)
		line := bytes.LastIndexByte(raw[:offset], '\n') + 1
		if !skip {
			out.Write(raw[start:line])
		}
		start = line
		skip = string(first.Data) == "mcp_servers" && keys.Next() && string(keys.Node().Data) == name
	}
	if err := parser.Error(); err != nil {
		return nil, err
	}
	if !skip {
		out.Write(raw[start:])
	}
	if next != nil {
		body, err := toml.Marshal(map[string]any{name: next})
		if err != nil {
			return nil, err
		}
		out.WriteByte('\n')
		for _, line := range bytes.Split(body, []byte("\n")) {
			if bytes.HasPrefix(line, []byte("[")) {
				line = append([]byte("[mcp_servers."), line[1:]...)
			}
			out.Write(line)
			out.WriteByte('\n')
		}
	}
	return out.Bytes(), nil
}

func Change(path, action, name, spec string, preview bool) error {
	if !serverName.MatchString(name) {
		return errors.New("invalid server name")
	}
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	doc, err := parseDocument(raw, path)
	if err != nil {
		return err
	}
	servers := table(doc, "mcp_servers")
	if servers == nil {
		if _, ok := doc["mcp_servers"]; ok {
			return errors.New("invalid catalog")
		}
		servers = map[string]any{}
		doc["mcp_servers"] = servers
	}
	if err := mutateServer(servers, action, name, spec); err != nil {
		return err
	}
	next, _ := servers[name].(map[string]any)
	data, err := changeTable(raw, name, next)
	if err != nil {
		return err
	}
	actual, err := parseDocument(data, path)
	if err != nil {
		return err
	}
	if len(servers) == 0 && table(actual, "mcp_servers") == nil {
		delete(doc, "mcp_servers")
	}
	// Normalize typed slices from endpoint() to the TOML decoder representation.
	expected, err := toml.Marshal(doc)
	if err != nil {
		return err
	}
	want, err := parseDocument(expected, path)
	if err != nil || !reflect.DeepEqual(want, actual) {
		return fmt.Errorf("unsupported catalog layout")
	}
	if preview {
		return nil
	}
	return atomicWrite(path, data, 0600)
}

func mutateServer(servers map[string]any, action, name, spec string) error {
	var err error
	old, exists := servers[name]
	if exists != (action != "create") {
		return errors.New("catalog entry conflict")
	}
	var next map[string]any
	switch action {
	case "create", "edit":
		next, err = endpoint(spec)
		if err != nil {
			return err
		}
		if exists {
			prev, ok := old.(map[string]any)
			if !ok {
				return errors.New("invalid entry")
			}
			if _, http := prev["url"]; http != (next["url"] != nil) {
				return errors.New("transport change requires removal")
			}
			for k, v := range prev {
				switch k {
				case "http_headers", "env_http_headers", "bearer_token_env_var", "env", "env_vars":
					if !reflect.DeepEqual(prev["url"], next["url"]) || !reflect.DeepEqual(prev["command"], next["command"]) {
						return errors.New("credential-bearing transports require explicit replacement")
					}
				}
				if k != "url" && k != "command" && k != "args" {
					next[k] = v
				}
			}
		}
		servers[name] = next
	case "drop":
		delete(servers, name)
	default:
		return errors.New("unknown action")
	}
	return nil
}
