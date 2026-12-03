package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(acts *[]Action) http.Handler {
	return Handler(Options{
		Snapshot: func() Snapshot {
			return Snapshot{
				Status:  Status{Name: "Atlas", LTEUsed: 6.4, LTECap: 10},
				Links:   []Link{{Name: "DASH", Via: "truck Wi-Fi", State: "up"}},
				LTE:     &LTE{Present: true, CapGB: 10, Antennas: []string{"roof", "camp mast"}},
				WiFi:    &WiFi{SSID: "Atlas", Hidden: true, PasswordSet: true},
				Logs:    []string{"secret log line"},
				Weather: &Weather{Now: "Snow", Kept: true},
				Share:   &Share{State: "running", Folders: []Folder{{Name: "/private"}}},
			}
		},
		Owner: BearerOwner(func(t string) bool { return t == "good" }),
		Act: func(a Action) error {
			*acts = append(*acts, a)
			return nil
		},
		Now: func() time.Time { return time.Unix(1_700_000_000, 0) },
	})
}

func get(h http.Handler, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func post(h http.Handler, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/dashboard/act", strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestDashboard_PageServedWithHeaders(t *testing.T) {
	var acts []Action
	w := get(fixture(&acts), "/", "")
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("<title>Atlas</title>")) {
		t.Fatalf("page: %d", w.Code)
	}
	for _, k := range []string{"Content-Security-Policy", "X-Frame-Options", "Cache-Control"} {
		if w.Header().Get(k) == "" {
			t.Errorf("missing %s", k)
		}
	}
}

func TestDashboard_StrangerSeesOnlyStatus(t *testing.T) {
	var acts []Action
	for _, tok := range []string{"", "wrong"} {
		w := get(fixture(&acts), "/api/dashboard", tok)
		body := w.Body.String()
		for _, leak := range []string{"secret log line", "DASH", "\"lte\"", "\"wifi\"", "Atlas\",\"hidden"} {
			if strings.Contains(body, leak) {
				t.Errorf("token %q: stranger sees %s: %s", tok, leak, body)
			}
		}
		var s Snapshot
		_ = json.Unmarshal(w.Body.Bytes(), &s)
		if s.Owner || s.Status.Now != 1_700_000_000 || s.Status.LTECap != 10 {
			t.Errorf("token %q: status %+v", tok, s)
		}
	}
}

func TestDashboard_OwnerSeesEverything(t *testing.T) {
	var acts []Action
	var s Snapshot
	_ = json.Unmarshal(get(fixture(&acts), "/api/dashboard", "good").Body.Bytes(), &s)
	if !s.Owner || s.LTE == nil || s.WiFi == nil || len(s.Logs) != 1 || len(s.Links) != 1 {
		t.Fatalf("owner snapshot: %+v", s)
	}
}

func TestDashboard_ActNeedsOwner(t *testing.T) {
	var acts []Action
	h := fixture(&acts)
	for _, tok := range []string{"", "wrong"} {
		if w := post(h, `{"do":"lte","on":false}`, tok); w.Code != http.StatusUnauthorized {
			t.Errorf("token %q: %d", tok, w.Code)
		}
	}
	if len(acts) != 0 {
		t.Fatalf("acted without owner: %+v", acts)
	}
}

func TestDashboard_ActChecks(t *testing.T) {
	cases := []struct {
		body string
		code int
	}{
		{`{"do":"lte","on":false}`, 200},
		{`{"do":"lte"}`, 400},
		{`{"do":"lte_cap","cap_gb":10,"day":1}`, 200},
		{`{"do":"lte_cap","cap_gb":0}`, 400},
		{`{"do":"lte_cap","cap_gb":10,"day":31}`, 400},
		{`{"do":"antenna","antenna":"camp mast"}`, 200},
		{`{"do":"antenna","antenna":"/dev/ttyUSB2"}`, 400},
		{`{"do":"wifi_pass","password":"correct horse"}`, 200},
		{`{"do":"wifi_pass","password":"short"}`, 400},
		{`{"do":"wifi_pass","password":"new\nline-password"}`, 400},
		{`{"do":"wifi_pass","password":"` + strings.Repeat("a", 64) + `"}`, 400},
		{`{"do":"wifi_show","minutes":10}`, 200},
		{`{"do":"wifi_show","minutes":600}`, 400},
		{`{"do":"wifi_hidden","on":true}`, 200},
		{`{"do":"shell","cmd":"reboot"}`, 400},
		{`{"do":"rm -rf"}`, 400},
		{`not json`, 400},
		{`{"do":"sync_now"}`, 200},
		{`{"do":"mechanic","on":false}`, 200},
		{`{"do":"mechanic"}`, 400},
	}
	for _, c := range cases {
		var acts []Action
		w := post(fixture(&acts), c.body, "good")
		if w.Code != c.code {
			t.Errorf("%s: got %d want %d (%s)", c.body, w.Code, c.code, w.Body.String())
		}
		if (c.code == 200) != (len(acts) == 1) {
			t.Errorf("%s: acts %+v", c.body, acts)
		}
		if c.code == 400 && strings.Contains(w.Body.String(), "bad action") {
			t.Errorf("%s: words should be plain: %s", c.body, w.Body.String())
		}
	}
}

