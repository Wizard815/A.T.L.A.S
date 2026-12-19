// Command atlas-bench is a bench test for Big_Mama (the Pi) and Lil_Guy (the
// bridge ESP) with no truck. It pretends to be the truck: a web page sets the
// key, speed, battery and codes, and atlas-bench sends the same dash-mod
// frames truckd would to the bridge over the Pi's UART. Every line both ways
// shows in the page's log, with what the bridge did about it (pong, fob
// presses, "please shut down").
//
// On the Pi, with the bridge wired to the header (brain/os/README.md):
//
//	./atlas-bench                      # page on http://atlas.local:8090
//	./atlas-bench -fake                # no ESP: a pretend bridge answers
//	./atlas-bench -listen 127.0.0.1:8090 -serial /dev/ttyAMA0
//
// It never shuts the Pi down: an "off" request from the bridge only shows on
// the page. Anyone on the same Wi-Fi can open the page, and the fob buttons
// press a real fob if one is wired, so run it on a bench network.
package main

import (
	"bufio"
	"embed"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/update"
)

//go:embed page.html
var pageFS embed.FS

func main() {
	listen := flag.String("listen", ":8090", "where the page listens")
	dev := flag.String("serial", "/dev/ttyAMA0", "the UART wired to the bridge")
	fake := flag.Bool("fake", false, "no ESP: a pretend bridge answers instead")
	every := flag.Duration("every", 2*time.Second, "how often the truck sends its frames")
	demo := flag.Bool("demo", false, "start the hour-long demo trip at once (it loops)")
	tty := flag.String("console", "", "draw a status screen on this terminal, e.g. /dev/tty1 (HDMI)")
	bankMah := flag.Float64("bank-mah", 0, "the bench's USB power bank in mAh, for a time-left estimate (0: none)")
	benchW := flag.Float64("bench-w", 2.6, "what the Pi, HDMI and the ESP draw together, in watts")
	esptool := flag.String("esptool", "python3 -m esptool", "the esptool command, for Flash on the page")
	esptoolPath := flag.String("esptool-path", "/opt/atlas/esptool", "PYTHONPATH for esptool")
	firmware := flag.String("firmware", "/opt/atlas/firmware/bridge-c3.bin", "the bridge firmware (merged image) for Flash")
	forge := flag.String("update-forge", "", "Forgejo to update from, e.g. https://repo.thefellashub.com (empty: no updates)")
	repo := flag.String("update-repo", "Wizard815/A.T.L.A.S", "owner/name of the repo whose releases Atlas installs")
	updateEvery := flag.Duration("update-every", 6*time.Hour, "how often to check for an update")
	flag.Parse()

	var link io.ReadWriter
	var sl *serialLink
	if *fake {
		link = newFakeBridge(60 * time.Second)
		log.Print("bench: using the pretend bridge (-fake)")
	} else {
		var err error
		sl, err = newSerialLink(*dev)
		if err != nil {
			log.Printf("bench: %v (trying again every 5 s)", err)
		}
		link = sl
	}

	b := newBench(link, *fake)
	b.serial = sl
	if *bankMah > 0 {
		b.host.bankWh = *bankMah / 1000 * 3.7 * 0.85 // cells at 3.7 V, about 85 % reaches the Pi
	}
	b.host.benchW = *benchW
	if sl != nil {
		if _, err := os.Stat(*firmware); err == nil {
			b.fl = &flasher{link: sl, esptool: strings.Fields(*esptool), env: []string{"PYTHONPATH=" + *esptoolPath}, firmware: *firmware}
		}
	}
	b.cam = &camera{}
	go b.cam.detect()
	if *demo {
		b.mu.Lock()
		b.startDemo()
		b.mu.Unlock()
	}
	if *tty != "" {
		go b.console(*tty, portOf(*listen))
	}
	if *forge != "" {
		self, _ := os.Executable()
		key, err := update.ParseKey(os.Getenv("ATLAS_UPDATE_KEY"))
		if err != nil {
			log.Printf("bench: updates off: %v", err)
		} else {
			u := &update.Updater{C: update.Config{
				Forge: *forge, Repo: *repo, Token: os.Getenv("ATLAS_FORGE_TOKEN"), Key: key,
				Current: version, State: filepath.Join(filepath.Dir(self), "update.json"),
				Parts: []update.Part{
					{Name: "atlas-bench", Asset: "atlas-bench-linux-arm64", Path: self, Kind: update.Program},
					// The app image for OTA, not the merged image Flash writes at 0x0.
					{Name: "bridge-c3", Asset: "bridge-c3-ota.bin", Path: filepath.Join(filepath.Dir(*firmware), "bridge-c3-ota.bin"), Kind: update.Firmware},
				},
			}}
			b.startUpdates(u, *updateEvery, self)
			log.Printf("bench: %s, updates from %s/%s every %s", version, *forge, *repo, *updateEvery)
		}
	}
	go b.readLoop(bufio.NewReader(link))
	go b.run(*every)

	page, _ := pageFS.ReadFile("page.html")
	mux := b.routes(page)
	log.Printf("bench: page on http://%s", *listen)
	for {
		// Keep the HDMI screen up even if the port is taken: say so and retry.
		err := http.ListenAndServe(*listen, mux)
		b.mu.Lock()
		b.webErr = err.Error()
		b.mu.Unlock()
		log.Printf("bench: page: %v (trying again in 5 s)", err)
		time.Sleep(5 * time.Second)
	}
}

// openSerial sets the UART to 115200 raw with stty (the Pi has it) and opens it.
func openSerial(dev string) (*os.File, error) {
	out, err := exec.Command("stty", "-F", dev, "115200", "raw", "-echo", "-echoe", "-echok", "-echoctl", "-echoke").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("can't set up %s (%v: %s). Run the setup in brain/os first, or try -fake", dev, err, out)
	}
	f, err := os.OpenFile(dev, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("can't open %s: %v. Run as a user in the dialout group, or try -fake", dev, err)
	}
	return f, nil
}

// portOf is ":8090" for a URL, or "" for port 80.
func portOf(listen string) string {
	for i := len(listen) - 1; i >= 0; i-- {
		if listen[i] == ':' {
			if listen[i:] == ":80" {
				return ""
			}
			return listen[i:]
		}
	}
	return ""
}
