package mcp

import (
	"context"
	"slices"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/actionlog"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/power"
)

// Deps are truckd's hooks for the Atlas tool list. A nil hook leaves its
// tool out, so a truck without a module offers no tool for it.
type Deps struct {
	Status    func() any // the owner's dashboard snapshot, without logs
	Weather   func() any
	Water     func() any
	MeshNodes func() any
	Lights    func() any
	// House is the house battery's usable Wh and its charge now (%).
	House func() (wh, pct float64)
	// Recent is the action log's newest entries.
	Recent func(n int) ([]actionlog.Entry, error)

	SetLight    func(ch int, on bool, level int) error
	Fob         func(ctx context.Context, action string) (string, error)
	Hotspot     func(on, guests bool) error
	ShareMode   func(on bool, minutes int) error
	Emergency   func(on bool) error
	SyncNow     func() error
	SetMechanic func(on bool) error
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func read(name, desc string, f func() any) Tool {
	return Tool{Name: name, Description: desc, Run: func(context.Context, Args) (any, error) { return f(), nil }}
}

// AtlasTools is the tool list truckd serves (docs/agents.md).
func AtlasTools(d Deps) []Tool {
	var ts []Tool
	if d.Status != nil {
		ts = append(ts, read("truck_status", "Atlas right now: power source and batteries, uplink, sync, 4G data, links and mods, with warnings in words.", d.Status))
	}
	if d.Weather != nil {
		ts = append(ts, read("weather", "Weather at the truck: its own sensors plus the saved forecast (may be old with no signal; check its age).", d.Weather))
	}
	if d.Water != nil {
		ts = append(ts, read("water", "Water tanks: litres, use per day, days left.", d.Water))
	}
	if d.MeshNodes != nil {
		ts = append(ts, read("mesh_nodes", "Meshtastic nodes (friends, packs): last place, distance, battery, when heard.", d.MeshNodes))
	}
	if d.Lights != nil {
		ts = append(ts, read("lights", "Light channels: number, name, on, level, and any speed lock.", d.Lights))
	}
	if d.House != nil {
		ts = append(ts, Tool{
			Name:        "energy_check",
			Description: "Battery maths, done by code: how much of the house battery running a load takes. Use it instead of working it out yourself.",
			Props: map[string]any{
				"watts": prop("number", "the load in watts"),
				"hours": prop("number", "how long it runs"),
				"ac":    prop("boolean", "true if it's plugged into an AC outlet (inverter losses)"),
			},
			Required: []string{"watts", "hours"},
			Run: func(_ context.Context, a Args) (any, error) {
				w, _ := Num(a, "watts")
				h, _ := Num(a, "hours")
				ac, _ := Bool(a, "ac")
				wh, pct := d.House()
				return power.Energy(w, h, wh, ac, pct)
			},
		})
	}
	if d.Recent != nil {
		ts = append(ts, Tool{
			Name:        "action_log",
			Description: "The last tool calls agents made on Atlas, done or refused, newest first.",
			Props:       map[string]any{"n": prop("integer", "how many, 1 to 50 (default 20)")},
			Run: func(_ context.Context, a Args) (any, error) {
				n, ok := Int(a, "n")
				if !ok || n < 1 || n > 50 {
					n = 20
				}
				return d.Recent(n)
			},
		})
	}

	if d.SetLight != nil {
		ts = append(ts, Tool{
			Name:        "lights_set",
			Description: "Turn a light channel on or off. Some channels stay off above road speed; Atlas says so.",
			Props: map[string]any{
				"channel": prop("integer", "channel number from the lights tool"),
				"on":      prop("boolean", "on or off"),
				"level":   prop("integer", "0 to 100 for dimmable channels; 0 means full"),
			},
			Required:       []string{"channel", "on"},
			Change:         true,
			SafeInMechanic: Is("on", false),
			Run: func(_ context.Context, a Args) (any, error) {
				ch, ok := Int(a, "channel")
				on, ok2 := Bool(a, "on")
				if !ok || !ok2 {
					return nil, refusal("channel must be a whole number and on true or false")
				}
				lvl, _ := Int(a, "level")
				if err := d.SetLight(ch, on, lvl); err != nil {
					return nil, refusal(err.Error())
				}
				return "done", nil
			},
		})
	}
	if d.Fob != nil {
		acts := []string{"start", "lock", "unlock_driver", "unlock_all"}
		ts = append(ts, Tool{
			Name: "fob",
			Description: "Press the truck's key fob: remote start, lock or unlock. The truck's own remote start does the starting " +
				"(Park, hood closed, its own run time); Lil_Guy adds its start rules. Start is refused while moving.",
			Props: map[string]any{
				"action": map[string]any{"type": "string", "enum": acts},
			},
			Required:       []string{"action"},
			Change:         true,
			BlockMoving:    Is("action", "start"),
			SafeInMechanic: Is("action", "lock"),
			Run: func(ctx context.Context, a Args) (any, error) {
				act, _ := Str(a, "action")
				if !slices.Contains(acts, act) {
					return nil, refusal("action is start, lock, unlock_driver or unlock_all")
				}
				return d.Fob(ctx, act)
			},
		})
	}
	if d.Hotspot != nil {
		ts = append(ts, Tool{
			Name:        "hotspot",
			Description: "Share the truck's 4G on its Wi-Fi. guests lets the Truck-Share network use it too. Uses the monthly data.",
			Props: map[string]any{
				"on":     prop("boolean", "on or off"),
				"guests": prop("boolean", "Truck-Share guests get internet too"),
			},
			Required:       []string{"on"},
			Change:         true,
			SafeInMechanic: Is("on", false),
			Run: func(_ context.Context, a Args) (any, error) {
				on, _ := Bool(a, "on")
				g, _ := Bool(a, "guests")
				return "done", d.Hotspot(on, g)
			},
		})
	}
	if d.ShareMode != nil {
		ts = append(ts, Tool{
			Name:        "share_mode",
			Description: "Truck Share guest mode (files for friends on the Truck-Share Wi-Fi). minutes 0 = until turned off, at most 720.",
			Props: map[string]any{
				"on":      prop("boolean", "on or off"),
				"minutes": prop("integer", "0 to 720"),
			},
			Required:       []string{"on"},
			Change:         true,
			SafeInMechanic: Is("on", false),
			Run: func(_ context.Context, a Args) (any, error) {
				on, _ := Bool(a, "on")
				m, _ := Int(a, "minutes")
				if m < 0 || m > 720 {
					return nil, refusal("minutes is 0 to 720")
				}
				return "done", d.ShareMode(on, m)
			},
		})
	}
	if d.Emergency != nil {
		ts = append(ts, Tool{
			Name:           "emergency_mode",
			Description:    "Emergency mode: keep Atlas checking in on short wakes below 15 % battery, down to 3 %.",
			Props:          map[string]any{"on": prop("boolean", "on or off")},
			Required:       []string{"on"},
			Change:         true,
			SafeInMechanic: Always,
			Run: func(_ context.Context, a Args) (any, error) {
				on, _ := Bool(a, "on")
				return "done", d.Emergency(on)
			},
		})
	}
	if d.SyncNow != nil {
		ts = append(ts, Tool{
			Name:           "sync_now",
			Description:    "Sync with home now (Overseer, Home Assistant, files), within the 4G data rules.",
			Props:          map[string]any{},
			Change:         true,
			SafeInMechanic: Always,
			Run:            func(context.Context, Args) (any, error) { return "syncing", d.SyncNow() },
		})
	}
	if d.SetMechanic != nil {
		ts = append(ts, Tool{
			Name: "mechanic_mode_on",
			Description: "Turn mechanic mode on: Atlas then only locks and turns things off. " +
				"Agents can't turn it off; the owner does that on the dashboard or the switch.",
			Props:          map[string]any{},
			Change:         true,
			SafeInMechanic: Always,
			Run:            func(context.Context, Args) (any, error) { return "mechanic mode on", d.SetMechanic(true) },
		})
	}
	return ts
}
