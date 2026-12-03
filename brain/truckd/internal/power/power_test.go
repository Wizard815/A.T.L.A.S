package power

import (
	"strings"
	"testing"
)

func TestPower_Source(t *testing.T) {
	l := DefaultLimits
	cases := []struct {
		name string
		r    Reading
		want string
	}{
		{"engine running", Reading{Running: true, TruckV: 14.2, HouseV: 12.9, HouseSoC: 80}, "truck"},
		{"key on, engine off: not the truck", Reading{Running: false, TruckV: 12.6, HouseV: 12.9, HouseSoC: 80}, "house"},
		{"running but not charging yet", Reading{Running: true, TruckV: 12.4, HouseV: 0, HouseSoC: -1}, "reserve"},
		{"house plugged, no data", Reading{HouseV: 12.8, HouseSoC: -1}, "house"},
		{"house below cutoff", Reading{HouseV: 12.0, HouseSoC: -1}, "reserve"},
		{"house empty by its own monitor", Reading{HouseV: 12.3, HouseSoC: 0}, "reserve"},
		{"nothing", Reading{HouseSoC: -1, ReserveSoC: 90}, "reserve"},
	}
	for _, c := range cases {
		if got := l.Source(c.r); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestPower_Warn(t *testing.T) {
	l := DefaultLimits
	if w := l.Warn(Reading{HouseSoC: -1, ReserveSoC: 14}); w != 3 {
		t.Errorf("reserve 14%%: %d, want 3", w)
	}
	if w := l.Warn(Reading{HouseSoC: -1, ReserveSoC: 25}); w != 2 {
		t.Errorf("reserve 25%%: %d, want 2", w)
	}
	if w := l.Warn(Reading{HouseV: 12.5, HouseSoC: 15, ReserveSoC: 100}); w != 2 {
		t.Errorf("house 15%%: %d, want 2", w)
	}
	// Reserve low doesn't matter while the truck runs.
	if w := l.Warn(Reading{Running: true, TruckV: 14, HouseSoC: -1, ReserveSoC: 3}); w != 0 {
		t.Errorf("truck running: %d, want 0", w)
	}
}

func TestPower_HoursLeft(t *testing.T) {
	r := Reading{HouseSoC: 50, HouseWh: 1000, HouseOut: 25, HouseIn: 0}
	if h := HoursLeft(r); h != 20 {
		t.Errorf("hours = %v, want 20", h)
	}
	r.HouseIn = 40 // solar covers it
	if h := HoursLeft(r); h != -1 {
		t.Errorf("charging: %v, want -1", h)
	}
}

func TestPower_Frame(t *testing.T) {
	f, err := DefaultLimits.Frame(Reading{
		TruckV: 0, HouseV: 12.94, HouseIn: 45, HouseOut: 18, HouseSoC: 82,
		HouseWh: 1000, HouseName: "Jackery", ReserveV: 13.21, ReserveSoC: 96,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"t":"power"`, `"src":"house"`, `"hv":12.9`, `"hsoc":82`, `"hin":45`, `"hn":"Jackery"`, `"rsoc":96`, `"w":0`} {
		if !strings.Contains(f, want) {
			t.Errorf("frame %s missing %s", f, want)
		}
	}
	g, _ := DefaultLimits.Frame(Reading{HouseSoC: -1, HouseName: "Jackery", ReserveSoC: 90})
	if strings.Contains(g, `"hv"`) {
		t.Errorf("unplugged house should leave out hv: %s", g)
	}
	if strings.Contains(f, `"hh"`) {
		t.Errorf("charging should leave out hh: %s", f)
	}
}
