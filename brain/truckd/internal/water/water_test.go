package water

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)

func TestWater_ScaleAndTare(t *testing.T) {
	tk := Tank{Name: "Camp", CapL: 18.9}
	tk.Tare(1.2) // empty bucket
	tk.FromScale(14.8, t0)
	if tk.Litres < 13.59 || tk.Litres > 13.61 {
		t.Errorf("litres = %v, want 13.6", tk.Litres)
	}
	tk.FromScale(0.9, t0) // bucket lifted off: never negative
	if tk.Litres != 0 {
		t.Errorf("litres = %v, want 0", tk.Litres)
	}
}

func TestWater_DaysLeftIgnoresRefill(t *testing.T) {
	tk := Tank{Name: "Camp", CapL: 20}
	// 1 L every 2 hours for a day, with a refill in the middle.
	l := 18.0
	for h := 0; h <= 24; h += 2 {
		if h == 12 {
			l = 20
		}
		tk.FromPercent(l/20*100, t0.Add(time.Duration(h)*time.Hour))
		l--
	}
	now := t0.Add(24 * time.Hour)
	u := tk.UsePerDay(now)
	if u < 11 || u > 13 {
		t.Errorf("use per day = %.2f, want about 12", u)
	}
	if d := tk.DaysLeft(now); d < 1.0 || d > 1.4 { // 14 L left at about 11 to 12 L a day
		t.Errorf("days left = %.2f", d)
	}
}

func TestWater_NotEnoughHistory(t *testing.T) {
	tk := Tank{CapL: 20}
	tk.FromPercent(50, t0)
	tk.FromPercent(45, t0.Add(time.Hour))
	if d := tk.DaysLeft(t0.Add(time.Hour)); d != -1 {
		t.Errorf("days left = %v, want -1", d)
	}
}

func TestWater_FrameMatchesDash(t *testing.T) {
	c := 3.1
	tanks := []Tank{{Name: "Camp", CapL: 18.9, Litres: 13.6, TempC: &c}, {Name: "Grey", CapL: 20, Litres: 4}}
	f, err := Frame(tanks, t0)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"m":"atlas","t":"water","n":["Camp","Grey"],"l":[13.6,4],"cap":[18.9,20],"c":[3.1,null],"dl":[null,null],"w":2}`
	if f != want {
		t.Errorf("frame\n got %s\nwant %s", f, want)
	}
	cold := 0.5
	tanks[0].TempC = &cold
	f, _ = Frame(tanks, t0)
	if !strings.HasSuffix(f, `"w":3}`) {
		t.Errorf("freezing: %s", f)
	}
	if _, err := Frame(make([]Tank, 5), t0); err == nil {
		t.Error("5 tanks accepted")
	}
}
