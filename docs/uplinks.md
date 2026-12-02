# Getting online (uplinks)

Networking is a core part of Atlas, not a mod. Every way of getting online
plugs into the main unit, and truckd picks the best one that works, switches
when it fails, and decides what may go over it.

## Every way online

| Way | Plugs in as | Metered by default | Notes |
| --- | --- | --- | --- |
| Home Wi-Fi | USB Wi-Fi adapter (`wlan1`) | no | proved by WireGuard to home; everything syncs |
| Wired Ethernet | the Pi's Ethernet port (`eth0`) | no | a cable at home, or a standard Starlink with its Ethernet adapter |
| Other Wi-Fi (campground, friend, a Starlink Mini's Wi-Fi) | `wlan1` | no (Starlink: yes, see below) | known networks list in the app; captive portals are detected and shown on the dashboard to log in |
| Starlink | its Wi-Fi on `wlan1`, or its Ethernet on `eth0` | yes, unless you mark the plan unlimited | detected by its dish answering at `192.168.100.1`; truckd reads its outage and obstruction stats |
| LTE | the EC25-AF in a USB adapter, or in an mPCIe HAT; any USB modem that shows up as `wwan0` or `usb0` | yes | its own budget ([lte-data.md](lte-data.md)) |
| Phone | USB tether (`usb0`) or Bluetooth tether (`bnep0`) | yes | plug in or pair once |
| Travel router (GL.iNet and the like) | its Wi-Fi on `wlan1`, or its LAN port on `eth0` | yes if it has a SIM, no if it repeats campground Wi-Fi | mark it in the app; the router does its own login pages |
| USB-C 4G router or stick | `usb0` (RNDIS/ECM) or `eth1` (HiLink) | yes | the same as a phone over USB |
| Meshtastic | the RAK4631 | n/a | alerts and heartbeats only, never a route |

A HAT, a USB modem and a phone all look the same to truckd: a network
interface. So any of them can be added or swapped without changing anything
else.

One radio is always the truck's own network (Truck-Share, DASH, modules) and
never joins other networks: the built-in Wi-Fi (`wlan0`), or a USB adapter with
a real antenna when you want more range (see "Wi-Fi radios" below).

## Each metered link has its own cap

Plans differ, so every metered link gets its own monthly budget on the
dashboard: the LTE line (10 GB on Wizard's), a phone plan, a travel router's
SIM, a Starlink data plan. truckd counts bytes per interface. When one link's
cap is used up it carries alerts only, and light data moves to the next link
that still has budget (`Uplink.CapGB`, `UsedGB`, `Capped()`). The LTE line's
steps at 70, 80 and 95 % are in [lte-data.md](lte-data.md).

## Wi-Fi radios

- **Hosting and joining at once:** the Pi's built-in chip can technically do
  both, but only on one channel and not reliably, so Atlas uses two radios.
- **The built-in radio** (2.4 and 5 GHz) has a tiny antenna on the board and no
  socket for an external one. It's fine in the cab, weak from inside a metal
  box, and poor for guests at camp.
- **Better:** a USB adapter with a screw-on antenna, for example the ALFA
  AWUS036ACM (MT7612U, in-kernel driver, can host a hotspot). Use one to host the
  truck network with an antenna on the back window or the camp mast, and one to
  join outside networks. The built-in radio is then the backup and setup network
  (`Atlas-Setup`, only when the adapter is missing).
- The Pi has four USB ports and they're taken (SSD, Wi-Fi, LTE, Meshtastic);
  the second adapter goes on the X852's own hub ports. No HAT or pins needed.
- **Firewall:** nftables. Guests reach only Truck Share; the truck network
  reaches truckd and Mosquitto; nothing from outside reaches the Pi except
  WireGuard.
- **The modem:** the EC25 is LTE Cat 4 (up to 150 Mbit/s down, 50 up). With the
  2x2 roof antenna expect about 10 to 50 Mbit/s where a phone gets LTE; at the
  very edge of coverage a phone does a little better.

## Which one it uses

Best first, by default:

1. Home Wi-Fi
2. Wired Ethernet
3. Other known Wi-Fi
4. Starlink
5. LTE
6. Phone
7. Meshtastic (alerts only)

Change the order per link in the app (for example Starlink above campground
Wi-Fi). truckd (`brain/truckd/internal/uplink`):

- Probes every link every 10 s: Overseer `/health` through WireGuard when home
  is reachable, otherwise a small check URL.
- **Fails over at once:** 3 failed probes in a row (30 s) and it moves to the
  next healthy link.
- **Moves up carefully:** a better link must stay healthy for 20 s first, so a
  flaky campground Wi-Fi doesn't flip the route every minute.
- Sets NetworkManager route metrics (picked link 50, others in order above it),
  so the kernel already has the next one ready.

## What goes over which

| Data | Unmetered (home, wired, Wi-Fi, unlimited Starlink) | Metered (LTE, phone, capped Starlink) | Meshtastic |
| --- | --- | --- | --- |
| Alerts, heartbeat | yes | yes | yes |
| Frames, logs, GPX, weather, thumbnails | yes | yes, within the budget | no |
| Photos, video, Truck Share sync | yes | no, waits | no |
| OS updates, map packs | yes | no, waits | no |

If the picked link is metered but an unmetered one is also healthy (for example
LTE picked while a slow campground Wi-Fi is up), big files use the unmetered one.

## Sharing it

Whatever uplink is in use, the truck Wi-Fi can share it (hotspot,
`POST /api/hotspot`). Guests on Truck-Share only get internet if you allow it,
and never over a metered link unless you allow that too.

## Ethernet does two jobs

The Pi's one Ethernet port is both the debug jack and a wired uplink:

- If something on the cable hands out addresses (a home router, a Starlink
  adapter), it's an uplink.
- If not (a laptop plugged in), the Pi hands the laptop `192.168.7.x` and serves
  the dashboard and SSH at `192.168.7.1` ([dashboard.md](dashboard.md)).

## Starlink in the truck

- A Starlink Mini draws about 25 to 40 W, more than all of Atlas. Run it from the
  house battery or power station, never from the reserve. truckd can switch its
  12 V feed with a relay on the lights module so it's only on at camp.
- Give it a clear view of the sky; truckd shows "obstructed" on the dashboard
  when the dish reports it.

## Where to see it

- `GET /api/status` → `"uplink": {"name": "wlan1", "kind": "wifi", "metered": false, "latency_ms": 42}`
  and every link's state.
- Home Assistant: `sensor.atlas_uplink`.
- DASH: the `sync` frame's link field.

What goes wrong:

- Captive portals (hotel or campground login pages) look connected but fail the
  probe. Atlas keeps using the next link and shows "log in needed" on the
  dashboard with the page link.
- Some phone plans block tethering; then `usb0` comes up but the probe fails.
- A USB modem in "HiLink" mode (many Huawei sticks) shows up as `eth1` with
  its own 192.168.8.1 router. truckd treats it as LTE by its USB ID; mark it
  metered if it isn't detected.
