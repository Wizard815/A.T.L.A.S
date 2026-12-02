# Atlas, Atlas Lite and Atlas-PAC

Three sizes of the same system. They run the same truckd, the same dashboard
([dashboard.md](dashboard.md)) and the same Atlas mod in the DASH app, so they
look and feel the same. What changes is the hardware and how many mods run.

| | Atlas | Atlas Lite | Atlas-PAC |
| --- | --- | --- | --- |
| For | the truck, full system | a smaller vehicle, a camper, or a first build | carried in a backpack when you leave the truck |
| Board | Pi 3B+ (staying the main unit) | one Pi (3B+, 4 or Zero 2 W) | Pi Zero 2 W |
| Always-on helper | bridge ESP on the carrier: wake, fob, clock, ESP-NOW | optional; without it the Pi runs only with the ignition | Pi Pico W or none: power button, battery gauge |
| Storage | X852 dual mSATA (NAS, boot) | one USB SSD or the SD card | microSD |
| Uplinks | home Wi-Fi, wired, Wi-Fi, Starlink, LTE, phone, mesh | Wi-Fi and phone; LTE if you add a modem | the truck's USB 4G modem and Wi-Fi adapter, moved over; phone |
| Mesh | RAK4631 | optional | Meshtastic admin node (the one you carry) |
| Mods | all ([mods.md](mods.md)) | Power, Lights, Mesh, Fob if the bridge is fitted | Mesh, Brain (through the phone), tracking the truck |
| Power | truck, house, reserve ([power.md](power.md)) | truck, plus a small reserve | a USB-C power bank (PD, 3 A) |

## Atlas-PAC (the one you carry)

Leaving the truck at a trailhead: put the truck in **limited mode** (below),
unplug the USB 4G modem and the Wi-Fi adapter, plug them into PAC, and go.

- **Board:** Pi Zero 2 W in a small case, with a powered USB hub (the Zero has one
  USB port). The modem's 2 A peaks need the hub's own power from the power bank,
  not the Zero.
- **Meshtastic admin node:** a RAK4631 or Heltec on the hub. PAC is the admin of
  the mesh: it sees the truck's node, your friends and the camp nodes, and can
  send the truck commands over the mesh (status, lights off, alarm on) with the
  mesh admin key. Start and unlock never go over the mesh.
- **Its own small network:** PAC's built-in Wi-Fi is a hotspot for your phone,
  so the DASH app reaches PAC like it reaches Atlas. It shares the 4G modem when
  you allow it, under the same per-link cap ([uplinks.md](uplinks.md)).
- **The truck while you're away:** PAC shows the truck's last state from the
  mesh (battery, alarm, tilt, position) and over 4G when both have signal.
- **Brain:** PAC has no model. Your phone answers as on a car ride
  ([D.A.S.H docs/app/offline-brain.md]).
- **Power:** a Zero 2 W with Wi-Fi is about 1 W; with the modem connected about
  2 to 3 W. A 20,000 mAh bank lasts roughly a day with 4G on, several days with
  4G off and mesh only.

What goes wrong:

- Swapping the modem means the truck loses 4G until you're back. The truck's
  alarms still go out over the mesh to PAC.
- A cheap power bank turns off when the draw is low. Use one with a
  "low current" or "always on" mode.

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
