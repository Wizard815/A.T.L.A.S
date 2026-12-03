# Bench SD image

`build.sh` turns Raspberry Pi OS Lite (64-bit) into the Atlas bench card:
atlas-bench on port 80 with the demo running, the HDMI status screen on
tty1, esptool and the C3 bridge firmware in `/opt/atlas`, the UART and awake
pin set up, and no login (no first-boot user dialog, no getty, SSH off).

## What it needs

- Linux as root (loop devices), Go 1.24+, xz, python3 with `pyfatfs`
  (`pip install pyfatfs "setuptools<70"`): the boot partition is edited
  without mounting it.
- The Pi OS image: `https://downloads.raspberrypi.com/raspios_lite_arm64_latest`.
- The bridge firmware, merged at 0x0, from D.A.S.H PR #2 (`bridge/`):

  ```sh
  cd D.A.S.H/bridge && cp include/bridge_config.example.h include/bridge_config.h
  pio run -e c3_supermini
  B=.pio/build/c3_supermini
  python3 -m esptool --chip esp32c3 merge_bin -o bridge-c3.bin --flash_mode dio \
    --flash_freq 80m --flash_size 4MB 0x0 $B/bootloader.bin 0x8000 $B/partitions.bin \
    0xe000 ~/.platformio/packages/framework-arduinoespressif32/tools/partitions/boot_app0.bin \
    0x10000 $B/firmware.bin
  ```

- esptool for the Pi, pure Python: unpack the wheels of esptool 4.8.1,
  pyserial 3.5, reedsolo 1.7.0 and intelhex 2.3.0 into one folder.

## Build

```sh
sudo brain/os/bench-image/build.sh raspios-lite-arm64.img.xz bridge-c3.bin esptool/ atlas-bench-pi3-arm64.img.xz
```

## What goes wrong

- **The HDMI screen shows a login prompt:** the getty mask didn't take; check
  `/etc/systemd/system/getty@tty1.service` is a link to `/dev/null`.
- **No address on the screen:** no DHCP on the Ethernet. Plug it into your
  router, not straight into a laptop.
- **Flash says it can't connect:** the C3 isn't in its bootloader. Hold BOOT,
  tap RST, let go, try again. Check TX and RX aren't swapped (Pi pin 8 to C3
  20, pin 10 to C3 21).
