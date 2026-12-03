package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/actionlog"
)

type rig struct {
	h        http.Handler
	log      *actionlog.Log
	presses  []string
	motion   Motion
	mechanic bool
	lights   map[int]bool
}

func newRig(t *testing.T) *rig {
	t.Helper()
	l, err := actionlog.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{log: l, motion: Motion{Known: true}, lights: map[int]bool{}}
	d := Deps{
		Status: func() any { return map[string]any{"supply": "truck"} },
		House:  func() (float64, float64) { return 1000, 80 },
		Recent: l.Recent,
		Fob: func(_ context.Context, a string) (string, error) {
			r.presses = append(r.presses, a)
			return a + " done", nil
		},
		SetLight:    func(ch int, on bool, _ int) error { r.lights[ch] = on; return nil },
		Hotspot:     func(on, guests bool) error { return nil },
		SetMechanic: func(on bool) error { r.mechanic = on; return nil },
	}
	r.h = Handler(Options{
		Tools: AtlasTools(d),
		Caller: func(tok string) (Caller, bool) {
			switch tok {
			case "owner-tok":
				return Caller{Name: "phone", Role: Owner}, true
			case "read-tok":
				return Caller{Name: "faith", Role: Read}, true
			}
			return Caller{}, false
		},
		Motion:   func() Motion { return r.motion },
		Mechanic: func() bool { return r.mechanic },
		Log:      l,
		Origins:  []string{"http://atlas.local"},
	})
	return r
}

func (r *rig) rpc(t *testing.T, tok, method string, params any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest("POST", "/mcp", bytes.NewReader(body))
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// call runs a tool and returns its text and isError.
func (r *rig) call(t *testing.T, tok, name string, args map[string]any) (string, bool) {
	t.Helper()
	_, out := r.rpc(t, tok, "tools/call", map[string]any{"name": name, "arguments": args})
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("%s: no result: %v", name, out)
	}
	c := res["content"].([]any)[0].(map[string]any)
	return c["text"].(string), res["isError"].(bool)
}

func toolNames(out map[string]any) []string {
	var n []string
	for _, t := range out["result"].(map[string]any)["tools"].([]any) {
		n = append(n, t.(map[string]any)["name"].(string))
	}
	return n
}

func TestMCP_NeedsToken(t *testing.T) {
	r := newRig(t)
	if code, _ := r.rpc(t, "", "tools/list", nil); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := r.rpc(t, "wrong", "tools/list", nil); code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", code)
	}
}

func TestMCP_RefusesOtherOrigins(t *testing.T) {
	r := newRig(t)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer owner-tok")
	req.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("origin: %d", w.Code)
	}
}

