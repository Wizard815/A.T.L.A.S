package main

import (
	"context"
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
		// The bench has no wire to the bridge's BOOT pin, and the bridge
		// firmware can't take an ota frame yet: Flash on the page uses it.
		b.say("update: new " + f.Part.Name + " firmware from " + rel.Tag + " is ready. Press Flash on the page (hold BOOT on the ESP first).")
	}
	if restart {
		b.say("update: installed " + rel.Tag + ", restarting")
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}
}

func (b *bench) say(text string) {
	log.Print(text)
	b.mu.Lock()
	b.note("note", text)
	b.mu.Unlock()
}
