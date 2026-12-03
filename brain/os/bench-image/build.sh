#!/usr/bin/env bash
# Builds the Atlas bench SD image: Raspberry Pi OS Lite (64-bit) with
# atlas-bench on port 80, the HDMI status screen, esptool and the bridge
# firmware baked in. No login, no first-boot questions.
#
#   sudo brain/os/bench-image/build.sh <raspios-lite-arm64.img.xz> <bridge-c3.bin> <esptool-dir> <out.img.xz>
#
# <bridge-c3.bin>: the D.A.S.H bridge for the C3 SuperMini, merged at 0x0
#   (pio run -e c3_supermini, then esptool merge_bin: see README.md here).
# <esptool-dir>: esptool, pyserial, reedsolo and intelhex unpacked (pure
#   Python, run with PYTHONPATH).
# Needs: Linux, root (loop devices), Go, xz, python3 with pyfatfs.
set -euo pipefail

src=$1 fw=$2 esp=$3 out=$4
here=$(cd "$(dirname "$0")" && pwd)
truckd=$(cd "$here/../../truckd" && pwd)
work=$(mktemp -d)
trap 'umount "$work/root" 2>/dev/null || true; for l in ${loops:-}; do losetup -d "$l" 2>/dev/null || true; done; rm -rf "$work"' EXIT

echo "== atlas-bench for arm64"
(cd "$truckd" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$work/atlas-bench" ./cmd/atlas-bench)

echo "== unpacking $src"
xz -dc "$src" > "$work/pi.img"

# The partition table: boot (FAT) and root (ext4).
read -r boot_start boot_size root_start root_size < <(python3 - "$work/pi.img" <<'PY'
import struct, sys
d = open(sys.argv[1], "rb").read(512)
p = [struct.unpack("<II", d[446 + 16 * i + 8:446 + 16 * i + 16]) for i in range(2)]
print(p[0][0], p[0][1], p[1][0], p[1][1])
PY
)
lb=$(losetup -f --show -o $((boot_start * 512)) --sizelimit $((boot_size * 512)) "$work/pi.img")
lr=$(losetup -f --show -o $((root_start * 512)) --sizelimit $((root_size * 512)) "$work/pi.img")
loops="$lb $lr"

echo "== root filesystem"
mkdir "$work/root"
mount -t ext4 "$lr" "$work/root"
r=$work/root
install -d "$r/opt/atlas/firmware" "$r/opt/atlas/esptool"
install -m 755 "$work/atlas-bench" "$r/opt/atlas/atlas-bench"
install -m 644 "$fw" "$r/opt/atlas/firmware/bridge-c3.bin"
cp -r "$esp/." "$r/opt/atlas/esptool/"
install -m 644 "$here/atlas-bench.service" "$r/etc/systemd/system/atlas-bench.service"
s=$r/etc/systemd/system
ln -sf /etc/systemd/system/atlas-bench.service "$s/multi-user.target.wants/atlas-bench.service"
rm -f "$s/multi-user.target.wants/userconfig.service"
# No login anywhere: no first-boot user dialog, no getty on the HDMI screen
# or the bridge's UART. SSH stays off (the image default).
for u in userconfig getty@tty1 serial-getty@ttyAMA0 serial-getty@serial0; do
  ln -sf /dev/null "$s/$u.service"
done
echo atlas-bench > "$r/etc/hostname"
sed -i 's/raspberrypi/atlas-bench/g' "$r/etc/hosts"
umount "$r"

echo "== boot partition"
python3 "$here/fat_edit.py" "$lb" "$here/ATLAS-BENCH.txt"
losetup -d "$lb" "$lr"
loops=""

echo "== compressing to $out"
xz -T0 -6 -c "$work/pi.img" > "$out"
ls -la "$out"
