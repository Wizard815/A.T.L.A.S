# Mods

Atlas mods are separate units that join the truck network (Wi-Fi + MQTT, or
ESP-NOW through the bridge) and speak the [module protocol](protocol.md). The
main box stays the same when you add one.

| Mod | What | Status |
| --- | --- | --- |
| Fob | wired to the bridge: remote start, lock, unlock, schedule ([remote-start.md](remote-start.md)) | firmware written, untested |
| Cooler | food temperatures and lid open | planned |
| Sentry cam | 24/7 driving camera, motion clips when parked | idea |
| Camp cam | IR night camera on a magnet, pan and tilt, alerts to DASH | idea |
| S.C.R.E.E.N | in-dash touchscreen, brother to DASH, voice later | idea |
| Offline maps | your state's maps and trails on the SSD | planned |
| Trail cams | front, under-body and rock cameras on DASH while crawling | planned |
| Lights | light bar, ditch, rock and amber lights from DASH, with road-speed lock | planned |
| House power | a big external battery or power station with solar runs Atlas at camp | planned |
| Mesh map | where each Meshtastic friend was last heard, on the offline map and DASH | planned |
| Water | camp water tanks: litres, days left, freeze warning | planned |
| Camp panel | a guest page with camp info, weather, water and music | planned |
| Music | the SSD's music (and Spotify Connect) to a Bluetooth speaker | planned |

OBD2 (WiCAN) and GPS (LTE modem) already cover trip and engine data.

## Cooler

An ESP32-C3 with DS18B20 probes, a reed switch on the lid, and a small battery
or the overland power.

- **1-Wire puts many sensors on one pin.** Every DS18B20 has its own 64-bit
  address, so 2, 3 or 10 probes share one GPIO and one 4.7 kΩ pull-up. Up to
  about 10 probes over a few metres of cable is easy.
- Suggested probes: meat (bottom), drinks or ice (top), and outside the cooler.
- I2C is the same idea for other sensors: many devices on the same 2 pins, each
  with its own address.
- Alerts: food probe above 4 °C for 30 min (food safety), lid open over 2 min,
  battery low. They go to DASH, the phone and HA.
- Waterproof probes on 1 m cables through the lid seal.

## Sentry cam (24/7 dashcam)

A unit of its own with its own battery and storage, so it never drains Atlas.

| Part | For |
| --- | --- |
| Raspberry Pi Zero 2 W | records and detects motion (about $15) |
| Camera Module 3 Wide (front), optional NoIR (cab or rear) | video |
| The spare 64 GB mSATA in a USB mSATA enclosure, or a high-endurance microSD | storage, loop recording |
| PIR sensor | wakes it when parked |
| ESP32-C3 + 12 V LiFePO4 (6 Ah) or a tap on the overland battery | power control, like the bridge |
| 5 V buck | power |

- **Driving:** records all the time in 1 min clips, oldest deleted first. A hard
  brake or bump (OBD2 or an accelerometer) locks the clip.
- **Parked:** the Zero is off. The PIR wakes it through the ESP32-C3, it records
  60 s, keeps the clip, and sends an alert with a snapshot when Atlas is on.
  Running the Zero all day parked costs about 25 to 30 Wh a day, so motion-only is
  what lets it last.
- It joins the truck Wi-Fi when the Pi is on and copies locked and motion clips
  to Truck Share `/private/cam`. Home sync sends them to Unraid with the rest.
- Software: `picamera2` with its built-in motion detection, written to the same
  envelope as other modules.

Easier route: a store-bought dashcam with parking mode and a hardwire kit. You
lose the Atlas alerts and sync, but it works on day one.

## Camp cam (IR, pan and tilt)

The same Pi Zero 2 W design with a NoIR camera, 850 nm IR LEDs, and a pan-tilt
bracket with two servos, in a small box with a magnetic base.

- One 5 m cable carries 12 V (or 5 V); video goes over the truck Wi-Fi, or put
  the camp mast 2.4 GHz antenna up for range.
- Pan and tilt cover all directions you need (two axes); control it from the DASH
  app or the DASH device.
- Detection: motion first; person and animal detection with a small TFLite model
  on the Zero (a few frames a second) later. Alerts go to DASH (buzz and light),
  the phone and the Meshtastic radio if you're away from the truck.
- Night: IR LEDs light about 5 to 10 m. Bigger IR floodlights reach further and
  run from the overland battery.

