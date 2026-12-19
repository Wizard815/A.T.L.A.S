// Package update keeps Atlas up to date from Wizard's Forgejo releases.
//
// It checks the latest release of one repo, downloads only the files Atlas
// uses, and refuses anything that isn't signed with the Atlas update key.
// It only runs when the truck is parked on an unmetered link (home Wi-Fi or
// a cable), never on LTE or the phone. A new Pi program is swapped in next to
// the old one; if the new one doesn't confirm it is healthy after two starts,
// Boot puts the old one back. Firmware for Lil_Guy is staged and offered to
// the bridge with an `ota` frame; the bridge pulls it over the truck Wi-Fi.
//
// See docs/updates.md.
package update

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/uplink"
)

// Sums and Sig are the release files every update must carry: a
// `sha256sum` list of the other files, and its ed25519 signature (raw 64
// bytes or base64), made by cmd/atlas-sign.
const (
	Sums = "SHA256SUMS"
	Sig  = "SHA256SUMS.sig"
)

// MaxFile caps one download (the Pi program is about 10 MB, firmware 2 MB).
const MaxFile = 64 << 20

// Kind says how a part is installed.
type Kind string

const (
	Program  Kind = "program"  // a Pi binary: swapped in, old one kept
	Firmware Kind = "firmware" // an ESP image: staged, offered to the bridge
)

// Part is one file Atlas takes from a release.
type Part struct {
	Name  string // short name in logs and frames, e.g. "atlas-bench", "lilguy"
	Asset string // the release file, e.g. "atlas-bench-linux-arm64"
	Path  string // where it goes on the Pi
	Kind  Kind
}

// Config says where updates come from.
type Config struct {
	Forge   string // e.g. https://repo.thefellashub.com
	Repo    string // owner/name
	Token   string // optional read-only Forgejo token, for a private repo
	Key     ed25519.PublicKey
	Current string // the running version, e.g. "v0.3.0"
	State   string // state file, e.g. /opt/atlas/update.json
	Parts   []Part
	Client  *http.Client
}

// Release is what Forgejo says about the latest release.
type Release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

// Asset is one release file.
type Asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// Conditions is what truckd knows about the truck right now.
type Conditions struct {
	Link       uplink.Uplink // the picked uplink
	Policy     uplink.Policy
	Moving     bool
	BatteryPct float64 // the reserve battery, 0 to 100
	OnHouse    bool    // plugged into house power
}

// MinBattery is the lowest reserve charge an update starts on (off house power).
const MinBattery = 50

// Blocked says why an update can't run now, or "" when it can.
func (c Conditions) Blocked() string {
	switch {
	case c.Moving:
		return "the truck is moving; updates wait until it's parked"
	case c.Link.Name == "":
		return "no uplink; updates wait for home Wi-Fi or a cable"
	case c.Link.Kind == uplink.Mesh:
		return "only the mesh is up; updates wait for home Wi-Fi or a cable"
	case c.Link.Kind == uplink.LTE || c.Link.Kind == uplink.Phone:
		return "on " + string(c.Link.Kind) + "; updates never use LTE or the phone's data"
	case !c.Policy.Allowed(c.Link, uplink.Updates):
		return "on a metered link (" + string(c.Link.Kind) + "); updates wait for home Wi-Fi or a cable"
	case !c.OnHouse && c.BatteryPct < MinBattery:
		return fmt.Sprintf("reserve battery at %.0f %%; updates wait for %d %% or house power", c.BatteryPct, MinBattery)
	}
	return ""
}

// State is kept on disk between starts.
type State struct {
	Pending string   `json:"pending,omitempty"` // version swapped in, not yet confirmed
	From    string   `json:"from,omitempty"`    // version it replaced
	Tries   int      `json:"tries,omitempty"`   // starts since the swap
	Bad     []string `json:"bad,omitempty"`     // versions that were rolled back: never tried again
	Checked string   `json:"checked,omitempty"` // last check, RFC 3339
	Note    string   `json:"note,omitempty"`    // what happened last, in words
}

// Updater does the work. Its methods are not safe for concurrent use.
type Updater struct{ C Config }

func (u *Updater) client() *http.Client {
	if u.C.Client != nil {
		return u.C.Client
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

// Load reads the state file (missing is empty).
func (u *Updater) Load() (State, error) {
	var s State
	b, err := os.ReadFile(u.C.State)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func (u *Updater) save(s State) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := u.C.State + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, u.C.State)
}

// Check asks Forgejo for the latest release. It returns nil when there is
// nothing newer (or the newer one was rolled back before).
func (u *Updater) Check(ctx context.Context) (*Release, error) {
	base, err := url.Parse(strings.TrimRight(u.C.Forge, "/"))
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return nil, fmt.Errorf("update: forge %q isn't a web address", u.C.Forge)
	}
	parts := strings.Split(u.C.Repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("update: repo %q should be owner/name", u.C.Repo)
	}
	api := base.String() + "/api/v1/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases/latest"
	var rel Release
	if err := u.getJSON(ctx, api, &rel); err != nil {
		return nil, err
	}
	s, _ := u.Load()
	s.Checked = time.Now().UTC().Format(time.RFC3339)
	defer u.save(s)
	if rel.Draft || rel.Prerelease || !Newer(rel.Tag, u.C.Current) {
		return nil, nil
	}
	for _, b := range s.Bad {
		if b == rel.Tag {
			return nil, nil
		}
	}
	return &rel, nil
}

