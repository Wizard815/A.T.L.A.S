package actionlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActionLog_UnsentAndSent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log", "actions.jsonl")
	l, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)
	for i, tool := range []string{"truck_status", "fob", "lights_set"} {
		if _, err := l.Add(Entry{TS: t0.Add(time.Duration(i) * time.Second), Who: "phone", Tool: tool, OK: i != 1, Why: "no confirm"}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := l.Unsent(2)
	if err != nil || len(b.Entries) != 2 || b.Entries[0].Tool != "truck_status" {
		t.Fatalf("first batch: %+v %v", b.Entries, err)
	}
	// Not marked sent: the same batch comes again.
	again, _ := l.Unsent(2)
	if again.Entries[0].ID != b.Entries[0].ID {
		t.Fatal("unsent entries skipped without Sent")
	}
	if err := l.Sent(b); err != nil {
		t.Fatal(err)
	}
	b, _ = l.Unsent(10)
	if len(b.Entries) != 1 || b.Entries[0].Tool != "lights_set" {
		t.Fatalf("second batch: %+v", b.Entries)
	}
	_ = l.Sent(b)
	if b, _ = l.Unsent(10); len(b.Entries) != 0 {
		t.Fatalf("all sent, got %+v", b.Entries)
	}
	in := ForOverseer([]Entry{{ID: "a_1", Who: "faith", Tool: "fob", Why: "The truck is moving"}})
	if in[0].ID != "truck-a_1" || in[0].Kind != "truck_agent" || !strings.Contains(in[0].Text, "refused: The truck is moving") {
		t.Fatalf("ingest: %+v", in[0])
	}
}

func TestActionLog_StartsOverOnlyWhenAllSent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "actions.jsonl")
	l, _ := Open(p)
	l.MaxBytes = 200
	for i := 0; i < 5; i++ {
		_, _ = l.Add(Entry{Who: "phone", Tool: "truck_status", Result: strings.Repeat("x", 50)})
	}
	b, _ := l.Unsent(3)
	_ = l.Sent(b) // two still unsent: the file stays
	if _, err := os.Stat(p); err != nil {
		t.Fatal("file removed with unsent lines")
	}
	b, _ = l.Unsent(10)
	if len(b.Entries) != 2 {
		t.Fatalf("unsent: %d", len(b.Entries))
	}
	_ = l.Sent(b)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("file should start over once everything is sent")
	}
	_, _ = l.Add(Entry{Who: "phone", Tool: "fob"})
	if b, _ = l.Unsent(10); len(b.Entries) != 1 {
		t.Fatalf("after start over: %d", len(b.Entries))
	}
}

func TestActionLog_ResultIsCut(t *testing.T) {
	l, _ := Open(filepath.Join(t.TempDir(), "a.jsonl"))
	e, _ := l.Add(Entry{Result: strings.Repeat("y", 1000)})
	if len(e.Result) != 300 || e.ID == "" {
		t.Fatalf("entry: %d %q", len(e.Result), e.ID)
	}
}
