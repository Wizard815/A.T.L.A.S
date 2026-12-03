package power

import "time"

// Emergency mode lets Atlas keep going on the reserve below the normal
// shutdown point (stranded, stuck, lost, or the truck stolen), trading the
// reserve's last energy for staying reachable.
//
// In emergency mode Atlas stops everything optional and duty-cycles the Pi:
// it wakes every CheckEvery, sends a GPS fix and heartbeat over the best
// link (LTE, Meshtastic), checks for messages, and shuts down again. The
// bridge keeps Bluetooth, the clock and the fob. At FloorSoC it shuts down
// for good to protect the cells; charging ends emergency mode.
type Emergency struct {
	On         bool
	Since      time.Time
	Reason     string // "owner", "theft", "sos"
	FloorSoC   float64
	CheckEvery time.Duration
	AwakeFor   time.Duration
}

// DefaultEmergency: run down to 3 %, wake every 30 min for 2 min.
func DefaultEmergency() Emergency {
	return Emergency{FloorSoC: 3, CheckEvery: 30 * time.Minute, AwakeFor: 2 * time.Minute}
}

// Action is what the reserve level calls for.
type Action string

const (
	Run        Action = "run"          // normal
	SaveAndOff Action = "save_and_off" // normal low-battery shutdown, no wakes until charging
	DutyCycle  Action = "duty_cycle"   // emergency: short wakes only
	FinalOff   Action = "final_off"    // emergency floor reached
)

// Decide returns what to do on the reserve at socPct. charging true (truck
// running or house power) always means Run and ends emergency mode.
func (l Limits) Decide(e *Emergency, r Reading, charging bool) Action {
	if charging || l.Source(r) != "reserve" {
		if e.On {
			e.On = false
		}
		return Run
	}
	soc := r.ReserveSoC
	if e.On {
		switch {
		case soc <= e.FloorSoC:
			return FinalOff
		case soc <= l.ReserveOffSoC:
			return DutyCycle
		}
		return Run
	}
	if soc <= l.ReserveOffSoC {
		return SaveAndOff
	}
	return Run
}

// HoursAt estimates how long emergency duty-cycling lasts on what's left
// between socPct and the floor. awakeW is the Pi + LTE while awake, sleepW
// the bridge while asleep.
func (e Emergency) HoursAt(socPct, capacityWh, awakeW, sleepW float64) float64 {
	usable := (socPct - e.FloorSoC) / 100 * capacityWh
	if usable <= 0 {
		return 0
	}
	cycle := e.CheckEvery.Hours()
	if cycle <= 0 {
		return 0
	}
	awake := e.AwakeFor.Hours()
	perHour := (awake*awakeW + (cycle-awake)*sleepW) / cycle
	return usable / perHour
}
