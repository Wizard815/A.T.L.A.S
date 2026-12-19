package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/update"
	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/uplink"
)

// version is set at build time: -ldflags "-X main.version=v0.3.0".
var version = "dev"

// startUpdates checks Forgejo for a new signed atlas-bench and bridge
// firmware (docs/updates.md). The bench sits on a desk on home Wi-Fi, so it
// counts as parked on an unmetered link with house power; the pretend speed
// on the page doesn't block updates. After a new program is swapped in, the
// bench exits and systemd starts the new one; two failed starts put the old
// one back.
func (b *bench) startUpdates(u *update.Updater, every time.Duration, _ string) {
	if rolled, err := u.Boot(); err != nil {
		log.Printf("update: %v", err)
	} else if rolled {
		log.Print("update: the new version didn't start healthy; put the old one back, restarting")
		os.Exit(1)
	}
	go func() {
		time.Sleep(2 * time.Minute)
		if err := u.Confirm(); err != nil {
			log.Printf("update: %v", err)
		}
	}()
	go func() {
		time.Sleep(time.Minute)
		for {
			b.updateOnce(u)
			time.Sleep(every)
		}
	}()
}

func (b *bench) updateOnce(u *update.Updater) {
	c := update.Conditions{
		Link:    uplink.Uplink{Name: "wlan0", Kind: uplink.HomeWiFi},
		Policy:  uplink.DefaultPolicy,
		OnHouse: true,
	}
	if why := c.Blocked(); why != "" {
		b.say("update: " + why)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	rel, err := u.Check(ctx)
	if err != nil {
		b.say(err.Error())
		return
	}
	if rel == nil {
		return
	}
	b.say("update: downloading " + rel.Tag)
	st, err := u.Fetch(ctx, rel)
	if err != nil {
		b.say(err.Error())
		return
	}
	restart, fw, err := u.Install(rel, st)
	if err != nil {
		b.say("update: install failed: " + err.Error())
		return
	}
	for _, f := range fw {
		b.sendFirmware(ctx, rel.Tag, f)
	}
	if restart {
		b.say("update: installed " + rel.Tag + ", restarting")
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}
}

// sendFirmware gives the bridge its new firmware over the UART. A bridge
// with firmware older than the ota frames doesn't answer; then Flash on the
// page (BOOT held) still works with the same file.
func (b *bench) sendFirmware(ctx context.Context, version string, f update.Staged) {
	b.mu.Lock()
	fake := b.br.Fake
	b.mu.Unlock()
	if fake {
		b.say("update: " + f.Part.Name + " firmware " + version + " is staged; the pretend bridge can't take it")
		return
	}
	b.mu.Lock()
	b.ota = make(chan update.OTAReply, 4)
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.ota = nil
		b.mu.Unlock()
	}()
	b.say("update: sending " + f.Part.Name + " firmware " + version + " to the bridge (a few minutes)")
	send := func(line string) error {
		b.wmu.Lock()
		defer b.wmu.Unlock()
		_, err := io.WriteString(b.w, line+"\n")
		return err
	}
	err := update.SendFirmware(ctx, f, version, send, b.ota, func(p int) { b.say(fmt.Sprintf("update: bridge firmware %d %%", p)) })
	if err != nil {
		b.say(err.Error() + ". Or press Flash on the page (hold BOOT on the ESP first).")
		return
	}
	b.say("update: the bridge has " + version + " and is restarting")
}

func (b *bench) say(text string) {
	log.Print(text)
	b.mu.Lock()
	b.note("note", text)
	b.mu.Unlock()
}
