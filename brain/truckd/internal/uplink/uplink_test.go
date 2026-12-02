package uplink

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func healthy(name string, k Kind, metered bool, since time.Duration) Uplink {
	return Uplink{Name: name, Kind: k, Metered: metered, Up: true, OKSince: t0.Add(-since)}
}

func TestUplink_PicksBestSettled(t *testing.T) {
	p := DefaultPolicy
	links := []Uplink{
		healthy("wwan0", LTE, true, time.Hour),
		healthy("wlan1", HomeWiFi, false, time.Minute),
		healthy("eth0", Starlink, true, time.Hour),
	}
	if got := p.Pick(links, "wwan0", t0); got != "wlan1" {
		t.Errorf("pick = %q, want wlan1", got)
	}
}

func TestUplink_WaitsForSettleBeforeSwitching(t *testing.T) {
	p := DefaultPolicy
	links := []Uplink{
		healthy("wwan0", LTE, true, time.Hour),
		healthy("wlan1", WiFi, false, 5*time.Second), // campground just joined
	}
	if got := p.Pick(links, "wwan0", t0); got != "wwan0" {
		t.Errorf("pick = %q, want wwan0 until wlan1 settles", got)
	}
	if got := p.Pick(links, "wwan0", t0.Add(20*time.Second)); got != "wlan1" {
		t.Errorf("pick after settle = %q, want wlan1", got)
	}
}

func TestUplink_FailsOverAtOnce(t *testing.T) {
	p := DefaultPolicy
	wifi := healthy("wlan1", WiFi, false, time.Hour)
	for i := 0; i < 3; i++ {
		wifi.Probe(false, 0, t0)
	}
	links := []Uplink{wifi, healthy("wwan0", LTE, true, 3*time.Second)}
	if got := p.Pick(links, "wlan1", t0); got != "wwan0" {
		t.Errorf("pick = %q, want wwan0 (not settled, but the current link is dead)", got)
	}
}

func TestUplink_NeverRoutesOverMesh(t *testing.T) {
	p := DefaultPolicy
	links := []Uplink{{Name: "mesh", Kind: Mesh, Up: true}}
	if got := p.Pick(links, "", t0); got != "" {
		t.Errorf("pick = %q, want offline", got)
	}
	if got := p.Route(links, "", Alerts); got != "mesh" {
		t.Errorf("alerts route = %q, want mesh", got)
	}
	if got := p.Route(links, "", Light); got != "" {
		t.Errorf("light route = %q, want none", got)
	}
}

func TestUplink_MeteredRules(t *testing.T) {
	p := DefaultPolicy
	links := []Uplink{
		healthy("wwan0", LTE, true, time.Hour),
		healthy("eth0", Starlink, true, time.Hour),
	}
	picked := p.Pick(links, "", t0)
	if picked != "eth0" {
		t.Fatalf("pick = %q, want eth0 (Starlink beats LTE)", picked)
	}
	if got := p.Route(links, picked, Light); got != "eth0" {
		t.Errorf("light = %q", got)
	}
	if got := p.Route(links, picked, Files); got != "" {
		t.Errorf("files on metered links = %q, want wait", got)
	}
	// Unmetered Starlink (unlimited plan): files go.
	links[1].Metered = false
	if got := p.Route(links, picked, Files); got != "eth0" {
		t.Errorf("files on unlimited Starlink = %q", got)
	}
}

func TestUplink_ProbeAndMetric(t *testing.T) {
	u := Uplink{Name: "wlan1", Kind: WiFi, Up: true}
	u.Probe(true, 40, t0)
	if !u.OKSince.Equal(t0) || !DefaultPolicy.Healthy(u) {
		t.Errorf("after good probe: %+v", u)
	}
	u.Probe(true, 30, t0.Add(10*time.Second))
	if !u.OKSince.Equal(t0) {
		t.Error("OKSince moved on a second good probe")
	}
	u.Probe(false, 0, t0.Add(20*time.Second))
	if DefaultPolicy.Healthy(u) {
		t.Error("healthy right after a failure resets OKSince")
	}
	if Metric(u, "wlan1") != 50 || Metric(u, "eth0") != 130 {
		t.Errorf("metrics = %d, %d", Metric(u, "wlan1"), Metric(u, "eth0"))
	}
}

func TestUplink_EachLinkHasItsOwnCap(t *testing.T) {
	p := DefaultPolicy
	lte := Uplink{Name: "wwan0", Kind: LTE, Metered: true, CapGB: 10, UsedGB: 10, Up: true, OKSince: t0.Add(-time.Minute)}
	phone := Uplink{Name: "usb0", Kind: Phone, Metered: true, CapGB: 50, UsedGB: 3, Up: true, OKSince: t0.Add(-time.Minute)}
	if p.Allowed(lte, Light) || !p.Allowed(lte, Alerts) {
		t.Fatal("a capped LTE line should carry alerts only")
	}
	if !p.Allowed(phone, Light) {
		t.Fatal("the phone has its own budget left")
	}
	if got := p.Route([]Uplink{lte, phone}, "wwan0", Light); got != "usb0" {
		t.Fatalf("light data should move to the phone, got %q", got)
	}
	free := Uplink{Kind: Starlink, Metered: true, UsedGB: 400}
	if free.Capped() {
		t.Fatal("no cap set means never capped")
	}
}
