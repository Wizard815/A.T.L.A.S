// Package mcp lets any AI that speaks MCP (FAITH, Hermes, the phone's offline
// brain, Claude) use Atlas through one tool list at POST /mcp (docs/agents.md).
//
// The rules are code, not prompts: a read token sees only reading tools;
// changing tools need an owner token and "confirm": true; some are refused
// while the truck moves (or when Atlas can't tell); mechanic mode refuses
// everything but the safe direction. Every call, done or refused, goes to
// the action log.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/actionlog"
)

// Role is what a token may do.
type Role int

const (
	// Read sees and calls reading tools only.
	Read Role = iota + 1
	// Owner can also call changing tools.
	Owner
)

func (r Role) String() string {
	if r == Owner {
		return "owner"
	}
	return "read"
}

// Caller is who sent a request.
type Caller struct {
	Name string // token name: "faith", "phone", "hermes"
	Role Role
}

// Args are a tool call's arguments.
type Args map[string]any

// Tool is one thing an agent can do.
type Tool struct {
	Name        string
	Description string
	// Props are the JSON Schema properties; Required names the needed ones.
	// Changing tools get a "confirm" property added.
	Props    map[string]any
	Required []string
	// Change marks a tool that changes something: owner only, confirm, log.
	Change bool
	// BlockMoving says whether this call is refused while the truck moves.
	// Nil: never.
	BlockMoving func(Args) bool
	// SafeInMechanic says whether this call still runs in mechanic mode
	// (locking, turning things off). Nil: refused, if Change.
	SafeInMechanic func(Args) bool
	// Secret names arguments left out of the action log.
	Secret []string
	Run    func(ctx context.Context, a Args) (any, error)
}

// Motion is the truck's speed, if Atlas knows it.
type Motion struct {
	MPH   float64
	Known bool // false: no fresh OBD2 or GPS speed
}

// Options wire the endpoint to truckd.
type Options struct {
	Tools []Tool
	// Caller checks the Bearer token. false: 401.
	Caller func(token string) (Caller, bool)
	// Motion gives the latest speed. Nil: always unknown, so moving-blocked
	// tools are always refused.
	Motion func() Motion
	// Mechanic says whether mechanic mode is on. Nil: off.
	Mechanic func() bool
	// Log records every tool call. Nil: nothing is kept (tests only).
	Log *actionlog.Log
	// MovingMPH is the speed above which the truck counts as moving. 0 means 2.
	MovingMPH float64
	// Origins lists browser origins allowed to call (DNS rebinding guard).
	// A request with any other Origin header is refused.
	Origins []string
	Now     func() time.Time
}

// Version is the MCP protocol revision this server speaks.
const Version = "2025-06-18"

var versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Handler serves MCP's Streamable HTTP transport, JSON answers only, at the
// path it is mounted on.
func Handler(o Options) http.Handler {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.MovingMPH == 0 {
		o.MovingMPH = 2
	}
	tools := map[string]Tool{}
	for _, t := range o.Tools {
		tools[t.Name] = t
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if org := r.Header.Get("Origin"); org != "" && !slices.Contains(o.Origins, org) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "POST only; Atlas doesn't stream", http.StatusMethodNotAllowed)
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		var c Caller
		if ok && tok != "" && o.Caller != nil {
			c, ok = o.Caller(tok)
		} else {
			ok = false
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="atlas"`)
			http.Error(w, "an Atlas token is needed (Authorization: Bearer)", http.StatusUnauthorized)
			return
		}
		var req request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		if err := dec.Decode(&req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
			reply(w, response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "send one JSON-RPC 2.0 message"}})
			return
		}
		if len(req.ID) == 0 { // a notification: nothing to answer
			w.WriteHeader(http.StatusAccepted)
			return
		}
		res, rerr := o.handle(r.Context(), c, tools, req)
		reply(w, response{JSONRPC: "2.0", ID: req.ID, Result: res, Error: rerr})
	})
}

func reply(w http.ResponseWriter, r response) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(r)
}

func (o Options) handle(ctx context.Context, c Caller, tools map[string]Tool, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := Version
		if slices.Contains(versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "atlas-truckd", "version": "0.1.0"},
			"instructions": "Atlas is a truck. Reading tools are free to use. " +
				"Changing tools need confirm: true, and you must ask the owner in words before setting it. " +
				"Some are refused while the truck moves or in mechanic mode; tell the owner the reason you get back.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		var list []map[string]any
		for _, t := range o.Tools {
			if t.Change && c.Role != Owner {
				continue
			}
			list = append(list, describe(t))
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments Args   `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "arguments must be a JSON object"}
		}
		t, ok := tools[p.Name]
		if !ok || (t.Change && c.Role != Owner) {
			return nil, &rpcError{-32602, "no tool named " + p.Name}
		}
		if p.Arguments == nil {
			p.Arguments = Args{}
		}
		return o.call(ctx, c, t, p.Arguments), nil
	}
	return nil, &rpcError{-32601, "Atlas doesn't do " + req.Method}
}