func TestMCP_Initialize(t *testing.T) {
	r := newRig(t)
	_, out := r.rpc(t, "read-tok", "initialize", map[string]any{"protocolVersion": "2025-03-26"})
	res := out["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" {
		t.Fatalf("version: %v", res["protocolVersion"])
	}
	_, out = r.rpc(t, "read-tok", "initialize", map[string]any{"protocolVersion": "1999-01-01"})
	if out["result"].(map[string]any)["protocolVersion"] != Version {
		t.Fatal("unknown version should get ours")
	}
}

func TestMCP_ReadTokenSeesOnlyReads(t *testing.T) {
	r := newRig(t)
	_, out := r.rpc(t, "read-tok", "tools/list", nil)
	names := toolNames(out)
	for _, n := range names {
		if n == "fob" || n == "lights_set" {
			t.Fatalf("read token sees %s", n)
		}
	}
	_, out = r.rpc(t, "read-tok", "tools/call", map[string]any{"name": "fob", "arguments": map[string]any{"action": "start", "confirm": true}})
	if out["error"] == nil || len(r.presses) != 0 {
		t.Fatalf("read token called fob: %v %v", out, r.presses)
	}
	if txt, isErr := r.call(t, "read-tok", "truck_status", nil); isErr || !strings.Contains(txt, "truck") {
		t.Fatalf("status: %s", txt)
	}
}

func TestMCP_ChangeNeedsConfirm(t *testing.T) {
	r := newRig(t)
	_, out := r.rpc(t, "owner-tok", "tools/list", nil)
	var fob map[string]any
	for _, tl := range out["result"].(map[string]any)["tools"].([]any) {
		if tl.(map[string]any)["name"] == "fob" {
			fob = tl.(map[string]any)
		}
	}
	req := fob["inputSchema"].(map[string]any)["required"].([]any)
	if req[len(req)-1] != "confirm" {
		t.Fatalf("confirm not required: %v", req)
	}
	txt, isErr := r.call(t, "owner-tok", "fob", map[string]any{"action": "lock"})
	if !isErr || !strings.Contains(txt, "confirm") || len(r.presses) != 0 {
		t.Fatalf("no confirm: %s %v", txt, r.presses)
	}
	if txt, isErr = r.call(t, "owner-tok", "fob", map[string]any{"action": "lock", "confirm": true}); isErr {
		t.Fatal(txt)
	}
	if len(r.presses) != 1 {
		t.Fatalf("presses: %v", r.presses)
	}
}

func TestMCP_NoStartWhileMovingOrUnknown(t *testing.T) {
	r := newRig(t)
	r.motion = Motion{MPH: 35, Known: true}
	txt, isErr := r.call(t, "owner-tok", "fob", map[string]any{"action": "start", "confirm": true})
	if !isErr || !strings.Contains(txt, "moving") {
		t.Fatalf("moving: %s", txt)
	}
	r.motion = Motion{}
	txt, isErr = r.call(t, "owner-tok", "fob", map[string]any{"action": "start", "confirm": true})
	if !isErr || !strings.Contains(txt, "can't tell") {
		t.Fatalf("unknown: %s", txt)
	}
	// Locking isn't blocked while moving.
	r.motion = Motion{MPH: 35, Known: true}
	if txt, isErr = r.call(t, "owner-tok", "fob", map[string]any{"action": "lock", "confirm": true}); isErr {
		t.Fatal(txt)
	}
	r.motion = Motion{MPH: 0, Known: true}
	if txt, isErr = r.call(t, "owner-tok", "fob", map[string]any{"action": "start", "confirm": true}); isErr {
		t.Fatal(txt)
	}
	if strings.Join(r.presses, ",") != "lock,start" {
		t.Fatalf("presses: %v", r.presses)
	}
}

func TestMCP_MechanicModeOnlySafeDirection(t *testing.T) {
	r := newRig(t)
	if txt, isErr := r.call(t, "owner-tok", "mechanic_mode_on", map[string]any{"confirm": true}); isErr {
		t.Fatal(txt)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		ok   bool
	}{
		{"fob", map[string]any{"action": "start"}, false},
		{"fob", map[string]any{"action": "unlock_all"}, false},
		{"fob", map[string]any{"action": "lock"}, true},
		{"lights_set", map[string]any{"channel": 0, "on": true}, false},
		{"lights_set", map[string]any{"channel": 0, "on": false}, true},
		{"hotspot", map[string]any{"on": true}, false},
	} {
		c.args["confirm"] = true
		txt, isErr := r.call(t, "owner-tok", c.tool, c.args)
		if isErr == c.ok {
			t.Errorf("%s %v: ok=%v want %v (%s)", c.tool, c.args, !isErr, c.ok, txt)
		}
	}
	if strings.Join(r.presses, ",") != "lock" {
		t.Fatalf("presses: %v", r.presses)
	}
	_, out := r.rpc(t, "owner-tok", "tools/list", nil)
	for _, n := range toolNames(out) {
		if strings.Contains(n, "mechanic") && n != "mechanic_mode_on" {
			t.Fatalf("an agent can turn mechanic mode off: %s", n)
		}
	}
}

func TestMCP_EveryCallIsLogged(t *testing.T) {
	r := newRig(t)
	r.call(t, "read-tok", "truck_status", nil)
	r.call(t, "owner-tok", "fob", map[string]any{"action": "start"})                                // no confirm
	r.call(t, "owner-tok", "lights_set", map[string]any{"channel": 2, "on": true, "confirm": true}) // done
	es, err := r.log.Recent(10)
	if err != nil || len(es) != 3 {
		t.Fatalf("entries: %v %v", es, err)
	}
	if es[0].Tool != "lights_set" || !es[0].OK || !es[0].Change || es[0].Who != "phone" {
		t.Fatalf("newest: %+v", es[0])
	}
	if strings.Contains(string(es[0].Args), "confirm") {
		t.Fatalf("confirm logged: %s", es[0].Args)
	}
	if es[1].OK || !strings.Contains(es[1].Why, "confirm") {
		t.Fatalf("refusal: %+v", es[1])
	}
	if es[2].Who != "faith" || es[2].Role != "read" || es[2].Change {
		t.Fatalf("read: %+v", es[2])
	}
	txt, _ := r.call(t, "read-tok", "action_log", map[string]any{"n": 2})
	if !strings.Contains(txt, "lights_set") {
		t.Fatalf("action_log tool: %s", txt)
	}
}

func TestMCP_SecretsStayOutOfTheLog(t *testing.T) {
	l, _ := actionlog.Open(filepath.Join(t.TempDir(), "a.jsonl"))
	h := Handler(Options{
		Tools: []Tool{{Name: "wifi_pass", Change: true, Secret: []string{"password"},
			Run: func(context.Context, Args) (any, error) { return "done", nil }}},
		Caller: func(string) (Caller, bool) { return Caller{Name: "phone", Role: Owner}, true },
		Log:    l,
	})
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"wifi_pass","arguments":{"password":"hunter22hunter","confirm":true}}}`
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer x")
	h.ServeHTTP(httptest.NewRecorder(), req)
	es, _ := l.Recent(1)
	if len(es) != 1 || strings.Contains(string(es[0].Args), "hunter") {
		t.Fatalf("secret in log: %+v", es)
	}
}

func TestMCP_EnergyCheckUsesCode(t *testing.T) {
	r := newRig(t)
	txt, isErr := r.call(t, "read-tok", "energy_check", map[string]any{"watts": 50, "hours": 10})
	if isErr || !strings.Contains(txt, `"Percent":50`) || !strings.Contains(txt, `"LeftPct":30`) {
		t.Fatalf("energy: %s", txt)
	}
}

func TestMCP_NotificationGets202(t *testing.T) {
	r := newRig(t)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Authorization", "Bearer read-tok")
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("notification: %d", w.Code)
	}
}
