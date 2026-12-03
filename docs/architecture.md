# Architecture

Everything in the truck talks only to the Pi, so a module never needs to know
whether home is reachable. The Pi picks the best link it has and sends as much
as that link can carry.

## The brain

| Part | Does | Connects to the Pi |
| --- | --- | --- |
| Atlas carrier board | the bridge ESP32-C3 (clock, fob, ignition sense, turns the Pi's 5 V buck on and off) | GPIO header ([system-map.md](system-map.md)) |
| Built-in Wi-Fi | truck network and `Truck-Share`, channel 6, up only while driving or in Share mode | built in |
| USB Wi-Fi adapter + antenna | finds home or the phone hotspot | USB |
| USB SSD 1 to 2 TB | NAS, log, boot disk | USB |
| LTE modem (Quectel EC25-AF mPCIe card in a mini PCIe to USB adapter; no HAT needed) | its own data link for sync and a truck hotspot; its built-in GNSS replaces the USB GPS | USB + 5 V straight from the buck |
| Weather: BME280 inside the box + DS18B20 probe outside | pressure and humidity; outside temperature on a long cable | I2C (GPIO 2/3) + 1-Wire (GPIO 17) |
| Battery monitor | INA226: voltage and current of the LiFePO4 | I2C |
| Tilt (attitude ball) | ISM330DHCX 6-axis IMU: pitch, roll, slip ball ([tilt.md](tilt.md)) | I2C (0x6A) |
| Ignition sense | PC817 from ACC | the bridge, and the 5 V buck enable |
| ESP32-C3 home scanner / DASH bridge | scans while the Pi is off; ESP-NOW bridge while it's on | UART (`dtoverlay=miniuart-bt`, `/dev/ttyAMA0`) + awake pin + buck enable |
| Meshtastic RAK4631 | mesh messages, always on at about 10 mA | USB serial |
| WiCAN | OBD2 | truck Wi-Fi, MQTT |
| Fob (wired to the bridge) | remote start, lock, unlock, schedule | bridge pins through optocouplers |

## Where everything plugs in

The Pi 3B has four USB ports. The X852 takes one and gives back two through its own USB hub, so there are spare ports:

| Port or pins | What |
| --- | --- |
| USB 1 | drive board under the Pi: X850 V3.0 (1 mSATA) or X852 V1.1 (2 mSATA). Slot 1: 64 GB mSATA, the NAS and boot disk truckd deletes synced trip files oldest first when space drops below 20 % |
| USB 2 | Wi-Fi adapter with antenna (finds home) |
| USB 3 | LTE modem HAT (GNSS too, read by gpsd from its NMEA port) |
| USB 4 | Meshtastic radio |
| GPIO | the carrier board: every pin is listed in [system-map.md](system-map.md#pi-3b-header) |
| Wireless | WiCAN (OBD2) and DASH join the truck Wi-Fi; overland modules later do the same |

Services on the Pi: `truckd` (Go), Mosquitto, gpsd, ModemManager + NetworkManager (LTE), copyparty (Truck Share), ffmpeg for video conversion.

## Powering the drive board

Two options; Wizard will buy one (2026-12-03). No micro-USB anywhere: the
switched 5 V buck feeds the Pi's GPIO 5 V pins, and the drive board gets its
power from the Pi ([power.md](power.md#final-wiring-with-the-agm-battery-2026-12-03)).

- **X850 V3.0 (1 mSATA):** under the Pi on USB, powered over that USB. Its
  micro-USB stays empty.
- **X852 V1.1 (2 mSATA):** under the Pi on USB, with its 2-pin cable to the
  Pi's GPIO 5 V (power flows Pi to X852). Its DC jack stays empty. Slot 2 is
  for camera clips or a spare.

## LTE modem and truck hotspot

A Quectel EC25-AF (the US variant) in an mPCIe-to-USB HAT gives Atlas its own
data link and lets the truck Wi-Fi share it.

- truckd picks links in order: home Wi-Fi, wired, other Wi-Fi, Starlink, LTE,
  phone, Meshtastic ([uplinks.md](uplinks.md)). LTE use is
  counted against a monthly cap, and only small data goes over it: see
  [lte-data.md](lte-data.md).
- Hotspot: while the Pi is on, the owner can turn on internet for the truck
  Wi-Fi from the app (`POST /api/hotspot`). Guests on `Truck-Share` get files
  only unless the owner allows internet for them too.
- The modem is off while the Pi is off (switched with the Pi's 5 V), so it costs
  nothing parked.
- Use a data SIM that allows hotspot or modem use (many phone plans forbid it).

What goes wrong:

- The modem pulls about 2 A in short peaks. Feed the HAT from the 5 V buck
  (3 A or more), not through the Pi, or the Pi browns out and reboots.
- The pictured HAT has one SMA socket. Use a board with two (main + diversity)
  and a 2-in-1 LTE roof antenna, or signal at the edge is much worse.
- Check the LTE board, the carrier and the X852 fit together. The simplest layout is
  the modem HAT beside the Pi on a USB cable, not stacked.
- No signal means no LTE. In the woods, Meshtastic and satellite still carry the
  heartbeat.

## Links home

| Link | Sends |
| --- | --- |
| Home Wi-Fi + WireGuard | everything, including files |
| LTE modem, data SIM (metered, monthly cap in config) | events, state, trip summary, small photos; big files wait for home |
| Phone hotspot or Bluetooth tether (metered) | same, if the modem has no signal or no SIM |
| Meshtastic, APRS, Iridium | heartbeat and alarms |
