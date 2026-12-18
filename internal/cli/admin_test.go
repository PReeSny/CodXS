package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/shirou/gopsutil/v4/process"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/gorilla/websocket"
	"os"
	"path/filepath"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestAdminOffline(t *testing.T) {
	root := setupCodXS(t)
	invokeCodXS(t, 0, "add", "one")
	invokeCodXS(t, 0, "bind", "one", root)
	if len(invokeCodXS(t, 0, "bindings")["bindings"].(object)) != 1 {
		t.Fatal("missing binding")
	}
	for _, op := range []string{"models", "limits", "usage", "account", "mcps"} {
		invokeCodXS(t, 2, op)
		invokeCodXS(t, 1, op, "missing")
		invokeCodXS(t, 1, op, "one")
	}
	invokeCodXS(t, 2, "daemon", "restart", "one")
	invokeCodXS(t, 1, "daemon", "status", "missing")
	if invokeCodXS(t, 0, "daemon", "status", "one")["running"] != false {
		t.Fatal("started daemon")
	}
}

func TestAutomationMCPCatalog(t *testing.T) {
	setupCodXS(t)
	home := t.TempDir()
	path := filepath.Join(home, "config.toml")
	original := []byte("# PRIVATE_MARKER\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	invokeCodXS(t, 0, "import", "--home", home, "external")
	invokeCodXS(t, 0, "add", "managed")
	shared, err := config.SharedMCPConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(shared), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(shared, []byte("[mcp_servers.demo]\ncommand='PRIVATE_MARKER'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invokeCodXS(t, 0, "mcp", "list")
	invokeCodXS(t, 1, "mcp", "preview", "external")
	invokeCodXS(t, 1, "mcp", "sync", "external")
	invokeCodXS(t, 0, "--dry-run", "mcp", "sync", "managed")
	invokeCodXS(t, 0, "mcp", "exclude", "external", "demo")
	invokeCodXS(t, 0, "mcp", "include", "external", "demo")
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) {
		t.Fatal("external write")
	}
	invokeCodXS(t, 0, "--dry-run", "mcp", "exclude", "managed", "demo")
	if invokeCodXS(t, 0, "mcp", "preview", "managed")["changed"] != true {
		t.Fatal("preview wrote changes")
	}
	if invokeCodXS(t, 0, "mcp", "sync", "managed")["changed"] != true || invokeCodXS(t, 0, "mcp", "sync", "managed")["changed"] != false {
		t.Fatal("sync not idempotent")
	}
	invokeCodXS(t, 0, "mcp", "exclude", "managed", "demo")
	if invokeCodXS(t, 0, "mcp", "preview", "managed")["changed"] != false {
		t.Fatal("missing exclusion")
	}
	invokeCodXS(t, 1, "mcp", "exclude", "managed", "missing")
}

func TestProfileQueryProjection(t *testing.T) {
	empty := make(chan struct{})
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var req struct {
				ID     json.RawMessage
				Method string
			}
			if conn.ReadJSON(&req) != nil {
				return
			}
			if len(req.ID) == 0 {
				continue
			}
			reply := "{}"
			switch req.Method {
			case "account/read":
				reply = `{"account":{"type":"chatgpt","planType":"plus","email":"PRIVATE_MARKER"}}`
			case "account/rateLimits/read":
				reply = `{"rateLimits":{"primary":{"usedPercent":42,"resetsAt":1700000000},"credits":{"balance":"PRIVATE_MARKER"}},"rateLimitsByLimitId":{"extra":{"secondary":{"usedPercent":62}}}}`
			}
			if req.Method == "account/rateLimits/read" {
				select {
				case <-empty:
					reply = "{}"
				default:
				}
			}
			if conn.WriteJSON(object{"id": req.ID, "result": json.RawMessage(reply)}) != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := appserver.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	data := object{}
	for _, op := range []string{"limits", "account"} {
		if err := (&App{expectedID: "fixture"}).queryProfile(ctx, c, op, data); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal(data)
	if err != nil || bytes.Contains(raw, []byte("PRIVATE_MARKER")) || data["additional_billing"] != "unknown" || data["authenticated"] != true || data["plan"] != "plus" || data["by_id"].(map[string]appserver.PublicQuota)["extra"].Secondary.Used != 62 || !bytes.Contains(raw, []byte("2023-11-14T22:13:20Z")) {
		t.Fatal("unexpected profile projection")
	}
	if _, ok := data["workspace"]; ok || data["type"] != "chatgpt" {
		t.Fatal("public account fields")
	}
	private := object{}
	if err := (&App{expectedID: "fixture", internalView: true}).queryProfile(ctx, c, "account", private); err != nil || private["email"] != "PRIVATE_MARKER" {
		t.Fatal("internal account")
	}
	if runtime.GOOS == "windows" {
		root := setupCodXS(t)
		p := invokeCodXS(t, 0, "add", "sample")
		dir := filepath.Join(root, "registry", "runtime", "app-server", "sample")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		proc, err := process.NewProcess(int32(os.Getpid()))
		if err != nil {
			t.Fatal(err)
		}
		created, err := proc.CreateTime()
		if err != nil {
			t.Fatal(err)
		}
		token := filepath.Join(dir, "capability.token")
		state, err := json.Marshal(appserver.State{Profile: "sample", Home: p["home"].(string), PID: os.Getpid(), Birth: strconv.FormatInt(created, 10), TokenFile: token, Endpoint: "ws" + strings.TrimPrefix(server.URL, "http")})
		if err != nil || os.WriteFile(token, []byte("fixture"), 0600) != nil || os.WriteFile(filepath.Join(dir, "state.json"), state, 0600) != nil {
			t.Fatal("daemon fixture")
		}
		id := p["id"].(string)
		account := invokeCodXS(t, 0, "account", "--id", id)
		if account["source"] != "daemon" || account["type"] != "chatgpt" || account["workspace"] != nil || account["email"] != nil {
			t.Fatal("daemon account by ID")
		}
		if invokeCodXS(t, 0, "limits", "--id", id)["additional_billing"] != "unknown" {
			t.Fatal("billing")
		}
		close(empty)
		invokeCodXS(t, 1, "limits", "--id", id)
	} else {
		close(empty)
	}
	if err := (&App{expectedID: "fixture"}).queryProfile(ctx, c, "limits", object{}); err != errNoLimits {
		t.Fatal("empty limits")
	}

}

func serveLimitsFixture(reply string) {
	page := 0
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req struct {
			ID     int
			Method string
		}
		if in.Decode(&req) != nil {
			return
		}
		if req.ID == 0 {
			continue
		}
		if log := os.Getenv("CODXS_TEST_CALLS"); log != "" {
			f, e := os.OpenFile(log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				return
			}
			f.WriteString(req.Method + "\n")
			f.Close()
		}
		var result any = object{}
		switch req.Method {
		case "account/read":
			result = object{"account": object{"type": "chatgpt", "planType": "plus", "email": "PRIVATE_MARKER", "workspaceName": "PRIVATE_MARKER"}}
		case "account/rateLimits/read":
			result = json.RawMessage(reply)
		case "model/list":
			page++
			result = object{"data": []object{{"id": "model"}}}
			if page == 1 {
				result.(object)["nextCursor"] = "next"
			}
		case "initialize", "account/login/start":
		default:
			return
		}
		if out.Encode(object{"id": req.ID, "result": result}) != nil {
			return
		}
	}
}

func TestLimitsBillingV1(t *testing.T) {
	setupCodXS(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	p := invokeCodXS(t, 0, "add", "sample")
	if err := os.WriteFile(filepath.Join(p["home"].(string), "auth.json"), []byte(`{"tokens":{"access_token":"synthetic-only","account_id":"test"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_TEST_LIMITS_RPC", "{}")
	for _, op := range []string{"account", "identity", "limits", "models"} {
		log := filepath.Join(t.TempDir(), "calls")
		t.Setenv("CODXS_TEST_CALLS", log)
		code := 0
		if op == "limits" {
			code = 1
		}
		d := invokeCodXS(t, code, op, "--id", p["id"].(string))
		if op == "account" && (d["authenticated"] != true || d["type"] != "chatgpt" || d["plan"] != "plus" || d["email"] != nil || d["workspace"] != nil) {
			t.Fatal("account projection")
		}
		calls, e := os.ReadFile(log)
		models := 0
		if op == "models" {
			models = 2
			if len(d["models"].([]any)) != 2 {
				t.Fatal("pagination")
			}
		}
		if e != nil || bytes.Count(calls, []byte("model/list")) != models || bytes.Contains(calls, []byte("rateLimits")) != (op == "limits") {
			t.Fatalf("%s: %s", op, calls)
		}
	}
	t.Setenv("CODXS_TEST_CALLS", "")
	read := func(reply string) object {
		t.Setenv("CODXS_TEST_LIMITS_RPC", reply)
		d := invokeCodXS(t, 0, "limits", "--id", p["id"].(string))
		if d["additional_billing"] != "unknown" || d["id"] != p["id"] || d["source"] != "temporary" {
			t.Fatal(d)
		}
		return d
	}
	d := read(`{"ordinaryUsageAllowed":false,"accountId":"PRIVATE_MARKER","rateLimits":{
 "limitId":"codex","primary":{"usedPercent":12},"planType":"business",
 "credits":{"hasCredits":false,"unlimited":false,"balance":"0"},
 "spendControlReached":true,"rateLimitReachedType":"workspace_member_usage_limit_reached",
 "individualLimit":{"unit":"usd","limit":"1.50","used":"1.50","remainingPercent":0,"resetsAt":123}},
 "rateLimitsByLimitId":{"other":{"credits":{"hasCredits":true,"unlimited":true,"balance":"23.40"},"spendControlReached":false}}}`)
	q := d["limits"].(object)
	c := q["credits"].(object)
	l := q["individual_limit"].(object)
	if d["ordinary_usage_allowed"] != false || q["id"] != "codex" ||
		q["primary"].(object)["used_percent"] != float64(12) || q["secondary"] != nil || q["plan_type"] != "business" {
		t.Fatal(d)
	}
	if c["has_credits"] != false || c["unlimited"] != false || c["balance"] != "0" {
		t.Fatal(c)
	}
	if q["spend_control_reached"] != true || q["rate_limit_reached_type"] != "workspace_member_usage_limit_reached" ||
		l["unit"] != "usd" || l["limit"] != "1.50" || l["used"] != "1.50" ||
		l["remaining_percent"] != float64(0) || l["resets_at"] != float64(123) {
		t.Fatal(q)
	}
	all := invokeCodXS(t, 0, "limits", "--all")
	row := all["profiles"].(object)["sample"].(object)
	other := row["by_id"].(object)["other"].(object)
	if row["additional_billing"] != "unknown" || other["credits"].(object)["balance"] != "23.40" || other["spend_control_reached"] != false || other["plan_type"] != nil {
		t.Fatal(row)
	}
	d = read(`{"rateLimits":{"primary":{"usedPercent":0},"credits":null,"futureBillingFlag":false}}`)
	q = d["limits"].(object)
	if d["ordinary_usage_allowed"] != nil || q["credits"] != nil || q["spend_control_reached"] != nil || q["individual_limit"] != nil || len(d["by_id"].(object)) != 0 {
		t.Fatal(d)
	}
	d = read(`{"rateLimits":{"planType":"unknown","credits":{"balance":"PRIVATE_MARKER","unlimited":null},"individualLimit":{"limit":"unlimited"}}}`)
	q = d["limits"].(object)
	c = q["credits"].(object)
	if c["has_credits"] != nil || c["balance"] != nil || c["unlimited"] != nil || q["individual_limit"].(object)["limit"] != "unlimited" {
		t.Fatal(d)
	}
}
