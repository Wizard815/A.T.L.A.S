package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// rig wires a bench to the pretend bridge, with one clock for both.
func rig(t *testing.T) (*bench, *fakeBridge, *clock) {
	t.Helper()
	c := &clock{t: time.Unix(1796212800, 0)}
	f := newFakeBridge(60 * time.Second)
	f.now = c.now
	b := newBench(f, true)
	b.now = c.now
	go b.readLoop(bufio.NewReader(f))
	return b, f, c
}

// waitFor polls the log for a line from the bridge containing want.
func waitFor(t *testing.T, b *bench, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		b.mu.Lock()
		for _, l := range b.log {
			if l.Dir == "in" && strings.Contains(l.Text, want) {
				b.mu.Unlock()
				return
			}
		}
		b.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no line from the bridge with %q; log: %+v", want, b.log)
}

func do(t *testing.T, srv *httptest.Server, body string) int {
	t.Helper()
	r, err := http.Post(srv.URL+"/api/do", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

func TestBench_PingAndFobThroughPage(t *testing.T) {
	b, _, _ := rig(t)
	srv := httptest.NewServer(b.routes([]byte("page")))
	defer srv.Close()
	if c := do(t, srv, `{"do":"ping"}`); c != 200 {
		t.Fatalf("ping: %d", c)
	}
	waitFor(t, b, `"t":"pong"`)
	if c := do(t, srv, `{"do":"fob","text":"lock"}`); c != 200 {
		t.Fatalf("fob: %d", c)
	}
	waitFor(t, b, `"a":"lock"`)
	b.mu.Lock()
	got := b.br.LastFob
	mac := b.br.MAC
	b.mu.Unlock()
	if !strings.HasPrefix(got, "lock: done") || mac == "" {
		t.Fatalf("last fob %q, mac %q", got, mac)
	}
	if c := do(t, srv, `{"do":"fob","text":"panic"}`); c != 400 {
		t.Fatalf("unknown fob action: %d, want 400", c)
	}
}

func TestBench_KeyOffAsksForShutdownAfterAMinute(t *testing.T) {
	b, _, c := rig(t)
	for _, a := range []Act{{Do: "ign", On: true}, {Do: "ign", On: false}} {
		lines, err := b.act(a)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			b.send(l)
		}
	}
	c.t = c.t.Add(61 * time.Second)
	for _, l := range b.step(2 * time.Second) {
		b.send(l)
	}
	waitFor(t, b, `"why":"acc"`)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.br.OffWhy != "acc" {
		t.Fatalf("off why %q", b.br.OffWhy)
	}
}

func TestBench_LowBatteryAsksForShutdown(t *testing.T) {
	b, _, _ := rig(t)
	lines, err := b.act(Act{Do: "scenario", Text: "low_battery"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		b.send(l)
	}
	// 18 % draining 2 %/min: under 15 % in about 2 minutes of steps.
	for i := 0; i < 60; i++ {
		for _, l := range b.step(5 * time.Second) {
			b.send(l)
		}
	}
	waitFor(t, b, `"why":"lowbatt"`)
}

func TestBench_FramesFitDashMod(t *testing.T) {
	b := newBench(&bytes.Buffer{}, true)
	b.act(Act{Do: "ign", On: true})
	b.act(Act{Do: "speed", Num: 100})
	for _, code := range []string{"P0420", "P0171", "P0300", "U0100", "C1234", "B0001", "P0128", "P0442"} {
		if _, err := b.act(Act{Do: "code", Text: code}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 10; i++ {
		for _, l := range b.step(2 * time.Second) {
			if len(l) > 240 {
				t.Fatalf("frame over 240 bytes: %s", l)
			}
			var v map[string]any
			if json.Unmarshal([]byte(l), &v) != nil || v["m"] != "atlas" {
				t.Fatalf("bad frame %s", l)
			}
		}
	}
	if b.car.Kph < 50 {
		t.Fatalf("speed didn't come up: %.1f", b.car.Kph)
	}
}

func TestBench_RefusesBadInput(t *testing.T) {
	b := newBench(&bytes.Buffer{}, true)
	for _, a := range []Act{
		{Do: "speed", Num: 50}, // key off
		{Do: "soc", Num: 120},
		{Do: "code", Text: "hello"},
		{Do: "sync", Text: "maybe"},
		{Do: "raw", Text: "not json"},
		{Do: "nope"},
	} {
		if _, err := b.act(a); err == nil {
			t.Errorf("%+v: want an error", a)
		}
	}
}

func TestBench_DemoHourIsRealistic(t *testing.T) {
	c := &clock{t: time.Unix(1796212800, 0)}
	b := newBench(&bytes.Buffer{}, true)
	b.now = c.now
	b.startDemo()
	sawCamp, sawHighway, keyChanges := false, false, 0
	lastIgn := b.car.Ign
	minSOC, maxSOC := 100.0, 0.0
	for i := 0; i < 1800; i++ { // 60 minutes in 2 s steps
		c.t = c.t.Add(2 * time.Second)
		for _, l := range b.step(2 * time.Second) {
			if len(l) > 240 {
				t.Fatalf("frame over 240 bytes: %s", l)
			}
		}
		if b.car.Ign != lastIgn {
			keyChanges++
			lastIgn = b.car.Ign
		}
		pw := b.power()
		if b.car.Camp {
			sawCamp = true
			if pw.LoadW < 12 || pw.LoadW > 20 {
				t.Fatalf("camp draw %.1f W, want about 15", pw.LoadW)
			}
			if pw.HoursLeft < 3 || pw.HoursLeft > 8 {
				t.Fatalf("camp hours left %.1f", pw.HoursLeft)
			}
		}
		if b.car.Kph > 95 {
			sawHighway = true
		}
		minSOC = min(minSOC, b.car.SOC)
		maxSOC = max(maxSOC, b.car.SOC)
	}
	if !sawCamp || !sawHighway {
		t.Fatalf("camp %v highway %v", sawCamp, sawHighway)
	}
	if keyChanges < 4 {
		t.Fatalf("key changed %d times", keyChanges)
	}
	// 20 min of camp at ~15 W is ~5 Wh of 115: a few percent, not tens.
	if minSOC < 70 || maxSOC > 100 {
		t.Fatalf("The_Juice went %.1f to %.1f %%", minSOC, maxSOC)
	}
	if b.demo.Loops != 1 && b.demo.Min > 1 {
		t.Fatalf("after an hour: loop %d minute %.1f", b.demo.Loops, b.demo.Min)
	}
	if s := b.screen(""); !strings.Contains(s, "ATLAS BENCH") || !strings.Contains(s, "Demo") {
		t.Fatalf("screen:\n%s", s)
	}
}

func TestBench_HandStopsDemo(t *testing.T) {
	b := newBench(&bytes.Buffer{}, true)
	b.startDemo()
	b.act(Act{Do: "ping"})
	if !b.demo.On {
		t.Fatal("ping stopped the demo")
	}
	b.act(Act{Do: "ign", On: true})
	if b.demo.On {
		t.Fatal("the key didn't stop the demo")
	}
}

func TestBench_ThrottledWords(t *testing.T) {
	for in, want := range map[string]string{
		"throttled=0x0":     "power good",
		"throttled=0x50005": "undervoltage now: the power bank or cable can't keep up",
		"throttled=0x50000": "undervoltage happened since boot (fine now)",
	} {
		if got := throttledWords(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestBench_ParseCameras(t *testing.T) {
	out := "Available cameras\n-----------------\n0 : imx708_wide [4608x2592 10-bit RGGB] (/base/soc/i2c0mux/i2c@1/imx708@1a)\n"
	if ok, m := parseCameras(out); !ok || m != "imx708_wide" {
		t.Fatalf("%v %q", ok, m)
	}
	if ok, _ := parseCameras("No cameras available!\n"); ok {
		t.Fatal("found a camera in 'No cameras available'")
	}
}
