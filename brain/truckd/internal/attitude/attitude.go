// Package attitude turns accelerometer and gyro readings into the truck's
// pitch (incline), roll (side tilt) and lateral g (the slip ball).
//
// Body axes after Remap: x forward, y left, z up. Accelerations are in g,
// rates in degrees per second.
//
//   - Pitch is positive nose up.
//   - Roll is positive leaning right (right side down).
//   - Lateral g is positive when the ball would swing right.
package attitude

import (
	"fmt"
	"math"
	"strings"
)

// Sample is one reading from the IMU, already in body axes.
type Sample struct {
	Ax, Ay, Az float64 // g
	Gx, Gy, Gz float64 // deg/s
	Dt         float64 // seconds since the previous sample
	// SpeedMS and AccelMS2 come from OBD2 or GPS. They remove the push of
	// braking, speeding up and turning from the tilt estimate. Zero is fine
	// when unknown.
	SpeedMS  float64
	AccelMS2 float64
}

// Attitude is the current estimate.
type Attitude struct {
	Pitch, Roll float64 // degrees
	LatG        float64 // g, body frame, the slip ball
}

// Limits are the warning angles in degrees. Level 2 is amber, level 3 red.
type Limits struct {
	PitchWarn, PitchDanger float64
	RollWarn, RollDanger   float64
	Hysteresis             float64
}

// DefaultLimits are cautious numbers for a stock mid-size pickup. Real
// rollover angles depend on load, tyres and lift, so treat red as "stop and
// think", not a guarantee.
var DefaultLimits = Limits{
	PitchWarn: 25, PitchDanger: 32,
	RollWarn: 20, RollDanger: 28,
	Hysteresis: 2,
}

const g0 = 9.80665

// Filter is a complementary filter: the gyro follows quick changes, the
// accelerometer pulls the result back to true over about a second.
type Filter struct {
	// Alpha is how much the gyro is trusted each step (0.98 at 50 Hz).
	Alpha float64
	// PitchZero and RollZero are the mount offsets from Level.
	PitchZero, RollZero float64

	att    Attitude
	primed bool
}

// NewFilter returns a filter with Alpha 0.98.
func NewFilter() *Filter { return &Filter{Alpha: 0.98} }

// AccelAngles gives pitch and roll from the accelerometer alone, after taking
// out the truck's own forward and turning acceleration.
func AccelAngles(s Sample) (pitch, roll float64) {
	ax := s.Ax - s.AccelMS2/g0
	// Turning: centripetal acceleration is v * yaw rate, toward the inside
	// of the turn (left turn = positive yaw rate = push to +y).
	ay := s.Ay - s.SpeedMS*rad(s.Gz)/g0
	az := s.Az
	pitch = deg(math.Atan2(ax, math.Hypot(ay, az)))
	roll = deg(math.Atan2(ay, az))
	return pitch, roll
}

// Update feeds one sample and returns the new attitude.
func (f *Filter) Update(s Sample) Attitude {
	ap, ar := AccelAngles(s)
	if !f.primed || s.Dt <= 0 {
		f.att.Pitch, f.att.Roll = ap, ar
		f.primed = true
	} else {
		// Positive rotation about +y (left) drops the nose; about +x
		// (forward) lifts the left side, which is leaning right.
		gp := f.att.Pitch - s.Gy*s.Dt
		gr := f.att.Roll + s.Gx*s.Dt
		f.att.Pitch = f.Alpha*gp + (1-f.Alpha)*ap
		f.att.Roll = f.Alpha*gr + (1-f.Alpha)*ar
	}
	// The ball swings opposite to the measured specific force.
	f.att.LatG = -s.Ay
	return f.Current()
}

// Current returns the estimate with the mount offsets removed.
func (f *Filter) Current() Attitude {
	return Attitude{
		Pitch: f.att.Pitch - f.PitchZero,
		Roll:  f.att.Roll - f.RollZero,
		LatG:  f.att.LatG,
	}
}

// Level records the current raw angles as zero. Call it parked on flat
// ground ("Level here" in the app).
func (f *Filter) Level() {
	f.PitchZero, f.RollZero = f.att.Pitch, f.att.Roll
}

// Warning tracks the alert level with hysteresis so it doesn't flicker on a
// bumpy trail.
type Warning struct {
	Limits Limits
	level  int
}

// Level returns 0 (fine), 2 (amber) or 3 (red) for the given attitude.
func (w *Warning) Level(a Attitude) int {
	l := w.Limits
	p, r := math.Abs(a.Pitch), math.Abs(a.Roll)
	h := 0.0
	want := 0
	switch {
	case p >= l.PitchDanger || r >= l.RollDanger:
		want = 3
	case p >= l.PitchWarn || r >= l.RollWarn:
		want = 2
	}
	if want < w.level {
		// Only drop once clear of the threshold by the hysteresis.
		h = l.Hysteresis
		switch {
		case w.level == 3 && (p >= l.PitchDanger-h || r >= l.RollDanger-h):
			want = 3
		case w.level >= 2 && want < 2 && (p >= l.PitchWarn-h || r >= l.RollWarn-h):
			want = 2
		}
	}
	w.level = want
	return want
}

// Remap turns sensor axes into body axes. spec names the sensor axis that
// points forward, left and up, for example "x,y,z" (board flat, x forward) or
// "-y,x,z" (board turned 90 degrees).
type Remap [3]struct {
	idx  int
	sign float64
}

// ParseRemap reads a spec like "-y,x,z".
func ParseRemap(spec string) (Remap, error) {
	var m Remap
	parts := strings.Split(strings.ReplaceAll(spec, " ", ""), ",")
	if len(parts) != 3 {
		return m, fmt.Errorf("attitude: remap %q needs three axes", spec)
	}
	seen := map[int]bool{}
	for i, p := range parts {
		sign := 1.0
		if strings.HasPrefix(p, "-") {
			sign, p = -1, p[1:]
		}
		idx := strings.Index("xyz", p)
		if len(p) != 1 || idx < 0 || seen[idx] {
			return m, fmt.Errorf("attitude: bad axis %q in remap %q", parts[i], spec)
		}
		seen[idx] = true
		m[i].idx, m[i].sign = idx, sign
	}
	return m, nil
}

// Apply remaps a vector from sensor axes to body axes.
func (m Remap) Apply(v [3]float64) [3]float64 {
	var out [3]float64
	for i := range m {
		out[i] = m[i].sign * v[m[i].idx]
	}
	return out
}

// Frame is the dash-mod "att" frame for DASH and S.C.R.E.E.N, one decimal.
func Frame(seq int, a Attitude, level int) string {
	return fmt.Sprintf(`{"m":"atlas","t":"att","s":%d,"p":%.1f,"r":%.1f,"g":%.2f,"w":%d}`,
		seq, round1(a.Pitch), round1(a.Roll), a.LatG, level)
}

func round1(v float64) float64 {
	r := math.Round(v*10) / 10
	if r == 0 {
		return 0 // no "-0.0"
	}
	return r
}

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }
