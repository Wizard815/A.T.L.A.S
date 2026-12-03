# Power

A battery of its own, charged by the truck while it runs, so the starter battery
is never used: a 5-cell LTO pack (about 115 Wh, charges from -30 °C, runs to
65 °C) charged at 13.5 V. The bridge ESP32-C3 switches the Pi's 5 V buck; there
is no Witty Pi. Wiring, the 7-day budget and the battery choice:
[system-map.md](system-map.md#power-lowest-draw).

| Mode | When | Draw |
| --- | --- | --- |
| Parked | ignition off | Pi off. Only while something is unsent: the ESP32-C3 scans for about 2 s an hour (about 0.02 Wh a day) |
| Driving | ignition on | about 1.5 to 3 W, plus 1 to 3 W with LTE on |
| Share | turned on from the app or the button | about 2 to 4 W (4 to 7 W as a hotspot over LTE), until off, a timeout, or 12.4 V |

## The_Juice as a 12 V powersports battery (2026-12-03)

Wizard is getting a 12 V four-wheeler battery for The_Juice instead of
building the LTO pack. Everything else stays the same: the bridge switches
the Pi's 5 V buck, and the 15 % shutdown and emergency mode work on the
battery's usable Wh.

**Size:** Atlas needs about 10 Wh a week parked, and a night of Truck Share or
the LTE hotspot at camp is about 12 h × 6 W = 70 Wh. Aim for about 100 Wh
usable.

| Battery | Rated | Usable | Cold | Notes |
| --- | --- | --- | --- | --- |
| **AGM, YTX20L-BS size, 18 to 20 Ah (pick)** | about 220 Wh | about 110 Wh (stop at 50 %), about 60 Wh at -20 °C | charges below freezing, slowly | about $80 to $110, about 6.5 kg; heat over 50 °C shortens its life, so keep it under the seat |
| LiFePO4 powersports, 12 Ah | about 150 Wh | about 135 Wh | must not charge below 0 °C: only with a BMS that has low-temperature charge cut-off | lighter, more cycles; check the listing says low-temp protection. Ignore "PbEq Ah" ratings: use the real Ah |

**Charging from the truck:** a small adjustable CC/CV buck-boost module (5 to
9 A class, about $20), set by hand, after the ideal-diode board:

| Battery | Voltage | Current |
| --- | --- | --- |
| AGM 18 to 20 Ah | 13.8 V (safe to hold for hours) | 3 A |
| LiFePO4 12 Ah | 14.2 V | 3 A |

- Its enable goes to ACC (through a small relay or its EN pin), so it charges
  only while the engine runs.
- Why not a 20 A DC-DC charger (Renogy, Victron Orion): 20 A is too much for
  a battery this small (AGM 18 Ah wants about 5 A or less). They suit a 50 Ah
  or larger house battery. A VSR or isolator doesn't work well either: the
  2017 Colorado's charging voltage moves around (it can sit near 12.6 V).
- Fuses: 15 A at the truck battery, 10 A at The_Juice's positive, 14 AWG wire.

**Protecting it:**

- truckd's 15 % is 15 % of the usable Wh: for AGM that's about 12.2 V
  resting (half charge). Set the INA226 capacity to the usable Wh, not the rated.
- A hardware low-voltage disconnect (about $15, set to 11.8 V for AGM or
  12.0 V for LiFePO4) on the output, in case the Pi and the bridge both fail.
- The bridge's always-on 3.3 V buck sits before the disconnect only if it
  draws under 1 mA; otherwise after it.

### Final wiring with the AGM battery (2026-12-03)

**Power rule (Wizard, 2026-12-03): no micro-USB anywhere.** Power goes in only
through the 5 V pins: the Pi's GPIO 5 V and Lil_Guy's 5V pin, each from a
buck with a fuse off the AGM. Drive boards get their power from the Pi.

| Drive board (pick one) | Drives | How it's powered |
| --- | --- | --- |
| Geekworm X850 V3.0 | 1 mSATA, under the Pi, on USB | from the Pi's USB; its micro-USB stays empty |
| Geekworm X852 V1.1 | 2 mSATA, under the Pi, on USB with a hub | its 2-pin cable from the Pi's GPIO 5 V (power flows Pi to X852); its DC jack stays empty |

Either way the boards turn off with the Pi, and with two SSDs (X852) budget
about 1 W more.

```
truck 12 V ─ 15 A fuse ─ ideal diode ─ CC/CV charger (13.8 V, 3 A, on with ACC) ─┐
                                                                                 AGM 18-20 Ah
                                                                                  │
                                    10 A fuse ─ low-voltage disconnect (11.8 V) ─┤
                                                                                  ├─ always-on 5 V buck (Pololu D36V6F5) ─ Lil_Guy 5V pin
                                                                                  └─ 5 V 5 A buck with EN (Pololu D24V50F5) ─ Pi GPIO 5 V (pins 2/4) + GND (pin 6)
                                                                                                                               └─ Pi ─ X850 (USB) or X852 (USB + 2-pin 5 V cable)
                                                     EN = Lil_Guy pin (power) OR ignition, through two diodes
```

- **How Lil_Guy turns Big_Mama on and off:** it doesn't carry the Pi's power.
  It drives the 5 V buck's EN pin (a 3.3 V logic signal). EN high: the buck
  runs and the Pi boots. EN low: the buck stops. It only drops EN after the Pi
  has shut down (the awake pin low for 10 s).
- **A buck with no EN pin:** switch its 12 V input with a P-MOSFET load switch
  driven by Lil_Guy. Avoid a relay: its coil draws about 70 mA the whole time
  the Pi is on.
- **The Pi can't be its own switch:** once it's off it can't turn itself back
  on. Only the always-on ESP can. The Pi asks to be turned off (the UART `off`
  frame flow above).
- **Feeding GPIO 5 V skips the Pi's input fuse:** keep the buck's 5 A limit
  and a 3 A fuse on its 12 V side, and set it to 5.1 V.
- **No micro-USB:** the Pi's, the X850's and Lil_Guy's USB ports stay empty
  (Lil_Guy's USB only for flashing on the bench, with its 5V wire off). The
  X852's DC jack stays empty too.
- One 64 GB mSATA draws well under 1 A; two on the X852 come from the same
  5 A buck through the Pi's 5 V rail, which is why the buck is 5 A.
- Draws: Lil_Guy about 5 mA (about 0.6 Wh a day, with Bluetooth listening);
  Big_Mama, SSD and LTE 3 to 7 W while on.

## Three sources, one reserve

| Source | When | Role |
| --- | --- | --- |
| Truck (ACC) | ignition on | charges the reserve, runs everything |
| House (overland) battery or power station + solar | plugged into the box at camp | charges the reserve and keeps it full, so the system runs off it |
| Reserve LTO pack (inside the box) | nothing else connected | the UPS: runs the Pi until it's turned off or 15 % is left (emergency mode goes lower) |

How it's wired:

- The Pi always runs from the reserve LiFePO4 through the 5 V converter, so
  nothing switches over and nothing reboots when a source comes or goes.
- The truck input and the overland input meet at an ideal-diode OR board (two
  inputs, about $10 to $15), which picks whichever is higher and stops current
  flowing back into either. Its output feeds the DC-DC charger that charges the
  reserve.
- Set the DC-DC charger's input cutoff (about 12.2 V) so it stops drawing from the
  overland battery before that battery is flat. Then the reserve takes over.
- The overland input is a fused Anderson SB50 or Powerpole socket on the box.
- A second INA226 reads the overland input, so `truckd` knows which source is
  live and reports it in the `pwr` frame (`src`: `truck`, `overland` or `reserve`).

## Low-battery shutdown (15 %)

An INA226 on I2C (about $5) reads the battery's voltage and current, so `truckd`
knows the charge level (LiFePO4 voltage is too flat to judge by eye).

- At 15 %, held for 30 s: `truckd` saves its store,
  stops any sync where it can resume, queues a "low battery" event, sends `bye`
  to DASH, and shuts down.
- It tells the ESP32-C3 not to wake the Pi until the
  battery is charging again (above about 13.2 V).
- The ignition coming on always wakes it, since the truck is then charging.

## Emergency mode (below 15 %)

For when staying reachable matters more than the reserve: stranded, stuck,
lost, or the truck stolen. Turn it on from the DASH device, the phone (on the
truck Wi-Fi, Bluetooth, or a signed text), or hold the box button 10 s. A theft
alert can turn it on by itself (setting `emergency.on_theft`).

- Atlas keeps running past 15 %, down to a 3 % floor that protects the cells.
- Below 15 % it stops everything optional (Truck Share, music, cameras, lights,
  hotspot) and duty-cycles: the bridge wakes the Pi every 30 minutes for about
  2 minutes to send a GPS fix and heartbeat (LTE, then Meshtastic) and read any
  messages, then the Pi shuts down again.
- The bridge stays on the whole time: clock, fob, Bluetooth, home scan.
- From 15 % that lasts about 2 days on the 115 Wh LTO pack (about 0.3 W
  average). Longer checks (`emergency.check_every`, for example 2 h) stretch
  it to about a week.
- At 3 % it sends a last fix with "battery empty" and shuts down for good.
- Any charging (engine running, house power, solar) ends emergency mode.
- DASH and the dashboard show "EMERGENCY" with the hours left: the `power`
  frame carries `"em":1,"eh":<hours>`.
- truckd tells the bridge with `{"m":"atlas","t":"emerg","on":1,"floor":3,"every_min":30,"awake_min":2}`
  (the bridge clamps floor 1 to 14, every 5 to 240 min, awake 1 to 15 min) and
  sends `"chg":1` in its `pwr` frames while charging, which ends it on the
  bridge too. Without the Pi: a signed Bluetooth `emergency` command, or a 10 s
  hold on the box button if it's wired to the bridge (`BRIDGE_BUTTON_PIN`).

truckd: `internal/power` (`Decide`, `Emergency`). The bridge stops sending its
own `lowbatt` off request while emergency mode is on.

## 72 hours parked in winter, no charging

Target: last 72 hours or more in a cold cab with no charge, doing one sync at the
start and hourly checks after.

| Load | Over 72 h |
| --- | --- |
| One sync at the start, Pi on up to 30 min at 3 W | 1.5 Wh |
| LTE modem | 0 (off with the Pi; a sync over LTE adds about 1 Wh) |
| Meshtastic radio, always on | about 4 Wh |
| Bucks idle, hourly scans | about 1 Wh |
| ESP32-C3 listening for Bluetooth remote start (about 5 mA, estimated) | about 2 Wh |
| LTE light sync every 6 h, Pi + modem on about 2 min at 4 W (12 times) | about 1.6 Wh |
| **Total** | **about 11 Wh** |

The LTO pack holds about 115 Wh. Cold takes some of that at -30 °C, which still
leaves many times the need, plus room for Share mode or the LTE hotspot at camp
(about 15 to 20 hours of hotspot).

- Charge LTO at 13.5 V. The truck's 14.4 V would overcharge it, so the charger
  module sits between the ideal-diode board and the pack.

What goes wrong:

- The bridge ESP32-C3 must run from the always-on 3.3 V buck, not the switched
  5 V, or it can't scan or turn the Pi back on.

- Without a clean shutdown the boot disk corrupts. The Pi always shuts down
  itself; the bridge cuts its 5 V only after the awake pin drops.
- Boot from the USB SSD, not the SD card (on a 3B: `program_usb_boot_mode=1` once).
- A cab in summer passes 60 °C. Mount the box under a seat.
- Every 12 V run gets a fuse at the battery end.