func TestDashboard_ActWithoutBackend(t *testing.T) {
	h := Handler(Options{Snapshot: func() Snapshot { return Snapshot{} }, Owner: func(*http.Request) bool { return true }})
	if w := post(h, `{"do":"sync_now"}`, "x"); w.Code != http.StatusNotImplemented {
		t.Fatalf("%d", w.Code)
	}
}

func TestDashboard_BarsAndTiers(t *testing.T) {
	for rsrp, want := range map[int]int{0: 0, -125: 0, -115: 1, -105: 2, -95: 3, -80: 4} {
		if got := Bars(rsrp); got != want {
			t.Errorf("Bars(%d) = %d, want %d", rsrp, got, want)
		}
	}
	for _, c := range []struct {
		used, cap float64
		want      int
	}{{1, 10, 0}, {7, 10, 70}, {8.1, 10, 80}, {9.5, 10, 95}, {10, 10, 100}, {1, 0, 100}} {
		if got := Tier(c.used, c.cap); got != c.want {
			t.Errorf("Tier(%v, %v) = %d, want %d", c.used, c.cap, got, c.want)
		}
	}
}

func TestDashboard_WeatherIsPublicShareIsNot(t *testing.T) {
	h := fixture(&[]Action{})
	body := get(h, "/api/dashboard", "").Body.String()
	if !strings.Contains(body, `"now":"Snow"`) {
		t.Errorf("stranger should see weather: %s", body)
	}
	if strings.Contains(body, "/private") || strings.Contains(body, `"share"`) {
		t.Errorf("stranger saw Truck Share: %s", body)
	}
	if body := get(h, "/api/dashboard", "good").Body.String(); !strings.Contains(body, "/private") {
		t.Errorf("owner should see Truck Share: %s", body)
	}
}

func TestDashboard_GuestShareChecks(t *testing.T) {
	var acts []Action
	h := fixture(&acts)
	if w := post(h, `{"do":"guest_share","on":true,"minutes":180}`, "good"); w.Code != 200 {
		t.Errorf("3 h guest share: %d %s", w.Code, w.Body)
	}
	if w := post(h, `{"do":"guest_share","on":true,"minutes":900}`, "good"); w.Code != 400 || !strings.Contains(w.Body.String(), "12 hours") {
		t.Errorf("900 min: %d %s", w.Code, w.Body)
	}
	if w := post(h, `{"do":"guest_share"}`, "good"); w.Code != 400 {
		t.Errorf("no on: %d", w.Code)
	}
	if len(acts) != 1 || acts[0].Minutes != 180 {
		t.Errorf("acts = %+v", acts)
	}
}

func TestDashboard_QRAndFolders(t *testing.T) {
	if q := QR("WIFI:T:WPA;S:Truck-Share;P:x;;"); !strings.HasPrefix(q, "data:image/png;base64,") || len(q) < 200 {
		t.Errorf("qr = %.40s", q)
	}
	root := t.TempDir()
	for _, f := range []string{"drop/a.jpg", "drop/b/c.mp4", "private/x.txt"} {
		p := filepath.Join(root, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, make([]byte, 1000), 0o644)
	}
	fs := FolderStats(root, map[string]string{"drop": "guests add", "private": "owner only", "music": "guests read"})
	if len(fs) != 3 || fs[0].Name != "/drop" || fs[0].Files != 2 || fs[1].Files != 0 || fs[2].Files != 1 {
		t.Errorf("folders = %+v", fs)
	}
	if used, free, total, err := Disk(root); err != nil || total <= 0 || free < 0 || used < 0 {
		t.Errorf("disk = %v %v %v %v", used, free, total, err)
	}
}
