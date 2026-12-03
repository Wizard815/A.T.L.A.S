package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// console draws a status screen on the Pi's HDMI (tty1) every 2 s: where to
// open the page, how long it's been running, the demo, power and the bridge.
func (b *bench) console(tty string, port string) {
	f, err := os.OpenFile(tty, os.O_WRONLY, 0)
	if err != nil {
		b.mu.Lock()
		b.note("note", "no HDMI status screen: "+err.Error())
		b.mu.Unlock()
		return
	}
	defer f.Close()
	io.WriteString(f, "\x1b[?25l") // hide the cursor
	for {
		io.WriteString(f, "\x1b[H\x1b[2J"+b.screen(port))
		time.Sleep(2 * time.Second)
	}
}

// screen is the text for the HDMI status screen.
func (b *bench) screen(port string) string {
	bi := b.benchInfo()
	b.mu.Lock()
	c, br, d, pw := b.car, b.br, b.demo, b.power()
	last := ""
	for i := len(b.log) - 1; i >= 0; i-- {
		if b.log[i].Dir == "in" {
			last = b.log[i].Text
			break
		}
	}
	now := b.now()
	flashing := b.flashing
	b.mu.Unlock()

	var s strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&s, f+"\n", a...) }
	w(" ATLAS BENCH")
	w("")
	url := false
	for _, ip := range bi.IPs {
		parts := strings.Fields(ip)
		if len(parts) == 2 {
			w(" Open  http://%s%s   (%s)", parts[1], port, parts[0])
			url = true
		}
	}
	if !url {
		w(" No network yet: plug in the Ethernet cable")
	}
	w("")
	w(" Running   %s    Pi up %s", bi.Running, bi.PiUp)
	if bi.BankLeft != "" {
		w(" Bench     %.1f W from the power bank, %s", bi.BenchW, bi.BankLeft)
	}
	if bi.Power != "" {
		w(" Power     %s, CPU %.0f C", bi.Power, bi.CPUC)
	}
	w("")
	if d.On {
		w(" Demo      minute %2.0f of 60 (loop %d)", d.Min, d.Loops+1)
		w("           %s", trimTo(d.Phase, 70))
	} else {
		w(" Demo      off (start it on the page)")
	}
	key := "off"
	if c.Ign {
		key = "on"
	}
	w(" Truck     key %s, %.0f mph, coolant %.0f F", key, c.Kph/1.609344, c.ECT*9/5+32)
	left := "charging"
	if pw.HoursLeft > 0 {
		left = fmt.Sprintf("%.1f h left", pw.HoursLeft)
	}
	w(" The_Juice %.0f %% (%.0f Wh), Atlas draws %.1f W, %s", c.SOC, pw.JuiceWh, pw.LoadW, left)
	w("")
	switch {
	case flashing:
		w(" Lil_Guy   flashing...")
	case br.LastHeard == 0:
		w(" Lil_Guy   nothing heard yet (check the wires, or Ping on the page)")
	default:
		w(" Lil_Guy   heard %s ago, %s", time.Duration(now.UnixMilli()-br.LastHeard)*time.Millisecond/time.Second*time.Second, br.MAC)
	}
	if br.OffWhy != "" {
		w("           asked Big_Mama to sleep: %s", offWords(br.OffWhy))
	}
	if last != "" {
		w("           last: %s", trimTo(last, 66))
	}
	if b.cam != nil {
		cs := b.cam.state()
		if cs.Found {
			w("")
			w(" Camera    %s, on the page", cs.Model)
		}
	}
	return s.String()
}

func trimTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
