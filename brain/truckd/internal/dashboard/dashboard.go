// Package dashboard serves Atlas's own web page at http://atlas.local
// (docs/dashboard.md): status for anyone on the truck Wi-Fi, and links,
// mods, power, the brain, logs and tools for the owner.
package dashboard

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed page.html
var page []byte

// Link is one connection Atlas has, in words.
type Link struct {
	Name   string `json:"name"`             // "DASH", "Phone (Pixel 8)", "Bridge ESP"
	Via    string `json:"via"`              // "truck Wi-Fi", "ESP-NOW via bridge", "UART", "USB", "I2C", "Bluetooth"
	State  string `json:"state"`            // "up", "asleep", "down", "not set up"
	Heard  int64  `json:"heard,omitempty"`  // unix seconds, 0 = never
	Detail string `json:"detail,omitempty"` // "-61 dBm", "MQTT", "247-byte frames"
}

// Mod is an installed mod or module and its last line.
type Mod struct {
	ID      string `json:"id"`   // "power", "lights", "cams", "mesh", "cooler", "obd"
	Name    string `json:"name"` // "Power"
	On      bool   `json:"on"`
	Heard   int64  `json:"heard,omitempty"`
	Summary string `json:"summary"`
	Warn    string `json:"warn,omitempty"` // words, shown as a badge
}

// Supply is one battery or source on the Power page.
type Supply struct {
	Name  string  `json:"name"` // "Truck", "House (Jackery)", "Reserve (LTO)"
	Volts float64 `json:"v"`
	Pct   *int    `json:"pct,omitempty"`
	In    *int    `json:"in,omitempty"`  // watts
	Out   *int    `json:"out,omitempty"` // watts
	Note  string  `json:"note,omitempty"`
}

// Point is one sample on the 24 h power graph.
type Point struct {
	At    int64   `json:"at"`
	Truck float64 `json:"truck"`
	House float64 `json:"house"`
}

// Brain is who answers DASH, S.C.R.E.E.N and voice right now (docs/api.md, "Offline brain").
type Brain struct {
	Answering string   `json:"answering"` // "phone", "home", "nobody"
	Phone     string   `json:"phone,omitempty"`
	Model     string   `json:"model,omitempty"`
	PhoneSeen int64    `json:"phone_seen,omitempty"`
	Home      string   `json:"home"`  // "reachable over LTE", "not set up", ...
	Cloud     string   `json:"cloud"` // "off", "last resort over LTE"
	Recent    []string `json:"recent,omitempty"`
}

// Snapshot is everything the page shows. Status is public; the rest is the owner's.
type Snapshot struct {
	Status Status   `json:"status"`
	Links  []Link   `json:"links,omitempty"`
	Mods   []Mod    `json:"mods,omitempty"`
	Power  []Supply `json:"power,omitempty"`
	Graph  []Point  `json:"graph,omitempty"`
	Brain  *Brain   `json:"brain,omitempty"`
	LTE    *LTE     `json:"lte,omitempty"`
	WiFi   *WiFi    `json:"wifi,omitempty"`
	Logs   []string `json:"logs,omitempty"`
	// Weather is public, like Status. Share is the owner's.
	Weather *Weather `json:"weather,omitempty"`
	Share   *Share   `json:"share,omitempty"`
	// Mechanic is mechanic mode: agents may only lock and turn things off
	// (docs/agents.md). Agents is the action log's newest lines, in words.
	Mechanic bool     `json:"mechanic"`
	Agents   []string `json:"agents,omitempty"`
	Owner    bool     `json:"owner"`
}

