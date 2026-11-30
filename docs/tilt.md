# Tilt (attitude ball)

Atlas shows how the truck is sitting, like an aircraft attitude indicator:

- **Pitch**: incline, nose up or down.
- **Roll**: side tilt, leaning left or right on a side slope.
- **Slip ball**: the sideways push you feel (lateral g). It sits in the middle
  driving straight and swings out in a turn.

DASH and S.C.R.E.E.N draw it as a ball with a horizon line, two numbers and a
coloured ring that turns amber and red near the limits.

## Which sensor, and how it connects

**Recommended: a 6-axis IMU on the Pi's I2C pins** (the same 4 wires the
weather sensor and battery monitors already share).

| Option | Part | Connects | Notes |
| --- | --- | --- | --- |
| **I2C (recommended)** | ISM330DHCX breakout with STEMMA QT/Qwiic (Adafruit 4502 or SparkFun, about $20) | daisy-chained on the I2C bus: 3.3 V, GND, SDA (GPIO 2), SCL (GPIO 3), address 0x6A | rated -40 to 105 °C, fine in a cold or hot cab; truckd does the maths |
| Cheaper I2C | LSM6DSOX breakout (about $12) | same | rated -40 to 85 °C |
| **USB (no soldering)** | WitMotion USB 9-axis unit (for example WT901C with USB, about $30 to $40) | a spare port on the X852's hub | does the maths itself; truckd reads its angle packets |

Why not a BNO085: it does the maths on the chip, but it stretches the I2C clock,
which the Pi 3B's I2C handles badly (random bad readings). It works on an ESP32,
not well on this Pi.

Why on the Pi: tilt only matters while you're driving or camped with the Pi on,
and the I2C bus is already wired, so it costs no new pins. It doesn't use a USB
port unless you pick the USB option.

## Mounting

- Mount it in the box, firmly to the truck (not on foam), anywhere in the cab.
- Any orientation works: set `tilt.axes` to which sensor axis points forward,
  left and up (for example `x,y,z` flat with x forward, `-y,x,z` turned 90°).
- Park on flat ground and press **Level here** in the app once. That zeroes the
  box's own crookedness.

## How it works

truckd (`brain/truckd/internal/attitude`) reads the IMU at 50 Hz:

- The gyro follows quick changes; the accelerometer pulls the angle back to
  true over about a second (complementary filter).
- Braking and speeding up would look like a hill, and turning would look like a
  side slope. truckd removes both using speed and acceleration from OBD2 or GPS.
- Warnings, with 2° hysteresis so a bumpy trail doesn't flicker:

| | Amber | Red |
| --- | --- | --- |
| Pitch | 25° | 32° |
| Roll | 20° | 28° |

These are cautious starting numbers for a stock Colorado. Load, roof gear and a
lift lower the real tipping angle, so set your own in `tilt.limits`. Red sends a
`tilt` alert (light and buzz on DASH).

## Where it goes

| Where | What | Rate |
| --- | --- | --- |
| DASH, S.C.R.E.E.N | `att` frame: `{"m":"atlas","t":"att","s":1,"p":-3.2,"r":12.5,"g":0.12,"w":0}` (`w` is 0, 2 or 3) | 10 Hz while driving |
| MQTT `truck/tilt/state` | pitch, roll, lateral g | 1 Hz |
| Trip log and GPX | max pitch and roll per minute | per minute |
| Home Assistant | `sensor.atlas_pitch`, `atlas_roll` | on sync |

## Settings

```yaml
tilt:
  sensor: ism330dhcx   # or lsm6dsox, witmotion
  axes: x,y,z
  limits: {pitch_warn: 25, pitch_danger: 32, roll_warn: 20, roll_danger: 28}
```

What goes wrong:

- Mounted on foam or a loose bracket, vibration makes the ball shake. Bolt it down.
- If **Level here** was pressed on a slope, every reading is off by that slope.
  Press it again on flat ground.
- Later: comparing the gyro heading to the GPS course could show sideways drift
  (crabbing on a slope), but the attitude ball doesn't need it.
