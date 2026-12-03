// Command atlas-dashboard-demo serves the Atlas dashboard with made-up data,
// to see and test the page without a truck. The owner key is "demo-owner-key".
// It also serves the agent endpoint at /mcp (docs/agents.md): "demo-owner-key"
// is an owner, "demo-read-key" may only read.
//
//	go run ./cmd/atlas-dashboard-demo -addr 127.0.0.1:8099
//	go run ./cmd/atlas-dashboard-demo -no-modem   # a truck without the 4G modem
//	go run ./cmd/atlas-dashboard-demo -mph 40     # a truck on the road
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/actionlog"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/dashboard"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/lights"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/mcp"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "listen address")
	noModem := flag.Bool("no-modem", false, "act like a truck with no 4G modem")
	mph := flag.Float64("mph", 0, "the truck's speed; -1 = unknown")
	logPath := flag.String("log", filepath.Join(os.TempDir(), "atlas-demo", "actions.jsonl"), "agent action log")
	flag.Parse()

	d := newDemo(time.Now(), !*noModem)
	d.mph = *mph
	alog, err := actionlog.Open(*logPath)
	if err != nil {
		log.Fatal(err)
	}
	d.alog = alog
	mux := http.NewServeMux()
	mux.Handle("/", dashboard.Handler(dashboard.Options{
		Snapshot: d.snapshot,
		Owner:    dashboard.BearerOwner(func(t string) bool { return t == "demo-owner-key" }),
		Act:      d.act,
	}))
	mux.Handle("/mcp", mcp.Handler(mcp.Options{
		Tools:  mcp.AtlasTools(d.deps()),
		Caller: demoCaller,
		Motion: func() mcp.Motion {
			d.mu.Lock()
			defer d.mu.Unlock()
			return mcp.Motion{MPH: d.mph, Known: d.mph >= 0}
		},
		Mechanic: func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.mechanic },
		Log:      alog,
		Origins:  []string{"http://" + *addr},
	}))
	log.Printf("Atlas dashboard demo on http://%s (owner key: demo-owner-key), MCP at /mcp (read key: demo-read-key), action log %s", *addr, *logPath)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func demoCaller(tok string) (mcp.Caller, bool) {
	switch tok {
	case "demo-owner-key":
		return mcp.Caller{Name: "owner", Role: mcp.Owner}, true
	case "demo-read-key":
		return mcp.Caller{Name: "reader", Role: mcp.Read}, true
	}
	return mcp.Caller{}, false
}

// deps wires the agent tools to the made-up truck.
func (d *demo) deps() mcp.Deps {
	return mcp.Deps{
		Status: func() any {
			s := d.snapshot()
			s.Logs, s.Graph, s.Agents, s.Share = nil, nil, nil, nil
			s.Status.Now = time.Now().Unix()
			return s
		},
		Weather: func() any { return demoWeather(time.Now()) },
		Lights: func() any {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.lights.Channels
		},
		House:  func() (float64, float64) { return 1070, 82 },
		Recent: d.alog.Recent,
		SetLight: func(ch int, on bool, level int) error {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.lights.Update(math.Max(d.mph, 0), true, time.Now())
			return d.lights.Set(ch, on, level)
		},
		Fob: func(_ context.Context, a string) (string, error) {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.logs = append(d.logs, time.Now().Format("15:04:05")+" bridge: fob "+a+" (agent)")
			return "Lil_Guy pressed " + a + " (demo: no truck)", nil
		},
		Hotspot: func(on, guests bool) error {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.lte.HotspotOn, d.lte.GuestsNet = on, on && guests
			return nil
		},
		SyncNow: func() error { return nil },
		SetMechanic: func(on bool) error {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.mechanic = on
			return nil
		},
	}
}

type demo struct {
	mu         sync.Mutex
	start      time.Time
	lte        dashboard.LTE
	wifi       dashboard.WiFi
	guestOn    bool
	guestUntil int64
	logs       []string
	mph        float64
	mechanic   bool
	alog       *actionlog.Log
	lights     lights.State
}

func ip(i int) *int { return &i }

