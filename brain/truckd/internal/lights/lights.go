// Package lights keeps the light module's channels and the rules that lock
// some of them off (a light bar above road speed, everything a while after
// the truck is parked).
package lights

import (
	"fmt"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// Channel is one output on the light module.
type Channel struct {
	Name     string
	Dimmable bool    // MOSFET with PWM; relays are on/off only
	MaxMPH   float64 // forced off above this speed, 0 = no limit
	On       bool
	Level    int // 0 to 100, only for dimmable channels
}

// State is every channel plus what the truck is doing.
type State struct {
	Channels []Channel
	// ParkedOffAfter turns everything off this long after the ignition goes
	// off, so lights can't flatten a battery. 0 = never.
	ParkedOffAfter time.Duration

	speedMPH float64
	ignOff   time.Time // zero while the ignition is on
	lockNote string
}

// MaxChannels is what fits in one frame and one module.
const MaxChannels = 8

// Set changes a channel. It returns an error the app can show as is.
func (s *State) Set(ch int, on bool, level int) error {
	if ch < 0 || ch >= len(s.Channels) {
		return fmt.Errorf("no light %d", ch)
	}
	c := &s.Channels[ch]
	if on && c.MaxMPH > 0 && s.speedMPH > c.MaxMPH {
		return fmt.Errorf("%s stays off above %.0f mph", c.Name, c.MaxMPH)
	}
	if level < 0 || level > 100 {
		return fmt.Errorf("level must be 0 to 100")
	}
	c.On = on
	switch {
	case !c.Dimmable && on:
		c.Level = 100
	case !on:
		c.Level = 0
	case level == 0:
		c.Level = 100
	default:
		c.Level = level
	}
	return nil
}

// Update feeds speed and ignition. It returns the channels it turned off.
func (s *State) Update(speedMPH float64, ignition bool, now time.Time) []int {
	s.speedMPH = speedMPH
	if ignition {
		s.ignOff = time.Time{}
	} else if s.ignOff.IsZero() {
		s.ignOff = now
	}
	var off []int
	s.lockNote = ""
	for i := range s.Channels {
		c := &s.Channels[i]
		if c.MaxMPH > 0 && speedMPH > c.MaxMPH {
			s.lockNote = fmt.Sprintf("%s off above %.0f mph", c.Name, c.MaxMPH)
			if c.On {
				c.On, c.Level = false, 0
				off = append(off, i)
			}
		}
		if c.On && s.ParkedOffAfter > 0 && !s.ignOff.IsZero() && now.Sub(s.ignOff) >= s.ParkedOffAfter {
			c.On, c.Level = false, 0
			off = append(off, i)
		}
	}
	return off
}

type lightsFrame struct {
	M    string   `json:"m"`
	T    string   `json:"t"`
	N    []string `json:"n"`
	On   []int    `json:"on"`
	Lvl  []*int   `json:"lvl"` // null for on/off-only channels
	Lock string   `json:"lock,omitempty"`
}

// Frame builds the DASH "lights" frame.
func (s *State) Frame() (string, error) {
	f := lightsFrame{M: "atlas", T: "lights", Lock: s.lockNote}
	for _, c := range s.Channels {
		f.N = append(f.N, c.Name)
		on := 0
		if c.On {
			on = 1
		}
		f.On = append(f.On, on)
		if c.Dimmable {
			l := c.Level
			f.Lvl = append(f.Lvl, &l)
		} else {
			f.Lvl = append(f.Lvl, nil)
		}
	}
	return frame.Encode(f)
}
