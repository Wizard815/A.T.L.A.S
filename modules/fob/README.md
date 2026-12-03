# The fob (on the bridge)

A spare key fob wired to the bridge ESP32's pins. It's not its own module any
more: the bridge presses the buttons, keeps the schedule and checks the rules.
What it does and the rules: [docs/remote-start.md](../../docs/remote-start.md).
Firmware: D.A.S.H `bridge/` (`BRIDGE_HAS_FOB`, `BRIDGE_HAS_ACC`,
`BRIDGE_HAS_RTC` in `bridge_config.h`).

## Parts

| Part | For | About |
| --- | --- | --- |
| Spare GM key fob, programmed to the truck | the buttons | $50 to $150 with programming |
| 4 PC817 optocouplers + 4 × 1 kΩ resistors | lock, unlock, start buttons; ACC sense | $3 |
| 10 kΩ resistor | ACC sense (12 V side, with the 1 kΩ) | |
| DS3231 clock module (I2C, with coin cell) | keeps time with the power off | $3 |
| 3.3 V supply for the fob (the ESP board's 3V3 pin) through a diode | replaces the fob's coin cell | |

## Wizard's fob (checked from photos, 2026-12-03)

- Factory GM 4-button remote: panic, lock, unlock and the curved-arrow remote
  start. So the truck has **factory remote start**, and the GM sequence (lock,
  then hold start about 4 s) works as written.
- Board A2C34526500 (Continental), PIC16F689 controller, KX442 transmitter:
  the fob used on 2015 to 2019 Colorado, Canyon, Silverado and Sierra.
- It's a separate remote, not a proximity key: the truck still needs the
  metal key to drive, so a fob living in the box can't let anyone drive off.
  Remote start runs the engine; it shuts off when someone presses the brake
  without the key in.
- Use a **spare** fob programmed to the truck, not your daily one. A used one
  needs programming (a dealer or locksmith; some need a scan tool).

### Soldering to this board

- Each button is a 4-pad tact switch. The two pads on one side are joined, so
  you only need one pad from each side. Meter it: beep across the two sides with
  the button pressed, open without.
- The board is seen from the back, so lock and unlock are mirrored compared
  with the case. Find each one with the meter or by pressing it next to the truck.
- Solder thin wire (30 AWG) to the pads, glue the wires down, and keep the
  board's antenna trace along the edge clear of wire and metal.
- The two gold diamond pads are the coin-cell contacts. Feed them about 3.0 V
  from Lil_Guy's 3V3 through a diode (check + and − with the cell in first),
  or keep a CR2032 and change it yearly.

### Keep it out of the metal box

The aluminium box blocks radio. Mount the fob board in a small plastic box
outside the main box (under the seat is fine) and run the 6 wires (4 buttons,
power, ground) to the carrier. Range from under the seat to the truck's own
receiver is no problem.

### Lil_Guy pins (Seeed XIAO ESP32C6)

Proposed, to confirm against Seeed's pinout when the firmware is ported:

| XIAO pin | GPIO | What |
| --- | --- | --- |
| D0 | 0 | ignition (ACC) sense, PC817 (low-power pin: wakes it) |
| D1 | 1 | "awake" from Big_Mama GPIO23 (wakes it) |
| D2 | 2 | box button: hold 10 s for emergency mode (wakes it) |
| D3 | 21 | 5 V buck enable (Big_Mama's power) |
| D4, D5 | 22, 23 | I2C: DS3231 clock |
| D6, D7 | 16, 17 | UART to Big_Mama |
| D8 | 19 | fob lock |
| D9 | 20 | fob unlock |
| D10 | 18 | fob remote start |

All 11 pins are used. In deep sleep the C6 only wakes on GPIO0 to 7, and
only D0, D1 and D2 reach those, so they go to the three wake inputs. The panic
button waits for now. The DS3231 stays, because the XIAO has no 32 kHz crystal
and its own clock drifts minutes a day, which would throw the start schedule off.

### Safety, unchanged

Lil_Guy refuses a start when the ignition is on or GPS shows the truck moving,
within 10 minutes of the last start, more than 3 times a day, or at home unless
the garage is open or the spot is marked outside. The truck's own remote start
also refuses with the key in or a door open.

## Wiring

| Part | C3 SuperMini pin | Classic ESP32 pin |
| --- | --- | --- |
| Lock button optocoupler | 5 | 18 (D18) |
| Unlock button optocoupler | 6 | 19 (D19) |
| Remote start button optocoupler | 7 | 23 (D23) |
| ACC sense optocoupler output | 10 | 26 (D26) |
| DS3231 SDA / SCL | 0 / 1 | 21 / 22 |

- **Fob buttons:** open the fob and find each button's two pads. Solder a
  PC817's output (pins 3 and 4) across the pads, collector (4) to the pad that
  measures higher. Its LED (pins 1 and 2) goes from the ESP pin through 1 kΩ to
  ground. The ESP pin high = button held. Check each with a multimeter before
  closing it up.
- **Fob power:** take out the coin cell and feed the fob from the ESP board's
  3V3 pin through a diode (about 3.0 V). Fob ground to ESP ground.
- **ACC sense:** a PC817 whose LED is fed from a fused ACC wire through about
  10 kΩ (plus a reverse diode), and whose output pulls the ESP pin to ground.
  Key on = pin low.
- **DS3231:** VCC to 3V3, GND, SDA, SCL. Leave its coin cell in.

## Testing on the bench

1. Wire the fob, not in the truck. Set `BRIDGE_HAS_FOB 1`, flash.
2. With the Pi connected, send `{"m":"bridge","t":"fob","a":"lock"}` on the
   UART; the truck should lock (stand near it) and truckd gets
   `{"m":"bridge","t":"fob","a":"lock",...,"ok":1,...}`.
3. Then `start` with the truck locked and nobody inside.

## What goes wrong

- **Nothing happens on a press:** optocoupler backwards across the pads, or
  the fob isn't programmed. Press the fob's own button first to check it.
- **Start refused, "the ignition is on":** the ACC optocoupler's output is
  wired to the wrong side, or `BRIDGE_HAS_ACC` is 1 with nothing wired.
- **Scheduled starts never run at home:** that's the garage rule. Set
  `BRIDGE_HOME_IS_OUTSIDE 1` only if the truck never parks in a garage.
- **Schedule runs an hour off:** `BRIDGE_TZ` is wrong for your time zone.