func newDemo(now time.Time, modem bool) *demo {
	d := &demo{start: now.Add(-3*time.Hour - 12*time.Minute)}
	reset := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
	days := []dashboard.DayUse{}
	for i := 29; i >= 0; i-- {
		day := time.Date(now.Year(), now.Month(), now.Day()-i, 0, 0, 0, 0, now.Location())
		mb := 40 + 30*math.Sin(float64(i)/3)
		if i%7 == 2 {
			mb += 420 // a camp weekend with the hotspot on
		}
		days = append(days, dashboard.DayUse{Day: day.Unix(), MB: mb})
	}
	used := 6.4
	d.lte = dashboard.LTE{
		Present: modem, On: modem, State: "connected", Carrier: "Verizon", Tech: "LTE",
		RSRP: -97, Bars: dashboard.Bars(-97), UsedGB: used, CapGB: 10, PlanGB: 15, BillingDay: 1,
		ResetsAt: reset.Unix(), Antenna: "roof (2-in-1)", Antennas: []string{"roof (2-in-1)", "camp mast", "modem's stub antennas"},
		Diversity: true, HotspotOn: true, GuestsNet: false, ProjectGB: 9.1,
		ByWhat: []dashboard.Use{{What: "hotspot (owner)", MB: 4310}, {What: "sync and frames", MB: 980}, {What: "thumbnails", MB: 640}, {What: "brain (cloud)", MB: 22}, {What: "guests", MB: 450}},
		Days:   days,
	}
	d.wifi = dashboard.WiFi{SSID: "Atlas", Hidden: true, PasswordSet: true, Clients: 4, Channel: 6, Uplink: "4G", Outside: "nothing (home not in range)"}
	if !modem {
		d.lte = dashboard.LTE{}
		d.wifi.Uplink = "phone hotspot"
		d.wifi.Outside = "Pixel 8 hotspot"
	}
	d.lights = lights.State{Channels: []lights.Channel{
		{Name: "Light bar", MaxMPH: 25}, {Name: "Rock lights"}, {Name: "Camp light", Dimmable: true, On: true, Level: 40}, {Name: "Ditch lights", MaxMPH: 25},
	}}
	d.limits()
	d.logs = []string{
		"16:02:11 truckd started (v0.3.0)",
		"16:02:12 bridge: UART up, 247-byte frames",
		"16:02:14 uplink: home Wi-Fi not found, 4G connected (-97 dBm)",
		"16:02:20 power: running on truck, 13.8 V charging",
		"16:05:41 brain: phone polling (Pixel 8, gemma-4-E4B)",
		"16:31:09 dash: joined truck Wi-Fi, -61 dBm",
		"17:44:02 lte: 64 % of 10 GB used",
		"18:10:55 mesh: friend KJ-2 heard, 3.1 km",
	}
	return d
}

// limits follows docs/lte-data.md's steps.
func (d *demo) limits() {
	l := &d.lte
	if !l.Present {
		return
	}
	l.Tier = dashboard.Tier(l.UsedGB, l.CapGB)
	switch {
	case !l.On:
		l.State, l.Limit = "off", "4G is off. Sync waits for Wi-Fi."
	case l.Tier >= 100:
		l.State, l.Limit = "capped", "Cap reached: only alarms until the month resets."
	case l.Tier >= 95:
		l.State, l.Limit = "connected", "Saving data: only alarms, heartbeat and frames. Your hotspot works, with a warning."
	case l.Tier >= 80:
		l.State, l.Limit = "connected", "Saving data: no thumbnails, guests have no internet."
	case l.Tier >= 70:
		l.State, l.Limit = "connected", "Saving data: no thumbnails, guests slowed to 1 Mbit/s."
	default:
		l.State, l.Limit = "connected", "Everything that's allowed over 4G is syncing."
	}
	l.Warn = ""
	if l.ProjectGB > l.CapGB {
		l.Warn = fmt.Sprintf("At this rate you'd hit the cap before %s", time.Unix(l.ResetsAt, 0).Format("Jan 2"))
	}
}

