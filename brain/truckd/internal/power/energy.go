package power

import (
	"fmt"
	"math"
)

// Use is the answer to "how much battery does running X watts for H hours
// take?". Language models get this wrong, so truckd answers it (the model
// calls it as a tool).
type Use struct {
	Wh        float64 // energy taken from the battery
	Percent   float64 // of the usable capacity
	LeftPct   float64 // what's left afterwards, from StartPct
	HoursFull float64 // how long a full battery runs this load
	Note      string
}

// Inverter is the AC efficiency when the load runs from the power
// station's AC outlets instead of its 12 V or USB ports.
const Inverter = 0.85

// Energy works out a load on a battery of capacityWh. ac true means the load
// is on the AC outlets. startPct is the charge now (100 if unknown).
func Energy(watts, hours, capacityWh float64, ac bool, startPct float64) (Use, error) {
	if watts < 0 || hours < 0 || capacityWh <= 0 {
		return Use{}, fmt.Errorf("watts and hours can't be negative, and the battery needs a capacity")
	}
	eff := 1.0
	note := "12 V or USB output"
	if ac {
		eff = Inverter
		note = fmt.Sprintf("AC outlet, %.0f %% inverter efficiency", Inverter*100)
	}
	wh := watts * hours / eff
	u := Use{
		Wh:      round1(wh),
		Percent: round1(wh / capacityWh * 100),
		Note:    note,
	}
	u.LeftPct = round1(math.Max(0, startPct-u.Percent))
	if watts > 0 {
		u.HoursFull = round1(capacityWh * eff / watts)
	}
	return u, nil
}
