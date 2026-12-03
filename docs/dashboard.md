# Atlas dashboard

A simple web page served by truckd for checking and debugging Atlas, at
`http://atlas.local` (port 80). Truck Share stays at `:3923`.

| Page | Shows | Owner can |
| --- | --- | --- |
| Weather | outside now (probe), tonight's low, pressure trend, humidity, the next 8 hours and 3 days; the last forecast is kept for when there's no signal. Public, like Status |
| Truck Share | copyparty running or not, space, each folder (who can do what, files, size, newest), what's waiting to go home, guest share on/off for 1, 3 or 12 hours with the two QR codes (join the Wi-Fi, open the share) |
| Status | uptime, which supply is running it, internet, sync, 4G data used, Pi temperature, disk space | unlock with the owner key |
| Links | every device Atlas talks to, how (truck Wi-Fi, ESP-NOW via the bridge, UART, USB, Bluetooth), its state and when it was last heard | |
| Mods | each installed mod, on or off, its last line and any warning | |
| Power | truck, house and reserve volts, watts and percent, last 24 h graph | |
| 4G data | the month's use against the cap, what used it, each day, signal, carrier, antenna | 4G on/off, cap and billing day, hotspot, guest internet, antenna, second lead ([lte-data.md](lte-data.md)) |
| Wi-Fi | the truck network's name, hidden or shown, devices connected, what the USB adapter joined | hide the name, show it for 10 minutes, change the password |
| Brain | who answers DASH, S.C.R.E.E.N and voice now (phone, home, cloud) and recent questions | |
| Logs and tools | truckd's log | sync now, restart truckd |

Later: Map (offline map with the truck and mesh friends) and Cams.

Everything but Status needs the owner key (the same pairing as the phone). The
page asks for it once and keeps it in the browser. Routes: `GET /api/dashboard`
and `POST /api/dashboard/act` ([api.md](api.md), "Dashboard").

Try it without a truck: `cd brain/truckd && go run ./cmd/atlas-dashboard-demo`,
open `http://127.0.0.1:8099`, owner key `demo-owner-key` (`-no-modem` for a
truck without 4G).

## The truck network

The Pi's built-in Wi-Fi is the truck network (hostapd), and everything joins it:
your phone, DASH, S.C.R.E.E.N, cams and guests. The 4G modem has no Wi-Fi of its
own; it's a USB card, and the Pi shares its internet when the hotspot is on.
The USB Wi-Fi adapter joins outside networks (home, your phone's hotspot, a
campground, Starlink) ([uplinks.md](uplinks.md)).

- **Hidden name, on by default.** Devices that know it (DASH, S.C.R.E.E.N, your
  phone) still join. To let a guest find it, tap **Show for 10 minutes**; the
  Wi-Fi QR also works hidden (it carries `H:true`).
- Hiding isn't security: phones set up for a hidden network call out its name
  to find it. The password (WPA2, 8 to 63 characters) is what keeps people out.
- A new password makes every device rejoin. DASH and S.C.R.E.E.N get it from
  the app when you re-pair; until then they fall back to ESP-NOW and Bluetooth.

## How to reach it

| Way | When | How |
| --- | --- | --- |
| Truck Wi-Fi | normal | join the truck network (owner) and open `http://atlas.local` |
| Ethernet jack on the box | Wi-Fi broken, or setting it up | a panel-mount RJ45 on the box wired to the Pi's own port. Plug in a laptop: the Pi gives it an address (`192.168.7.x`), then `http://192.168.7.1` and `ssh` work |
| Home network | parked at home | `http://atlas.local` over home Wi-Fi or WireGuard while the Pi is awake |
| Status LED and button | no screen at all | LED: green blinking = running, solid = syncing, amber = on reserve, red = fault. Hold the button 5 s for pairing, 15 s for a clean shutdown |

Optional: a small 0.96" OLED (SSD1306, I2C 0x3C, about $5) on the box showing
the IP address, supply and last error, for when nothing else works.

The ESP32's USB port is only for flashing it. Leave it reachable through a
grommet or a short USB extension so the bridge can be reflashed without opening
the box.

What goes wrong:

- `atlas.local` doesn't resolve on some Android phones; use `http://192.168.4.1`
  on the truck Wi-Fi.
- The dashboard is off while the Pi is off. A parked truck shows its last
  state in Home Assistant instead.

## Weather

`internal/weather` reads the outside probe and the BME280, and fetches a
3-day forecast from Open-Meteo (free, no key, about 6 KB) whenever there's a
link: every 3 hours, and right after the truck gets online. The position is
rounded to about 10 km before it leaves the truck. The forecast is saved on
the SSD, so with no signal the page shows the kept one and says how old it is.
It also sends DASH the `wx` frame (`c`, `rh`, `hpa`, `txt`, `hi`, `lo`): the
temperature from the outside probe, the words and today's high and low from
the forecast while it's under 2 days old.

To try the pages without a truck: `cd brain/truckd && go run ./cmd/atlas-dashboard-demo`
(owner key `demo-owner-key`).
