package main

import (
	"bytes"
	"context"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// camera takes snapshots from a Pi camera on the CSI slot with rpicam-still,
// only while someone is looking at the page, so it costs nothing otherwise.
type camera struct {
	mu       sync.Mutex
	found    bool
	model    string
	err      string
	jpg      []byte
	at       time.Time
	wanted   time.Time // last time the page asked for a picture
	looping  bool
	shotTime time.Duration
}

type camState struct {
	Found  bool   `json:"found"`
	Model  string `json:"model"`
	Err    string `json:"err"`
	At     int64  `json:"at"`      // unix ms of the last picture, 0 none
	ShotMs int64  `json:"shot_ms"` // how long the last picture took
}

// detect asks libcamera which cameras are plugged in.
func (c *camera) detect() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "rpicam-hello", "--list-cameras").CombinedOutput()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil && len(out) == 0 {
		c.found, c.err = false, "rpicam-hello isn't here, so no camera support (it is on the bench image)"
		return
	}
	found, model := parseCameras(string(out))
	c.found, c.model = found, model
	if !found {
		c.err = "No camera found. Power off, plug the ribbon into the CAMERA slot (blue tab toward the Ethernet port), power on."
	} else {
		c.err = ""
	}
}

// parseCameras reads rpicam-hello --list-cameras: "0 : imx708_wide [4608x2592 ...]".
func parseCameras(out string) (bool, string) {
	if strings.Contains(out, "No cameras available") {
		return false, ""
	}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "0 : ") {
			f := strings.Fields(strings.TrimPrefix(l, "0 : "))
			if len(f) > 0 {
				return true, f[0]
			}
		}
	}
	return false, ""
}

// want notes that the page is looking, and starts taking pictures.
func (c *camera) want() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wanted = time.Now()
	if c.found && !c.looping {
		c.looping = true
		go c.loop()
	}
}

func (c *camera) loop() {
	for {
		c.mu.Lock()
		idle := time.Since(c.wanted) > 15*time.Second
		if idle {
			c.looping = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		var buf bytes.Buffer
		cmd := exec.CommandContext(ctx, "rpicam-still", "-n", "-t", "500", "--width", "1280", "--height", "720", "-q", "75", "-o", "-")
		cmd.Stdout = &buf
		err := cmd.Run()
		cancel()
		c.mu.Lock()
		if err != nil || buf.Len() < 100 {
			c.err = "The camera didn't take a picture. Check the ribbon is in straight, and that nothing else is using the camera."
		} else {
			c.jpg, c.at, c.err = buf.Bytes(), time.Now(), ""
			c.shotTime = time.Since(start)
		}
		c.mu.Unlock()
		time.Sleep(1500 * time.Millisecond)
	}
}

func (c *camera) state() camState {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := camState{Found: c.found, Model: c.model, Err: c.err, ShotMs: c.shotTime.Milliseconds()}
	if !c.at.IsZero() {
		s.At = c.at.UnixMilli()
	}
	return s
}

func (c *camera) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cam", func(w http.ResponseWriter, r *http.Request) {
		c.want()
		writeJSON(w, 200, c.state())
	})
	mux.HandleFunc("POST /api/cam/detect", func(w http.ResponseWriter, r *http.Request) {
		c.detect()
		writeJSON(w, 200, c.state())
	})
	mux.HandleFunc("GET /api/cam.jpg", func(w http.ResponseWriter, r *http.Request) {
		c.want()
		c.mu.Lock()
		jpg := c.jpg
		c.mu.Unlock()
		if jpg == nil {
			http.Error(w, "no picture yet", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(jpg)
	})
}
