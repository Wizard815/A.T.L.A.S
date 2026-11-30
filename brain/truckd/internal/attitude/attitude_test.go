package attitude

import (
	"math"
	"strings"
	"testing"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.3f, want %.3f (±%.3f)", name, got, want, tol)
	}
}

// gravity returns what a still accelerometer reads at a pitch and roll.
func gravity(pitch, roll float64) Sample {
	p, r := rad(pitch), rad(roll)
	return Sample{
		Ax: math.Sin(p),
		Ay: math.Cos(p) * math.Sin(r),
		Az: math.Cos(p) * math.Cos(r),
	}
}

func TestAttitude_StaticAngles(t *testing.T) {
	for _, c := range []struct{ p, r float64 }{
		{0, 0}, {15, 0}, {-20, 0}, {0, 25}, {0, -10}, {12, -18},
	} {
		p, r := AccelAngles(gravity(c.p, c.r))
		near(t, "pitch", p, c.p, 0.01)
		near(t, "roll", r, c.r, 0.01)
	}
}

func TestAttitude_BrakingIsNotAHill(t *testing.T) {
	// Braking at 0.4 g on flat ground pushes the reading forward.
	s := gravity(0, 0)
	s.Ax = -0.4
	s.AccelMS2 = -0.4 * g0
	p, _ := AccelAngles(s)
	near(t, "pitch while braking", p, 0, 0.01)
}

func TestAttitude_TurnIsNotASideSlope(t *testing.T) {
	// Left turn at 15 m/s and 20 deg/s on flat ground.
	s := gravity(0, 0)
	s.SpeedMS, s.Gz = 15, 20
	s.Ay = s.SpeedMS * rad(s.Gz) / g0
	_, r := AccelAngles(s)
	near(t, "roll while turning", r, 0, 0.01)
}

func TestAttitude_FilterFollowsGyroAndSettles(t *testing.T) {
	f := NewFilter()
	f.Update(gravity(0, 0))
	// Tip to 10 deg roll over 1 s at 50 Hz using the gyro, with the
	// accelerometer agreeing at each step.
	for i := 1; i <= 50; i++ {
		s := gravity(0, float64(i)*0.2)
		s.Gx, s.Dt = 10, 0.02
		f.Update(s)
	}
	near(t, "roll after tip", f.Current().Roll, 10, 0.3)
	// Hold still; it stays.
	for i := 0; i < 100; i++ {
		s := gravity(0, 10)
		s.Dt = 0.02
		f.Update(s)
	}
	near(t, "roll held", f.Current().Roll, 10, 0.05)
}

func TestAttitude_GyroSignNoseUp(t *testing.T) {
	f := NewFilter()
	f.Alpha = 1 // gyro only
	f.Update(gravity(0, 0))
	s := gravity(0, 0)
	s.Gy, s.Dt = -10, 1 // rotation about -y lifts the nose
	near(t, "pitch from gyro", f.Update(s).Pitch, 10, 0.001)
}

func TestAttitude_Level(t *testing.T) {
	f := NewFilter()
	f.Update(gravity(3, -2)) // box mounted slightly crooked
	f.Level()
	a := f.Current()
	near(t, "pitch after level", a.Pitch, 0, 1e-9)
	near(t, "roll after level", a.Roll, 0, 1e-9)
}

func TestAttitude_WarningHysteresis(t *testing.T) {
	w := Warning{Limits: DefaultLimits}
	steps := []struct {
		roll float64
		want int
	}{
		{10, 0}, {20, 2}, {19, 2}, {17.9, 0}, {28, 3}, {26.5, 3}, {25.9, 2}, {5, 0},
	}
	for _, s := range steps {
		if got := w.Level(Attitude{Roll: s.roll}); got != s.want {
			t.Errorf("roll %.1f: level %d, want %d", s.roll, got, s.want)
		}
	}
	if got := w.Level(Attitude{Pitch: -33}); got != 3 {
		t.Errorf("pitch -33: level %d, want 3", got)
	}
}

func TestAttitude_Remap(t *testing.T) {
	m, err := ParseRemap("-y, x, z")
	if err != nil {
		t.Fatal(err)
	}
	got := m.Apply([3]float64{1, 2, 3})
	if got != [3]float64{-2, 1, 3} {
		t.Errorf("remap = %v", got)
	}
	for _, bad := range []string{"x,y", "x,x,z", "x,w,z", "xy,z,y"} {
		if _, err := ParseRemap(bad); err == nil {
			t.Errorf("ParseRemap(%q) should fail", bad)
		}
	}
}

func TestAttitude_FrameFitsAndRounds(t *testing.T) {
	f := Frame(123456, Attitude{Pitch: -0.04, Roll: 12.345, LatG: -0.123}, 2)
	want := `{"m":"atlas","t":"att","s":123456,"p":0.0,"r":12.3,"g":-0.12,"w":2}`
	if f != want {
		t.Errorf("frame\n got %s\nwant %s", f, want)
	}
	if len(f) > 240 || strings.Contains(f, "-0.0,") {
		t.Errorf("frame too long or has -0.0: %s", f)
	}
}
