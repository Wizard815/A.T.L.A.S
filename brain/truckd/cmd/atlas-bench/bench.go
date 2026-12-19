package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/update"
)

// Car is the pretend truck the page drives.
type Car struct {
	Ign      bool     `json:"ign"`
	Target   float64  `json:"target_kph"` // where the speed is heading
	Kph      float64  `json:"kph"`
	RPM      float64  `json:"rpm"`
	ECT      float64  `json:"ect"` // coolant, deg C
	Fuel     float64  `json:"fuel"`
	Volts    float64  `json:"volts"` // truck battery
	SOC      float64  `json:"soc"`   // The_Juice, percent
	Chg      bool     `json:"chg"`   // The_Juice charging (shore power, solar)
	Drain    float64  `json:"drain"` // percent lost per minute with the key off (sped up for the bench)
	Codes    []string `json:"codes"`
	Lat      float64  `json:"lat"`
	Lon      float64  `json:"lon"`
	Hdg      float64  `json:"hdg"`
	SyncSt   string   `json:"sync"`
	Queue    int      `json:"queue"`
	UpSecs   int      `json:"up"`
	Emerg    bool     `json:"emerg"`
	NeedSync bool     `json:"need_sync"`
	Camp     bool     `json:"camp"` // camp lights and speaker on (the demo)
}

// Bridge is what the page knows about the ESP from its lines.
type Bridge struct {
	MAC       string `json:"mac"`
	LastHeard int64  `json:"last_heard"` // unix ms, 0 never
	Dash      bool   `json:"dash"`
	OffWhy    string `json:"off_why"` // its last "please shut down", "" none
	OffAt     int64  `json:"off_at"`
	LastFob   string `json:"last_fob"`
	Fake      bool   `json:"fake"`
}

// Line is one entry in the page's log.
type Line struct {
	N    int    `json:"n"`
	At   int64  `json:"at"`  // unix ms
	Dir  string `json:"dir"` // "out" (Pi to ESP), "in" (ESP to Pi), "note"
	Text string `json:"text"`
}

type bench struct {
	ota  chan update.OTAReply // bridge answers while a firmware update runs, else nil
	mu   sync.Mutex
	w    io.Writer
	car  Car
	br   Bridge
	log  []Line
	n    int
	seq  int
	tick int
	now  func() time.Time
	wmu  sync.Mutex

	demo      Demo
	demoStart time.Time
	uplink    string
	started   time.Time
	host      hostInfo
	flashing  bool
	fl        *flasher
	cam       *camera
	serial    *serialLink
	webErr    string
}

func newBench(w io.Writer, fake bool) *bench {
	return &bench{
		w:       w,
		now:     time.Now,
		started: time.Now(),
		uplink:  "home wifi",
		br:      Bridge{Fake: fake},
		car: Car{
			ECT: 20, Fuel: 62, Volts: 12.6, SOC: 80, Drain: 1,
			Lat: 44.9778, Lon: -93.2650, Hdg: 270,
			SyncSt: "waiting", Queue: 37, NeedSync: true,
			Codes: []string{},
		},
	}
}

const maxLog = 400

func (b *bench) note(dir, text string) {
	b.n++
	b.log = append(b.log, Line{N: b.n, At: b.now().UnixMilli(), Dir: dir, Text: text})
	if len(b.log) > maxLog {
		b.log = append([]Line(nil), b.log[len(b.log)-maxLog:]...)
	}
}

// send writes one line to the bridge and logs it. Call without b.mu held.
func (b *bench) send(line string) error {
	b.wmu.Lock()
	_, err := io.WriteString(b.w, line+"\n")
	b.wmu.Unlock()
	b.mu.Lock()
	if err != nil {
		b.note("note", "couldn't write to the UART: "+err.Error())
	} else {
		b.note("out", line)
	}
	b.mu.Unlock()
	return err
}

// atlas builds a dash-mod frame with the next sequence number.
func (b *bench) atlas(t string, fields map[string]any) string {
	b.seq++
	m := map[string]any{"m": "atlas", "t": t, "s": b.seq}
	for k, v := range fields {
		m[k] = v
	}
	s, err := frame.Encode(m)
	if err != nil {
		return ""
	}
	return s
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }

