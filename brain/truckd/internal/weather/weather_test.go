package weather

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var loc = time.FixedZone("EST", -5*3600)
var now = time.Date(2026, 12, 3, 16, 20, 0, 0, loc)

// fakeService answers like Open-Meteo: 3 days, hourly, local time.
func fakeService(t *testing.T, gotQuery *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gotQuery = r.URL.RawQuery
		var ts, temp, rain, code, wind []string
		for h := 0; h < 72; h++ {
			at := time.Date(2026, 12, 3, 0, 0, 0, 0, loc).Add(time.Duration(h) * time.Hour)
			ts = append(ts, `"`+at.Format("2006-01-02T15:04")+`"`)
			c := 2 - float64(h%24-14)*float64(h%24-14)/20 // warmest at 14:00
			temp = append(temp, fmt.Sprintf("%.1f", c))
			rain = append(rain, "10")
			code = append(code, "3")
			wind = append(wind, "12.5")
		}
		fmt.Fprintf(w, `{"utc_offset_seconds":-18000,
		 "hourly":{"time":[%s],"temperature_2m":[%s],"precipitation_probability":[%s],"weather_code":[%s],"wind_speed_10m":[%s]},
		 "daily":{"time":["2026-12-03","2026-12-04","2026-12-05"],"temperature_2m_max":[2,3,1],"temperature_2m_min":[-8,-6,-9],
		  "precipitation_probability_max":[10,60,20],"weather_code":[3,71,0],
		  "sunrise":["2026-12-03T07:41","2026-12-04T07:42","2026-12-05T07:43"],"sunset":["2026-12-03T17:00","2026-12-04T17:00","2026-12-05T17:00"]}}`,
			strings.Join(ts, ","), strings.Join(temp, ","), strings.Join(rain, ","), strings.Join(code, ","), strings.Join(wind, ","))
	}))
}

func TestWeather_FetchSaveLoad(t *testing.T) {
	var q string
	srv := fakeService(t, &q)
	defer srv.Close()
	c := &Client{Base: srv.URL, Dir: t.TempDir()}
	f, err := c.Fetch(context.Background(), 42.33141, -83.04581, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "latitude=42.3") || strings.Contains(q, "42.33") {
		t.Errorf("position not rounded before it left the truck: %s", q)
	}
	if len(f.Hours) != 72 || len(f.Days) != 3 || f.Days[1].Sunrise != "07:42" {
		t.Fatalf("forecast = %d hours, %d days, %+v", len(f.Hours), len(f.Days), f.Days)
	}
	if err := c.Save(f); err != nil {
		t.Fatal(err)
	}
	g, err := c.Load()
	if err != nil || g == nil || len(g.Hours) != 72 {
		t.Fatalf("load = %v, %v", g, err)
	}
	next := g.Next(now, 8)
	if len(next) != 8 || next[0].At.Hour() != 16 {
		t.Errorf("next 8 = %d hours starting %v", len(next), next[0].At)
	}
	lo, at, ok := g.TonightLow(now)
	if !ok || at.Day() != 4 || at.Hour() != 0 || lo > -7.7 || lo < -7.9 { // coldest at midnight, -7.8
		t.Errorf("tonight low = %.1f at %v", lo, at)
	}
}

func TestWeather_LoadMissing(t *testing.T) {
	c := &Client{Dir: t.TempDir()}
	if f, err := c.Load(); f != nil || err != nil {
		t.Errorf("load = %v, %v", f, err)
	}
}

func TestWeather_FetchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	if _, err := c.Fetch(context.Background(), 1, 1, now); err == nil {
		t.Error("503 accepted")
	}
}

func TestWeather_FrameUsesProbeThenForecast(t *testing.T) {
	out, rh, hpa := -3.24, 81.0, 1012.6
	f := &Forecast{Fetched: now.Add(-time.Hour),
		Hours: []Hour{{At: now.Truncate(time.Hour), C: -1, Code: 71}},
		Days:  []Day{{Date: "2026-12-03", Hi: 2, Lo: -8}}}
	s, err := Frame(Now{OutsideC: &out, RH: &rh, HPa: &hpa}, f, now)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"m":"atlas","t":"wx","c":-3.2,"rh":81,"hpa":1013,"txt":"Snow","hi":2,"lo":-8}`
	if s != want {
		t.Errorf("frame\n got %s\nwant %s", s, want)
	}
	// No probe: the forecast's hour stands in.
	s, _ = Frame(Now{}, f, now)
	if !strings.Contains(s, `"c":-1`) {
		t.Errorf("no probe: %s", s)
	}
	// Stale forecast: sensors only.
	f.Fetched = now.Add(-72 * time.Hour)
	s, _ = Frame(Now{OutsideC: &out}, f, now)
	if s != `{"m":"atlas","t":"wx","c":-3.2}` {
		t.Errorf("stale: %s", s)
	}
}

func TestWeather_WordsAndTrend(t *testing.T) {
	for code, want := range map[int]string{0: "Clear", 2: "Partly cloudy", 45: "Fog", 63: "Rain", 73: "Snow", 81: "Showers", 95: "Thunderstorms"} {
		if got := Words(code); got != want {
			t.Errorf("Words(%d) = %q, want %q", code, got, want)
		}
	}
	if Trend(-4) != "falling fast: weather coming" || Trend(0.5) != "steady" || Trend(2) != "rising" {
		t.Error("trend words")
	}
}