// LTE is the 4G modem and its monthly data (docs/lte-data.md).
type LTE struct {
	Present    bool     `json:"present"`              // false: no modem fitted (or not found); the page hides the controls
	On         bool     `json:"on"`                   // the owner's switch; off = the modem is powered down
	State      string   `json:"state"`                // "connected", "searching", "no SIM", "off", "capped"
	Carrier    string   `json:"carrier,omitempty"`    // "Verizon"
	Tech       string   `json:"tech,omitempty"`       // "LTE", "LTE-M", "3G"
	RSRP       int      `json:"rsrp,omitempty"`       // dBm, -44 (great) to -140 (none)
	Bars       int      `json:"bars"`                 // 0 to 4, from RSRP
	UsedGB     float64  `json:"used_gb"`              // this billing month
	CapGB      float64  `json:"cap_gb"`               // the owner's cap (Wizard: 10)
	PlanGB     float64  `json:"plan_gb,omitempty"`    // the plan's high-speed data, for reference
	BillingDay int      `json:"billing_day"`          // 1 to 28
	ResetsAt   int64    `json:"resets_at,omitempty"`  // unix seconds
	Limit      string   `json:"limit"`                // what truckd allows now, in words
	Tier       int      `json:"tier"`                 // 0 normal, 70, 80, 95, 100
	Antenna    string   `json:"antenna"`              // "roof", "camp mast", "internal"
	Antennas   []string `json:"antennas,omitempty"`   // what the owner can pick
	Diversity  bool     `json:"diversity"`            // second LTE lead in use (MIMO)
	ByWhat     []Use    `json:"by_what,omitempty"`    // this month, MB per kind of data
	Days       []DayUse `json:"days,omitempty"`       // last 30 days
	HotspotOn  bool     `json:"hotspot_on"`           // sharing the uplink on the truck Wi-Fi
	GuestsNet  bool     `json:"guests_net"`           // Truck-Share guests get internet too
	ProjectGB  float64  `json:"project_gb,omitempty"` // month-end estimate at this rate
	Warn       string   `json:"warn,omitempty"`
}

// Use is data used by one kind of traffic.
type Use struct {
	What string  `json:"what"` // "sync", "thumbnails", "hotspot (owner)", "guests", "brain (cloud)"
	MB   float64 `json:"mb"`
}

// DayUse is one day's LTE data.
type DayUse struct {
	Day int64   `json:"day"` // unix seconds, midnight
	MB  float64 `json:"mb"`
}

// WiFi is the truck's own network (the Pi's built-in Wi-Fi, hostapd).
type WiFi struct {
	SSID        string `json:"ssid"`
	Hidden      bool   `json:"hidden"`
	ShownUntil  int64  `json:"shown_until,omitempty"` // name shown for a while, then hidden again
	PasswordSet bool   `json:"password_set"`          // the password itself is never sent
	Clients     int    `json:"clients"`
	Channel     int    `json:"channel,omitempty"`
	Uplink      string `json:"uplink"`            // what the hotspot would share: "LTE", "phone hotspot", "none"
	Outside     string `json:"outside,omitempty"` // what the USB adapter is joined to
}

// Status is the public part: enough to see Atlas is alive and healthy.
type Status struct {
	Name     string  `json:"name"`
	Now      int64   `json:"now"`
	UpSince  int64   `json:"up_since"`
	Supply   string  `json:"supply"`  // "truck", "house", "reserve"
	Uplink   string  `json:"uplink"`  // "home Wi-Fi", "LTE", "none"
	Sync     string  `json:"sync"`    // "synced", "waiting", ...
	LTEUsed  float64 `json:"lte_gb"`  // this month
	LTECap   float64 `json:"lte_cap"` // the plan's GB
	Signal   string  `json:"signal,omitempty"`
	CPUTempC float64 `json:"cpu_c"`
	DiskFree float64 `json:"disk_free_gb"`
	Fault    string  `json:"fault,omitempty"`
}

// Options wires the page to truckd.
type Options struct {
	// Snapshot gives the current state. Called on every refresh (every 5 s per open page).
	Snapshot func() Snapshot
	// Owner says whether a request carries a paired owner's token.
	Owner func(r *http.Request) bool
	// Act carries out an owner's change. Nil: the page's switches are read-only.
	Act func(a Action) error
	// Now is the clock (tests).
	Now func() time.Time
}

// Action is one change from the owner's page, checked before Act sees it.
type Action struct {
	Do       string   `json:"do"`
	On       *bool    `json:"on,omitempty"`
	CapGB    *float64 `json:"cap_gb,omitempty"`
	Day      int      `json:"day,omitempty"`
	Password string   `json:"password,omitempty"`
	Antenna  string   `json:"antenna,omitempty"`
	Minutes  int      `json:"minutes,omitempty"`
}

// Actions the page can ask for, and what each needs.
//
//	lte          on            modem on or off
//	lte_cap      cap_gb, day   monthly cap in GB (0.1 to 1000), billing day (1 to 28)
//	hotspot      on            share the uplink on the truck Wi-Fi
//	guests_net   on            Truck-Share guests get internet (throttled, docs/lte-data.md)
//	antenna      antenna       one of LTE.Antennas
//	diversity    on            use the second LTE lead
//	wifi_hidden  on            hide the network name
//	wifi_show    minutes       show the name for 1 to 60 minutes, then hide it again
//	wifi_pass    password      8 to 63 printable ASCII characters (WPA2)
//	guest_share  on, minutes   Truck Share guest mode; minutes 0 = until turned off, at most 720
//	mechanic     on            mechanic mode (agents only lock and turn things off)
//	sync_now, restart         no fields
var actions = map[string]bool{
	"lte": true, "lte_cap": true, "hotspot": true, "guests_net": true, "antenna": true,
	"diversity": true, "wifi_hidden": true, "wifi_show": true, "wifi_pass": true,
	"sync_now": true, "restart": true, "guest_share": true, "mechanic": true,
}

