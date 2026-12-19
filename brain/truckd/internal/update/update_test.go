package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/uplink"
)

// fakeForge serves one release with the given files at /dl/<name>.
type fakeForge struct {
	*httptest.Server
	tag    string
	files  map[string][]byte
	tokens []string
}

func newForge(t *testing.T, tag string, files map[string][]byte) *fakeForge {
	f := &fakeForge{tag: tag, files: files}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.tokens = append(f.tokens, r.Header.Get("Authorization"))
		if r.URL.Path == "/api/v1/repos/wiz/atlas/releases/latest" {
			rel := Release{Tag: f.tag}
			for n, b := range f.files {
				rel.Assets = append(rel.Assets, Asset{Name: n, Size: int64(len(b)), URL: f.URL + "/dl/" + n})
			}
			json.NewEncoder(w).Encode(rel)
			return
		}
		if b, ok := f.files[strings.TrimPrefix(r.URL.Path, "/dl/")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

func sumLine(name string, b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) + "  " + name + "\n"
}

func signed(t *testing.T, priv ed25519.PrivateKey, files map[string][]byte) map[string][]byte {
	var sums string
	for n, b := range files {
		sums += sumLine(n, b)
	}
	out := map[string][]byte{Sums: []byte(sums), Sig: []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(sums))))}
	for n, b := range files {
		out[n] = b
	}
	return out
}

func setup(t *testing.T, files map[string][]byte, tag string) (*Updater, *fakeForge, string) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	f := newForge(t, tag, signed(t, priv, files))
	dir := t.TempDir()
	u := &Updater{C: Config{
		Forge: f.URL, Repo: "wiz/atlas", Key: pub, Current: "v0.1.0", Token: "tok",
		State: filepath.Join(dir, "update.json"),
		Parts: []Part{
			{Name: "atlas-bench", Asset: "atlas-bench-linux-arm64", Path: filepath.Join(dir, "atlas-bench"), Kind: Program},
			{Name: "lilguy", Asset: "lilguy-esp32c6.bin", Path: filepath.Join(dir, "fw", "lilguy.bin"), Kind: Firmware},
		},
	}}
	return u, f, dir
}

