# Remote start, lock and unlock (the fob on the bridge)

A spare key fob is wired to the bridge, the always-on ESP32 next to the Pi.
The bridge presses its buttons, keeps the schedule and checks the start rules
itself, so starts work with the Pi off, no signal and no phone. One board, one
power feed; there's no separate fob module. Wiring is in
[modules/fob](../modules/fob/README.md), the firmware in D.A.S.H `bridge/`
(`docs/mods/atlas.md`, "The fob").

The truck's own remote start does the starting, so its safety checks (in Park,
hood closed, shuts off after its run time) stay in charge.

## What it does

| Action | Fob presses |
| --- | --- |
| Start | lock, then hold remote start about 4 s (GM's sequence) |
| Lock | lock once |
| Unlock driver | unlock once |
| Unlock all doors | unlock twice (the truck's default; check "Remote unlock" in the truck's settings) |

## Schedule

The schedule lives on the bridge (in flash), so it runs with the Pi off.

- Up to 8 entries: days of the week, local time, action.
- **Pause:** skip the next one, skip up to 4 dates (days off), or pause
  everything until a date (vacation). Set from the app the night before.
- Set from the DASH phone app or the DASH device (Atlas mod) while the Pi is
  on. truckd passes it to the bridge over the UART, which stores it and
  answers.
- Later: Home Assistant can add skip dates from your calendar the next time
  the truck syncs.

## Manual commands

| From | Path | Delay |
| --- | --- | --- |
| DASH phone app on the truck Wi-Fi, or over LTE/home | truckd API, then the UART to the bridge | about 1 s, plus the press |
| DASH device in the cab ("Fob" page) | truckd HTTP API with its own owner token (`DASH_ATLAS_OWNER_TOKEN`), so a spoofed ESP-NOW frame can never start the truck | about 1 s |
| Phone near the truck, Pi off | signed Bluetooth to the bridge, which presses the fob itself | a few seconds to find it, then about 6 s |
| Schedule | the bridge on its own | none |

Every manual start needs a confirm on the phone or a long press on DASH.

## Time

- The Pi sets its clock from NTP whenever it has LTE or home Wi-Fi (chrony).
- truckd's frames carry the time; the bridge sets its clock from them and
  writes it to a DS3231 clock chip. The ESP32's own clock drifts minutes a day
  in deep sleep and is lost with power; the DS3231 drifts about a minute a
  year and has its own coin cell.
- Schedule times are local: `BRIDGE_TZ` holds the time zone, with daylight
  saving.
- Without a DS3231 the schedule waits after a power loss until truckd sets
  the clock again.

## Rules the bridge enforces

These live on the bridge, since it often acts while the Pi is off. Tested in
D.A.S.H `bridge/test/test_fob`.

- **Never a scheduled start in a closed garage.** While a home Wi-Fi name is in
  range, scheduled starts don't run unless `BRIDGE_HOME_IS_OUTSIDE` is 1.
  Carbon monoxide in an attached garage can kill. A start you press on the
  phone isn't stopped by this rule: you're there.
- No start with the ignition on (ACC sense), or within 10 minutes of the last.
- At most 3 scheduled starts a day.
- Lock and unlock always go through.
- Every action, done or refused, is logged with its reason (schedule, app,
  ble) and sent to truckd, then Overseer and Home Assistant. Actions while the
  Pi is off wait in the bridge (the last 4).

## Garage door (later)

At home, before a scheduled start, the bridge could join the home Wi-Fi and
ask Home Assistant to open the garage (MQTT `atlas/fob/garage`), and only
start once HA says it's open. Not built: until then, the home rule above
applies.

## Bluetooth from the phone

The bridge listens while the Pi is off (about 5 mA on a C3: it wakes every
6 s and listens for 1.5 s). Expect about 30 to 100 m to a phone.

- The phone signs `remote_start|<nonce>|<exp>` with the start key it got at
  pairing. The bridge refuses bad signatures, repeated nonces (last 8), more
  than one start a minute, and `exp` more than 120 s ahead or in the past.
- Then the start rules above, then the press. The phone sees `ok: start done`
  or `refused: <why>`.

## Power

The bridge with the fob runs from an always-on fused 5 V feed (truck battery
or the reserve battery's always-on 3.3 V buck), not the Pi's switched output. On a C3
SuperMini it averages about 5 mA with Bluetooth listening, about 3.6 Ah a
month. A classic ESP32 dev board adds about 10 mA of its own.