// step moves the pretend truck on by dt and returns the frames to send.
func (b *bench) step(dt time.Duration) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := &b.car
	sec := dt.Seconds()
	b.tick++
	var out []string
	if b.demo.On {
		out = b.demoStep()
	}
	c.UpSecs += int(sec)
	if c.Ign {
		// Speed eases toward the target, the engine warms up, fuel goes down.
		c.Kph += (c.Target - c.Kph) * math.Min(1, 0.3*sec)
		if math.Abs(c.Kph-c.Target) < 0.5 {
			c.Kph = c.Target
		}
		c.RPM = 700 + c.Kph*22
		c.ECT += (92 - c.ECT) * math.Min(1, 0.02*sec)
		c.Fuel = math.Max(0, c.Fuel-c.Kph*sec/3600*0.12)
		c.Volts = 14.1
		// Drive west-ish.
		d := c.Kph * sec / 3600 / 111
		c.Lon -= d
		c.Lat += d * 0.2
	} else {
		c.Kph, c.RPM, c.Target = 0, 0, 0
		c.ECT += (20 - c.ECT) * math.Min(1, 0.01*sec)
		c.Volts = 12.6
	}
	if b.demo.On || c.Ign || c.Chg {
		b.juice(dt) // real watts
	} else {
		c.SOC = math.Max(0, c.SOC-c.Drain*sec/60) // the bench's sped-up drain
	}
	ts := b.now().Unix()
	add := func(t string, f map[string]any) {
		if s := b.atlas(t, f); s != "" {
			out = append(out, s)
		}
	}
	mode := "parked"
	if c.Ign {
		mode = "driving"
	}
	if b.tick%5 == 1 {
		add("hi", map[string]any{"from": "atlas-bench", "up": c.UpSecs, "ign": b01(c.Ign), "mode": mode, "ts": ts})
	}
	if c.Ign {
		add("obd", map[string]any{"ect": r1(c.ECT), "iat": 25, "oil": r1(c.ECT + 8), "atf": r1(c.ECT - 5),
			"v": c.Volts, "rpm": math.Round(c.RPM), "kph": r1(c.Kph), "fuel": r1(c.Fuel),
			"l100": 13.2, "l100a": 12.8, "rng": math.Round(c.Fuel * 6.5)})
		if b.tick%2 == 0 {
			add("gps", map[string]any{"lat": math.Round(c.Lat*1e5) / 1e5, "lon": math.Round(c.Lon*1e5) / 1e5, "kph": r1(c.Kph), "hdg": c.Hdg})
		}
	}
	if b.tick%3 == 1 || !c.Ign {
		f := map[string]any{"v": c.Volts, "soc": math.Floor(c.SOC)}
		if c.Chg {
			f["chg"] = 1
		}
		add("pwr", f)
	}
	return out
}

// hiFrame is the truck's hello with the key state. Called with b.mu held.
func (b *bench) hiFrame(ts int64) string {
	mode := "parked"
	if b.car.Ign {
		mode = "driving"
	}
	return b.atlas("hi", map[string]any{"from": "atlas-bench", "up": b.car.UpSecs, "ign": b01(b.car.Ign), "mode": mode, "ts": ts})
}

func b01(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (b *bench) run(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	n := 0
	for range t.C {
		for _, l := range b.step(every) {
			b.send(l)
		}
		// The bridge only speaks when it has something to say: ping it
		// every 20 s so the page knows it's there.
		if n++; n%10 == 0 {
			b.send(`{"m":"bridge","t":"ping"}`)
		}
	}
}

// heard handles one line from the bridge.
func (b *bench) heard(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if r, ok := update.ParseOTAReply(line); ok && b.ota != nil {
		select {
		case b.ota <- r:
		default:
		}
		b.br.LastHeard = b.now().UnixMilli()
		return // thousands of these: progress is logged instead
	}
	b.note("in", line)
	b.br.LastHeard = b.now().UnixMilli()
	var f struct {
		M, T, Why, MAC, A, Msg, Via string
		Dash                        *bool
		OK                          *int
	}
	if json.Unmarshal([]byte(line), &f) != nil || f.M != "bridge" {
		return
	}
	switch f.T {
	case "hi", "pong":
		if f.MAC != "" {
			b.br.MAC = f.MAC
		}
		if f.Dash != nil {
			b.br.Dash = *f.Dash
		}
	case "off":
		b.br.OffWhy, b.br.OffAt = f.Why, b.now().UnixMilli()
		b.note("note", "The bridge asks the Pi to shut down ("+offWords(f.Why)+"). On the bench nothing shuts down.")
	case "fob":
		ok := f.OK != nil && *f.OK == 1
		s := f.A + ": " + f.Msg
		if !ok {
			s = f.A + " refused: " + f.Msg
		}
		b.br.LastFob = strings.TrimPrefix(s, ": ")
	}
}

func offWords(why string) string {
	switch why {
	case "acc":
		return "key off for a minute"
	case "lowbatt":
		return "The_Juice is low"
	case "done":
		return "its wake job is done"
	}
	return why
}

func (b *bench) readLoop(r *bufio.Reader) {
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			b.heard(line)
		}
		if err != nil {
			b.mu.Lock()
			b.note("note", "the UART stopped: "+err.Error())
			b.mu.Unlock()
			return
		}
	}
}

