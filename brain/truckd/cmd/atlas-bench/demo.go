package main

import (
	"fmt"
	"math"
	"time"
)

// The demo: an hour of a pretend trip that loops, so the bench shows
// something real with nobody touching it. Each phase sets the key, the speed
// and what's switched on; the power numbers are what Atlas's parts draw.

// JuiceWh is The_Juice's size: the LTO 5S pack (docs/power.md).
const JuiceWh = 115.0

// Part is one thing drawing power, in watts.
type Part struct {
	Name string  `json:"name"`
	W    float64 `json:"w"`
}

// Power is the truck system's draw right now.
type Power struct {
	Parts     []Part  `json:"parts"`
	LoadW     float64 `json:"load_w"`     // everything Atlas runs, with the buck's loss
	ChargeW   float64 `json:"charge_w"`   // into The_Juice from the truck or shore
	JuiceWh   float64 `json:"juice_wh"`   // in the pack now
	HoursLeft float64 `json:"hours_left"` // at this draw, down to the 15 % shutdown; 0 while charging
	Uplink    string  `json:"uplink"`
}

// Demo is where the loop is.
type Demo struct {
	On    bool    `json:"on"`
	Min   float64 `json:"min"` // minutes into the hour
	Phase string  `json:"phase"`
	Loops int     `json:"loops"`
}

type phase struct {
	from, to float64 // minutes
	words    string
	ign      bool
	kph      float64
	uplink   string // home wifi, lte
	camp     bool   // camp lights and speaker on
	sync     string // "" leaves it alone
}

var demoScript = []phase{
	{0, 3, "Parked at home. Lil_Guy woke Big_Mama to sync on home Wi-Fi", false, 0, "home wifi", false, "syncing"},
	{3, 5, "Key on, warming up in the driveway", true, 0, "home wifi", false, "synced"},
	{5, 22, "Highway at 65 mph, light sync over 4G", true, 105, "lte", false, ""},
	{22, 28, "Trail at crawling speed", true, 15, "lte", false, ""},
	{28, 30, "At camp, key off. Lil_Guy asks Big_Mama to sleep after a minute (the bench keeps it on)", false, 0, "lte", false, ""},
	{30, 50, "Camp: lights and music on The_Juice", false, 0, "lte", true, ""},
	{50, 52, "Packing up, key on", true, 0, "lte", false, ""},
	{52, 58, "Driving home at 55 mph", true, 90, "lte", false, "waiting"},
	{58, 60, "Home: Wi-Fi found, syncing the trip", false, 0, "home wifi", false, "syncing"},
}

func phaseAt(min float64) phase {
	for _, p := range demoScript {
		if min >= p.from && min < p.to {
			return p
		}
	}
	return demoScript[len(demoScript)-1]
}

// demoStep sets the car from the script. Called with b.mu held. Returns
// frames for anything that changed (key, sync, codes).
func (b *bench) demoStep() []string {
	c := &b.car
	el := b.now().Sub(b.demoStart).Minutes()
	b.demo.Loops = int(el / 60)
	b.demo.Min = math.Mod(el, 60)
	p := phaseAt(b.demo.Min)
	b.demo.Phase = p.words
	var out []string
	ts := b.now().Unix()
	if c.Ign != p.ign {
		c.Ign = p.ign
		out = append(out, b.hiFrame(ts))
		if !p.ign {
			out = append(out, b.atlas("bye", map[string]any{"why": "ign_off"}))
		} else {
			b.br.OffWhy = ""
		}
	}
	c.Target = p.kph
	c.Camp = p.camp
	b.uplink = p.uplink
	if p.sync != "" && c.SyncSt != p.sync {
		c.SyncSt = p.sync
		if p.sync == "synced" {
			c.Queue = 0
		} else if p.sync == "waiting" {
			c.Queue = 41
		}
		out = append(out, b.atlas("sync", map[string]any{"st": c.SyncSt, "q": c.Queue, "last": ts - 3600, "via": p.uplink, "err": ""}))
	}
	// A check-engine code shows up on the highway and is cleared at home.
	if b.demo.Min >= 15 && b.demo.Min < 58 && len(c.Codes) == 0 {
		c.Codes = []string{"P0420"}
		out = append(out, b.atlas("dtc", map[string]any{"mil": 1, "codes": c.Codes}))
	} else if (b.demo.Min < 15 || b.demo.Min >= 58) && len(c.Codes) > 0 {
		c.Codes = []string{}
		out = append(out, b.atlas("dtc", map[string]any{"mil": 0, "codes": c.Codes}))
	}
	return out
}

// power works out what Atlas draws now. Called with b.mu held.
func (b *bench) power() Power {
	c := &b.car
	syncing := c.SyncSt == "syncing"
	pi := 2.4
	if syncing {
		pi += 0.8
	}
	modem := 0.0
	switch {
	case b.uplink == "lte" && c.Ign:
		modem = 1.4 // light sync bursts while driving
	case b.uplink == "lte":
		modem = 0.6 // connected, idle
	}
	parts := []Part{
		{"Big_Mama (Pi 3B+)", pi},
		{"SSD (X852 + mSATA)", 0.9},
		{"Lil_Guy (bridge ESP)", 0.3},
	}
	if modem > 0 {
		parts = append(parts, Part{"4G modem", modem})
	}
	if c.Camp {
		parts = append(parts, Part{"Camp lights", 6}, Part{"Speaker", 4})
	}
	sum := 0.0
	for _, p := range parts {
		sum += p.W
	}
	loss := sum * 0.1 // the 5 V buck is about 90 % efficient
	parts = append(parts, Part{"Buck loss", r1(loss)})
	pw := Power{Parts: parts, LoadW: r1(sum + loss), Uplink: b.uplink}
	if c.Ign {
		pw.ChargeW = 25 // the truck's DC-DC charger
	} else if c.Chg {
		pw.ChargeW = 20 // shore power or solar
	}
	if c.SOC >= 100 {
		pw.ChargeW = 0
	}
	pw.JuiceWh = r1(c.SOC / 100 * JuiceWh)
	if pw.ChargeW == 0 && pw.LoadW > 0 {
		pw.HoursLeft = r1(math.Max(0, (c.SOC-15)/100*JuiceWh/pw.LoadW))
	}
	return pw
}

// juice moves The_Juice by the power balance over dt. Called with b.mu held.
func (b *bench) juice(dt time.Duration) {
	pw := b.power()
	net := pw.ChargeW - pw.LoadW // while charging, the charger covers the load too
	b.car.SOC = math.Max(0, math.Min(100, b.car.SOC+net*dt.Hours()/JuiceWh*100))
}

func hm(d time.Duration) string {
	d = d.Round(time.Second)
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}
