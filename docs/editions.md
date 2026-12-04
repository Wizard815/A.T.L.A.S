# Atlas, Atlas Lite and the Atlas-PAC packs

Three sizes of the same system. They run the same truckd, the same dashboard
([dashboard.md](dashboard.md)) and the same Atlas mod in the DASH app, so they
look and feel the same. What changes is the hardware and how many mods run.

| | Atlas | Atlas Lite | S.A.R.G.E (admin PAC) |
| --- | --- | --- | --- |
| For | the truck, full system | a smaller vehicle, a camper, or a first build | carried in a backpack when you leave the truck |
| Board | Pi 3B+ (staying the main unit) | one Pi (3B+, 4 or Zero 2 W) | Pi Zero 2 W |
| Always-on helper | bridge ESP on the carrier: wake, fob, clock, ESP-NOW | optional; without it the Pi runs only with the ignition | Pi Pico W or none: power button, battery gauge |
| Storage | X852 dual mSATA (NAS, boot) | one USB SSD or the SD card | microSD |
| Uplinks | home Wi-Fi, wired, Wi-Fi, Starlink, LTE, phone, mesh | Wi-Fi and phone; LTE if you add a modem | the truck's USB 4G modem and Wi-Fi adapter, moved over; phone |
| Mesh | RAK4631 | optional | Meshtastic admin node (the one you carry) |
| Mods | all ([mods.md](mods.md)) | Power, Lights, Mesh, Fob if the bridge is fitted | Mesh, Brain (through the phone), tracking the truck |
| Power | truck, house, reserve ([power.md](power.md)) | truck, plus a small reserve | a USB-C power bank (PD, 3 A) |

Atlas PAC is the family of carried units, ranked:

- **S.A.R.G.E** (Signal And Relay Gateway for Expeditions): Wizard's admin
  pack. A Pi Zero 2 W with the big relay radios.
- **G.R.U.N.T** (Ground Relay Unit for Navigation & Tracking): the full
  portable radio with all the fixings, keyboard included. ESP32-S3,
  Meshtastic and Wi-Fi HaLow, no Linux.
- **PRIVATE**: the smallest. Mostly a receiver and relay: no keyboard, a dial
  with push, about 15 canned replies, and set voice phrases.

| | SARGE | GRUNT | PRIVATE |
| --- | --- | --- | --- |
| Role | captain, mobile relay | full handheld | receiver and relay |
| Keyboard | no: text from the phone (DASH app) over SARGE's Wi-Fi | yes (T-Deck style) | no: dial with push |
| Speaker | yes | yes (I2S amp + speaker) | speaker or buzzer for alerts |
| Meshtastic | Station G2 (up to 1 W) | yes | yes |
| Wi-Fi HaLow | access point | client | optional |
| Camera, GPS | no camera; GPS | yes | GPS only |

Privates and GRUNTs report to SARGE, SARGE reports to Atlas, and Atlas keeps
everything.

## S.A.R.G.E (the admin pack)

Leaving the truck at a trailhead: put the truck in **limited mode** (below),
unplug the USB 4G modem and the Wi-Fi adapter, plug them into SARGE, and go.

- **Board:** Pi Zero 2 W in a small case, with a powered USB hub (the Zero has one
  USB port). The modem's 2 A peaks need the hub's own power from the power bank,
  not the Zero.
- **Meshtastic admin node:** a Station G2 (up to 1 W) for range, or a RAK4631
  to save power, on the hub.
- **Wi-Fi HaLow access point** (900 MHz, 1 to 3 km or more): the GRUNTs join
  it for voice, photos and chat. A Pi HaLow HAT or USB HaLow adapter (check
  current Seeed and ALFA part numbers before buying).
- **Relay and store:** a Mumble server for walkie-talkie voice, and a store
  for the GRUNTs' chat, photos and positions until it reaches Atlas. SARGE is the admin of
  the mesh: it sees the truck's node, your friends and the camp nodes, and can
  send the truck commands over the mesh (status, lights off, alarm on) with the
  mesh admin key. Start and unlock never go over the mesh.
- **Its own small network:** SARGE's built-in Wi-Fi is a hotspot for your phone,
  so the DASH app reaches SARGE like it reaches Atlas. It shares the 4G modem when
  you allow it, under the same per-link cap ([uplinks.md](uplinks.md)).
