# Start here: the first build

What Wizard owns today: a **Raspberry Pi 3B+**, **3 ESP32-C3 SuperMini** boards and
**3 ESP32 30-pin dev boards** (ESP32-WROOM-32, CH340, with screw-terminal shields). This is
how to get Atlas doing something useful with that, then what to buy, in order.

## Pi 3B+ notes

The design was written for a 3B; the 3B+ is a drop-in and slightly better:

- USB boot works out of the box (no `program_usb_boot_mode` step).
- Its built-in Wi-Fi also does 5 GHz, so Truck Share can run faster on 5 GHz
  later. DASH and the ESP-NOW modules stay on 2.4 GHz channel 6.
- It draws about 0.5 W more, still inside the power budget.

## Which board does what

| Board | Job | Notes |
| --- | --- | --- |
| ESP32-C3 SuperMini #1 | bridge on the Pi's UART, with the fob wired to it (D.A.S.H `bridge/`, C3 build) | lowest parked draw; wiring in [brain/os](../brain/os/README.md) and [modules/fob](../modules/fob/README.md). No antenna socket; swap for a C3 with one later for Bluetooth range |
| ESP32-C3 SuperMini #2 | cooler (DS18B20 probes on one pin) | |
| ESP32-C3 SuperMini #3 | spare, or the weather or camera power controller later | |
| ESP32 30-pin #1 | DASH device | DASH's pin plan is for this classic ESP32 |
| ESP32 30-pin #2 | DIY OBD2 reader, if you want to skip the WiCAN for now | the classic ESP32 has a CAN controller: add an SN65HVD230 board (about $5) and an OBD2 pigtail; pinout in `modules/obd2` |
| ESP32 30-pin #3 | spare for testing, or the camera power controller later | |

The screw-terminal shields are good for the truck: wires won't shake loose like
jumper leads.

## Step 0: with only the Pi and the ESP

| Part | Job now |
| --- | --- |
| Pi 3B+ | truckd, Mosquitto, copyparty; built-in Wi-Fi joins your phone hotspot or home Wi-Fi as a client |
| ESP32 | the bridge firmware from D.A.S.H (`bridge/`), on the Pi's UART. Builds for an ESP32-C3 SuperMini or a classic 30-pin ESP32 (`esp32dev`, Wizard's "ESP-32S" CH340 board). An ESP8266 can't do Bluetooth |
| microSD | boot disk for now |

- Power it from a good 12 V to 5 V 3 A car adapter. It's on with the truck.
- Without the reserve battery and switched buck, losing power at ignition-off can corrupt the SD card.
  Turn on the read-only root (`raspi-config` overlay file system) and keep data on
  a separate partition, until the reserve battery and switched buck arrive.
- What works: Truck Share from the Pi, syncing when it sees home Wi-Fi as you pull
  in, DASH over the bridge. No OBD2, LTE or parked wake-ups yet.

**Do it:** [brain/os/README.md](../brain/os/README.md) walks through flashing the
Pi, the setup script, flashing and wiring the ESP32, and a link test.

## Buy list, in order

| # | Buy | Why first | About |
| --- | --- | --- | --- |
| 1 | MeatPi WiCAN, or an SN65HVD230 + OBD2 pigtail for a spare ESP32 | OBD2 data in DASH and HA right away | $42 (DIY: about $15) |
| 2 | LTO pack (5 × 2.3 V 10 Ah cells + 5S LTO BMS) + 13.5 V CC/CV charger module + ideal-diode board + 5 V 4 A buck with an EN pin + 3.3 V micro buck + fuses + proto HAT for the carrier ([system-map.md](system-map.md#power-lowest-draw)) | clean shutdowns, parked wake-ups, never drains the truck | $110 to $150 |
| 3 | SSD: X852 (often out of stock) or a USB mSATA enclosure for one of your 64 GB drives | NAS and boot disk off the SD card | $10 to $35 |
| 4 | USB Wi-Fi adapter with antenna | finds home while the built-in Wi-Fi runs the truck network | $15 to $25 |
| 5 | LTE: EC25-AF card + mPCIe-to-USB adapter + 2x2 roof antenna + the $10 line (see below) | light sync anywhere, GPS, hotspot | $110 to $150 |
| 6 | ISM330DHCX tilt, BME280 weather, 2 × INA226 | sensors on the I2C pins | $45 |
| 7 | RAK4631 Meshtastic | messages with no signal | $60 to $90 |
| 8 | Fob on the bridge (spare fob, PC817s, DS3231), then mods: cooler, cameras, S.C.R.E.E.N | one at a time | see mods.md |

## LTE: USB modem or HAT?

Your coworker is right that you don't need a HAT. The mPCIe HAT for a Pi 3 talks
to the Pi over USB anyway; the HAT is just a holder.

**Recommended: the EC25-AF card you found in a mini PCIe to USB adapter** (an
"mPCIe to USB adapter with SIM slot", about $10 to $20, with two u.FL to SMA
pigtails). Same modem, no HAT, nothing on the GPIO header. It keeps:

- Verizon certification (EC25-AF is on Verizon's list), which matters on a
  dedicated hotspot line;
- the built-in GPS, so no separate GPS;
- the ring pin for waking the Pi by text, if the adapter brings it out (most
  don't; check before buying if you want that);
- two antenna sockets for the roof antenna.

| Option | Good | Bad |
| --- | --- | --- |
| EC25-AF + mPCIe-USB adapter (recommended) | Verizon certified, GPS, standard Linux driver, $55 to $65 total | small board in the box, needs an enclosure |
| Mobile hotspot sticks (Huawei E3372, ZTE MF833) | cheap, plug in | most aren't Verizon certified, so the line may not work; no GPS; often only small internal antennas |
| Verizon-branded USB modems (Inseego/Novatel USB730L, used) | made for Verizon lines, plug and play on Linux | no GPS, no wake pin, hard to fit a roof antenna |

Plug the adapter into a powered port (or the X852's hub) and feed it from the
5 V buck if it has a power input: LTE pulls about 2 A in short bursts.
