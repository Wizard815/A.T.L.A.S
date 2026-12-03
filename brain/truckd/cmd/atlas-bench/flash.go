package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// serialLink is the UART to the bridge. It can let go of the port while
// esptool flashes the ESP over the same wires, then take it back.
type serialLink struct {
	dev     string
	mu      sync.Mutex
	f       *os.File
	lastErr string // why the port isn't open, "" when it is
	holding bool   // released on purpose (flashing): don't reopen
}

var errPaused = errors.New("the UART is busy flashing the ESP")

// newSerialLink opens the port, and keeps trying every 5 s if it can't, so
// the page and the HDMI screen still run (and say why) without the UART.
func newSerialLink(dev string) (*serialLink, error) {
	s := &serialLink{dev: dev}
	err := s.open()
	go func() {
		for range time.Tick(5 * time.Second) {
			s.mu.Lock()
			retry := s.f == nil && !s.holding
			s.mu.Unlock()
			if retry {
				s.open()
			}
		}
	}()
	return s, err
}

func (s *serialLink) open() error {
	f, err := openSerial(s.dev)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holding = false
	if err != nil {
		s.lastErr = err.Error()
		return err
	}
	s.f, s.lastErr, s.holding = f, "", false
	return nil
}

// problem says why the UART isn't working, or "".
func (s *serialLink) problem() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

func (s *serialLink) Read(p []byte) (int, error) {
	for {
		s.mu.Lock()
		f := s.f
		s.mu.Unlock()
		if f == nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		n, err := f.Read(p)
		if err != nil {
			s.mu.Lock()
			swapped := s.f != f
			s.mu.Unlock()
			if swapped || errors.Is(err, os.ErrClosed) {
				continue // closed for a flash; wait for the port to come back
			}
			// A real error: drop the port; the retry loop opens it again.
			s.mu.Lock()
			if s.f == f {
				s.f, s.lastErr = nil, "the UART stopped: "+err.Error()
			}
			s.mu.Unlock()
			f.Close()
			if n == 0 {
				continue
			}
			err = nil
		}
		return n, err
	}
}

func (s *serialLink) Write(p []byte) (int, error) {
	s.mu.Lock()
	f := s.f
	s.mu.Unlock()
	if f == nil {
		return 0, errPaused
	}
	return f.Write(p)
}

// release closes the port so another program can use it.
func (s *serialLink) release() {
	s.mu.Lock()
	f := s.f
	s.f, s.holding = nil, true
	s.mu.Unlock()
	if f != nil {
		f.Close()
	}
}

// flasher writes the bridge firmware to the ESP over the UART with esptool.
type flasher struct {
	link     *serialLink
	esptool  []string // the command, e.g. python3 -m esptool
	env      []string
	firmware string // merged image, written at 0x0
}

// flash runs esptool and logs its output. The ESP must already be waiting
// in its bootloader (BOOT held while it powers up), because the bench has
// no wire to its reset pin.
func (b *bench) flash(fl *flasher) {
	b.mu.Lock()
	b.flashing = true
	b.note("note", "Flashing Lil_Guy with "+fl.firmware+". The ESP must be in flash mode: hold BOOT, tap RST (or power it up holding BOOT), then let go.")
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.flashing = false
		b.mu.Unlock()
	}()

	fl.link.release()
	defer func() {
		if err := fl.link.open(); err != nil {
			b.mu.Lock()
			b.note("note", "couldn't take the UART back after flashing: "+err.Error())
			b.mu.Unlock()
		}
	}()

	args := append([]string{}, fl.esptool[1:]...)
	args = append(args, "--chip", "esp32c3", "--port", fl.link.dev, "--baud", "115200",
		"--before", "no_reset", "--after", "no_reset", "write_flash", "0x0", fl.firmware)
	cmd := exec.Command(fl.esptool[0], args...)
	cmd.Env = append(os.Environ(), fl.env...)
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		b.mu.Lock()
		b.note("note", "esptool didn't start: "+err.Error())
		b.mu.Unlock()
		return
	}
	lastPct := ""
	sc := bufio.NewScanner(out)
	sc.Split(splitCRLF)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// Progress comes as "Writing at 0x... (42 %)": log every 10 %.
		if strings.HasPrefix(line, "Writing at") {
			if i := strings.LastIndex(line, "("); i >= 0 {
				pct := strings.TrimSuffix(line[i+1:], ")")
				if p := strings.Fields(pct); len(p) > 0 && (strings.HasSuffix(p[0], "0") || p[0] == "100") && p[0] != lastPct {
					lastPct = p[0]
					b.mu.Lock()
					b.note("note", "flash "+p[0]+" %")
					b.mu.Unlock()
				}
			}
			continue
		}
		b.mu.Lock()
		b.note("note", "esptool: "+line)
		b.mu.Unlock()
	}
	err := cmd.Wait()
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.note("note", fmt.Sprintf("Flashing failed (%v). If it says it can't connect: hold BOOT on the C3, tap RST, let go of BOOT, then press Flash again.", err))
		return
	}
	b.note("note", "Flashed. Press RST on the C3 (or unplug its 5 V wire and plug it back) to start the new firmware, then Ping.")
}

// splitCRLF splits on \r or \n, so esptool's progress lines come one by one.
func splitCRLF(data []byte, atEOF bool) (int, []byte, error) {
	for i, c := range data {
		if c == '\n' || c == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var _ io.Reader = (*serialLink)(nil)
