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

## The_Juice as a small 12 V AGM (7 Ah)

Wizard picked a small 7 Ah AGM (2026-12-28): the 18 to 20 Ah one doesn't fit.
It is a small backup, **not** the main supply when camping. Camp power comes in
on the overland input. The bridge switches the Pi's 5 V buck, and the 15 %
shutdown and emergency mode work on the battery's usable Wh.

Numbers are for a
[Power-Sonic PS-1270](https://lightingsupply.com/cdn/shop/files/PS1270.pdf);
check the sheet of the one you buy.

| | |
| --- | --- |
| Size and weight | 151 x 65 x 94 mm, about 2.2 kg |
| Rated | 7 Ah, 84 Wh |
| Usable (stop at 50 %) | about 40 Wh, about 25 Wh at -20 °C |
| Charge | 2.1 A at most; 14.4 to 15.0 V cycle, 13.5 to 13.8 V float (at 20 °C) |
| Temperature | charge -20 to 50 °C, run -40 to 60 °C |

| With no charging | Lasts |
| --- | --- |
| Parked, Pi off (1.5 to 4 Wh a day) | 10 to 27 days |
| Pi on (3 to 7 W) | 6 to 13 hours |

**Charging from the truck or overland input:** a small adjustable CC/CV
buck-boost module (about $20), after the ideal-diode board, set to **13.8 V and
1 A**.

- The charger is always enabled, so overland power works with ignition off. The
  **truck** feed is switched by ignition (a relay before the ideal-diode board).
- 1 A runs the Pi (about 0.5 A) and still charges the battery. The battery
  covers short peaks.
- The ideal-diode board must take at least 9 to 18 V in. If it has an
  under-voltage trim per input, set the overland one to 12.2 V.
- Fuses: 15 A at the truck battery, 7.5 A at The_Juice's positive, 14 AWG wire.

**Protecting it:**

- truckd's 15 % is 15 % of the usable Wh. Set the INA226 capacity to 40 Wh.
- A hardware low-voltage disconnect set to 11.8 V, in case the Pi and the bridge
  both fail. Pick a solid-state one that draws under 5 mA. A relay board with a
  display can draw more than all of parked Atlas.
- The bridge's always-on buck sits before the disconnect only if it draws
  under 1 mA; otherwise after it.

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
truck 12 V ─ 15 A fuse ─ ACC relay ─┐
                                    ideal diode ─ CC/CV charger (13.8 V, 1 A) ─ Schottky ─┐
overland socket ─ fuse ─────────────┘                                                      │
                                                                                  AGM 7 Ah │
                                  7.5 A fuse ─ low-voltage disconnect (11.8 V) ─┬──────────┘
                                                                                  ├─ always-on 5 V buck (Pololu D36V6F5) ─ Lil_Guy 5V pin
                                                                                  └─ 5 V 5 A buck with EN (Pololu D24V50F5) ─ Pi GPIO 5 V (pins 2/4) + GND (pin 6)
                                                                                                                               └─ Pi ─ X850 (USB) or X852 (USB + 2-pin 5 V cable)
                                                     EN = Lil_Guy pin (power) OR ignition, see "The EN pin" below
```

### The EN pin (pull-down needed)

The D24V50F5 has a
[100 k pull-up from EN to its input](https://www.pololu.com/product/2851): left
alone it is **on**. Diodes can only pull EN up, so without a pull-down the Pi
would never turn off. Add the resistors:

```
ignition ─ 10 k ─ diode ─┬─ buck EN
Lil_Guy D3 ─ 1 k ─ diode ┤        (diodes point towards EN; Schottky, for example BAT85)
                         └─ 3.3 k ─ GND
```

- Off: EN sits under 0.5 V. On: about 3 V from ignition or Lil_Guy.
- The 10 k also limits spikes on the ignition wire.

### Budget buck: Mini560 Pro (fixed 5 V, with EN)

A few dollars, instead of the D24V50F5. EN high is on, low is off
([seller](https://electropeak.com/mini560-pro-dc-dc-step-down-regulator-power-supply-module-5a)):
3 A continuous with heat dissipation, 5 A maximum, 5.5 to 32 V in.

- Use the same EN resistors. What a floating EN does on this board is not
  confirmed: with EN unconnected, check whether 5 V comes out, then check that
  3.3 k to ground turns it off.
- 3 A covers the Pi 3B+ (about 1.4 A peak) plus its USB ports (1.2 A limit). It
  does **not** leave room if the LTE adapter is also fed from the buck; then use
  the D24V50F5.
- Check the output is 5.0 to 5.2 V before connecting the Pi. It has no
  reverse-polarity protection that we know of.
- The 3 A input fuse still fits (5 A out is about 2.4 A in).

### Budget low-voltage cut-off (optional, not tested)

About 1 USD of parts. It blocks only **Lil_Guy's** request to run the Pi, below
11.8 V, and lets go again at 13.0 V. Ignition still powers the Pi.

```
LM393 and TL431, powered from the + bus:
  TL431: REF tied to cathode, 6.8 k to + bus, anode to GND = 2.5 V reference
  comparator A:  + = divider (41.2 k to + bus, 10 k to GND; 39 k + 2.2 k is fine), 390 k from A's output
                 - = 2.5 V
                 output: 10 k to + bus
  comparator B:  + = A's output,  - = 2.5 V
                 output: the node between Lil_Guy's 1 k and its diode
```

It draws about 3 mA. It does not disconnect Lil_Guy or itself (about 5 mA
together), so a battery left like that still runs flat in 2 to 3 weeks without
sun. Without this circuit, the pull-down already keeps the Pi off if Lil_Guy
dies or loses power; only hung firmware holding D3 high is left uncovered.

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

A 10 W panel and a small solar controller keep The_Juice full while the truck
is parked. The panel goes to its own controller, **not** into the Anderson
(overland) socket.

### Parts

| Part | Notes | About (USD) |
| --- | --- | --- |
| 10 W 12 V mono panel, Voc 23 V or less | 20 W also works; see below | 20 to 30, not checked |
| [Genasun GV-5-Pb-12V](https://sunforgellc.com/product/gv-5/) MPPT controller | 0.2 mA of its own draw, 14.2 V absorb, 13.5 V float, temperature compensated, 27 V panel limit | 75 to 85 |
| Inline blade fuse holder with a 5 A fuse | controller's battery lead | 8 |
| MC4 extension cable and a cable gland | panel into the box | 15 |
| 10 A Schottky diode (MBR1045) | on the CC/CV charger's output, so nothing flows back into it | 5 |
| INA226 breakout with an **R010** shunt, set to address 0x45 | shows solar watts | 5 |

**Cheaper controller:** a CN3767 "12 V lead-acid MPPT" board. It draws about
1 mA while charging and microamps in the dark
([datasheet](https://make.net.za/wp-content/datasheets/Consonance%20Elec%20CN3767%20Datasheet%20v1.0.pdf)).
But it charges to 14.8 V with no temperature compensation, which is hard on a
battery in a hot cab. Check the board is set for an 18 V panel.

Not suitable: "solar lamp" charge boards (one small lithium cell), and
controllers that draw 10 mA or more (about 7 Ah in a month of snow).

### Wiring

Every source and load joins one + bus **after** the reserve INA226 shunt, so
truckd counts all the charge going in and out.

```
                 AGM + ─ 7.5 A fuse ─ reserve INA226 shunt ─┬─ + bus
panel ─ GV-5 ─ 5 A fuse ─ solar INA226 shunt ───────────────┤
CC/CV charger ─ Schottky ───────────────────────────────────┤
                                                            ├─ low-voltage disconnect (11.8 V) ─ the 5 V buck for the Pi
                                                            └─ Lil_Guy's buck (as in the drawing above)
```

- Battery minus, controller minus and all loads share one ground.
- Connect the battery to the controller first, then the panel. Unplug the panel first.
- Set the charger to 13.8 V measured **after** the diode.
- Both chargers can be on at once: 1 A plus at most 0.7 A from a 10 W panel,
  under the battery's 2.1 A. With a 20 W panel (up to 1.4 A), set the charger to
  0.7 A.
- The GV-5 sits before the low-voltage disconnect, so solar can bring a flat
  battery back.
- Most INA226 breakouts have an R100 shunt, which reads only 0.8 A. Buy R010
  ones for both the reserve and the solar line.

### Is 10 W enough?

Detroit gets about 2 sun hours a day in December and 6.4 in June on a panel
tilted 20° ([source](https://www.thegreenwatt.com/michigan-peak-sun-hours/)).
The figures below assume a flat panel (about 1.4 and 6 hours) and 65 % of the
rating reaching the battery. They are estimates.

| | December | June |
| --- | --- | --- |
| 10 W panel | 9 Wh a day | 39 Wh a day |
| 20 W panel | 18 Wh a day | 78 Wh a day |

Parked Atlas uses 1.5 to 4 Wh a day, so 10 W keeps it full if the panel sees
sky. Neither size can run the Pi all day (72 to 168 Wh): use the overland input
at camp. Snow on the panel or a garage gives nothing.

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
| Reserve 7 Ah AGM (inside the box) | nothing else connected | the UPS: runs the Pi until it's turned off or 15 % is left (emergency mode goes lower) |

How it's wired:

- The Pi always runs from the reserve AGM through the 5 V converter, so
  nothing switches over and nothing reboots when a source comes or goes.
- The truck input (through its ACC relay) and the overland input meet at an ideal-diode OR board (two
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
- On the 7 Ah AGM, 15 % down to 3 % is about 5 Wh: about 16 hours at 0.3 W.
  Longer checks (`emergency.check_every`, for example 2 h) stretch it to a few
  days.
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

About 11 Wh for 72 hours, with a sync at the start, hourly scans, Meshtastic and
a light sync every 6 hours. The 7 Ah AGM holds about 25 Wh usable at -20 °C, so
it lasts about 6 days.

What goes wrong:

- The bridge ESP32-C3 must run from the always-on 3.3 V buck, not the switched
  5 V, or it can't scan or turn the Pi back on.

- Without a clean shutdown the boot disk corrupts. The Pi always shuts down
  itself; the bridge cuts its 5 V only after the awake pin drops.
- Boot from the USB SSD, not the SD card (on a 3B: `program_usb_boot_mode=1` once).
- A cab in summer passes 60 °C. Mount the box under a seat.
- Every 12 V run gets a fuse at the battery end.
