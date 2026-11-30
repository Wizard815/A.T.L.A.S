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