// Act is one change from the page.
type Act struct {
	Do   string  `json:"do"`
	On   bool    `json:"on"`
	Num  float64 `json:"num"`
	Text string  `json:"text"`
}

// act applies a change and returns the lines to send now.
func (b *bench) act(a Act) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := &b.car
	ts := b.now().Unix()
	hi := func() string {
		mode := "parked"
		if c.Ign {
			mode = "driving"
		}
		return b.atlas("hi", map[string]any{"from": "atlas-bench", "up": c.UpSecs, "ign": b01(c.Ign), "mode": mode, "ts": ts})
	}
	switch a.Do {
	case "ping", "fob", "raw", "alert", "demo", "need", "emerg":
	default:
		b.demo.On = false // a hand on the controls stops the demo
	}
	switch a.Do {
	case "demo":
		if a.On {
			b.startDemo()
		} else {
			b.demo.On = false
		}
		return []string{hi()}, nil
	case "ign":
		c.Ign = a.On
		if a.On {
			b.br.OffWhy = ""
		} else {
			return []string{hi(), b.atlas("bye", map[string]any{"why": "ign_off"})}, nil
		}
		return []string{hi()}, nil
	case "speed":
		if a.Num < 0 || a.Num > 200 {
			return nil, fmt.Errorf("speed is 0 to 200 km/h")
		}
		if !c.Ign && a.Num > 0 {
			return nil, fmt.Errorf("turn the key on first")
		}
		c.Target = a.Num
	case "soc":
		if a.Num < 0 || a.Num > 100 {
			return nil, fmt.Errorf("battery is 0 to 100 %%")
		}
		c.SOC = a.Num
		return []string{b.atlas("pwr", map[string]any{"v": c.Volts, "soc": math.Floor(c.SOC)})}, nil
	case "drain":
		if a.Num < 0 || a.Num > 60 {
			return nil, fmt.Errorf("drain is 0 to 60 %% a minute")
		}
		c.Drain = a.Num
	case "chg":
		c.Chg = a.On
	case "code":
		code := strings.ToUpper(strings.TrimSpace(a.Text))
		if len(code) != 5 || !strings.ContainsRune("PCBU", rune(code[0])) {
			return nil, fmt.Errorf("a code looks like P0420")
		}
		if len(c.Codes) < 8 {
			c.Codes = append(c.Codes, code)
		}
		return []string{b.atlas("dtc", map[string]any{"mil": 1, "codes": c.Codes})}, nil
	case "clear_codes":
		c.Codes = []string{}
		return []string{b.atlas("dtc", map[string]any{"mil": 0, "codes": c.Codes})}, nil
	case "sync":
		switch a.Text {
		case "waiting", "syncing", "synced", "partial", "failed", "off":
		default:
			return nil, fmt.Errorf("sync is waiting, syncing, synced, partial, failed or off")
		}
		c.SyncSt = a.Text
		if a.Text == "synced" {
			c.Queue = 0
		}
		return []string{b.atlas("sync", map[string]any{"st": c.SyncSt, "q": c.Queue, "last": ts - 3*3600, "via": "home wifi", "err": ""})}, nil
	case "need":
		c.NeedSync = a.On
		return []string{fmt.Sprintf(`{"m":"bridge","t":"need","sync":%d}`, b01(a.On))}, nil
	case "emerg":
		c.Emerg = a.On
		return []string{b.atlas("emerg", map[string]any{"on": b01(a.On), "floor": 3, "every_min": 30, "awake_min": 2})}, nil
	case "ping":
		return []string{`{"m":"bridge","t":"ping"}`}, nil
	case "fob":
		switch a.Text {
		case "lock", "unlock_driver", "unlock_all", "start":
		default:
			return nil, fmt.Errorf("fob is lock, unlock_driver, unlock_all or start")
		}
		return []string{fmt.Sprintf(`{"m":"bridge","t":"fob","a":%q}`, a.Text)}, nil
	case "alert":
		msg := strings.TrimSpace(a.Text)
		if msg == "" {
			msg = "Bench test alert"
		}
		if len(msg) > 120 {
			return nil, fmt.Errorf("keep the alert under 120 characters")
		}
		return []string{b.atlas("alert", map[string]any{"id": "bench", "k": "power", "lvl": 1, "msg": msg})}, nil
	case "raw":
		t := strings.TrimSpace(a.Text)
		var v map[string]any
		if json.Unmarshal([]byte(t), &v) != nil {
			return nil, fmt.Errorf("that isn't one JSON object")
		}
		if len(t) > 500 {
			return nil, fmt.Errorf("the bridge takes lines up to 500 bytes")
		}
		return []string{t}, nil
	case "scenario":
		return b.scenario(a.Text)
	default:
		return nil, fmt.Errorf("unknown change %q", a.Do)
	}
	return nil, nil
}

