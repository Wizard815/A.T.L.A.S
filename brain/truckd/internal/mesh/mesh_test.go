package mesh

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func TestMesh_KeepsNewestPosition(t *testing.T) {
	tb := NewTable()
	if !tb.Position("!a1", 43.1, -85.6, t0, t0) {
		t.Fatal("first position refused")
	}
	// An older packet arriving late doesn't move the node back.
	if tb.Position("!a1", 44, -86, t0.Add(-time.Hour), t0.Add(time.Minute)) {
		t.Error("older position accepted")
	}
	n := tb.Nodes()[0]
	if n.Lat != 43.1 || !n.HeardAt.Equal(t0.Add(time.Minute)) {
		t.Errorf("node = %+v", n)
	}
	// No fix is not a position.
	if tb.Position("!b2", 0, 0, t0, t0) {
		t.Error("0,0 accepted")
	}
	if len(tb.Nodes()) != 1 {
		t.Errorf("nodes = %d, want 1", len(tb.Nodes()))
	}
}

func TestMesh_HeardUpdatesNameAndOrder(t *testing.T) {
	tb := NewTable()
	tb.Position("!a1", 43, -85, t0, t0)
	tb.Position("!b2", 42, -84, t0, t0)
	tb.Heard("!a1", "Dad", t0.Add(5*time.Minute), 6.5, 80, 1)
	ns := tb.Nodes()
	if ns[0].ID != "!a1" || ns[0].Name != "Dad" || ns[0].Battery != 80 || ns[0].Hops != 1 {
		t.Errorf("first node = %+v", ns[0])
	}
	if ns[1].Battery != -1 {
		t.Errorf("unknown battery = %d, want -1", ns[1].Battery)
	}
}

func TestMesh_Age(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{{30 * time.Second, "now"}, {12 * time.Minute, "12 min"}, {3 * time.Hour, "3 h"}, {72 * time.Hour, "3 d"}} {
		if got := Age(t0.Add(-c.d), t0); got != c.want {
			t.Errorf("Age(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestMesh_Distance(t *testing.T) {
	// Detroit to Grand Rapids is about 225 km.
	d := DistanceKm(42.3314, -83.0458, 42.9634, -85.6681)
	if d < 215 || d > 235 {
		t.Errorf("distance = %.1f km", d)
	}
}

func TestMesh_Frame(t *testing.T) {
	f, err := Frame(Node{ID: "!a1b2c3d4", Name: "Dad", Lat: 43.123456789, Lon: -85.6, PosAt: t0, SNR: 6.54, Battery: 80, Hops: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"m":"atlas","t":"node","id":"!a1b2c3d4","n":"Dad","lat":43.12346,"lon":-85.6,"at":1796212800,"snr":6.5,"bat":80,"hops":1}`
	if f != want {
		t.Errorf("frame\n got %s\nwant %s", f, want)
	}
	f, _ = Frame(Node{ID: "!x", Battery: -1, Hops: -1, Name: strings.Repeat("é", 40)})
	if strings.Contains(f, "bat") || strings.Contains(f, "hops") || len(f) > 240 {
		t.Errorf("frame = %s", f)
	}
}