// ErrBadAction is returned for an action the page shouldn't send.
var ErrBadAction = errors.New("bad action")

// Check says what's wrong with an action, in words, or nil.
func (a Action) Check(antennas []string) error {
	bad := func(why string) error { return errors.Join(ErrBadAction, errors.New(why)) }
	if !actions[a.Do] {
		return bad("unknown action")
	}
	switch a.Do {
	case "lte", "hotspot", "guests_net", "diversity", "wifi_hidden", "mechanic":
		if a.On == nil {
			return bad("say on or off")
		}
	case "guest_share":
		if a.On == nil {
			return bad("say on or off")
		}
		if a.Minutes < 0 || a.Minutes > 720 {
			return bad("share for up to 12 hours, or 0 for until you turn it off")
		}
	case "lte_cap":
		if a.CapGB == nil || *a.CapGB < 0.1 || *a.CapGB > 1000 {
			return bad("the cap must be between 0.1 and 1000 GB")
		}
		if a.Day != 0 && (a.Day < 1 || a.Day > 28) {
			return bad("the billing day must be 1 to 28")
		}
	case "antenna":
		ok := false
		for _, n := range antennas {
			ok = ok || n == a.Antenna
		}
		if !ok {
			return bad("pick one of the listed antennas")
		}
	case "wifi_show":
		if a.Minutes < 1 || a.Minutes > 60 {
			return bad("show the name for 1 to 60 minutes")
		}
	case "wifi_pass":
		n := utf8.RuneCountInString(a.Password)
		if n < 8 || n > 63 {
			return bad("the password needs 8 to 63 characters")
		}
		for _, c := range a.Password {
			if c < 0x20 || c > 0x7e {
				return bad("use letters, numbers and plain symbols only")
			}
		}
	}
	return nil
}

// Handler serves the page at / and its data at /api/dashboard.
func Handler(o Options) http.Handler {
	if o.Now == nil {
		o.Now = time.Now
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data:")
		w.Header().Set("X-Frame-Options", "DENY")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		s := o.Snapshot()
		s.Status.Now = o.Now().Unix()
		owner := o.Owner != nil && o.Owner(r)
		if !owner {
			s = Snapshot{Status: s.Status, Weather: s.Weather}
		}
		s.Owner = owner
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(s)
	})
	mux.HandleFunc("POST /api/dashboard/act", func(w http.ResponseWriter, r *http.Request) {
		if o.Owner == nil || !o.Owner(r) {
			say(w, http.StatusUnauthorized, "owner key needed")
			return
		}
		if o.Act == nil {
			say(w, http.StatusNotImplemented, "Atlas can't change this from the page yet")
			return
		}
		var a Action
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			say(w, http.StatusBadRequest, "that request wasn't understood")
			return
		}
		var antennas []string
		if a.Do == "antenna" {
			if l := o.Snapshot().LTE; l != nil {
				antennas = l.Antennas
			}
		}
		if err := a.Check(antennas); err != nil {
			say(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), ErrBadAction.Error()+"\n"))
			return
		}
		if err := o.Act(a); err != nil {
			say(w, http.StatusBadGateway, err.Error())
			return
		}
		say(w, http.StatusOK, "done")
	})
	return mux
}

func say(w http.ResponseWriter, code int, words string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"words": words})
}

// Bars turns RSRP (dBm) into 0 to 4 bars.
func Bars(rsrp int) int {
	switch {
	case rsrp == 0 || rsrp <= -120:
		return 0
	case rsrp <= -110:
		return 1
	case rsrp <= -100:
		return 2
	case rsrp <= -90:
		return 3
	}
	return 4
}

// Tier is the limit step for used of cap (docs/lte-data.md): 0, 70, 80, 95 or 100.
func Tier(used, cap float64) int {
	if cap <= 0 {
		return 100
	}
	p := used / cap * 100
	for _, t := range []int{100, 95, 80, 70} {
		if p >= float64(t) {
			return t
		}
	}
	return 0
}

// BearerOwner checks `Authorization: Bearer <token>` with check (truckd's hashed owner tokens).
func BearerOwner(check func(token string) bool) func(r *http.Request) bool {
	return func(r *http.Request) bool {
		t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		return ok && t != "" && check(t)
	}
}
