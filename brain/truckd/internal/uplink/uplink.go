// Package uplink picks how Atlas gets online. Every way is a core feature:
// home or campground Wi-Fi, wired Ethernet (a home cable or Starlink),
// Starlink over Wi-Fi, the LTE modem (USB or HAT), a phone over USB or
// Bluetooth, and Meshtastic for tiny messages only.
//
// truckd probes each up link, picks the best healthy one, and tells
// NetworkManager by setting route metrics. What may go over a link depends on
// whether it's metered.
package uplink

import (
	"sort"
	"time"
)

// Kind is the type of link.
type Kind string

const (
	HomeWiFi Kind = "home_wifi" // a known home network (WireGuard to home)
	Wired    Kind = "wired"     // Ethernet with a DHCP server on it (home cable, Starlink with its Ethernet adapter)
	WiFi     Kind = "wifi"      // other known Wi-Fi: campground, friend, Starlink router's Wi-Fi
	Starlink Kind = "starlink"  // Starlink detected (by its 192.168.100.1 dish API) on Wi-Fi or Ethernet
	LTE      Kind = "lte"       // the modem, USB or HAT (wwan0)
	Phone    Kind = "phone"     // USB tether (usb0) or Bluetooth tether (bnep0)
	Mesh     Kind = "mesh"      // Meshtastic: alerts and heartbeats only
)

// Class is what wants to be sent.
type Class int

const (
	Alerts  Class = iota // alarms, heartbeat: tiny
	Light                // frames, logs, GPX, weather, thumbnails
	Files                // photos, video, Truck Share sync
	Updates              // OS, containers, map packs
)

// Uplink is one way online and what truckd knows about it right now.
type Uplink struct {
	Name     string // interface or connection, e.g. "wlan1", "eth0", "wwan0"
	Kind     Kind
	Metered  bool // counts against a cap (LTE, phone, Starlink on a data plan)
	Priority int  // lower is better; defaults come from DefaultPriority

	// Each metered link has its own monthly budget: the LTE line, a phone
	// plan, a travel router's SIM, a Starlink data plan. 0 = no cap.
	CapGB  float64
	UsedGB float64 // this billing month, counted by truckd on the interface

	Up        bool      // interface has an address
	OKSince   time.Time // first good probe in the current good run, zero if failing
	Failures  int       // failed probes in a row
	LatencyMS int
}

// DefaultPriority is the order Atlas prefers, best first.
var DefaultPriority = map[Kind]int{
	HomeWiFi: 10,
	Wired:    20,
	WiFi:     30,
	Starlink: 40,
	LTE:      50,
	Phone:    60,
	Mesh:     90,
}

// Policy holds the switching rules.
type Policy struct {
	// FailAfter failed probes in a row mark a link down (probes every 10 s).
	FailAfter int
	// Settle is how long a better link must be healthy before Atlas moves to
	// it, so a flaky campground Wi-Fi doesn't flip the route every minute.
	Settle time.Duration
	// MeteredOver tells whether a metered link may carry a class; the LTE
	// budget (docs/lte-data.md) can tighten it further.
	MeteredOver map[Class]bool
}

// DefaultPolicy: 3 failures (30 s), settle 20 s; metered links carry alerts
// and light data, not files or updates.
var DefaultPolicy = Policy{
	FailAfter: 3,
	Settle:    20 * time.Second,
	MeteredOver: map[Class]bool{
		Alerts: true, Light: true, Files: false, Updates: false,
	},
}

func (u Uplink) prio() int {
	if u.Priority != 0 {
		return u.Priority
	}
	if p, ok := DefaultPriority[u.Kind]; ok {
		return p
	}
	return 100
}

// Healthy means up and passing probes. Mesh has no IP; it's healthy when up.
func (p Policy) Healthy(u Uplink) bool {
	if !u.Up {
		return false
	}
	if u.Kind == Mesh {
		return true
	}
	return u.Failures < p.FailAfter && !u.OKSince.IsZero()
}

// settled is healthy long enough to switch to.
func (p Policy) settled(u Uplink, now time.Time) bool {
	return p.Healthy(u) && (u.Kind == Mesh || now.Sub(u.OKSince) >= p.Settle)
}

// Pick returns the name of the link the default route should use, given the
// one in use now (may be ""). It keeps the current link while it's healthy
// unless a better one has settled, and drops it at once when it fails. Mesh
// is never a default route. "" means offline.
func (p Policy) Pick(links []Uplink, current string, now time.Time) string {
	ls := append([]Uplink(nil), links...)
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].prio() < ls[j].prio() })
	var cur *Uplink
	for i := range ls {
		if ls[i].Name == current {
			cur = &ls[i]
		}
	}
	for _, u := range ls {
		if u.Kind == Mesh {
			continue
		}
		if cur != nil && u.Name == cur.Name && p.Healthy(u) {
			return u.Name // nothing better has settled
		}
		if p.settled(u, now) {
			return u.Name
		}
		// A healthy link that hasn't settled yet still beats being offline
		// when the current one is gone.
		if (cur == nil || !p.Healthy(*cur)) && p.Healthy(u) {
			return u.Name
		}
	}
	return ""
}

// Allowed says whether a class may go over a link.
func (p Policy) Allowed(u Uplink, c Class) bool {
	if u.Kind == Mesh {
		return c == Alerts
	}
	if !u.Metered {
		return true
	}
	if u.Capped() {
		return c == Alerts
	}
	return p.MeteredOver[c]
}

// Capped means a metered link has used its whole monthly cap: only alerts.
func (u Uplink) Capped() bool {
	return u.Metered && u.CapGB > 0 && u.UsedGB >= u.CapGB
}

// Route returns the link to use for a class: the picked default route if the
// class may use it, otherwise the best healthy link that allows it, otherwise
// "" (wait). Alerts fall back to Mesh.
func (p Policy) Route(links []Uplink, picked string, c Class) string {
	ls := append([]Uplink(nil), links...)
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].prio() < ls[j].prio() })
	for _, u := range ls {
		if u.Name == picked && p.Healthy(u) && p.Allowed(u, c) {
			return u.Name
		}
	}
	for _, u := range ls {
		if p.Healthy(u) && p.Allowed(u, c) {
			return u.Name
		}
	}
	return ""
}

// Metric is the NetworkManager route metric for a link: the picked one gets
// 50, the rest keep their order above it, so failover works even before
// truckd's next probe.
func Metric(u Uplink, picked string) int {
	if u.Name == picked {
		return 50
	}
	return 100 + u.prio()
}

// Probe records one health check (truckd fetches Overseer /health through
// WireGuard when home is reachable, else a captive-portal check URL).
func (u *Uplink) Probe(ok bool, latencyMS int, now time.Time) {
	if ok {
		if u.Failures > 0 || u.OKSince.IsZero() {
			u.OKSince = now
		}
		u.Failures = 0
		u.LatencyMS = latencyMS
		return
	}
	u.Failures++
	u.OKSince = time.Time{}
}