func describe(t Tool) map[string]any {
	props := map[string]any{}
	for k, v := range t.Props {
		props[k] = v
	}
	req := append([]string{}, t.Required...)
	if t.Change {
		props["confirm"] = map[string]any{"type": "boolean", "description": "true only after the owner said yes to this exact change"}
		req = append(req, "confirm")
	}
	schema := map[string]any{"type": "object", "properties": props}
	if len(req) > 0 {
		schema["required"] = req
	}
	return map[string]any{
		"name": t.Name, "description": t.Description, "inputSchema": schema,
		"annotations": map[string]any{"readOnlyHint": !t.Change, "destructiveHint": t.Change},
	}
}

// refusal is a reason the guard gives, shown to the agent as is.
type refusal string

func (r refusal) Error() string { return string(r) }

// guard checks the safety rules before a changing tool runs.
func (o Options) guard(t Tool, a Args) error {
	for _, k := range t.Required {
		if _, ok := a[k]; !ok {
			return refusal("missing " + k)
		}
	}
	if !t.Change {
		return nil
	}
	if b, _ := a["confirm"].(bool); !b {
		return refusal("Ask the owner first, then call again with confirm: true.")
	}
	if o.Mechanic != nil && o.Mechanic() && (t.SafeInMechanic == nil || !t.SafeInMechanic(a)) {
		return refusal("Mechanic mode is on: Atlas only locks and turns things off until the owner turns it off on the dashboard or the switch.")
	}
	if t.BlockMoving != nil && t.BlockMoving(a) {
		m := Motion{}
		if o.Motion != nil {
			m = o.Motion()
		}
		if !m.Known {
			return refusal("Atlas can't tell whether the truck is moving (no OBD2 or GPS speed), so it won't do that.")
		}
		if m.MPH > o.MovingMPH {
			return refusal(fmt.Sprintf("The truck is moving (%.0f mph); that waits until it's parked.", m.MPH))
		}
	}
	return nil
}

func (o Options) call(ctx context.Context, c Caller, t Tool, a Args) map[string]any {
	start := o.Now()
	e := actionlog.Entry{TS: start, Who: c.Name, Role: c.Role.String(), Tool: t.Name, Change: t.Change, Args: logArgs(a, t.Secret)}
	var out any
	err := o.guard(t, a)
	if err == nil {
		out, err = t.Run(ctx, a)
	}
	text := ""
	if err == nil {
		switch v := out.(type) {
		case string:
			text = v
		default:
			b, _ := json.Marshal(v)
			text = string(b)
		}
		e.OK, e.Result = true, text
	} else {
		text = err.Error()
		var rf refusal
		if !errors.As(err, &rf) {
			text = "That didn't work: " + text
		}
		e.Why = text
	}
	e.Ms = o.Now().Sub(start).Milliseconds()
	if o.Log != nil {
		if _, lerr := o.Log.Add(e); lerr != nil && t.Change {
			// A change that can't be logged still happened; say so.
			text += " (not written to the action log: " + lerr.Error() + ")"
		}
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": err != nil,
	}
}

func logArgs(a Args, secret []string) json.RawMessage {
	c := Args{}
	for k, v := range a {
		if k == "confirm" {
			continue
		}
		if slices.Contains(secret, k) {
			v = "(hidden)"
		}
		c[k] = v
	}
	if len(c) == 0 {
		return nil
	}
	b, _ := json.Marshal(c)
	return b
}

// Str, Bool, Num and Int read arguments; missing or wrong types give the zero
// value and false.
func Str(a Args, k string) (string, bool) { v, ok := a[k].(string); return v, ok }

// Bool reads a boolean argument.
func Bool(a Args, k string) (bool, bool) { v, ok := a[k].(bool); return v, ok }

// Num reads a number argument.
func Num(a Args, k string) (float64, bool) { v, ok := a[k].(float64); return v, ok }

// Int reads a whole-number argument.
func Int(a Args, k string) (int, bool) {
	v, ok := a[k].(float64)
	if !ok || v != float64(int(v)) {
		return 0, false
	}
	return int(v), true
}

// Is gives a check for SafeInMechanic and BlockMoving: argument k is one of vals.
func Is(k string, vals ...any) func(Args) bool {
	return func(a Args) bool { return slices.Contains(vals, a[k]) }
}

// Always is a check that is always true.
func Always(Args) bool { return true }
