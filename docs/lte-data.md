# LTE data budget

The modem is a Quectel EC25-AF (Verizon-certified) on a bundled dedicated
hotspot line. truckd counts every byte and keeps Atlas under the cap you set:
**10 GB a month** for Wizard's line (set it to your plan's high-speed data, a
little under). Change it any time on the dashboard's 4G page.

Atlas works without a modem too: everything on the truck network keeps going,
and internet comes from the phone's hotspot, Bluetooth tethering, home Wi-Fi
or Starlink ([uplinks.md](uplinks.md)). The 4G page then says "No 4G modem".

## What goes over LTE

| Data | Over LTE | Size |
| --- | --- | --- |
| Frames, events, heartbeat, `pwr`, `gps`, `wx` | yes | a few MB a month |
| Logs, GPX tracks, trip summaries | yes, compressed | tens of MB a month |
| OBD2 history | yes, batched every 15 min | small |
| Photo thumbnails (so HA's travel book shows the trip) | yes, if under 70 % | about 50 KB each |
| Full photos and video | no, held for home Wi-Fi | |
| Guest Truck-Share internet | only if the owner turns it on, throttled | see below |
| OS and container updates | no, home Wi-Fi only | |

## Counting

- truckd reads the modem interface's byte counters (`wwan0`) every minute and
  keeps a monthly total on the SSD, so it survives reboots.
- The month resets on the plan's billing day (`lte.billing_day`, default 1).
- `GET /api/status` and the `sync` frame show `lte_used` and `lte_cap` so DASH and
  HA can show them. HA gets a sensor `sensor.atlas_lte_used`.
- The carrier's count can differ slightly from the modem's, so set the cap a
  little under the plan (10 GB on a 15 GB plan leaves plenty).
- The 4G page shows the month's use against the cap, an estimate for the month's
  end at the current rate, what used it (sync, thumbnails, owner hotspot,
  guests, cloud brain) and each day of the last 30.

## Limits

| Used | What truckd does |
| --- | --- |
| under 70 % | everything in the table above |
| 70 % | stop thumbnails; guest internet drops to 1 Mbit/s |
| 80 % (8 GB on a 10 GB cap) | warning to the phone, DASH and HA; guest internet off |
| 95 % | only frames, events and heartbeat; owner hotspot still works, with a warning |
| 100 % of the cap | LTE off for sync except alarms (about 1 KB each) until the month resets |

Guest internet, when the owner allows it: each guest device gets 2 Mbit/s and
200 MB a day (`tc` on the Truck-Share interface), and video streaming sites
can't be blocked reliably, so the caps do the work.

## Settings

```yaml
lte:
  apn: vzwinternet
  cap_gb: 10          # the 4G page changes it
  plan_gb: 15         # shown for reference
  billing_day: 1
  warn_percent: 80
  guest:
    allowed: false
    mbit: 2
    mb_per_day: 200
```

## Controls (dashboard, 4G page)

| Control | Does |
| --- | --- |
| 4G on/off | powers the modem down (AT+CFUN=0). Sync waits for Wi-Fi; alarms go by Meshtastic |
| Monthly cap, billing day | the limits above follow the new cap at once |
| Hotspot | shares the uplink on the truck Wi-Fi |
| Guests get internet | `Truck-Share` guests too, at 2 Mbit/s and 200 MB a day each |
| Antenna | which antenna is on the modem's cable: roof (2-in-1), camp mast, or the modem's stubs. Swap the cable at the box, then pick it here; truckd logs signal before and after, so you can compare |
| Second lead (MIMO) | uses both LTE leads (AT+QCFG="divctl"). Leave it on unless a lead is unplugged |
| Signal | bars from RSRP: 4 above -90 dBm, 3 to -100, 2 to -110, 1 to -120 |

What goes wrong:

- A dedicated hotspot line may be tied to the carrier's hotspot device. Ask the
  carrier to move the line to the SIM in the modem (give them the modem's IMEI);
  the EC25-AF is on Verizon's certified list.
- Phones on the truck Wi-Fi do background updates and photo backups. With guest
  internet on, these eat the budget first; that's why the per-device caps exist.
- "Unlimited" plans slow down after their high-speed data; truckd doesn't see
  that, so keep the cap at the plan's high-speed amount.
