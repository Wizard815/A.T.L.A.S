package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// fakeBridge answers like the bridge firmware (D.A.S.H bridge/src/main.cpp)
// does in bridge mode, for trying the page with no ESP wired. It is a rough
// copy: pong, fob, sched, emergency acks, and the "off" request after the
// key has been off for accGrace, or when The_Juice drops under 15 %.
type fakeBridge struct {
	mu       sync.Mutex
	pr       *io.PipeReader
	pw       *io.PipeWriter
	buf      bytes.Buffer
	accGrace time.Duration
	now      func() time.Time

	hadAcc   bool
	accOffAt time.Time
	offAsked bool
	soc      int
	emerg    bool
}

func newFakeBridge(accGrace time.Duration) *fakeBridge {
	pr, pw := io.Pipe()
	f := &fakeBridge{pr: pr, pw: pw, accGrace: accGrace, now: time.Now, soc: -1}
	go func() { f.say(`{"m":"bridge","t":"hi","mac":"FA:KE:00:00:00:01"}`) }()
	return f
}

func (f *fakeBridge) Read(p []byte) (int, error) { return f.pr.Read(p) }

func (f *fakeBridge) say(line string) { f.pw.Write([]byte(line + "\n")) }

func (f *fakeBridge) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.buf.Write(p)
	var lines []string
	for {
		i := bytes.IndexByte(f.buf.Bytes(), '\n')
		if i < 0 {
			break
		}
		lines = append(lines, string(f.buf.Next(i + 1)[:i]))
	}
	f.mu.Unlock()
	for _, l := range lines {
		for _, out := range f.handle(l) {
			go f.say(out)
		}
	}
	return len(p), nil
}

func (f *fakeBridge) handle(line string) []string {
	var d struct {
		M, T, A string
		Ign     *int
		Soc     *float64
		On      *int
		Chg     int
	}
	if json.Unmarshal([]byte(line), &d) != nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	if d.M == "bridge" {
		switch d.T {
		case "ping":
			out = append(out, `{"m":"bridge","t":"pong","mac":"FA:KE:00:00:00:01","dash":false}`)
		case "fob":
			switch d.A {
			case "lock", "unlock_driver", "unlock_all", "start":
				out = append(out, fmt.Sprintf(`{"m":"bridge","t":"fob","a":%q,"via":"app","ok":1,"msg":"done (pretend bridge)","ts":%d}`, d.A, f.now().Unix()))
			default:
				out = append(out, `{"m":"bridge","t":"fob","ok":0,"msg":"unknown action"}`)
			}
		case "sched":
			out = append(out, `{"m":"bridge","t":"sched","ok":1,"n":0}`)
		}
		return out
	}
	switch d.T {
	case "hi":
		if d.Ign != nil {
			if *d.Ign != 0 {
				f.hadAcc, f.accOffAt, f.offAsked = true, time.Time{}, false
			} else if f.hadAcc && f.accOffAt.IsZero() {
				f.accOffAt = f.now()
			}
		}
	case "emerg":
		f.emerg = d.On != nil && *d.On != 0
		out = append(out, fmt.Sprintf(`{"m":"bridge","t":"emerg","on":%d,"floor":3,"every_min":30}`, b01(f.emerg)))
	case "pwr":
		if d.Soc != nil {
			f.soc = int(*d.Soc)
		}
	}
	// When to ask the Pi to shut down (the key is on: never).
	if !f.offAsked {
		why := ""
		floor := 15
		low := f.soc >= 0 && f.soc < floor
		if f.emerg {
			low = f.soc >= 0 && f.soc <= 3
		}
		keyOn := f.hadAcc && f.accOffAt.IsZero()
		switch {
		case keyOn:
		case low:
			why = "lowbatt"
		case !f.accOffAt.IsZero() && f.now().Sub(f.accOffAt) >= f.accGrace:
			why = "acc"
		}
		if why != "" {
			f.offAsked = true
			out = append(out, fmt.Sprintf(`{"m":"bridge","t":"off","why":%q}`, why))
		}
	}
	return out
}
