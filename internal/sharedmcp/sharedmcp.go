package sharedmcp

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	beginMarker = "# >>> codxs shared MCP servers (managed; do not edit)"
	endMarker   = "# <<< codxs shared MCP servers"
)

type Result struct {
	Changed        bool
	SharedServers  []string
	Inherited      []string
	LocalOverrides []string
	Excluded       []string
}

func ServerNames(sharedConfigPath string) ([]string, error) {
	servers, err := readServers(sharedConfigPath)
	if err != nil {
		return nil, err
	}
	return sortedKeys(servers), nil
}

// Sync copies shared MCP server definitions into a marked block in a profile's
// config.toml. Settings and comments outside that block are preserved. A
// profile-local server with the same name wins over the shared definition.
func Sync(sharedConfigPath, profileConfigPath string, excluded []string, write bool) (Result, error) {
	shared, err := readServers(sharedConfigPath)
	if err != nil {
		return Result{}, err
	}
	return syncServers(shared, profileConfigPath, excluded, write, false)
}

func syncServers(shared map[string]any, profileConfigPath string, excluded []string, write, recipient bool) (Result, error) {
	result := Result{SharedServers: sortedKeys(shared)}

	data, err := os.ReadFile(profileConfigPath)
	if err != nil {
		return result, err
	}
	base, hadManagedBlock, err := stripManagedBlock(data)
	if err != nil {
		return result, fmt.Errorf("invalid managed MCP block in %s: %w", profileConfigPath, err)
	}
	local, err := parseDocument(base, profileConfigPath)
	if err != nil {
		return result, err
	}
	localServers := table(local, "mcp_servers")
	excludedSet := make(map[string]bool, len(excluded))
	for _, name := range excluded {
		excludedSet[name] = true
	}

	inherited := make(map[string]any)
	for name, value := range shared {
		switch {
		case excludedSet[name]:
			result.Excluded = append(result.Excluded, name)
		case localServers != nil:
			if localValue, ok := localServers[name]; ok {
				if digestValue(localValue) != digestValue(value) {
					result.LocalOverrides = append(result.LocalOverrides, name)
				}
				continue
			}
			inherited[name] = value
		default:
			inherited[name] = value
		}
	}
	result.Inherited = sortedKeys(inherited)
	sort.Strings(result.LocalOverrides)
	sort.Strings(result.Excluded)
	if !hadManagedBlock && len(inherited) == 0 {
		return result, nil
	}

	if recipient && hadManagedBlock {
		// Only replace a verified CodXS block. Never silently drop a managed entry.
		all, e := parseDocument(data, profileConfigPath)
		if e != nil {
			return result, ErrConflict
		}
		old := map[string]any{}
		for k, v := range table(all, "mcp_servers") {
			if _, ok := localServers[k]; ok {
				continue
			}
			if _, ok := inherited[k]; !ok {
				return result, ErrConflict
			}
			old[k] = v
		}
		canonical, e := render(base, old)
		if e != nil || !bytes.Equal(canonical, data) {
			return result, ErrConflict
		}
	}
	desired, err := render(base, inherited)
	if err != nil {
		return result, err
	}
	if _, err := parseDocument(desired, profileConfigPath); err != nil {
		return result, fmt.Errorf("cannot merge shared MCP servers: %w", err)
	}
	result.Changed = !bytes.Equal(data, desired)
	if write && result.Changed {
		// Do not replace intervening edits made outside CodXS lock.
		if latest, e := regular(profileConfigPath); e != nil || !bytes.Equal(data, latest) {
			return result, ErrConflict
		}
		if err := atomicWrite(profileConfigPath, desired, 0o600); err != nil {
			return result, err
		}
	}
	return result, nil
}

func readServers(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	doc, err := parseDocument(data, path)
	if err != nil {
		return nil, err
	}
	servers := table(doc, "mcp_servers")
	if servers == nil {
		return map[string]any{}, nil
	}
	for name, value := range servers {
		if _, ok := value.(map[string]any); !ok {
			return nil, fmt.Errorf("invalid MCP server %q in %s: expected a table", name, path)
		}
	}
	return servers, nil
}

func parseDocument(data []byte, path string) (map[string]any, error) {
	doc := make(map[string]any)
	if len(bytes.TrimSpace(data)) == 0 {
		return doc, nil
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid TOML %s: %w", path, err)
	}
	return doc, nil
}

func table(doc map[string]any, key string) map[string]any {
	if raw, ok := doc[key]; ok {
		if value, ok := raw.(map[string]any); ok {
			return value
		}
	}
	return nil
}

func render(base []byte, servers map[string]any) ([]byte, error) {
	if len(servers) == 0 {
		return base, nil
	}
	body, err := toml.Marshal(map[string]any{"mcp_servers": servers})
	if err != nil {
		return nil, fmt.Errorf("encode shared MCP servers: %w", err)
	}
	if !bytes.HasSuffix(body, []byte("\n")) {
		body = append(body, '\n')
	}
	out := bytes.NewBuffer(nil)
	out.Write(base)
	joined := len(base) > 0 && base[len(base)-1] != '\n'
	if joined {
		out.WriteByte('\n')
	}
	fmt.Fprintf(out, "%s\n# hub-v1 %s %t\n", beginMarker, hash(body), joined)
	out.Write(body)
	out.WriteString(endMarker + "\n")
	return out.Bytes(), nil
}

func stripManagedBlock(data []byte) ([]byte, bool, error) {
	lines := bytes.SplitAfter(data, []byte("\n"))
	start, end := -1, -1
	for i, line := range lines {
		switch string(bytes.TrimSpace(line)) {
		case beginMarker:
			if start != -1 {
				return nil, false, errors.New("multiple begin markers")
			}
			start = i
		case endMarker:
			if end != -1 {
				return nil, false, errors.New("multiple end markers")
			}
			end = i
		}
	}
	if start < 0 && end < 0 {
		return data, false, nil
	}
	if start < 0 || end <= start {
		return nil, false, errors.New("unmatched marker")
	}
	before := bytes.Join(lines[:start], nil)
	bodyStart := start + 1
	if strings.HasPrefix(string(lines[start+1]), "# hub-v1 ") {
		bodyStart++
		fields := strings.Fields(string(lines[start+1]))
		if len(fields) != 4 || end < bodyStart || hash(bytes.Join(lines[bodyStart:end], nil)) != fields[2] || (fields[3] != "true" && fields[3] != "false") {
			return nil, false, ErrConflict
		}
		if fields[3] == "true" && len(bytes.Join(lines[end+1:], nil)) == 0 {
			before = bytes.TrimSuffix(before, []byte("\n"))
		}
	}
	// TOML editors can insert new tables before a trailing closing comment.
	// Even a matching digest (or a legacy block) cannot authorize their removal.
	doc, err := parseDocument(bytes.Join(lines[bodyStart:end], nil), "managed MCP block")
	if err != nil || len(doc) != 1 || table(doc, "mcp_servers") == nil {
		return nil, false, ErrConflict
	}
	return append(before, bytes.Join(lines[end+1:], nil)...), true, nil
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func atomicWrite(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".mcp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmp, perm)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