// startDemo starts the hour from the top. Called with b.mu held.
func (b *bench) startDemo() {
	b.car = newBench(nil, false).car
	b.car.SOC = 82
	b.demo = Demo{On: true}
	b.demoStart = b.now()
	b.br.OffWhy = ""
}

// scenario sets up a ready-made test. Called with b.mu held.
func (b *bench) scenario(name string) ([]string, error) {
	c := &b.car
	switch name {
	case "drive":
		c.Ign, c.Target, c.Chg = true, 100, false
		b.br.OffWhy = ""
	case "park":
		c.Ign, c.Target = false, 0
	case "low_battery":
		c.Ign, c.Target, c.Chg, c.SOC, c.Drain = false, 0, false, 18, 2
	case "reset":
		b.car = newBench(nil, false).car
		b.br.OffWhy, b.br.LastFob = "", ""
	default:
		return nil, fmt.Errorf("unknown test %q", name)
	}
	ts := b.now().Unix()
	mode := "parked"
	if c.Ign {
		mode = "driving"
	}
	out := []string{b.atlas("hi", map[string]any{"from": "atlas-bench", "up": c.UpSecs, "ign": b01(c.Ign), "mode": mode, "ts": ts})}
	out = append(out, b.atlas("pwr", map[string]any{"v": c.Volts, "soc": math.Floor(c.SOC)}))
	return out, nil
}

type state struct {
	Car    Car       `json:"car"`
	Bridge Bridge    `json:"bridge"`
	Demo   Demo      `json:"demo"`
	Power  Power     `json:"power"`
	Bench  benchInfo `json:"bench"`
	Log    []Line    `json:"log"`
	Now    int64     `json:"now"`
}

func (b *bench) routes(page []byte) *http.ServeMux {
	mux := http.NewServeMux()
	if b.cam != nil {
		b.cam.routes(mux)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		b.mu.Lock()
		s := state{Car: b.car, Bridge: b.br, Demo: b.demo, Power: b.power(), Bench: b.benchInfo(), Now: b.now().UnixMilli()}
		s.Car.Codes = append([]string{}, b.car.Codes...)
		for _, l := range b.log {
			if l.N > after {
				s.Log = append(s.Log, l)
			}
		}
		b.mu.Unlock()
		writeJSON(w, 200, s)
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		var a Act
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&a); err != nil {
			writeJSON(w, 400, map[string]string{"error": "send JSON like {\"do\":\"ign\",\"on\":true}"})
			return
		}
		if a.Do == "flash" {
			b.mu.Lock()
			fl, busy := b.fl, b.flashing
			b.mu.Unlock()
			switch {
			case b.br.Fake:
				writeJSON(w, 400, map[string]string{"error": "This is the pretend bridge: there's no ESP to flash. Restart without -fake."})
			case fl == nil:
				writeJSON(w, 400, map[string]string{"error": "No bridge firmware on this Pi (/opt/atlas/firmware/bridge-c3.bin). Use the Atlas bench image, or pass -firmware."})
			case busy:
				writeJSON(w, 409, map[string]string{"error": "Already flashing. Watch the log."})
			default:
				go b.flash(fl)
				writeJSON(w, 200, map[string]string{"words": "flashing: watch the log"})
			}
			return
		}
		lines, err := b.act(a)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		for _, l := range lines {
			if l != "" {
				b.send(l)
			}
		}
		writeJSON(w, 200, map[string]string{"words": "done"})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