func TestUpdate_InstallsSignedReleaseAndKeepsOld(t *testing.T) {
	u, f, dir := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new"), "lilguy-esp32c6.bin": []byte("fw")}, "v0.2.0")
	os.WriteFile(filepath.Join(dir, "atlas-bench"), []byte("old"), 0o755)
	ctx := context.Background()
	rel, err := u.Check(ctx)
	if err != nil || rel == nil {
		t.Fatalf("check: %v %v", rel, err)
	}
	st, err := u.Fetch(ctx, rel)
	if err != nil || len(st) != 2 {
		t.Fatalf("fetch: %v %v", st, err)
	}
	restart, fw, err := u.Install(rel, st)
	if err != nil || !restart || len(fw) != 1 {
		t.Fatalf("install: %v %v %v", restart, fw, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "atlas-bench")); string(b) != "new" {
		t.Fatalf("program = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "atlas-bench.old")); string(b) != "old" {
		t.Fatalf("old = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fw", "lilguy.bin")); string(b) != "fw" {
		t.Fatalf("firmware = %q", b)
	}
	for _, tok := range f.tokens {
		if tok != "token tok" {
			t.Fatalf("token header = %q", tok)
		}
	}
	fr, err := Offer("http://10.42.0.1:8080", rel.Tag, fw[0])
	if err != nil || !strings.Contains(fr, `"t":"ota"`) || !strings.Contains(fr, "/fw/lilguy.bin") {
		t.Fatalf("offer: %s %v", fr, err)
	}
}

func TestUpdate_RefusesBadSignature(t *testing.T) {
	u, _, _ := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	u.C.Key = other
	rel, _ := u.Check(context.Background())
	if _, err := u.Fetch(context.Background(), rel); err == nil || !strings.Contains(err.Error(), "bad signature") {
		t.Fatalf("want bad signature, got %v", err)
	}
}

func TestUpdate_RefusesNoKeyAndUnsigned(t *testing.T) {
	u, f, _ := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	rel, _ := u.Check(context.Background())
	key := u.C.Key
	u.C.Key = nil
	if _, err := u.Fetch(context.Background(), rel); err == nil {
		t.Fatal("fetched with no key")
	}
	u.C.Key = key
	delete(f.files, Sig)
	rel, _ = u.Check(context.Background())
	if _, err := u.Fetch(context.Background(), rel); err == nil {
		t.Fatal("fetched an unsigned release")
	}
}

func TestUpdate_RefusesChangedFile(t *testing.T) {
	u, f, dir := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	f.files["atlas-bench-linux-arm64"] = []byte("evil")
	rel, _ := u.Check(context.Background())
	if _, err := u.Fetch(context.Background(), rel); err == nil || !strings.Contains(err.Error(), "doesn't match") {
		t.Fatalf("want mismatch, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "atlas-bench.download")); err == nil {
		t.Fatal("left the broken download")
	}
}

func TestUpdate_RefusesFilesOffTheForge(t *testing.T) {
	u, _, _ := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	rel, _ := u.Check(context.Background())
	for i := range rel.Assets {
		rel.Assets[i].URL = "https://elsewhere.example/" + rel.Assets[i].Name
	}
	if _, err := u.Fetch(context.Background(), rel); err == nil || !strings.Contains(err.Error(), "isn't on the forge") {
		t.Fatalf("want refusal, got %v", err)
	}
}

func TestUpdate_NothingNewer(t *testing.T) {
	u, _, _ := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.1.0")
	if rel, err := u.Check(context.Background()); rel != nil || err != nil {
		t.Fatalf("got %v %v", rel, err)
	}
}

func TestUpdate_RollsBackAfterTwoBadStarts(t *testing.T) {
	u, _, dir := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	os.WriteFile(filepath.Join(dir, "atlas-bench"), []byte("old"), 0o755)
	ctx := context.Background()
	rel, _ := u.Check(ctx)
	st, _ := u.Fetch(ctx, rel)
	u.Install(rel, st)
	for i := 0; i < MaxTries; i++ {
		if rb, err := u.Boot(); rb || err != nil {
			t.Fatalf("start %d rolled back early: %v", i+1, err)
		}
	}
	if rb, err := u.Boot(); !rb || err != nil {
		t.Fatalf("no rollback: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "atlas-bench")); string(b) != "old" {
		t.Fatalf("program = %q", b)
	}
	// The bad version is never offered again.
	if rel, _ := u.Check(ctx); rel != nil {
		t.Fatalf("offered %s again", rel.Tag)
	}
}

func TestUpdate_ConfirmStopsRollback(t *testing.T) {
	u, _, dir := setup(t, map[string][]byte{"atlas-bench-linux-arm64": []byte("new")}, "v0.2.0")
	ctx := context.Background()
	rel, _ := u.Check(ctx)
	st, _ := u.Fetch(ctx, rel)
	u.Install(rel, st)
	u.Boot()
	if err := u.Confirm(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if rb, _ := u.Boot(); rb {
			t.Fatal("rolled back after confirm")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "atlas-bench")); string(b) != "new" {
		t.Fatalf("program = %q", b)
	}
}

func TestUpdate_Blocked(t *testing.T) {
	home := uplink.Uplink{Name: "wlan1", Kind: uplink.HomeWiFi}
	lte := uplink.Uplink{Name: "wwan0", Kind: uplink.LTE, Metered: true}
	lteUnmetered := uplink.Uplink{Name: "wwan0", Kind: uplink.LTE}
	p := uplink.DefaultPolicy
	cases := []struct {
		c    Conditions
		want string
	}{
		{Conditions{Link: home, Policy: p, BatteryPct: 90}, ""},
		{Conditions{Link: home, Policy: p, BatteryPct: 10, OnHouse: true}, ""},
		{Conditions{Link: home, Policy: p, BatteryPct: 90, Moving: true}, "moving"},
		{Conditions{Link: lte, Policy: p, BatteryPct: 90}, "LTE"},
		{Conditions{Link: lteUnmetered, Policy: p, BatteryPct: 90}, "never use LTE"},
		{Conditions{Link: home, Policy: p, BatteryPct: 20}, "battery"},
		{Conditions{Policy: p, BatteryPct: 90}, "no uplink"},
	}
	for _, c := range cases {
		got := c.c.Blocked()
		if (c.want == "") != (got == "") || (c.want != "" && !strings.Contains(got, c.want) && !strings.Contains(got, strings.ToLower(c.want))) {
			t.Errorf("%+v: got %q, want %q", c.c, got, c.want)
		}
	}
}

func TestUpdate_Newer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v1.2.10", "v1.2.9", true}, {"v1.2.9", "v1.2.10", false}, {"v1.0.0", "v1.0.0", false},
		{"v0.2", "dev", true}, {"junk", "v0.1.0", false}, {"v2.0.0-rc1", "v1.9.9", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
