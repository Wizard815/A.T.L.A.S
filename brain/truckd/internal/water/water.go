// Package water keeps the camp water tanks: levels from a scale or level
// strips, tare, days left, and the DASH "water" frame.
package water

import (
	"fmt"
	"math"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// MaxTanks is what fits in the frame and the module.
const MaxTanks = 4

// Tank is one container.
type Tank struct {
	Name    string
	CapL    float64 // capacity in litres
	TareKg  float64 // weight of the empty container (scale tanks)
	Litres  float64
	TempC   *float64 // nil when the tank has no probe
	history []point  // level over the last 26 hours
}

type point struct {
	at time.Time
	l  float64
}

// FromScale sets the level from a scale reading: 1 L of water = 1 kg.
func (t *Tank) FromScale(kg float64, at time.Time) {
	t.set(math.Max(0, kg-t.TareKg), at)
}

// FromPercent sets the level from level strips (percent of capacity).
func (t *Tank) FromPercent(pct float64, at time.Time) {
	t.set(t.CapL*pct/100, at)
}

// Tare records the current scale reading as empty ("Empty now").
func (t *Tank) Tare(kg float64) { t.TareKg = kg; t.Litres = 0; t.history = nil }

func (t *Tank) set(l float64, at time.Time) {
	if t.CapL > 0 && l > t.CapL*1.05 {
		l = t.CapL
	}
	t.Litres = l
	t.history = append(t.history, point{at, l})
	cut := at.Add(-26 * time.Hour)
	i := 0
	for i < len(t.history) && t.history[i].at.Before(cut) {
		i++
	}
	t.history = t.history[i:]
}

// UsePerDay is litres used over the last day (refills don't count), or -1
// with less than 6 hours of history.
func (t *Tank) UsePerDay(now time.Time) float64 {
	if len(t.history) < 2 || now.Sub(t.history[0].at) < 6*time.Hour {
		return -1
	}
	from := now.Add(-24 * time.Hour)
	used := 0.0
	var start time.Time
	for i := 1; i < len(t.history); i++ {
		a, b := t.history[i-1], t.history[i]
		if b.at.Before(from) {
			continue
		}
		if start.IsZero() {
			start = a.at
			if start.Before(from) {
				start = from
			}
		}
		if d := a.l - b.l; d > 0 {
			used += d
		}
	}
	span := now.Sub(start).Hours()
	if start.IsZero() || span <= 0 {
		return -1
	}
	return used * 24 / span
}

// DaysLeft at the last day's use, or -1 when unknown or not being used.
func (t *Tank) DaysLeft(now time.Time) float64 {
	u := t.UsePerDay(now)
	if u <= 0.05 {
		return -1
	}
	return t.Litres / u
}

// Warn is 3 for freezing (<= 1 C), 2 for 20 % or less, else 0.
func (t *Tank) Warn() int {
	switch {
	case t.TempC != nil && *t.TempC <= 1:
		return 3
	case t.CapL > 0 && t.Litres <= t.CapL*0.2:
		return 2
	}
	return 0
}

type waterFrame struct {
	M   string     `json:"m"`
	T   string     `json:"t"`
	N   []string   `json:"n"`
	L   []float64  `json:"l"`
	Cap []float64  `json:"cap"`
	C   []*float64 `json:"c"`
	DL  []*float64 `json:"dl"`
	W   int        `json:"w"`
}

// Frame builds the DASH "water" frame for up to MaxTanks tanks.
func Frame(tanks []Tank, now time.Time) (string, error) {
	if len(tanks) > MaxTanks {
		return "", fmt.Errorf("water: %d tanks, at most %d", len(tanks), MaxTanks)
	}
	f := waterFrame{M: "atlas", T: "water"}
	for i := range tanks {
		t := &tanks[i]
		f.N = append(f.N, t.Name)
		f.L = append(f.L, r1(t.Litres))
		f.Cap = append(f.Cap, r1(t.CapL))
		if t.TempC != nil {
			c := r1(*t.TempC)
			f.C = append(f.C, &c)
		} else {
			f.C = append(f.C, nil)
		}
		if d := t.DaysLeft(now); d >= 0 {
			d = r1(d)
			f.DL = append(f.DL, &d)
		} else {
			f.DL = append(f.DL, nil)
		}
		if w := t.Warn(); w > f.W {
			f.W = w
		}
	}
	return frame.Encode(f)
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }
