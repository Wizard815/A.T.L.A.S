package power

import (
	"strings"
	"testing"
	"time"
)

func TestPower_EmergencyGoesPastShutdown(t *testing.T) {
	l := DefaultLimits
	onReserve := func(soc float64) Reading { return Reading{HouseSoC: -1, ReserveSoC: soc} }
	e := DefaultEmergency()

	if a := l.Decide(&e, onReserve(14), false); a != SaveAndOff {
		t.Errorf("normal at 14%%: %s, want save_and_off", a)
	}
	e.On = true
	if a := l.Decide(&e, onReserve(14), false); a != DutyCycle {
		t.Errorf("emergency at 14%%: %s, want duty_cycle", a)
	}
	if a := l.Decide(&e, onReserve(40), false); a != Run {
		t.Errorf("emergency at 40%%: %s, want run", a)
	}
	if a := l.Decide(&e, onReserve(3), false); a != FinalOff {
		t.Errorf("emergency at floor: %s, want final_off", a)
	}
	// Charging ends emergency mode.
	if a := l.Decide(&e, onReserve(3), true); a != Run || e.On {
		t.Errorf("charging: %s, on=%v", a, e.On)
	}
}

func TestPower_EmergencyHours(t *testing.T) {
	e := DefaultEmergency()
	// 115 Wh LTO at 15 %, Pi + LTE 4 W awake 2 min, bridge 0.03 W asleep.
	h := e.HoursAt(15, 115, 4, 0.03)
	if h < 40 || h > 55 {
		t.Errorf("hours = %.0f, want about 2 days", h)
	}
	e.CheckEvery = time.Duration(0)
	if e.HoursAt(15, 115, 4, 0.03) != 0 {
		t.Error("zero cycle should give 0")
	}
}

func TestPower_FrameEmergency(t *testing.T) {
	f, err := DefaultLimits.Frame(Reading{HouseSoC: -1, ReserveSoC: 9, Emergency: true, EmergencyHours: 14.4})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f, `"em":1,"eh":14`) {
		t.Errorf("frame = %s", f)
	}
	g, _ := DefaultLimits.Frame(Reading{HouseSoC: -1, ReserveSoC: 90})
	if strings.Contains(g, `"em"`) {
		t.Errorf("em when off: %s", g)
	}
}
