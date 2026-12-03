// Package weather puts together Atlas's weather: what its own sensors read
// now (outside probe, cab BME280, pressure trend) and a forecast fetched
// from Open-Meteo whenever there's a link, kept on disk for when there
// isn't. It builds the DASH "wx" frame and the dashboard's Weather page.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// Now is the sensors' reading.
type Now struct {
	At       time.Time
	OutsideC *float64 // DS18B20 probe outside, nil if not fitted
	CabC     *float64 // BME280 in the box
	RH       *float64 // %
	HPa      *float64
}

// Hour is one forecast hour.
type Hour struct {
	At    time.Time `json:"at"`
	C     float64   `json:"c"`
	Rain  int       `json:"rain"` // chance, %
	Code  int       `json:"code"` // WMO weather code
	WindK float64   `json:"wind_kph"`
}

// Day is one forecast day.
type Day struct {
	Date    string  `json:"date"` // yyyy-mm-dd, local
	Hi      float64 `json:"hi"`
	Lo      float64 `json:"lo"`
	Rain    int     `json:"rain"`
	Code    int     `json:"code"`
	Sunrise string  `json:"sunrise,omitempty"` // "07:41"
	Sunset  string  `json:"sunset,omitempty"`
}

// Forecast is the last fetched forecast.
type Forecast struct {
	Fetched time.Time `json:"fetched"`
	Lat     float64   `json:"lat"`
	Lon     float64   `json:"lon"`
	Hours   []Hour    `json:"hours"`
	Days    []Day     `json:"days"`
}

// Words turns a WMO weather code into a few words.
func Words(code int) string {
	switch {
	case code == 0:
		return "Clear"
	case code <= 2:
		return "Partly cloudy"
	case code == 3:
		return "Cloudy"
	case code == 45 || code == 48:
		return "Fog"
	case code >= 51 && code <= 57:
		return "Drizzle"
	case code >= 61 && code <= 67:
		return "Rain"
	case code >= 71 && code <= 77:
		return "Snow"
	case code >= 80 && code <= 82:
		return "Showers"
	case code == 85 || code == 86:
		return "Snow showers"
	case code >= 95:
		return "Thunderstorms"
	}
	return "Unknown"
}

// Trend is the 3-hour pressure change in words, the old barometer rule.
func Trend(dropHPa float64) string {
	switch {
	case dropHPa <= -3:
		return "falling fast: weather coming"
	case dropHPa <= -1:
		return "falling"
	case dropHPa >= 3:
		return "rising fast: clearing"
	case dropHPa >= 1:
		return "rising"
	}
	return "steady"
}

