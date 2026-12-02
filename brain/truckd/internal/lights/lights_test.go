package lights

import (
	"strings"
	"testing"
	"time"
)

func newState() *State {
	return &State{
		Channels: []Channel{
			{Name: "Bar", MaxMPH: 25},
			{Name: "Ditch"},
			{Name: "Rock", Dimmable: true},
			{Name: "Amber"},
		},
		ParkedOffAfter: 30 * time.Minute,
	}
}

var t0 = time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)

func TestLights_SetAndLevels(t *testing.T) {
	s := newState()
	if err := s.Set(2, true, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(1, true, 40); err != nil {
		t.Fatal(err)
	}
	if s.Channels[2].Level != 40 || s.Channels[1].Level != 100 {
		t.Errorf("levels = %d, %d", s.Channels[2].Level, s.Channels[1].Level)
	}
	if err := s.Set(9, true, 0); err == nil {
		t.Error("channel 9 accepted")
	}
	if err := s.Set(2, true, 150); err == nil {
		t.Error("level 150 accepted")
	}
}

func TestLights_BarLockedAboveSpeed(t *testing.T) {
	s := newState()
	s.Update(10, true, t0)
	if err := s.Set(0, true, 0); err != nil {
		t.Fatal(err)
	}
	off := s.Update(40, true, t0)
	if len(off) != 1 || off[0] != 0 || s.Channels[0].On {
		t.Errorf("bar not turned off at 40 mph: %v", off)
	}
	if err := s.Set(0, true, 0); err == nil || !strings.Contains(err.Error(), "25 mph") {
		t.Errorf("err = %v", err)
	}
	f, _ := s.Frame()
	if !strings.Contains(f, `"lock":"Bar off above 25 mph"`) {
		t.Errorf("frame = %s", f)
	}
}

func TestLights_OffAfterParked(t *testing.T) {
	s := newState()
	s.Set(1, true, 0)
	s.Update(0, false, t0)
	if off := s.Update(0, false, t0.Add(29*time.Minute)); len(off) != 0 {
		t.Errorf("off too early: %v", off)
	}
	if off := s.Update(0, false, t0.Add(30*time.Minute)); len(off) != 1 {
		t.Errorf("not off after 30 min: %v", off)
	}
	// Ignition on resets the timer.
	s.Set(1, true, 0)
	s.Update(0, true, t0.Add(31*time.Minute))
	if off := s.Update(0, false, t0.Add(32*time.Minute)); len(off) != 0 {
		t.Errorf("timer not reset: %v", off)
	}
}

func TestLights_Frame(t *testing.T) {
	s := newState()
	s.Set(0, true, 0)
	s.Set(2, true, 40)
	f, err := s.Frame()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"m":"atlas","t":"lights","n":["Bar","Ditch","Rock","Amber"],"on":[1,0,1,0],"lvl":[null,null,40,null]}`
	if f != want {
		t.Errorf("frame\n got %s\nwant %s", f, want)
	}
}