func (d *demo) snapshot() dashboard.Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	n := now.Unix()
	graph := []dashboard.Point{}
	for i := 96; i >= 0; i-- {
		t := now.Add(-time.Duration(i) * 15 * time.Minute)
		h := float64(t.Hour()) + float64(t.Minute())/60
		driving := (h > 8 && h < 10) || (h > 15 && h < 18)
		truck := 12.6 - 0.002*float64(i%40)
		if driving {
			truck = 14.1
		}
		sun := math.Max(0, math.Sin((h-6)/12*math.Pi))
		house := 12.9 + 0.5*sun - 0.15*(1-sun)
		graph = append(graph, dashboard.Point{At: t.Unix(), Truck: truck, House: house})
	}
	lte := d.lte
	wifi := d.wifi
	if wifi.ShownUntil != 0 && wifi.ShownUntil <= n {
		d.wifi.ShownUntil, wifi.ShownUntil = 0, 0
	}
	uplink, signal := "4G", "3 of 4 bars"
	if !lte.Present || !lte.On {
		uplink, signal = wifi.Uplink, ""
	}
	return dashboard.Snapshot{
		Status: dashboard.Status{Name: "Atlas", UpSince: d.start.Unix(), Supply: "truck", Uplink: uplink, Sync: "synced 4 min ago",
			LTEUsed: lte.UsedGB, LTECap: lte.CapGB, Signal: signal, CPUTempC: 58, DiskFree: 412.6},
		Links: []dashboard.Link{
			{Name: "DASH", Via: "truck Wi-Fi", State: "up", Heard: n - 3, Detail: "-61 dBm, MQTT"},
			{Name: "Phone (Pixel 8)", Via: "truck Wi-Fi", State: "up", Heard: n - 8, Detail: "DASH app, brain polling"},
			{Name: "Bridge ESP", Via: "UART", State: "up", Heard: n - 1, Detail: "247-byte frames"},
			{Name: "S.C.R.E.E.N", Via: "truck Wi-Fi", State: "not set up"},
			{Name: "WiCAN (OBD2)", Via: "truck Wi-Fi", State: "up", Heard: n - 2, Detail: "ELM327 over TCP"},
			{Name: "Meshtastic", Via: "USB", State: "up", Heard: n - 40, Detail: "3 friends heard"},
			{Name: "Cooler", Via: "ESP-NOW via bridge", State: "asleep", Heard: n - 1800},
			{Name: "Home", Via: "WireGuard over 4G", State: "up", Heard: n - 240},
		},
		Mods: []dashboard.Mod{
			{ID: "power", Name: "Power", On: true, Heard: n - 5, Summary: "Truck 13.8 V charging, house 82 %"},
			{ID: "lights", Name: "Lights", On: true, Heard: n - 30, Summary: "Rock lights off, camp light 40 %"},
			{ID: "mesh", Name: "Mesh", On: true, Heard: n - 40, Summary: "3 friends, nearest 3.1 km"},
			{ID: "cams", Name: "Cams", On: false, Heard: n - 7200, Summary: "Off while driving", Warn: "Sentry cam SD card 91 % full"},
			{ID: "cooler", Name: "Cooler", On: true, Heard: n - 1800, Summary: "36 °F, set 37 °F"},
			{ID: "obd", Name: "OBD2", On: true, Heard: n - 2, Summary: "No engine codes"},
		},
		Power: []dashboard.Supply{
			{Name: "Truck", Volts: 13.82, In: ip(0), Note: "charging from the alternator"},
			{Name: "House (Jackery)", Volts: 13.1, Pct: ip(82), In: ip(64), Out: ip(18)},
			{Name: "Reserve (LTO)", Volts: 13.4, Pct: ip(100), Note: "standing by"},
		},
		Graph: graph,
		Brain: &dashboard.Brain{Answering: "phone", Phone: "Pixel 8", Model: "gemma-4-E4B (phone)", PhoneSeen: n - 8,
			Home: "reachable over 4G", Cloud: "off", Recent: []string{"DASH: engine temp? (phone, 4 s)", "S.C.R.E.E.N: how far to camp? (phone, 6 s)", "voice: is the cooler cold? (phone, 9 s)"}},
		LTE:      &lte,
		WiFi:     &wifi,
		Logs:     d.logs,
		Weather:  demoWeather(now),
		Share:    d.share(now),
		Mechanic: d.mechanic,
		Agents:   d.agentLines(),
	}
}

func (d *demo) agentLines() []string {
	if d.alog == nil {
		return nil
	}
	es, _ := d.alog.Recent(8)
	var out []string
	for _, e := range es {
		what := "done"
		if !e.OK {
			what = "refused: " + e.Why
		}
		out = append(out, e.TS.Local().Format("15:04:05")+" "+e.Who+" "+e.Tool+" "+string(e.Args)+": "+what)
	}
	return out
}

func fp(v float64) *float64 { return &v }