- **The truck while you're away:** SARGE shows the truck's last state from the
  mesh (battery, alarm, tilt, position) and over 4G when both have signal.
- **Brain:** SARGE has no model. Your phone answers as on a car ride
  ([D.A.S.H docs/app/offline-brain.md]).
- **Power:** a Zero 2 W with Wi-Fi is about 1 W; with the modem connected about
  2 to 3 W. A 20,000 mAh bank lasts roughly a day with 4G on, several days with
  4G off and mesh only.

What goes wrong:

- Swapping the modem means the truck loses 4G until you're back. The truck's
  alarms still go out over the mesh to PAC.
- A cheap power bank turns off when the draw is low. Use one with a
  "low current" or "always on" mode.

## G.R.U.N.T (a friend's handheld)

A basic unit for each friend, built around an ESP32-S3 (the LilyGo T-Deck is
close to it already):

| Part | Does |
| --- | --- |
| ESP32-S3 with a small screen and a keyboard (the T-Deck has one) | chat, map, push-to-talk |
| LoRa radio (915 MHz, Meshtastic) | text, position and SOS, 5 to 50 km through the mesh |
| Wi-Fi HaLow module | voice, photos, short video to SARGE or Atlas within 1 to 3 km |
| camera, mic, I2S amp (MAX98357) and speaker | photos, voice clips, push-to-talk, hearing alerts and voice |
| GPS | its own position on everyone's map |
| battery (18650 or a small pack), USB-C | about a day of use |

The easy first version: a cheap Android phone with no SIM plus a small HaLow
bridge, and a Meshtastic node paired by Bluetooth.

## PRIVATE (receiver and relay)

The smallest unit: an ESP32-S3 with a LoRa radio, GPS, a small screen, a
rotary dial with push, a mic and a speaker or buzzer.

- **Canned replies:** Meshtastic's built-in canned messages module runs from a
  rotary encoder: turn to pick, push to send. About 15 short replies fit (the
  module holds about 200 characters for all of them): "OK", "On my way",
  "Need help", "At camp", ...
- **Voice picks a reply:** ESP-SR on the ESP32-S3 recognizes set phrases
  offline, so saying "on my way" sends that reply. Free dictation needs Whisper,
  so it goes through SARGE or Atlas over HaLow.
- **HaLow is optional.** It adds cost and battery drain. Fit it only to hear
  Mumble voice or for voice-to-text through SARGE; Meshtastic alone is enough
  for a receiver.
- Mostly receives: alerts and messages show on the screen and beep or speak.

## Three layers, Atlas as the base

| Range | Link | Carries |
| --- | --- | --- |
| camp, up to about 300 m | Atlas's own Wi-Fi (antenna on the mast) | everything at full speed |
| 1 to 3 km or more | Wi-Fi HaLow from Atlas or SARGE | voice (Mumble), photos, short video, chat |
| 5 to 50 km | Meshtastic | text, positions, SOS |

- Atlas hosts it: Mumble on Big_Mama, chat and photos on the drives (photos
  and videos into Truck Share), positions on the mesh map. Everything syncs
  home and into Mattermost when a link is up.
- **HaLow and Meshtastic share 902 to 928 MHz in the US.** Give each its own
  slice of the band (for example HaLow low, Meshtastic's channel high) or they
  step on each other.
- Voice over Meshtastic itself isn't practical on 915 MHz (the Audio module
  needs 2.4 GHz boards); Voicetastic's recorded clips may work later, when its
  Android app ships.
- CB and GMRS stay separate voice radios; the radio mod can listen to them
  ([mods.md](mods.md)).

## Atlas Lite

One Pi, no carrier board, the same feel with fewer parts.

- Without the bridge ESP: the Pi runs only while the ignition is on (a 12 V to
  5 V buck switched by ACC), there's no remote start, and DASH links over Wi-Fi
  only. Add a bridge ESP later and it becomes a full Atlas.
- Storage on one USB SSD (or the SD card, with a clean shutdown on ignition off).
- The dashboard shows only the pages for what's fitted. A missing modem says so
  on the 4G page.

## Pi Pico W

A microcontroller (RP2040 with Wi-Fi and Bluetooth), not a Linux computer. Good
for wired jobs: tank levels, the cooler probe, a button box, PAC's power button
and battery gauge. It has no ESP-NOW, so mods that talk wirelessly to DASH and
the bridge stay on ESP32 boards.
