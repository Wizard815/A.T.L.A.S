// Package power works out which supply is running Atlas and builds the
// "power" frame.
//
// Three supplies, picked by the hardware (ideal diodes), reported here:
//
//   - truck: only while the engine runs (the truck feed is switched by
//     ignition and only wins once the alternator lifts it above about 13.2 V);
//   - house: an external 12 V battery or power station (Jackery, EcoFlow,
//     a 12 V battery with solar) on the Anderson socket;
//   - reserve: the LTO pack in the box, used only when both are gone, for
//     the final sync and shutdown.
package power

import (
	"math"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// Reading is one snapshot of the sensors.
type Reading struct {
	Running    bool    // engine running (OBD2 rpm > 0, or ACC and > 13.2 V)
	TruckV     float64 // truck feed volts (0 when switched off)
	HouseV     float64 // house input volts (0 when unplugged)
	HouseIn    float64 // house watts in (solar), from its monitor if any
	HouseOut   float64 // watts Atlas draws from the house input
	HouseSoC   float64 // percent, -1 when unknown
	HouseWh    float64 // house capacity in Wh when known (for hours left)
	HouseName  string
	ReserveV   float64
	ReserveSoC float64 // percent

	// Emergency mode, for the frame: on, and hours left at its duty cycle.
	Emergency      bool
	EmergencyHours float64
}

// Limits for picking and warnings.
type Limits struct {
	ChargingV     float64 // truck volts that mean the alternator is charging
	HouseCutoffV  float64 // the charger stops drawing from the house below this
	HouseLowSoC   float64 // amber warning for the house supply
	ReserveLowSoC float64 // amber
	ReserveOffSoC float64 // red: save and shut down (emergency mode goes below it)
}

// DefaultLimits match docs/power.md.
var DefaultLimits = Limits{
	ChargingV: 13.2, HouseCutoffV: 12.2,
	HouseLowSoC: 20, ReserveLowSoC: 30, ReserveOffSoC: 15,
}

// Source returns "truck", "house" or "reserve".
func (l Limits) Source(r Reading) string {
	switch {
	case r.Running && r.TruckV >= l.ChargingV:
		return "truck"
	case r.HouseV >= l.HouseCutoffV && (r.HouseSoC < 0 || r.HouseSoC > 0):
		return "house"
	default:
		return "reserve"
	}
}

// Warn returns 0, 2 (amber) or 3 (red: shut down now).
func (l Limits) Warn(r Reading) int {
	src := l.Source(r)
	switch {
	case src == "reserve" && r.ReserveSoC <= l.ReserveOffSoC:
		return 3
	case src == "reserve" && r.ReserveSoC <= l.ReserveLowSoC:
		return 2
	case src == "house" && r.HouseSoC >= 0 && r.HouseSoC <= l.HouseLowSoC:
		return 2
	}
	return 0
}

// HoursLeft is how long the house supply lasts at the current net draw, or
// -1 when unknown or charging.
func HoursLeft(r Reading) float64 {
	net := r.HouseOut - r.HouseIn
	if r.HouseSoC < 0 || r.HouseWh <= 0 || net <= 0 {
		return -1
	}
	return r.HouseWh * r.HouseSoC / 100 / net
}

type powerFrame struct {
	M    string   `json:"m"`
	T    string   `json:"t"`
	Src  string   `json:"src"`
	Run  int      `json:"run"`
	TV   float64  `json:"tv"`
	HV   *float64 `json:"hv,omitempty"` // left out when nothing is plugged in
	HSoC *int     `json:"hsoc,omitempty"`
	HIn  int      `json:"hin"`
	HOut int      `json:"hout"`
	HH   *int     `json:"hh,omitempty"`
	HN   string   `json:"hn,omitempty"`
	RV   float64  `json:"rv"`
	RSoC int      `json:"rsoc"`
	W    int      `json:"w"`
	Em   int      `json:"em,omitempty"`
	EH   *int     `json:"eh,omitempty"`
}

// Frame builds the DASH "power" frame.
func (l Limits) Frame(r Reading) (string, error) {
	f := powerFrame{
		M: "atlas", T: "power", Src: l.Source(r),
		TV:  round1(r.TruckV),
		HIn: int(math.Round(r.HouseIn)), HOut: int(math.Round(r.HouseOut)),
		HN: r.HouseName, RV: round1(r.ReserveV),
		RSoC: int(math.Round(r.ReserveSoC)), W: l.Warn(r),
	}
	if r.Running {
		f.Run = 1
	}
	if r.Emergency {
		f.Em = 1
		h := int(math.Round(r.EmergencyHours))
		f.EH = &h
	}
	if r.HouseV > 1 {
		v := round1(r.HouseV)
		f.HV = &v
	}
	if r.HouseSoC >= 0 && r.HouseV > 0 {
		v := int(math.Round(r.HouseSoC))
		f.HSoC = &v
	}
	if h := HoursLeft(r); h >= 0 {
		v := int(math.Round(h))
		f.HH = &v
	}
	return frame.Encode(f)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
