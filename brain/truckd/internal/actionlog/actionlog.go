// Package actionlog keeps every agent tool call on disk, done or refused,
// as JSON lines (docs/agents.md). Home sync sends the unsent lines to
// Overseer's ingest; ids are stable, so a resend is harmless.
package actionlog

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Entry is one tool call.
type Entry struct {
	ID     string          `json:"id"`               // "a_<unix ms>_<n>"
	TS     time.Time       `json:"ts"`               // when it was asked
	Who    string          `json:"who"`              // token name: "faith", "phone", "hermes"
	Role   string          `json:"role"`             // "read" or "owner"
	Tool   string          `json:"tool"`             // "fob", "lights_set", ...
	Change bool            `json:"change"`           // a changing tool (not a read)
	Args   json.RawMessage `json:"args,omitempty"`   // secrets already removed
	OK     bool            `json:"ok"`               // done
	Why    string          `json:"why,omitempty"`    // refused or failed: why, in words
	Result string          `json:"result,omitempty"` // first 300 characters of the answer
	Ms     int64           `json:"ms"`               // how long it took
}

// Log is an append-only file plus a sidecar that remembers how far sync got.
type Log struct {
	mu   sync.Mutex
	path string
	n    int
	// MaxBytes: once everything is sent and the file is bigger, it starts
	// over. 0 means 8 MB. Unsent lines are never dropped.
	MaxBytes int64
}

// Open makes the folder if needed. The file is created on the first Add.
func Open(path string) (*Log, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return &Log{path: path}, nil
}

// Add appends e, filling ID and TS when empty, and returns the stored entry.
func (l *Log) Add(e Entry) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.TS.IsZero() {
		e.TS = time.Now()
	}
	e.TS = e.TS.UTC()
	if e.ID == "" {
		l.n++
		e.ID = fmt.Sprintf("a_%d_%d", e.TS.UnixMilli(), l.n)
	}
	if len(e.Result) > 300 {
		e.Result = e.Result[:300]
	}
	b, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return e, err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return e, err
}

// Recent gives the last n entries, newest first.
func (l *Log) Recent(n int) ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, _, err := l.read(0)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for i := len(all) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, all[i])
	}
	return out, nil
}

// Batch is unsent entries and where the next sync should start.
type Batch struct {
	Entries []Entry
	next    int64
}

// Unsent gives up to max entries that sync hasn't confirmed yet.
func (l *Log) Unsent(max int) (Batch, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	from := l.sent()
	all, offs, err := l.read(from)
	if err != nil {
		return Batch{}, err
	}
	if len(all) > max {
		all, offs = all[:max], offs[:max]
	}
	b := Batch{Entries: all, next: from}
	if len(offs) > 0 {
		b.next = offs[len(offs)-1]
	}
	return b, nil
}

// Sent marks a batch as delivered. Call it only after Overseer said yes.
func (l *Log) Sent(b Batch) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.WriteFile(l.path+".sent", []byte(strconv.FormatInt(b.next, 10)), 0o600); err != nil {
		return err
	}
	max := l.MaxBytes
	if max == 0 {
		max = 8 << 20
	}
	if st, err := os.Stat(l.path); err == nil && b.next >= st.Size() && st.Size() > max {
		if err := os.Remove(l.path); err != nil {
			return err
		}
		return os.WriteFile(l.path+".sent", []byte("0"), 0o600)
	}
	return nil
}

func (l *Log) sent() int64 {
	b, err := os.ReadFile(l.path + ".sent")
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return n
}

// read returns entries from byte offset from, and the offset after each.
func (l *Log) read(from int64) ([]Entry, []int64, error) {
	f, err := os.Open(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && from > st.Size() {
		from = 0 // the file started over
	}
	if _, err := f.Seek(from, 0); err != nil {
		return nil, nil, err
	}
	var out []Entry
	var offs []int64
	r := bufio.NewReader(f)
	pos := from
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			pos += int64(len(line))
			var e Entry
			if json.Unmarshal(line, &e) == nil {
				out = append(out, e)
				offs = append(offs, pos)
			}
		}
		if err != nil {
			break // a half-written last line waits for the next read
		}
	}
	return out, offs, nil
}

// Ingest is one line for Overseer's POST /api/ingest?name=truck.
type Ingest struct {
	ID   string    `json:"id"`
	TS   time.Time `json:"ts"`
	Kind string    `json:"kind"`
	Text string    `json:"text"`
	Data Entry     `json:"data"`
}

// ForOverseer turns entries into ingest lines with kind "truck_agent".
func ForOverseer(es []Entry) []Ingest {
	out := make([]Ingest, 0, len(es))
	for _, e := range es {
		what := "done"
		if !e.OK {
			what = "refused: " + e.Why
		}
		out = append(out, Ingest{
			ID: "truck-" + e.ID, TS: e.TS, Kind: "truck_agent",
			Text: fmt.Sprintf("%s asked Atlas for %s: %s", e.Who, e.Tool, what),
			Data: e,
		})
	}
	return out
}
