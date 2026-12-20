package appserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/codex"
)

// TemporaryProfile runs only with an explicitly selected native binary. No
// refresh credential, original home, CLI login, daemon or inference request.
type TemporaryProfile struct {
	Plan          string `json:"-"`
	WorkspaceName string `json:"-"`
	Email         string `json:"-"`
	RateLimitsResponse
	Models []Model
}

type QueryFields struct {
	Limits, Models bool
}

func QueryTemporary(parent context.Context, token, account string, fields QueryFields) (TemporaryProfile, error) {
	var limits TemporaryProfile
	var failed error = codex.Communication
	exe := os.Getenv("CODXS_CODEX_BIN")
	if !filepath.IsAbs(exe) && exe != codex.PortableUnconfigured && exe != codex.NativeUnavailable {
		return limits, codex.Invalid
	}
	runner, err := codex.Find()
	if err != nil {
		return limits, err
	}
	if token == "" || account == "" {
		return limits, codex.Authentication
	}
	dir, err := os.MkdirTemp("", "codxs-query-")
	if err != nil {
		return limits, failed
	}
	// Windows can release handles shortly after the native process exits.
	defer func() {
		for i := 0; i < 8; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			if i < 7 {
				time.Sleep(125 * time.Millisecond)
			}
		}
		fmt.Fprintln(os.Stderr, "CodXS: temporary query cleanup incomplete")
	}()
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runner.Executable, "-c", "features.plugins=false", "-c", "features.remote_plugin=false", "-c", `cli_auth_credentials_store="ephemeral"`, "app-server", "--listen", "stdio://")
	cmd.Dir = dir
	for _, item := range codex.EnvWithCodexHome(os.Environ(), dir) {
		k, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(k) {
		case "RUST_LOG", "CODEX_LOG_DIR", "CHATGPT_BASE_URL", "CODEX_CHATGPT_BASE_URL":
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.Env = append(cmd.Env, "RUST_LOG=off")
	in, err := cmd.StdinPipe()
	if err != nil {
		return limits, failed
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return limits, failed
	}
	if cmd.Start() != nil {
		return limits, failed
	}
	defer func() {
		in.Close()
		timer := time.AfterFunc(time.Second, cancel)
		cmd.Wait()
		timer.Stop()
	}()
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 4<<20)
	rpc := func(id int, method string, params, dest any) bool {
		if enc.Encode(map[string]any{"id": id, "method": method, "params": params}) != nil {
			return false
		}
		for scan.Scan() {
			var msg struct {
				ID     *int
				Method string
				Result json.RawMessage
				Error  *RPCError
			}
			if json.Unmarshal(scan.Bytes(), &msg) != nil {
				return false
			}
			if msg.ID == nil {
				continue
			}
			if *msg.ID == id && msg.Error != nil {
				failed = QueryProblem(msg.Error)
				return false
			}
			return msg.Method == "" && *msg.ID == id && len(msg.Result) > 0 && string(msg.Result) != "null" && (dest == nil || json.Unmarshal(msg.Result, dest) == nil)
		}
		return false
	}
	info := map[string]any{"clientInfo": map[string]string{"name": "codxs", "version": "1"}, "capabilities": map[string]bool{"experimentalApi": true}}
	login := map[string]string{"type": "chatgptAuthTokens", "accessToken": token, "chatgptAccountId": account}
	var a AccountResponse
	if !rpc(1, "initialize", info, nil) || enc.Encode(map[string]string{"method": "initialized"}) != nil ||
		!rpc(2, "account/login/start", login, nil) || !rpc(3, "account/read", map[string]bool{"refreshToken": false}, &a) {
		return TemporaryProfile{}, failed
	}
	if a.Account == nil || a.Account.Type != "chatgpt" {
		return TemporaryProfile{}, codex.Authentication
	}
	limits.WorkspaceName = a.Account.WorkspaceName
	limits.Email = a.Account.Email
	limits.Plan = a.Account.PlanType
	// A quota outage does not invalidate a successful identity lookup.
	var measured RateLimitsResponse
	if fields.Limits {
		if rpc(4, "account/rateLimits/read", nil, &measured) {
			limits.RateLimitsResponse = measured
		} else if !fields.Models || failed != codex.Communication {
			return TemporaryProfile{}, failed
		}
	}
	if !fields.Models {
		return limits, nil
	}
	var page struct {
		Data []Model
		Next string `json:"nextCursor"`
	}
	params := map[string]any{"includeHidden": false, "limit": 100}
	seen := map[string]bool{}
	for id := 5; id < 25; id++ {
		page.Data = nil
		page.Next = ""
		if !rpc(id, "model/list", params, &page) || page.Data == nil || seen[page.Next] {
			break
		}
		limits.Models = append(limits.Models, page.Data...)
		if page.Next == "" {
			return limits, nil
		}
		seen[page.Next] = true
		params["cursor"] = page.Next
	}
	limits.Models = nil
	if !fields.Limits {
		return limits, failed
	}
	return limits, nil
}

// Keep provider payloads out of user-visible errors.
func QueryProblem(err error) codex.Problem {
	var problem codex.Problem
	if errors.As(err, &problem) {
		return problem
	}
	var rpc *RPCError
	if errors.As(err, &rpc) {
		m := strings.ToLower(rpc.Message)
		for _, s := range []string{"session expired", "session has expired", "token expired", "token has expired", "token_expired", "session_expired", "expired token"} {
			if strings.Contains(m, s) {
				return codex.Expired
			}
		}
		if rpc.Code == 401 || strings.Contains(m, "unauthorized") || strings.Contains(m, "invalid_token") || strings.Contains(m, "authentication failed") || strings.Contains(m, "not logged in") || strings.Contains(m, "not authenticated") {
			return codex.Authentication
		}
	}
	return codex.Communication
}
