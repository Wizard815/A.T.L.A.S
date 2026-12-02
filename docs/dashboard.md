# Atlas dashboard

A simple web page served by truckd for checking and debugging Atlas, at
`http://atlas.local` (port 80). Truck Share stays at `:3923`.

| Page | Shows |
| --- | --- |
| Status | uptime, which supply is running it (`power` frame), sync state, LTE data used, CPU temperature, disk space |
| Modules | every module and when it was last heard: bridge, fob, cooler, lights, cams, WiCAN, Meshtastic |
| Power | truck, house and reserve volts, watts and percent, last 24 h graph |
| Map | the offline map with the truck and the mesh friends |
| Cams | the trail cams, when the camera hub is on |
| Logs | the last 500 lines of truckd's log, and the bridge's UART lines |
| Tools | Level here (tilt), restart truckd, ask for a sync now, shut down |

Everything but Status needs the owner login (the same pairing as the phone).

## How to reach it

| Way | When | How |
| --- | --- | --- |
| Truck Wi-Fi | normal | join `Truck-Share` (owner) and open `http://atlas.local` |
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