// Next returns the forecast hours from now on, at most n.
func (f *Forecast) Next(now time.Time, n int) []Hour {
	var out []Hour
	for _, h := range f.Hours {
		if !h.At.Before(now.Truncate(time.Hour)) {
			out = append(out, h)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// TonightLow is the lowest forecast temperature from now until 9 the next
// morning, and when it happens.
func (f *Forecast) TonightLow(now time.Time) (float64, time.Time, bool) {
	end := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, now.Location())
	if now.Hour() < 6 {
		end = time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
	}
	lo, at, ok := math.Inf(1), time.Time{}, false
	for _, h := range f.Hours {
		if h.At.Before(now.Truncate(time.Hour)) || h.At.After(end) {
			continue
		}
		if h.C < lo {
			lo, at, ok = h.C, h.At, true
		}
	}
	return lo, at, ok
}

// Age says how old the forecast is, for "kept from 6 h ago".
func (f *Forecast) Age(now time.Time) time.Duration { return now.Sub(f.Fetched) }

// Stale is true when the forecast is too old to trust (2 days).
func (f *Forecast) Stale(now time.Time) bool { return f.Fetched.IsZero() || f.Age(now) > 48*time.Hour }

type wxFrame struct {
	M   string   `json:"m"`
	T   string   `json:"t"`
	C   *float64 `json:"c,omitempty"`
	RH  *int     `json:"rh,omitempty"`
	HPa *int     `json:"hpa,omitempty"`
	Txt string   `json:"txt,omitempty"`
	Hi  *float64 `json:"hi,omitempty"`
	Lo  *float64 `json:"lo,omitempty"`
}

// Frame builds the DASH "wx" frame: c, rh, hpa from the sensors (outside
// probe first, else the forecast's current hour), txt, hi, lo from today's
// forecast while it's fresh.
func Frame(n Now, f *Forecast, now time.Time) (string, error) {
	w := wxFrame{M: "atlas", T: "wx"}
	if n.OutsideC != nil {
		c := r1(*n.OutsideC)
		w.C = &c
	}
	if n.RH != nil {
		v := int(math.Round(*n.RH))
		w.RH = &v
	}
	if n.HPa != nil {
		v := int(math.Round(*n.HPa))
		w.HPa = &v
	}
	if f != nil && !f.Stale(now) {
		if hs := f.Next(now, 1); len(hs) == 1 {
			w.Txt = Words(hs[0].Code)
			if w.C == nil {
				c := r1(hs[0].C)
				w.C = &c
			}
		}
		today := now.Format("2006-01-02")
		for _, d := range f.Days {
			if d.Date == today {
				hi, lo := r1(d.Hi), r1(d.Lo)
				w.Hi, w.Lo = &hi, &lo
			}
		}
	}
	return frame.Encode(w)
}

// Client fetches forecasts from Open-Meteo (free, no key).
type Client struct {
	HTTP *http.Client
	Base string // default https://api.open-meteo.com/v1/forecast
	Dir  string // where the last forecast is kept
}

// Fetch gets a 3-day forecast near lat, lon. The position is rounded to 0.1°
// (about 10 km) before it leaves the truck. The answer is about 6 KB, fine
// over LTE.
func (c *Client) Fetch(ctx context.Context, lat, lon float64, now time.Time) (*Forecast, error) {
	lat, lon = math.Round(lat*10)/10, math.Round(lon*10)/10
	base := c.Base
	if base == "" {
		base = "https://api.open-meteo.com/v1/forecast"
	}
	q := url.Values{}
	q.Set("latitude", fmt.Sprint(lat))
	q.Set("longitude", fmt.Sprint(lon))
	q.Set("hourly", "temperature_2m,precipitation_probability,weather_code,wind_speed_10m")
	q.Set("daily", "temperature_2m_max,temperature_2m_min,precipitation_probability_max,weather_code,sunrise,sunset")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "3")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather: forecast service answered %d", res.StatusCode)
	}
	var raw struct {
		UTCOffset int `json:"utc_offset_seconds"`
		Hourly    struct {
			Time []string  `json:"time"`
			Temp []float64 `json:"temperature_2m"`
			Rain []int     `json:"precipitation_probability"`
			Code []int     `json:"weather_code"`
			Wind []float64 `json:"wind_speed_10m"`
		} `json:"hourly"`
		Daily struct {
			Time    []string  `json:"time"`
			Hi      []float64 `json:"temperature_2m_max"`
			Lo      []float64 `json:"temperature_2m_min"`
			Rain    []int     `json:"precipitation_probability_max"`
			Code    []int     `json:"weather_code"`
			Sunrise []string  `json:"sunrise"`
			Sunset  []string  `json:"sunset"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("weather: forecast wasn't readable: %w", err)
	}
	loc := time.FixedZone("forecast", raw.UTCOffset)
	f := &Forecast{Fetched: now, Lat: lat, Lon: lon}
	hr := raw.Hourly
	for i, ts := range hr.Time {
		at, err := time.ParseInLocation("2006-01-02T15:04", ts, loc)
		if err != nil || i >= len(hr.Temp) {
			continue
		}
		f.Hours = append(f.Hours, Hour{At: at, C: hr.Temp[i], Rain: at0(hr.Rain, i), Code: at0(hr.Code, i), WindK: atf(hr.Wind, i)})
	}
	d := raw.Daily
	for i, ds := range d.Time {
		if i >= len(d.Hi) || i >= len(d.Lo) {
			continue
		}
		f.Days = append(f.Days, Day{Date: ds, Hi: d.Hi[i], Lo: d.Lo[i], Rain: at0(d.Rain, i), Code: at0(d.Code, i), Sunrise: clock(d.Sunrise, i), Sunset: clock(d.Sunset, i)})
	}
	if len(f.Hours) == 0 {
		return nil, errors.New("weather: forecast had no hours")
	}
	return f, nil
}

// Save keeps the forecast on disk for when there's no signal.
func (c *Client) Save(f *Forecast) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := filepath.Join(c.Dir, "forecast.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(c.Dir, "forecast.json"))
}

// Load reads the kept forecast, or nil if there isn't one.
func (c *Client) Load() (*Forecast, error) {
	b, err := os.ReadFile(filepath.Join(c.Dir, "forecast.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f Forecast
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func at0(a []int, i int) int {
	if i < len(a) {
		return a[i]
	}
	return 0
}

func atf(a []float64, i int) float64 {
	if i < len(a) {
		return a[i]
	}
	return 0
}

func clock(a []string, i int) string {
	if i < len(a) && len(a[i]) >= 16 {
		return a[i][11:16]
	}
	return ""
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }
