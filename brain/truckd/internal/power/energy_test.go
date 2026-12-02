package power

import "testing"

func TestPower_EnergyJackery1000(t *testing.T) {
	// The trip-test question: 2 h at 105 W on a Jackery 1000 (about 1002 Wh).
	u, err := Energy(105, 2, 1002, false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if u.Wh != 210 || u.Percent != 21 || u.LeftPct != 79 {
		t.Errorf("12 V: %+v", u)
	}
	u, _ = Energy(105, 2, 1002, true, 100)
	if u.Wh != 247.1 || u.Percent != 24.7 {
		t.Errorf("AC: %+v", u)
	}
	if _, err := Energy(-1, 2, 1000, false, 100); err == nil {
		t.Error("negative watts accepted")
	}
}
