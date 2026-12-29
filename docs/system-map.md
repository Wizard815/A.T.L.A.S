# System map: the main unit, every pin, every module

## Main unit vs modules

**The main unit** is one box under the rear seat. Everything in it is wired
together, and it works on its own:

| In the box | Does |
| --- | --- |
| **Big_Mama**: Raspberry Pi 3B+ | truckd, Truck Share (NAS), sync, LTE, the brains |
| **Atlas carrier board** (a proto HAT on the Pi's header) | **Lil_Guy**, the always-on bridge ESP (Seeed XIAO ESP32C6, chosen 2026-12-03): fob, timer, clock, power switching; sensor connectors |
| **The_Juice**: reserve battery + charger | keeps Lil_Guy always on, and Big_Mama running when the truck is off |
| SSD (USB) | NAS, boot disk, logs, offline maps |
| LTE modem (USB) | data and GPS |
| USB Wi-Fi adapter | finds home |
| Meshtastic radio (USB) | messages with no signal |
| Fuse block, Anderson socket | truck and overland power in |

**Modules** are separate boxes somewhere else in the truck. Each has its own
small chip (ESP32 or Pi Zero) and talks to the main unit wirelessly, because
running wires to the bed or the dash is the hard part.

A mod connects one of three ways:

1. **Wired to Big_Mama** (header pins or USB): tilt chip, temperature probe,
   Meshtastic, the 4G modem.
2. **Wi-Fi to Big_Mama** (MQTT): bigger things, such as cams, WiCAN and
   S.C.R.E.E.N.
3. **ESP-NOW to Lil_Guy** (radio, no pins): small battery mods (lights, cooler)
   and DASH. Each sends packets of up to 250 bytes to Lil_Guy's radio address
   with the shared key, and Lil_Guy passes them to Big_Mama over UART. These
   keep working in limited mode while Big_Mama sleeps.

Lil_Guy board: the Seeed XIAO ESP32C6. It has Wi-Fi 6 and ESP-NOW on 2.4 GHz,
Bluetooth 5, Zigbee and Thread, a low-power core for the timer and ignition
watch, and a board antenna plus a U.FL socket ([antennas.md](antennas.md)). It
has 11 pins (D0 to D10); Lil_Guy needs 10. The pin table below is still the
ESP32-C3 one and moves to the XIAO's pins when the firmware is ported. An
ESP32-C3 SuperMini also works (weaker antenna, no Zigbee).

## What needs its own ESP, and what doesn't

| Thing | Own ESP? | How it connects |
| --- | --- | --- |
| NAS / Truck Share | no | SSD on the Pi's USB |
| GPS | no | the LTE modem |
| Tilt (attitude ball) | no | IMU on the Pi's I2C |
| Weather in the cab, outside temperature | no | BME280 on I2C; DS18B20 probe on 1-Wire, cable out through a grommet |
| Battery monitor | no | 2 × INA226 on I2C |
| Remote start, lock, unlock (fob) | no, it shares the bridge ESP | PC817s on the carrier board; the fob sits in the box |
| OBD2 | no, if wired | MCP2515 CAN board on the Pi's SPI, a 2 m cable to the OBD2 port (see below). The WiCAN is its own ESP if you'd rather not run a cable |
| Meshtastic | its own chip, but not an ESP | RAK4631 on USB |
| DASH | yes, it is one | Freenove ESP32 Display 4.0" (ESP32-WROOM-32E, 320×480 touch), ESP-NOW through the bridge and the truckd API |
| S.C.R.E.E.N | yes | ESP32-S3 touchscreen in the dash, truck Wi-Fi |
| Cooler | yes | an ESP32-C3 in the bed or back seat, ESP-NOW |
| Cameras | Pi Zero 2 W each | truck Wi-Fi |

So the only always-on chip is the **bridge ESP32-C3 on the carrier board**.

### OBD2: wired is lower power

The OBD2 port is under the dash, about 2 m from the seat. A thin twisted pair
(CAN high, CAN low) plus ground under the carpet to an MCP2515 + SN65HVD230 CAN
board (3.3 V, about $8) on the Pi's SPI pins:

- no extra box and no Wi-Fi, and it draws nothing when the Pi is off;
- it only reads while the Pi is on, which is whenever you're driving;
- listen-only by default, so it can't disturb the truck's network.

The WiCAN is still the no-wiring option.

## Pi 3B+ header

| Pin | GPIO | Goes to |
| --- | --- | --- |
| 1 | 3V3 | I2C sensors' power |
| 2, 4 | 5 V | in from the switched 5 V buck |
| 3, 5 | 2, 3 (I2C) | INA226 reserve (0x40), INA226 overland (0x41), [solar](power.md#solar-on-the_juice) INA226 (0x45), tilt IMU ISM330DHCX (0x6A), BME280 (0x76); one Qwiic chain |
| 6 | GND | bridge ESP ground |
| 8, 10 | 14, 15 (UART) | bridge ESP RX, TX (`/dev/ttyAMA0`) |
| 11 | 17 | 1-Wire: outside DS18B20 probe(s), 4.7 kΩ to 3V3 |
| 16 | 23 | "awake" to the bridge: high while running, low after shutdown (`gpio-poweroff`) |
| 19, 21, 23, 24 | 10, 9, 11, 8 (SPI) | MCP2515 CAN board for OBD2 |
| 22 | 25 | MCP2515 interrupt |
| 29 | 5 | pairing button on the box |
| 31 | 6 | status LED |
| the rest | | free |

## USB (four ports)

| Port | What |
| --- | --- |
| 1 | SSD (mSATA in a USB enclosure, or the X852) |
| 2 | Wi-Fi adapter with antenna (finds home; the built-in Wi-Fi runs the truck network) |
| 3 | LTE modem (EC25-AF in an mPCIe to USB adapter) |
| 4 | Meshtastic RAK4631 |

Ethernet is free for the camp cam on a cable later.

## Bridge ESP32-C3 pins (on the carrier)

| C3 pin | What |
| --- | --- |
| 20, 21 | UART to the Pi |
| 5, 6, 7 | fob lock, unlock, start (PC817s) |
| 10 | ignition (ACC) sense (PC817) |
| 0, 1 | DS3231 clock (I2C) |
| 3 | "awake" from Pi GPIO23 (`BRIDGE_AWAKE_PIN`) |
| 4 | 5 V buck enable (`BRIDGE_WAKE_PIN`, held high while the Pi should be on) |

These match `bridge_config.example.h` in D.A.S.H. "Please shut down" (ignition
off, low battery) is a UART frame, so it needs no pin. Pins 8 (LED) and 9 (BOOT)
are left alone.

## Limited mode (Pi off)

When the Pi is off (parked, or you took Atlas-PAC and left the truck), the
bridge ESP keeps going on about 0.1 W:

| Who | Does |
| --- | --- |
| Lil_Guy (bridge ESP) | keeps the clock; watches ignition and volts; remote start, lock and unlock, and the start schedule; scans for home; wakes Big_Mama on an alarm, a low battery or a schedule; links DASH by ESP-NOW; logs events to its own flash |
| DASH | shows its own readings; fob buttons through the bridge; asks the phone's brain over Bluetooth (Brain mod) |
| Meshtastic | the RAK4631 sends the truck's heartbeat and alarms if it's powered in limited mode (about 0.1 W) |

- **The drives stay off.** The X852 is fed from the switched 5 V, and the ESP
  can't read SATA or a Linux filesystem anyway; keeping it on would cost 1 to
  2 W. Lil_Guy logs to its own 4 MB flash (LittleFS, about 1 MB for the log, a
  few KB of events a day; the C3 has no pins left for a microSD card), and
  truckd moves the log to the drives when Big_Mama wakes.
- Turn it on from the dashboard (Logs and tools) or the DASH app before you
  leave; the Pi shuts down cleanly and the bridge takes over.

## Power: lowest draw

The ESP is the power switch, so nothing else sits idle:

```
truck ACC ─┐
           ├─ ideal diode ─ charger (13.5 V for LTO) ─ reserve pack ─ main fuse ─┬─ 3.3 V micro buck (always on, ~20 µA idle) ─ bridge C3, DS3231, fob
overland ──┘                                                                     └─ 5 V 4 A buck, EN pin ─ Pi, SSD, LTE, Wi-Fi, Meshtastic
                                                         EN = bridge pin 4 OR ignition (so the key always powers the Pi)
```

- Ignition on: the 5 V buck turns on through the ignition line even if the ESP
  is stuck, so a firmware bug can never keep the Pi dark while driving.
- Ignition off: the bridge asks the Pi to finish (a UART frame). The Pi syncs if home,
  shuts down, drops GPIO23, and the bridge turns the 5 V buck off. Draw then is
  only the bridge.
- Parked: the bridge keeps time, runs the fob schedule, scans for home hourly
  while something is unsent, and wakes the Pi for a sync or a 6-hourly LTE
  light sync by turning the 5 V buck back on.
- This replaces the Witty Pi (decided 2026-11-30): one less board and its standby
  draw.

### 7 days parked, no charging

| Load | 7 days |
| --- | --- |
| Bridge C3 with Bluetooth listening (about 5 mA at 3.3 V, with buck losses) | 3.5 Wh |
| DS3231, fob, buck idle | 0.2 Wh |
| Hourly home scans while unsent | 0.1 Wh |
| One final sync, Pi on 30 min | 1.5 Wh |
| LTE light sync every 6 h (optional) | 3.6 Wh |
| **Total** | **about 9 Wh** (about 5 Wh without LTE check-ins) |

Bluetooth listening is the biggest piece. With it off (fob schedule and home
scans only) the bridge sleeps at well under 1 mA and lasts months.

### A battery for a cab that freezes and bakes

Under the seat in a Michigan winter can sit at -25 °C; in summer a closed cab
passes 60 °C (under the seat stays cooler than the dash).

| Chemistry | Charge | Use | Fit |
| --- | --- | --- | --- |
| **LTO, 5 cells in series (recommended)** | -30 to 55 °C | -40 to 65 °C | 11.5 V nominal, 13.5 V full: matches a 12 V truck. 20,000 cycles. 5 × 2.3 V 10 Ah cells (about 115 Wh) + a 5S LTO BMS, about $70 |
| LiFePO4 with self-heating and low-temp cut-off | 0 to 45 °C (heater warms it first) | -20 to 60 °C | off the shelf, more energy per size; the heater uses energy in the cold |
| Li-ion (18650 packs, power banks) | 0 to 45 °C | -20 to 60 °C | no: swells and ages fast in a hot cab |

LTO holds much less per kilo, but Atlas only needs about 10 Wh a week, so a
115 Wh pack lasts weeks, even with half lost to cold. Charge it at 13.5 V
(a CC/CV buck-boost set to 13.5 V, 2 A, from the ideal-diode output): the
truck's 14.4 V would overcharge it.

## Under the seat

The 2017 Colorado crew cab's rear seat cushion flips up. Measure the space
before buying the box; a target that should fit:

| Part | Size (about) |
| --- | --- |
| Aluminium box (also a heat sink) | 30 × 20 × 8 cm |
| LTO pack, 5 × 33140 cells side by side | 17 × 14 × 3.5 cm |
| Pi 3B+ + carrier HAT | 9 × 6 × 3 cm |
| SSD enclosure, LTE adapter, bucks, charger, fuse block | the rest |

- Cable glands for: 12 V in (fused at the truck battery), Anderson overland
  socket, ACC wire, OBD2 cable, antenna leads (LTE ×2, GPS, Wi-Fi, 915 MHz),
  outside temperature probe.
- Antennas go on the roof and window, never inside the metal box.
- Bolt the box down (tilt sensor) and keep 1 cm of air around the Pi.

## Modules

| Module | What | Chip | Status |
| --- | --- | --- | --- |
| DASH | the dash display and controls | Freenove ESP32 Display 4.0" | building |
| [S.C.R.E.E.N](https://github.com/Wizard815/S.C.R.E.E.N) | bigger in-dash screen, Ask FAITH, voice | ESP32-S3 touchscreen | own repo, design |
| OBD2 (WiCAN) | only if not wired | ESP32-C3 (in the WiCAN) | optional |
| Cooler | food temperatures, lid | ESP32-C3 | planned |
| Sentry cam | 24/7 driving, motion parked | Pi Zero 2 W | idea |
| Camp cam | IR pan/tilt on a magnet | Pi Zero 2 W | idea |

New ideas:

| Module | What | Chip |
| --- | --- | --- |
| Cab air / CO alarm | CO and air quality in the cab; stops a remote start or heater if CO rises | ESP32-C3 + a CO sensor (for example a Winsen ZE07-CO) |
| Diesel heater control | run a cheap 12 V diesel heater on a timer, from DASH, with the CO alarm as a safety | ESP32 (classic) |
| Camp lights | rock lights, awning and bed lights on relays, from DASH or on a timer | ESP32 (classic) + relay board |
| Solar and overland battery | read a Victron or Renogy controller over Bluetooth | no module: the Pi or the bridge reads it |
| Tyre pressures | the Colorado's own TPMS sensors | no module: OBD2 (GM mode 22) |
| Water tank | fresh water level for camping | ESP32-C3 + a pressure or float sensor |
| Bed and toolbox | open/closed sensors and a bed light, part of theft | ESP32-C3 + reed switches |
| Trailer | trailer battery, lights check, its own TPMS | ESP32 (classic) in the trailer |

Your spare classic ESP32s suit the heater, lights and trailer modules (more
pins, relays); spare C3s suit the battery-powered sensor modules.
