package main

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// hostInfo is the real Pi the bench runs on: its addresses, how long it's
// been up, and whether its power bank is keeping up.
type hostInfo struct {
	mu        sync.Mutex
	bankWh    float64 // usable energy in the power bank
	benchW    float64 // what the Pi 3B+, HDMI and the C3 draw together
	throttled string
	cpuC      float64
	checked   time.Time
}

type benchInfo struct {
	Running  string   `json:"running"`   // h:mm:ss since atlas-bench started
	PiUp     string   `json:"pi_up"`     // h:mm:ss since the Pi booted
	IPs      []string `json:"ips"`       // "eth0 192.168.1.40"
	BankLeft string   `json:"bank_left"` // estimate, "" if no bank size
	BenchW   float64  `json:"bench_w"`   // estimated draw
	Power    string   `json:"power"`     // undervoltage words from vcgencmd
	CPUC     float64  `json:"cpu_c"`     // 0 if unknown
}

func (b *bench) benchInfo() benchInfo {
	h := &b.host
	h.refresh()
	run := b.now().Sub(b.started)
	bi := benchInfo{Running: hm(run), IPs: addrs(), BenchW: h.benchW}
	if up, ok := piUptime(); ok {
		bi.PiUp = hm(up)
	}
	h.mu.Lock()
	bi.Power, bi.CPUC = h.throttled, h.cpuC
	h.mu.Unlock()
	if h.bankWh > 0 && h.benchW > 0 {
		used := h.benchW * run.Hours()
		if up, ok := piUptime(); ok {
			used = h.benchW * up.Hours() // the bank fed the Pi from boot
		}
		left := time.Duration((h.bankWh - used) / h.benchW * float64(time.Hour))
		if left < 0 {
			bi.BankLeft = "past the estimate: running on the bank's last bit"
		} else {
			bi.BankLeft = "about " + strings.TrimSuffix(left.Round(time.Minute).String(), "0s") + " left"
		}
	}
	return bi
}

// refresh reads the Pi's power flags and temperature at most every 20 s.
func (h *hostInfo) refresh() {
	h.mu.Lock()
	if time.Since(h.checked) < 20*time.Second {
		h.mu.Unlock()
		return
	}
	h.checked = time.Now()
	h.mu.Unlock()
	words := ""
	if out, err := exec.Command("vcgencmd", "get_throttled").Output(); err == nil {
		words = throttledWords(strings.TrimSpace(string(out)))
	}
	c := 0.0
	if raw, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
			c = float64(v) / 1000
		}
	}
	h.mu.Lock()
	h.throttled, h.cpuC = words, c
	h.mu.Unlock()
}

// throttledWords turns "throttled=0x50005" into plain words.
func throttledWords(s string) string {
	i := strings.Index(s, "=")
	if i < 0 {
		return ""
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(s[i+1:], "0x"), 16, 32)
	if err != nil {
		return ""
	}
	switch {
	case v&0x1 != 0:
		return "undervoltage now: the power bank or cable can't keep up"
	case v&0x10000 != 0:
		return "undervoltage happened since boot (fine now)"
	case v&0x4 != 0 || v&0x40000 != 0:
		return "slowed down for heat or power"
	}
	return "power good"
}

func piUptime() (time.Duration, bool) {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	f := strings.Fields(string(raw))
	if len(f) == 0 {
		return 0, false
	}
	s, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0, false
	}
	return time.Duration(s * float64(time.Second)), true
}

// addrs lists the IPv4 addresses of the wired and Wi-Fi ports.
func addrs() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, i.Name+" "+n.IP.String())
			}
		}
	}
	return out
}