## S.C.R.E.E.N

An ESP32-S3 touchscreen in the dash (for example a 4.3 or 7 inch ESP32-S3 RGB
display, about $30 to $50), brother to DASH. Name ideas: "Sensors, Controls,
Routes, Engine, Entertainment, Navigation", or "Smart Cab Readout for Every
Expedition Need".

- Shows sensors, OBD2 and codes, fob buttons, cooler, camera alerts, LTE data,
  battery. It uses the same truckd API and owner token as the DASH device, and
  can reuse DASH's `dash_core` library (Atlas, fob and alert parsing, plain C++).
- **Voice:** the ESP32-S3 can be a voice satellite (mic + speaker, wake word on
  the chip). Speech goes over LTE or home Wi-Fi to the Omi and Argos setup at home,
  which has the real models.
- **Offline brain:** with no internet, the owner's phone answers instead
  (Gemma 4 E2B/E4B in Termux, started by the DASH app; truckd routes the
  question, [api.md](api.md#offline-brain)). The Pi 3B runs no model.
- A used Pi 4 (4 GB, about $35 to $45) could run whisper tiny, Piper text to
  speech and a small model (about 1 to 1.5 B, a few words a second) without the
  phone. It's a later add-on; the Pi 3B can't do it.

## Offline maps

The 64 GB SSD has room for your whole state.

- OpenStreetMap extracts by state (Geofabrik) are about 0.2 to 1 GB; a vector
  tile file for the state is a few GB, plus contour lines and trail layers.
- truckd serves them from the SSD over Truck Share; OsmAnd or Organic Maps on
  the phone can use them too.
- Updates download at home only (never over LTE).

## Trail cams (rock, under-body, front)

For seeing rocks and the trail around the tyres at crawling speed.

| Part | For | About |
| --- | --- | --- |
| Up to 4 waterproof USB cameras (UVC, IP67, 720p, with LEDs; "USB endoscope" style, 8 mm head) | front bumper, under the diff, each rocker | $15 to $25 each |
| A used Pi 3B or Pi 4 as the **camera hub**, in its own small box | takes all 4 on USB, makes snapshots and streams | $25 to $40 used |
| 2 to 5 m USB extension per camera, sealed at the joints | reach | $5 each |

- The hub runs `ustreamer` per camera. It joins the truck Wi-Fi and its 5 V is
  switched: it's off until you open the Cams page on DASH or the phone.
- truckd serves `GET /api/cam/<id>.jpg?w=320` (owner token): a baseline JPEG of
  at most 320 × 240 and under 40 KB, for DASH a few times a second. The phone
  gets the full MJPEG stream from the hub through truckd.
- truckd sends the `cams` frame (`{"t":"cams","c":[["front","Front"],["under","Under"]]}`)
  when cameras come and go.
- Mud is the enemy: mount the cameras behind skid plates and angle them
  down so water runs off. A washer-fluid squirt line on the front one helps.
- Why not on the main Pi: its 4 USB ports are full, and video would load it
  while it's also syncing and serving Truck Share.

## Lights

A light controller module: an ESP32 (one of the classic 30-pin boards) in a
sealed box near the battery, with fused outputs.

| Part | For |
| --- | --- |
| Classic ESP32 + screw-terminal shield | the module |
| 4 automotive relays (40 A) on a relay board, for the light bar and ditch lights | on/off |
| 4 logic-level MOSFETs (for example IRLZ44N) with PWM, for rock and amber lights | dimmable |
| Fuse block, one fuse per light | each run |
| The existing dash switches as inputs | lights still work if Atlas is off |

- DASH and the phone send `POST /api/lights {"ch":0,"on":1,"lvl":100}` with
  the owner token; truckd passes it to the module over ESP-NOW through the
  bridge and answers with the new `lights` frame.
- Rules in truckd (`internal/lights`): the light bar turns off and stays off
  above 25 mph (off-road lights aren't road-legal in most states); everything
  turns off 30 minutes after the ignition goes off so it can't flatten a
  battery. Both are settings.
- A physical switch on each relay's input still works with the ESP dead.
- Up to 8 channels per module.

## House power (external battery or power station)

Wizard's three supplies, in the order Atlas uses them:

| Supply | When | Role |
| --- | --- | --- |
| Truck battery | only with the engine running | runs Atlas and charges the reserve |
| **House**: a 12 V battery (with solar), or a power station like a Jackery or EcoFlow | plugged into the Anderson socket at camp | runs Atlas and keeps the reserve full; the main supply when parked |
| Reserve (LTO in the box) | when the other two are gone | only the final sync and a clean shutdown |

How it's wired (no software decides it, so it works with the Pi off):

- The truck feed goes through a relay switched by ignition, so a parked truck
  never feeds Atlas from the starter battery.
- Both feeds meet at the ideal-diode board, which takes whichever is higher.
  With the engine running the alternator (about 14 V) beats the house battery
  (about 13 V), so the truck takes over by itself.
- The charger stops drawing from the house below 12.2 V, so the house battery
  is never run flat; then the reserve takes over.
- A power station: use its 12 V car-socket or Anderson output (not the inverter,
  which wastes 10 to 20 %). Turn off its auto-sleep on the 12 V port.

What Atlas knows about the house supply:

- Always: volts and watts from the INA226 on the house input.
- A 12 V battery with solar: an optional **battery monitor module**: an
  ESP32-C3 with a 50 A shunt and INA226 at the battery, counting amp-hours for a
  real percentage, plus the solar controller's watts read over Bluetooth
  (Victron or Renogy) by the same ESP.
- A power station: its own app has the percentage. EcoFlow and newer Jackery
  units talk Bluetooth, which the bridge or monitor module can read later;
  until then Atlas shows volts and watts only.
- truckd (`internal/power`) sends the `power` frame every 10 s:
  `{"t":"power","src":"house","run":0,"tv":0,"hv":12.9,"hsoc":82,"hin":45,"hout":18,"hn":"Jackery","rv":13.2,"rsoc":96,"w":0}`
  with hours left (`hh`) when it's running down. `hv` is left out when nothing is
  plugged in. In the `lights` frame, `lvl` is `null` for on/off-only channels. Amber at 20 % house or 30 %
  reserve; red at 15 % reserve (save and shut down, unless emergency mode is on: see power.md).

## Mesh map (Meshtastic friends)

Atlas's RAK4631 hears every Meshtastic node in range, and nodes with GPS send
their position.

- truckd reads the radio over its USB serial API and keeps, for each node: name,
  last position and when it was taken, when it was last heard, signal, battery
  and hops (`internal/mesh`). It survives reboots on the SSD.
- Each new position goes to DASH as a `node` frame
  (`{"t":"node","id":"!a1b2c3d4","n":"Dad","lat":43.1,"lon":-85.6,"at":...,"snr":6.5,"bat":80,"hops":1}`),
  and all of them on request.
- The dashboard and the phone show them on the offline map: a dot per friend,
  "Dad, 12 min ago, 3.4 km NE". Positions older than 2 hours fade.
- Nodes without GPS show in a list with "last heard", not on the map.
- Meshtastic positions are only as good as the sender's settings (precision
  can be set to blur a position on purpose).

## Map tiles for DASH

DASH draws its map from tiles on its SD card (`/maps/<z>/<x>/<y>.jpg`, 256 px,
baseline JPEG). Bulk downloading tiles from openstreetmap.org isn't allowed, so
Atlas makes its own from the OpenStreetMap data it already keeps:

1. At home, a tile renderer on Unraid (for example `tileserver-gl` with the
   state's OpenMapTiles file, made by `tilemaker` from the Geofabrik extract)
   renders raster tiles for an area: a trip's box, or the home state at zoom 6
   to 12 plus trails at 13 to 15 around saved places.
2. A script converts them to baseline JPEG (quality about 70, about 10 to 20 KB
   each) and packs them as `maps-<name>.tar`.
3. Atlas keeps the packs on the SSD; DASH copies one to its SD over the truck
   Wi-Fi (`GET /api/maps/<name>.tar`).

The Pi 3B+ is too slow to render tiles itself, so it only stores and serves them.

## Water

Kit (also in D.A.S.H `docs/mods/atlas-more.md`): an ESP32-C3 with either

- an HX711 load-cell scale under a 5 gal (18.9 L) water jug or bucket: 1 L of
  water is 1 kg, so it's accurate to a few hundred ml; or
- XKC-Y25 non-contact level strips on the side of a fixed tank (steps, not
  exact);

plus a DS18B20 on the tank for freezing. It sends readings over ESP-NOW to the
bridge (or MQTT on the truck Wi-Fi).

truckd (`internal/water`):

- litres from the scale (minus the empty container) or the strips;
- **Empty now** (tare) and each tank's name and capacity are set on the
  dashboard or with `POST /api/water/tare {"tank":0}` and
  `PUT /api/water/tanks [{"name":"Camp","cap_l":18.9,"kind":"scale"}]`;
- days left from the last day's use (refills don't count), once it has 6 hours
  of readings;
- `water` frame every minute and on change:
  `{"t":"water","n":["Camp","Grey"],"l":[13.6,4],"cap":[18.9,20],"c":[3.1,null],"dl":[2.4,null],"w":0}`;
  `w` 3 at 1 °C or less (freezing), 2 at 20 % or less. Up to 4 tanks.

## Camp panel

A guest page at `http://atlas.local/camp` on the truck Wi-Fi: no login, no truck
controls.

- Shows: camp name and notes, sunrise and sunset, weather (outside temperature,
  pressure trend), water, and what's playing.
- Guests can play, pause and skip music if the owner allows it (on by default
  at camp, off while driving).
- Later: the same page on an ESP32-S3 screen at the tailgate.

## Music

- `mpd` plays the music folder on the SSD (Truck Share `/music`, which syncs
  from Unraid at home) to a Bluetooth speaker through a USB Bluetooth dongle on
  the X852's hub (the Pi's own Bluetooth is turned off for the UART).
- Optional `librespot` makes Atlas a Spotify Connect speaker (needs Premium and
  internet; over a metered link it's off unless you allow it, about 50 to 100 MB
  an hour).
- `GET /api/music` (now playing, volume, speaker) and `POST /api/music`
  `{"cmd":"play|pause|next|prev|vol","v":60}`. DASH, S.C.R.E.E.N, the phone and
  the camp page use these. Owner only, except the camp page's play, pause and
  skip when guests are allowed.
- Pair the speaker once from the dashboard. Atlas reconnects to it when it's on.

## Units

Frames and the API use metric (litres, °C, km, metres) so every display does
its own maths. Settings have `units: imperial`; then truckd also adds ready-made
display text where it writes words (alerts, camera detections like "rock 30 cm
from the front tyre" become "rock 12 in from the front tyre", the camp page and
the dashboard).

## Battery maths tool

"How much will 2 h at 105 W take from the Jackery?" is answered by truckd, not
guessed by a model: `GET /api/energy?w=105&h=2&wh=1002&ac=0&pct=100` →
`{"wh":210,"percent":21,"left_pct":79,"hours_full":9.5,"note":"12 V or USB output"}`
(`internal/power.Energy`). With `ac=1` it adds the inverter loss (85 %
efficient: 24.7 %). Any assistant (FAITH, S.C.R.E.E.N voice) should call this as
a tool.

## Radio (AM, FM, weather)

Receive only; transmitting on these bands isn't allowed.

| Part | Does |
| --- | --- |
| RTL-SDR Blog V4 (USB, on the X852's spare port) | AM, FM, NOAA weather radio (162 MHz), and later aircraft (ADS-B) and APRS positions |
| or a Si4735 board (I2C) | AM, FM and shortwave at much lower power, no SDR |

- **Weather alerts with no cell service:** truckd listens to the nearest NOAA
  station's alert tone (SAME codes) and posts storm warnings to DASH, the
  dashboard and Mattermost `~truck`.
- **Listening:** audio streams to the phone (DASH app) or the truck stereo
  (AUX or Bluetooth).
- **Antenna:** FM and weather radio can share the truck's own radio antenna
  through a receive splitter; AM wants the truck antenna directly. Its socket
  is on the radio panel ([antennas.md](antennas.md)).

- **CB and GMRS scanner:** the same SDR hears CB (27 MHz) and GMRS (462 MHz).
  Atlas can watch channel 19, channel 9 (emergency) or the group's GMRS channel
  and show activity on DASH. Talking stays on the CB or GMRS radio itself;
  Atlas never transmits on its own.

Meshtastic vs CB/GMRS: Meshtastic carries encrypted text, positions and alerts
far through other nodes (no photos, video or practical voice); CB and GMRS are
instant voice. Use a private Meshtastic channel with a random key; the default
`LongFast` key is public.

What goes wrong: the SDR draws about 1.5 W and warms up; it's on only while
driving or at camp, not in limited mode.
