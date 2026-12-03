# brain/os: set up the Pi and the bridge

Step by step for the first build: a Raspberry Pi 3B or 3B+ and one ESP32 board
(an ESP32-C3 SuperMini, or a classic 30-pin ESP32 dev board like the
"ESP-32S" CH340 boards). Why this order and what to buy next:
[docs/start-here.md](../../docs/start-here.md).

At the end you have Truck Share on the Pi, Mosquitto ready for truckd and
DASH, and the ESP32 bridge talking to the Pi over its UART. truckd itself
isn't written yet, so nothing sends real truck data today.

## You need

- the Pi, a microSD card (16 GB or more, A1 rated), a 5 V 2.5 A micro-USB
  power supply for the desk;
- the ESP32 and a USB cable that carries data (many charge-only cables don't);
- 4 jumper wires (female-female, or bare wire into the breakout board's screw
  terminals);
- a computer on the same Wi-Fi.

## 1. Flash the Pi

1. Install Raspberry Pi Imager on the computer and open it.
2. Device: Raspberry Pi 3. OS: Raspberry Pi OS (other), **Raspberry Pi OS Lite
   (64-bit)**. Storage: the microSD card.
3. When it asks about OS customisation, choose Edit settings:
   - hostname `atlas`;
   - your username and a password;
   - your home Wi-Fi name and password, and your country;
   - Services: enable SSH.
4. Write, put the card in the Pi, power it on, and wait about 2 minutes.

## 2. Run the setup

From the computer:

```sh
ssh <you>@atlas.local
sudo apt update && sudo apt full-upgrade -y
sudo apt install -y git
git clone https://github.com/Wizard815/A.T.L.A.S.git atlas
sudo atlas/brain/os/setup.sh
sudo reboot
```

If you have a spare USB stick for the share files, plug it in and use
`sudo atlas/brain/os/setup.sh --data /dev/sda1` instead (format it first with
`sudo mkfs.ext4 /dev/sda1`; this erases it). Step 6 explains why.

The script ([setup.sh](setup.sh)), safe to run again:

| Part | Result |
| --- | --- |
| UART | `/dev/ttyAMA0` at 115200 for the bridge (`dtoverlay=miniuart-bt`), serial console off |
| Awake pin | GPIO23 (header pin 16) high while the Pi runs, low at power-off (`gpio-poweroff`) |
| Mosquitto | port 1883, user `atlas`, no anonymous logins |
| Truck Share | copyparty 1.20.26 on port 3923 with [copyparty.conf](../copyparty.conf), as the `atlas` user, files in `/srv/atlas/share` |
| Passwords | made once, kept in `/etc/atlas/passwords` (root only) |

Check it after the reboot:

```sh
sudo cat /etc/atlas/passwords
systemctl status atlas-share mosquitto --no-pager
```

Then open `http://atlas.local:3923` on your phone. Log in as `owner` to upload.

## 3. Flash the ESP32

On the computer (Windows, macOS or Linux):

1. Install Python 3, then `pip install platformio`.
2. Windows and macOS may need the CH340 USB driver (from WCH) before the board
   shows up. A C3 SuperMini needs no driver.
3. Get the bridge firmware and make its config:

   ```sh
   git clone https://github.com/Wizard815/D.A.S.H.git
   cd D.A.S.H
   git checkout claude/project-thread-cysk63   # D.A.S.H PR #2, until the bridge is on main
   cd bridge
   cp include/bridge_config.example.h include/bridge_config.h
   ```

   With no DASH yet, leave `BRIDGE_DASH_MAC` and `BRIDGE_ESPNOW_KEY` empty.
   Set `BRIDGE_HOME_SSIDS` to your home Wi-Fi name.
4. Plug in the ESP32 and flash it:

   ```sh
   pio run -e esp32dev -t upload       # classic ESP32 (ESP-32S, 30 pins)
   pio run -e c3_supermini -t upload   # ESP32-C3 SuperMini
   ```

   If it stops at "Connecting...", hold the board's BOOT button until the
   upload starts.
5. Watch it: `pio device monitor`. With nothing wired it says it's in scan
   mode and goes to sleep. That's right: it thinks the Pi is off.

## 4. Wire the ESP32 to the Pi

Power both off first. Both run on 3.3 V signals, so wire them straight.

| Pi header pin | Pi signal | Classic ESP32 | C3 SuperMini |
| --- | --- | --- | --- |
| 6 | GND | GND | GND |
| 8 | GPIO14 (TXD) | 16 (RX2) | 20 |
| 10 | GPIO15 (RXD) | 17 (TX2) | 21 |
| 16 | GPIO23 (awake) | 27 (D27) | 3 |

Pin 1 is the corner pin nearest the SD card end of the header, on the inner
row; even pins are on the outer edge.

Power the ESP32 from its USB cable for now (to the computer, so you can watch
its log). In the truck, feed its VIN or 5V pin from Pi header pin 2 or 4 (5 V)
instead. Never both at once.

Once the fob is wired to it ([modules/fob](../../modules/fob/README.md)), the
ESP32 must stay on with the truck off: feed it from an always-on fused 5 V
supply instead of the Pi.

The power line (ESP32 25, C3 pin 4) drives the 5 V buck's enable once the
reserve battery and buck are in ([docs/system-map.md](../../docs/system-map.md#power-lowest-draw)).

### Bench demo without the fob

All the `BRIDGE_HAS_*` switches start at 0, so only the 4 wires above are
needed. To see fob presses, set `BRIDGE_HAS_FOB 1` and put an LED with a
330 Ω resistor from each fob pin to GND (C3: 5 lock, 6 unlock, 7 start;
classic ESP32: 18, 19, 23). A press lights it for about half a second. Leave
the power line (C3 4) unwired on the bench.

**Pi on a USB power bank:** a Pi 3B+ wants 5 V 2.5 A. Most 5000 mAh banks give
2 A to 2.4 A, which is fine with nothing on its USB ports. `vcgencmd
get_throttled` should say `0x0`; `0x50005` means the bank sags (undervoltage).
Expect about 5 to 6 hours. Some banks switch off below about 100 mA, so they
can drop a Pi that's shut down but still plugged in.

## 5. Test the link

Power on the Pi. The ESP32's log shows `bridge: MAC ..., channel 6`. On the
Pi:

```sh
stty -F /dev/ttyAMA0 115200 raw -echo
cat /dev/ttyAMA0 &
echo '{"m":"bridge","t":"ping"}' > /dev/ttyAMA0
```

You should see `{"m":"bridge","t":"pong","mac":"...","dash":false}`. Stop the
reader with `kill %1`.

To send DASH a short pretend drive, copy `tools/atlas-sim.sh` from D.A.S.H to
the Pi and run `atlas-sim.sh lines > /dev/ttyAMA0`. Any DASH with the Atlas
mod on channel 6 shows it. Over MQTT instead:
`atlas-sim.sh mqtt atlas.local` (add `-u atlas -P <MQTT_PW>` to the
`mosquitto_pub` line in the script).

## Bench SD image: flash and go

The quickest bench: an SD card image with everything below baked in. Flash
`atlas-bench-pi3-arm64.img.xz` (built with [bench-image/](bench-image/README.md); Wizard has a copy) with Raspberry
Pi Imager ("Use custom") or balenaEtcher, put it in the Pi, plug in Ethernet
and HDMI, power on. There is no login and nothing to set up.

- The HDMI screen shows the page's address (`http://<Ethernet IP>`), a run
  timer, the power bank estimate, the demo, The_Juice and what Lil_Guy said
  last.
- The page runs the hour-long demo trip by itself (it loops) and talks to the
  C3 on the header pins.
- **Flash Lil_Guy from the page:** hold BOOT on the C3, tap RST, let go of
  BOOT, press Flash. The Pi writes the D.A.S.H bridge firmware over the same
  TX/RX wires with esptool; no computer, no USB. A brand-new C3: hold BOOT
  while it powers up instead.
- **Camera:** a Pi camera on the CAMERA slot (blue tab toward the Ethernet
  port; plug it in with the power off) shows on the page, a picture every
  couple of seconds while the page is open.
- SSH is off and the `pi` user is locked. atlas-bench runs as root (bench card only). `ATLAS-BENCH.txt` on the card's
  boot partition says the same.

Build it yourself: [bench-image/](bench-image/README.md).

## Bench page: a pretend truck

`atlas-bench` runs on the Pi and pretends to be the truck. Its page sets the
key, speed, The_Juice and codes, and it sends the same frames truckd would to
the bridge over the UART. It shows every line both ways and what the bridge
did about it: pong, fob presses, and "please shut down". It never shuts the Pi
down, so a bench on a power bank is fine. The ESP needs no USB: just the 5
wires above (5 V, GND, TX, RX, awake).

1. Get the program. Build it on any computer with Go 1.24 or later:

   ```sh
   cd brain/truckd
   GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o atlas-bench ./cmd/atlas-bench   # 64-bit Pi OS
   GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o atlas-bench ./cmd/atlas-bench   # 32-bit Pi OS
   scp atlas-bench <you>@atlas.local:
   ```

2. On the Pi: `./atlas-bench`. Without the ESP wired yet, try `./atlas-bench -fake`
   (a pretend bridge answers).
3. On your phone or computer, on the same Wi-Fi: `http://atlas.local:8090`.

Tests to try:

| Do | You should see |
| --- | --- |
| Ping | `← pong` with the C3's MAC; Link turns green |
| Drive | gauges move; `→ hi`, `obd`, `gps`, `pwr` frames every 2 s |
| Key off, wait 60 s | `← off` with `acc` (key off for a minute) |
| Drain the battery | The_Juice drops 2 % a minute; under 15 % the bridge sends `off` `lowbatt` |
| Emergency mode on, then drain | no `off` until 3 % |
| Lock, Unlock | `← fob` replies. With `BRIDGE_HAS_FOB 0` the bridge says there's no fob; with LEDs on 5, 6, 7 they light |

The bridge asks for shutdown once until the key goes on again, so press Key on
between tests. Anyone on your Wi-Fi can open the page; stop it with Ctrl-C
when you're done.

## 6. Before it goes in the truck

Until the reserve battery and switched buck are in, the Pi loses power the moment the ignition goes off, and
that can corrupt the SD card. Make the system read-only:

```sh
sudo raspi-config nonint do_overlayfs 0
sudo reboot
```

Everything on the SD card now resets at each boot, so uploads to Truck Share
vanish unless the share is on a USB stick (`--data` in step 2). To change
settings later, turn it off with `do_overlayfs 1`, reboot, change, turn it on
again.

Power the Pi from a good 12 V to 5 V 3 A car adapter (switched with the
ignition), not a phone charger port.

## What goes wrong

- **`ssh: Could not resolve hostname atlas.local`:** the Pi isn't on Wi-Fi.
  Check the Wi-Fi name, password and country in Imager and flash again, or
  find the Pi's address in your router.
- **No pong:** TX and RX swapped (Pi TXD goes to the ESP's RX), GND missing,
  or the reboot after setup didn't happen. `ls -l /dev/serial0` should point
  at `ttyAMA0`.
- **ESP32 log says scan mode while the Pi runs:** the awake wire is off or on
  the wrong pin. `pinctrl get 23` on the Pi should say `hi`.
- **Upload fails on the ESP32:** charge-only cable, missing CH340 driver, or
  hold BOOT.
- **copyparty won't start:** `journalctl -u atlas-share -n 50`. A typo in
  `/etc/atlas/copyparty.conf` is the usual cause.
- **The classic ESP32 drains the battery while parked:** it draws about
  10 mA even asleep (its USB chip and regulator). Fine while it's powered from
  the Pi; for parked scan mode use a C3 SuperMini.
