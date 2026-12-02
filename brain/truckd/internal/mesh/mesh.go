// Package mesh keeps the last known place of every Meshtastic node Atlas
// hears, for the offline map, DASH and the dashboard.
package mesh

import (
	"math"
	"sort"
	"sync"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// Node is what Atlas knows about one radio.
type Node struct {
	ID       string // "!a1b2c3d4"
	Name     string // short or long name from the node's user info
	Lat, Lon float64
	PosAt    time.Time // when that position was taken (the node's own time if sent)
	HeardAt  time.Time // when Atlas last heard anything from it
	SNR      float64
	Battery  int // percent, -1 when unknown
	Hops     int // hops away, -1 when unknown
	HasPos   bool
}

// Table holds the nodes. It's safe for use from several goroutines.
type Table struct {
	mu    sync.Mutex
	nodes map[string]*Node
}

// NewTable returns an empty table.
func NewTable() *Table { return &Table{nodes: map[string]*Node{}} }

// Heard records any packet from a node: name, signal, battery.
func (t *Table) Heard(id, name string, at time.Time, snr float64, battery, hops int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.get(id)
	if name != "" {
		n.Name = name
	}
	if at.After(n.HeardAt) {
		n.HeardAt = at
		n.SNR = snr
		n.Hops = hops
	}
	if battery >= 0 {
		n.Battery = battery
	}
}

// Position records a position packet. Positions older than the one we have
// are ignored (packets can arrive out of order over the mesh), and (0, 0)
// means the node has no GPS fix.
func (t *Table) Position(id string, lat, lon float64, posAt, heardAt time.Time) bool {
	if lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.get(id)
	if heardAt.After(n.HeardAt) {
		n.HeardAt = heardAt
	}
	if n.HasPos && !posAt.After(n.PosAt) {
		return false
	}
	n.Lat, n.Lon, n.PosAt, n.HasPos = lat, lon, posAt, true
	return true
}

func (t *Table) get(id string) *Node {
	n, ok := t.nodes[id]
	if !ok {
		n = &Node{ID: id, Battery: -1, Hops: -1}
		t.nodes[id] = n
	}
	return n
}

// Nodes returns a copy of every node with a position, most recently heard
// first.
func (t *Table) Nodes() []Node {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Node, 0, len(t.nodes))
	for _, n := range t.nodes {
		if n.HasPos {
			out = append(out, *n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].HeardAt.After(out[j].HeardAt) })
	return out
}

// Age describes how old a time is in words for the map: "now", "12 min",
// "3 h", "2 d".
func Age(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < 2*time.Minute:
		return "now"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + " min"
	case d < 48*time.Hour:
		return itoa(int(d.Hours())) + " h"
	default:
		return itoa(int(d.Hours()/24)) + " d"
	}
}

// DistanceKm is the great-circle distance between two points.
func DistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := p2-p1, (lon2-lon1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

type nodeFrame struct {
	M    string  `json:"m"`
	T    string  `json:"t"`
	ID   string  `json:"id"`
	N    string  `json:"n,omitempty"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	At   int64   `json:"at"`
	SNR  float64 `json:"snr"`
	Bat  *int    `json:"bat,omitempty"`
	Hops *int    `json:"hops,omitempty"`
}

// Frame builds the DASH "node" frame. Positions are rounded to 5 decimals
// (about 1 m), which is all a mesh fix is worth.
func Frame(n Node) (string, error) {
	f := nodeFrame{
		M: "atlas", T: "node", ID: n.ID, N: trim(n.Name, 24),
		Lat: math.Round(n.Lat*1e5) / 1e5, Lon: math.Round(n.Lon*1e5) / 1e5,
		At: n.PosAt.Unix(), SNR: math.Round(n.SNR*10) / 10,
	}
	if n.Battery >= 0 {
		b := n.Battery
		f.Bat = &b
	}
	if n.Hops >= 0 {
		h := n.Hops
		f.Hops = &h
	}
	return frame.Encode(f)
}

func trim(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
