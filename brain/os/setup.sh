#!/usr/bin/env bash
# Atlas first-build setup for a Raspberry Pi 3B/3B+ on Raspberry Pi OS Lite
# (64-bit, Bookworm or newer). Run on the Pi, from a clone of this repo:
#
#   sudo brain/os/setup.sh                # UART, awake pin, Mosquitto, Truck Share
#   sudo brain/os/setup.sh --data /dev/sda1   # also keep share files on a USB stick
#
# Safe to run again: it keeps passwords it already made.
# What it does and how to check it: brain/os/README.md.
set -euo pipefail

COPYPARTY_VERSION=1.20.26 # pinned; check the release is 2+ weeks old before bumping
AWAKE_GPIO=23             # header pin 16: high while the Pi runs, low at power-off
DATA_DEV=""

while [ $# -gt 0 ]; do
  case "$1" in
    --data) DATA_DEV="${2:?--data needs a device, e.g. /dev/sda1}"; shift 2 ;;
    -h|--help) sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option: $1 (try --help)" >&2; exit 2 ;;
  esac
done

[ "$(id -u)" = 0 ] || { echo "Run with sudo: sudo $0" >&2; exit 1; }
REPO="$(cd "$(dirname "$0")/../.." && pwd)"
BOOT=/boot/firmware
[ -f "$BOOT/config.txt" ] || BOOT=/boot
CONFIG="$BOOT/config.txt"
CMDLINE="$BOOT/cmdline.txt"
[ -f "$CONFIG" ] || { echo "Can't find config.txt in /boot/firmware or /boot. Is this Raspberry Pi OS?" >&2; exit 1; }

say() { printf '\n== %s\n' "$*"; }
need_reboot=0

# Adds a line to config.txt under an [all] section once.
config_line() {
  grep -qxF "$1" "$CONFIG" && return 0
  if ! grep -q '^# atlas$' "$CONFIG"; then printf '\n[all]\n# atlas\n' >>"$CONFIG"; fi
  echo "$1" >>"$CONFIG"
  need_reboot=1
}

say "UART for the ESP32 bridge (/dev/ttyAMA0, 115200)"
config_line "enable_uart=1"
config_line "dtoverlay=miniuart-bt"
# Awake pin: gpio-poweroff with active_low holds it high from boot and drops
# it at power-off, so the bridge knows when the Pi is gone.
config_line "dtoverlay=gpio-poweroff,gpiopin=${AWAKE_GPIO},active_low=1"
if grep -q 'console=serial0,[0-9]*' "$CMDLINE"; then
  sed -i 's/console=serial0,[0-9]* //' "$CMDLINE"
  need_reboot=1
fi
systemctl disable --now serial-getty@ttyAMA0.service serial-getty@serial0.service 2>/dev/null || true

say "Packages"
apt-get update -q
apt-get install -y -q mosquitto mosquitto-clients python3 python3-venv python3-pil \
  avahi-daemon git

say "Data folder /srv/atlas"
id atlas >/dev/null 2>&1 || useradd --system --home /srv/atlas --shell /usr/sbin/nologin atlas
usermod -aG dialout atlas
mkdir -p /srv/atlas
if [ -n "$DATA_DEV" ]; then
  uuid="$(blkid -s UUID -o value "$DATA_DEV")" || { echo "No file system on $DATA_DEV. Format it first (sudo mkfs.ext4 $DATA_DEV)." >&2; exit 1; }
  if ! grep -q "UUID=$uuid" /etc/fstab; then
    echo "UUID=$uuid /srv/atlas auto defaults,noatime,nofail 0 2" >>/etc/fstab
  fi
  systemctl daemon-reload
  mountpoint -q /srv/atlas || mount /srv/atlas
fi
mkdir -p /srv/atlas/share/{drop,private,dash}
chown -R atlas:atlas /srv/atlas

say "Passwords (/etc/atlas, root only)"
install -d -m 700 /etc/atlas
pw() { tr -dc 'A-Za-z0-9' </dev/urandom | head -c 20; }
SECRETS=/etc/atlas/passwords
if [ ! -f "$SECRETS" ]; then
  (
    umask 077
    {
      echo "OWNER_PW=$(pw)"
      echo "DASH_PW=$(pw)"
      echo "MQTT_PW=$(pw)"
    } >"$SECRETS"
  )
fi
# shellcheck disable=SC1090
. "$SECRETS"

say "Mosquitto on :1883 (login: atlas)"
mosquitto_passwd -b -c /etc/mosquitto/atlas.passwd atlas "$MQTT_PW"
chown root:mosquitto /etc/mosquitto/atlas.passwd
chmod 640 /etc/mosquitto/atlas.passwd
cat >/etc/mosquitto/conf.d/atlas.conf <<'EOF'
# Atlas: truckd and DASH on the truck network. No anonymous logins.
listener 1883
allow_anonymous false
password_file /etc/mosquitto/atlas.passwd
EOF
systemctl enable mosquitto
systemctl restart mosquitto

say "Truck Share (copyparty $COPYPARTY_VERSION on :3923)"
if [ ! -x /opt/copyparty/bin/copyparty ] || ! /opt/copyparty/bin/pip show copyparty 2>/dev/null | grep -qx "Version: $COPYPARTY_VERSION"; then
  python3 -m venv --system-site-packages /opt/copyparty
  /opt/copyparty/bin/pip install -q "copyparty==$COPYPARTY_VERSION"
fi
install -m 644 "$REPO/brain/copyparty.conf" /etc/atlas/copyparty.conf
(
  umask 077
  cat >/etc/atlas/copyparty-accounts.conf <<EOF
[accounts]
  owner: $OWNER_PW
  dash: $DASH_PW
EOF
)
chown root:atlas /etc/atlas /etc/atlas/copyparty-accounts.conf /etc/atlas/copyparty.conf
chmod 750 /etc/atlas
chmod 640 /etc/atlas/copyparty-accounts.conf
mkdir -p /srv/atlas/.hist
chown atlas:atlas /srv/atlas/.hist
cat >/etc/systemd/system/atlas-share.service <<'EOF'
[Unit]
Description=Atlas Truck Share (copyparty)
After=network-online.target local-fs.target
Wants=network-online.target

[Service]
User=atlas
Group=atlas
ExecStart=/opt/copyparty/bin/copyparty -c /etc/atlas/copyparty.conf --hist /srv/atlas/.hist
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable atlas-share
systemctl restart atlas-share

say "Done"
host="$(hostname).local"
cat <<EOF
Truck Share:  http://$host:3923   (owner login: owner / see below)
MQTT:         $host:1883, user atlas
Passwords:    sudo cat $SECRETS
UART:         /dev/ttyAMA0 to the ESP32 bridge
Awake pin:    GPIO$AWAKE_GPIO (header pin 16)
EOF
if [ "$need_reboot" = 1 ]; then
  echo
  echo "Boot settings changed. Reboot now: sudo reboot"
fi
