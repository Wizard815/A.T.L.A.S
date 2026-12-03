package dashboard

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"rsc.io/qr"
)

// Weather is the Weather page: the truck's own sensors now, plus the last
// forecast (kept for when there's no signal). Anyone on the truck Wi-Fi may
// see it.
type Weather struct {
	OutsideC *float64 `json:"outside_c,omitempty"` // outside probe
	CabC     *float64 `json:"cab_c,omitempty"`     // BME280 in the box
	RH       *float64 `json:"rh,omitempty"`
	HPa      *float64 `json:"hpa,omitempty"`
	Trend    string   `json:"trend,omitempty"` // "falling fast: weather coming"
	Now      string   `json:"now,omitempty"`   // "Snow"
	LowC     *float64 `json:"low_c,omitempty"` // tonight's low
	LowAt    int64    `json:"low_at,omitempty"`
	Hours    []WxHour `json:"hours,omitempty"` // next 8
	Days     []WxDay  `json:"days,omitempty"`  // 3
	Fetched  int64    `json:"fetched,omitempty"`
	Kept     bool     `json:"kept"` // no link now: this is the kept forecast
	Place    string   `json:"place,omitempty"`
}

// WxHour is one forecast hour on the page.
type WxHour struct {
	At   int64   `json:"at"`
	C    float64 `json:"c"`
	Rain int     `json:"rain"`
	Txt  string  `json:"txt"`
}

// WxDay is one forecast day on the page.
type WxDay struct {
	Date    string  `json:"date"`
	Hi      float64 `json:"hi"`
	Lo      float64 `json:"lo"`
	Rain    int     `json:"rain"`
	Txt     string  `json:"txt"`
	Sunrise string  `json:"sunrise,omitempty"`
	Sunset  string  `json:"sunset,omitempty"`
}

// Share is the Truck Share page (copyparty, docs/share.md). Owner only.
type Share struct {
	State      string   `json:"state"` // "running", "stopped", "not installed"
	URL        string   `json:"url"`   // "http://atlas.local:3923"
	Folders    []Folder `json:"folders,omitempty"`
	UsedGB     float64  `json:"used_gb"`
	FreeGB     float64  `json:"free_gb"`
	TotalGB    float64  `json:"total_gb"`
	WaitFiles  int      `json:"wait_files"` // waiting to go home
	WaitGB     float64  `json:"wait_gb"`
	WaitVia    string   `json:"wait_via,omitempty"` // "home Wi-Fi"
	LastSync   int64    `json:"last_sync,omitempty"`
	GuestOn    bool     `json:"guest_on"`              // Share mode
	GuestUntil int64    `json:"guest_until,omitempty"` // 0 = until turned off
	Guests     int      `json:"guests"`                // on Truck-Share now
	JoinQR     string   `json:"join_qr,omitempty"`     // PNG data URI: join the Wi-Fi
	PageQR     string   `json:"page_qr,omitempty"`     // PNG data URI: open the share page
}

// Folder is one top-level share folder.
type Folder struct {
	Name   string  `json:"name"` // "/drop"
	Who    string  `json:"who"`  // "guests read", "guests add", "owner only"
	Files  int     `json:"files"`
	GB     float64 `json:"gb"`
	Newest int64   `json:"newest,omitempty"`
}

// QR makes a PNG data URI for text, or "" if it can't.
func QR(text string) string {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	c.Scale = 6
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG())
}

// FolderStats counts files, size and newest change in each folder under
// root (one level down, everything inside each). who maps a folder name to
// its access words; folders not in who are left out.
func FolderStats(root string, who map[string]string) []Folder {
	var out []Folder
	for name, w := range who {
		f := Folder{Name: "/" + name, Who: w}
		var bytes int64
		_ = filepath.WalkDir(filepath.Join(root, name), func(_ string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				f.Files++
				bytes += info.Size()
				if t := info.ModTime().Unix(); t > f.Newest {
					f.Newest = t
				}
			}
			return nil
		})
		f.GB = float64(bytes) / 1e9
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Disk returns used, free and total GB for the file system holding path.
func Disk(path string) (used, free, total float64, err error) {
	var s syscall.Statfs_t
	if err = syscall.Statfs(path, &s); err != nil {
		return
	}
	total = float64(s.Blocks) * float64(s.Bsize) / 1e9
	free = float64(s.Bavail) * float64(s.Bsize) / 1e9
	used = total - float64(s.Bfree)*float64(s.Bsize)/1e9
	return
}
