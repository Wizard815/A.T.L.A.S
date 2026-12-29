# Power

A battery of its own (The_Juice, a 12 V AGM), charged by the truck while it
runs and by a small [solar panel](#solar-on-the_juice) all day, so the starter
battery is never used. The bridge switches the Pi's 5 V buck; there is no Witty
Pi. The older LTO pack plan and the 7-day budget:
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

## Solar on The_Juice

A 30 W panel and a small solar controller keep The_Juice full while the truck
is parked. The panel goes straight to its own controller, **not** into the
Anderson (overland) socket: that path runs through the CC/CV charger, which only
works while ignition is on.

### Parts

| Part | Notes | About (USD, checked 2026-12) |
| --- | --- | --- |
| 30 W 12 V mono panel, for example Newpowa NPA30S-12J (Voc 22.3 V, 1.69 A, 53 × 35 cm) | Voc is about 25 V at -25 °C, under the controller's 27 V limit. Its maker recommends 22 V or less at 25 °C, so this is slightly over that. Don't use a panel over 23 V | 56 |
| [Genasun GV-5-Pb-12V](https://sunforgellc.com/product/gv-5/) MPPT controller | 0.2 mA of its own draw, 14.2 V absorb, 13.5 V float, temperature compensated | 75 to 85 |
| Inline blade fuse holder with a 5 A fuse | controller's battery lead | 8 |
| MC4 extension cable and a cable gland | panel into the box | 15 |
| 10 A Schottky diode (MBR1045) | on the CC/CV charger's output, so nothing flows back into it when it's off | 5 |
| INA226 breakout with an **R010** shunt, set to address 0x45 | shows solar watts | 5 |

Not suitable: the cheap "solar lamp" charge boards. They are for one small
lithium cell, not a 12 V AGM.

A Victron SmartSolar 75/10 also works and has Bluetooth, but it draws 20 mA all
the time (about 6 Wh a day). That is more than parked Atlas uses, and it drains
the battery when snow covers the panel.

### Wiring

Every source and load joins one + bus **after** the reserve INA226 shunt, so
truckd counts all the charge going in and out.

```
                 AGM + ─ 10 A fuse ─ reserve INA226 shunt ─┬─ + bus
panel ─ GV-5 ─ 5 A fuse ─ solar INA226 shunt ──────────────┤
CC/CV charger (ACC) ─ Schottky ────────────────────────────┤
                                                           ├─ low-voltage disconnect (11.8 V) ─ the 5 V buck for the Pi
                                                           └─ Lil_Guy's buck (as in the drawing below)
```

- Battery minus, controller minus and all loads share one ground.
- Connect the battery to the controller first, then the panel. Unplug the panel first.
- Set the charger to 13.8 V measured **after** the diode.
- Both chargers can be on at once. Each only pushes current while the battery is
  below its set voltage. Together they give about 4.7 A at most, inside what an
  18 to 20 Ah AGM takes (about 5 A).
- The GV-5 sits before the low-voltage disconnect, so solar can bring a flat
  battery back.
- Most INA226 breakouts have an R100 shunt, which reads only 0.8 A. Buy R010
  ones for both the reserve and the solar line.

### Is 30 W enough?

Detroit gets about 2 sun hours a day in December and 6.4 in June on a panel
tilted 20° ([source](https://www.thegreenwatt.com/michigan-peak-sun-hours/)).
The figures below assume a flat panel (about 1.4 and 6 hours) and 65 % of the
rating reaching the battery. They are estimates.

| | December | June |
| --- | --- | --- |
| 20 W panel | 18 Wh a day | 78 Wh a day |
| 30 W panel | 27 Wh a day | 117 Wh a day |

| Load | Uses | Does 30 W cover it? |
| --- | --- | --- |
| Parked, Pi off (bridge, scans, syncs, Meshtastic) | 1.5 to 4 Wh a day | yes, all year, if the panel sees sky |
| A night of Share or hotspot at camp | about 70 Wh | June: refilled in a day. December: about three days |
| Pi on all day | 72 to 168 Wh a day | June: only at the low end. December: no |

20 W is enough for parked only. Snow on the panel or a garage gives nothing.

### What the software needs

- **Solar must not count as "charging".** truckd may send `"chg":1` only for the
  truck or house supply. Solar can lift the battery above 13.2 V with very
  little current; counting that would end emergency mode and let the Pi drain
  the battery. This also applies to the "don't wake until charging" rule below.
- truckd has no solar reading yet. `internal/power` has `HouseIn` (solar on the
  house battery) but nothing for solar on The_Juice. No I2C driver reads any
  INA226 yet.
- The solar INA226 gives volts, amps and watts while the Pi runs. It can't count
  what arrives while the Pi is off. So truckd must reset the charge level from
  resting or full-charge voltage, not only by counting amps.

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
- Charging from the engine or house power ends emergency mode. Solar on
  The_Juice alone does not ([why](#what-the-software-needs)).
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