func demoWeather(now time.Time) *dashboard.Weather {
	w := &dashboard.Weather{OutsideC: fp(-3.4), CabC: fp(6.1), RH: fp(78), HPa: fp(1008.2), Trend: "falling: weather coming",
		Now: "Light snow", Fetched: now.Add(-95 * time.Minute).Unix(), Place: "Pigeon River camp"}
	base := now.Truncate(time.Hour)
	low, lowAt := 99.0, int64(0)
	for i := 0; i < 8; i++ {
		t := base.Add(time.Duration(i) * time.Hour)
		c := -3.4 - 0.6*float64(i)
		txt := "Light snow"
		if i > 4 {
			txt = "Cloudy"
		}
		w.Hours = append(w.Hours, dashboard.WxHour{At: t.Unix(), C: c, Rain: 70 - 8*i, Txt: txt})
	}
	for _, x := range w.Hours {
		if x.C < low {
			low, lowAt = x.C, x.At
		}
	}
	w.LowC, w.LowAt = fp(math.Round(low*10)/10), lowAt
	days := []struct {
		hi, lo float64
		rain   int
		txt    string
	}{{-1, -9, 70, "Snow"}, {2, -6, 20, "Partly cloudy"}, {4, -4, 10, "Clear"}}
	for i, d := range days {
		w.Days = append(w.Days, dashboard.WxDay{Date: now.AddDate(0, 0, i).Format("2006-01-02"), Hi: d.hi, Lo: d.lo, Rain: d.rain, Txt: d.txt, Sunrise: "07:41", Sunset: "17:01"})
	}
	return w
}

func (d *demo) share(now time.Time) *dashboard.Share {
	n := now.Unix()
	sh := &dashboard.Share{State: "running", URL: "http://atlas.local:3923", UsedGB: 21.4, FreeGB: 36.9, TotalGB: 58.3,
		WaitFiles: 148, WaitGB: 3.2, WaitVia: "home Wi-Fi", LastSync: n - 4*86400, GuestOn: d.guestOn, GuestUntil: d.guestUntil, Guests: 0,
		Folders: []dashboard.Folder{
			{Name: "/", Who: "guests read", Files: 412, GB: 9.8, Newest: n - 3600},
			{Name: "/drop", Who: "guests add", Files: 37, GB: 1.6, Newest: n - 900},
			{Name: "/dash", Who: "DASH adds, guests read", Files: 22, GB: 0.4, Newest: n - 7200},
			{Name: "/music", Who: "guests read", Files: 860, GB: 6.1, Newest: n - 30*86400},
			{Name: "/private", Who: "owner only (hidden)", Files: 95, GB: 3.5, Newest: n - 86400},
		}}
	if d.guestOn {
		sh.Guests = 3
		sh.JoinQR = dashboard.QR("WIFI:T:WPA;S:Truck-Share;P:demo-pass-123;;")
		sh.PageQR = dashboard.QR("http://192.168.4.1:3923/")
	}
	return sh
}

func (d *demo) act(a dashboard.Action) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	on := a.On != nil && *a.On
	switch a.Do {
	case "lte":
		d.lte.On = on
	case "lte_cap":
		d.lte.CapGB = *a.CapGB
		if a.Day != 0 {
			d.lte.BillingDay = a.Day
		}
	case "hotspot":
		d.lte.HotspotOn = on
		if !on {
			d.lte.GuestsNet = false
		}
	case "guests_net":
		d.lte.GuestsNet = on && d.lte.HotspotOn
	case "antenna":
		d.lte.Antenna = a.Antenna
	case "diversity":
		d.lte.Diversity = on
	case "wifi_hidden":
		d.wifi.Hidden, d.wifi.ShownUntil = on, 0
	case "wifi_show":
		d.wifi.ShownUntil = time.Now().Add(time.Duration(a.Minutes) * time.Minute).Unix()
	case "wifi_pass":
		d.wifi.PasswordSet = true
	case "mechanic":
		d.mechanic = on
	case "guest_share":
		d.guestOn, d.guestUntil = on, 0
		if on && a.Minutes > 0 {
			d.guestUntil = time.Now().Add(time.Duration(a.Minutes) * time.Minute).Unix()
		}
	}
	d.limits()
	d.logs = append(d.logs, time.Now().Format("15:04:05")+" owner: "+a.Do)
	return nil
}