// onForge says whether a download address is on the forge itself, so the
// token never goes anywhere else and a release can't point at another site.
func (u *Updater) onForge(raw string) bool {
	a, err1 := url.Parse(raw)
	b, err2 := url.Parse(u.C.Forge)
	return err1 == nil && err2 == nil && a.Scheme == b.Scheme && a.Host == b.Host
}

func (u *Updater) get(ctx context.Context, raw string) (*http.Response, error) {
	if !u.onForge(raw) {
		return nil, fmt.Errorf("update: %s isn't on the forge %s; refusing it", raw, u.C.Forge)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if u.C.Token != "" {
		req.Header.Set("Authorization", "token "+u.C.Token)
	}
	res, err := u.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: can't reach the forge: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		switch res.StatusCode {
		case http.StatusNotFound:
			return nil, fmt.Errorf("update: %s: not found (no release yet, or the repo is private and needs a token)", raw)
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, fmt.Errorf("update: the forge refused the token (%d); make a new read-only token", res.StatusCode)
		}
		return nil, fmt.Errorf("update: %s: %s", raw, res.Status)
	}
	return res, nil
}

func (u *Updater) getJSON(ctx context.Context, raw string, v any) error {
	res, err := u.get(ctx, raw)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v)
}

func (u *Updater) getSmall(ctx context.Context, a Asset) ([]byte, error) {
	res, err := u.get(ctx, a.URL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// Staged is one verified file, ready to install.
type Staged struct {
	Part   Part
	File   string // the verified download, next to Part.Path
	SHA256 string
}

// Fetch downloads the signed list, checks its signature, then downloads
// every part the release has and checks each against the list. Nothing is
// installed. Parts the release doesn't carry are skipped.
func (u *Updater) Fetch(ctx context.Context, rel *Release) ([]Staged, error) {
	if len(u.C.Key) != ed25519.PublicKeySize {
		return nil, errors.New("update: no update key set (ATLAS_UPDATE_KEY); Atlas won't install unsigned files")
	}
	assets := map[string]Asset{}
	for _, a := range rel.Assets {
		assets[a.Name] = a
	}
	sa, ok1 := assets[Sums]
	ga, ok2 := assets[Sig]
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("update: release %s has no %s and %s; it wasn't signed, so it's skipped", rel.Tag, Sums, Sig)
	}
	sums, err := u.getSmall(ctx, sa)
	if err != nil {
		return nil, err
	}
	sig, err := u.getSmall(ctx, ga)
	if err != nil {
		return nil, err
	}
	if !Verify(u.C.Key, sums, sig) {
		return nil, fmt.Errorf("update: release %s has a bad signature; it's skipped. Check it was signed with the Atlas update key", rel.Tag)
	}
	want, err := ParseSums(sums)
	if err != nil {
		return nil, err
	}
	var out []Staged
	for _, p := range u.C.Parts {
		a, ok := assets[p.Asset]
		if !ok {
			continue
		}
		sum, ok := want[p.Asset]
		if !ok {
			return nil, fmt.Errorf("update: %s isn't in the signed list; release %s is skipped", p.Asset, rel.Tag)
		}
		if a.Size > MaxFile {
			return nil, fmt.Errorf("update: %s is %d MB, over the %d MB cap", p.Asset, a.Size>>20, MaxFile>>20)
		}
		file, err := u.download(ctx, a, p, sum)
		if err != nil {
			return nil, err
		}
		out = append(out, Staged{Part: p, File: file, SHA256: sum})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("update: release %s has none of the files Atlas uses", rel.Tag)
	}
	return out, nil
}

func (u *Updater) download(ctx context.Context, a Asset, p Part, sum string) (string, error) {
	res, err := u.get(ctx, a.URL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if err := os.MkdirAll(filepath.Dir(p.Path), 0o755); err != nil {
		return "", err
	}
	file := p.Path + ".download"
	f, err := os.OpenFile(file, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, MaxFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxFile {
		err = fmt.Errorf("update: %s is over the %d MB cap", p.Asset, MaxFile>>20)
	}
	if err == nil && hex.EncodeToString(h.Sum(nil)) != sum {
		err = fmt.Errorf("update: %s doesn't match the signed list (download broken or changed); it's skipped", p.Asset)
	}
	if err != nil {
		os.Remove(file)
		return "", err
	}
	return file, nil
}

// Install puts staged files in place. A program is swapped in (the old one
// kept as .old) and the state marks the version pending, so Boot can roll
// it back. Firmware is moved to its path and returned for Offer. truckd
// restarts itself after a program swap (systemd starts it again).
func (u *Updater) Install(rel *Release, staged []Staged) (restart bool, fw []Staged, err error) {
	s, err := u.Load()
	if err != nil {
		return false, nil, err
	}
	for _, st := range staged {
		switch st.Part.Kind {
		case Program:
			if err := os.Chmod(st.File, 0o755); err != nil {
				return restart, fw, err
			}
			if _, err := os.Stat(st.Part.Path); err == nil {
				if err := os.Rename(st.Part.Path, st.Part.Path+".old"); err != nil {
					return restart, fw, err
				}
			}
			if err := os.Rename(st.File, st.Part.Path); err != nil {
				os.Rename(st.Part.Path+".old", st.Part.Path)
				return restart, fw, err
			}
			restart = true
		case Firmware:
			if err := os.Rename(st.File, st.Part.Path); err != nil {
				return restart, fw, err
			}
			fw = append(fw, st)
		}
	}
	if restart {
		s.Pending, s.From, s.Tries = rel.Tag, u.C.Current, 0
		s.Note = "installed " + rel.Tag + "; waiting for it to start healthy"
	} else {
		s.Note = "staged firmware from " + rel.Tag
	}
	return restart, fw, u.save(s)
}

// MaxTries is how many starts a new program gets to confirm itself.
const MaxTries = 2

// Boot runs first thing at startup. If a swapped-in program has started
// MaxTries times without Confirm, it puts the old programs back, marks the
// version bad, and returns rolledBack (truckd should exit so systemd starts
// the old one).
func (u *Updater) Boot() (rolledBack bool, err error) {
	s, err := u.Load()
	if err != nil || s.Pending == "" {
		return false, err
	}
	s.Tries++
	if s.Tries <= MaxTries {
		return false, u.save(s)
	}
	for _, p := range u.C.Parts {
		if p.Kind != Program {
			continue
		}
		if _, err := os.Stat(p.Path + ".old"); err == nil {
			if err := os.Rename(p.Path+".old", p.Path); err != nil {
				return false, err
			}
		}
	}
	s.Bad = append(s.Bad, s.Pending)
	s.Note = fmt.Sprintf("%s didn't start healthy after %d tries; put %s back", s.Pending, MaxTries, s.From)
	s.Pending, s.From, s.Tries = "", "", 0
	return true, u.save(s)
}

// Confirm is called once the new program has run healthy for a while.
func (u *Updater) Confirm() error {
	s, err := u.Load()
	if err != nil || s.Pending == "" {
		return err
	}
	s.Note = s.Pending + " is running fine"
	s.Pending, s.From, s.Tries = "", "", 0
	return u.save(s)
}

// Offer is the frame truckd sends Lil_Guy over the UART for staged
// firmware: the bridge downloads url over the truck Wi-Fi, checks sha and
// flashes its spare OTA slot. base is truckd's address on the truck Wi-Fi,
// e.g. http://10.42.0.1:8080, which serves the file at /fw/<name>.bin.
func Offer(base, version string, st Staged) (string, error) {
	return frame.Encode(map[string]any{
		"m": "bridge", "t": "ota", "p": st.Part.Name, "v": version,
		"url": strings.TrimRight(base, "/") + "/fw/" + st.Part.Name + ".bin",
		"sha": st.SHA256,
	})
}

// Verify checks an ed25519 signature given raw (64 bytes) or base64.
func Verify(key ed25519.PublicKey, msg, sig []byte) bool {
	if len(sig) != ed25519.SignatureSize {
		d, err := decodeB64(strings.TrimSpace(string(sig)))
		if err != nil {
			return false
		}
		sig = d
	}
	return len(sig) == ed25519.SignatureSize && ed25519.Verify(key, msg, sig)
}

// ParseSums reads `sha256sum` output: "<64 hex>  <name>" per line.
func ParseSums(b []byte) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 || len(f[0]) != 64 {
			return nil, fmt.Errorf("update: %s has a bad line: %q", Sums, line)
		}
		if _, err := hex.DecodeString(f[0]); err != nil {
			return nil, fmt.Errorf("update: %s has a bad line: %q", Sums, line)
		}
		out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
	}
	return out, nil
}

// Newer says whether tag a is a later version than b ("v1.2.10" > "v1.2.9").
// An unknown current version ("" or "dev") is older than any release.
func Newer(a, b string) bool {
	pa, oka := parseVer(a)
	if !oka {
		return false
	}
	pb, okb := parseVer(b)
	if !okb {
		return true
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parseVer(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	f := strings.Split(s, ".")
	if len(f) == 0 || len(f) > 3 || f[0] == "" {
		return v, false
	}
	for i, x := range f {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
