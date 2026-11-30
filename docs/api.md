# truckd HTTP API

For the Atlas mod in the DASH phone app. Status stays on
MQTT (`dash/v1/atlas/*`); pairing, Share mode and commands use this API; files are
served by copyparty.

Base: `http://atlas.local:8080` on the truck Wi-Fi (Pi at `10.42.0.1`), or the
Pi's WireGuard address when away. Errors are `{"error": "what happened and what to do"}`.

## Who can call what

| Caller | Header | Can |
| --- | --- | --- |
| Guest on `Truck-Share` | none | nothing here; guests use copyparty |
| Owner (paired phone) | `Authorization: Bearer atl_...` | everything below |

Guests reach only copyparty; every truckd route returns 403 without an owner key.

## Pairing

Press the box's button: a 2 minute pairing window opens (status LED blinks).

`POST /api/pair` `{"name": "Pixel 8"}` → `{"token": "atl_...", "name": "pixel-8", "start_key": "<64 hex>"}`.
The token is shown once and the Pi stores only its hash. `start_key` is the shared
Bluetooth remote-start key (the same `BRIDGE_START_KEY` the ESP32-C3 holds); the
app keeps it in the phone's keystore. Outside the window: 403. Removing every
owner or `POST /api/start-key/rotate` makes a new key, which truckd sends to the
bridge over the UART only (`{"m":"bridge","t":"key","k":"<64 hex>"}`; the bridge
stores it in flash and answers `{"m":"bridge","t":"key","ok":1}`, or `ok` 0
with `err`).

`GET /api/owners` lists paired phones; `DELETE /api/owners/{name}` removes one.

## Status

`GET /api/status` → the latest `hi`, `obd`, `dtc`, `sync`, `wx`, `pwr`, `gps`
frames in one object, for when MQTT isn't reachable (over WireGuard).

## Truck Share

Files are served by copyparty, not truckd: listing, downloads with `Range`,
thumbnails and resumable uploads all use copyparty's own HTTP API and web page
(see [share.md](share.md)). The DASH app's Atlas mod logs in to copyparty with
the owner account for delete, move and hide.

truckd keeps only the Share controls:

| Route | Who | Does |
| --- | --- | --- |
| `POST /api/share/mode` `{"on": true, "minutes": 120}` | owner | Share mode on or off; `minutes` 0 = until turned off |
| `POST /api/tilt/level` | owner | park on flat ground first; zeroes the tilt sensor's mount offset ([tilt.md](tilt.md)) |
| `POST /api/hotspot` `{"on": true, "guests": false}` | owner | share LTE internet on the truck Wi-Fi; `guests` lets `Truck-Share` use it too. Status shows data used this month |
| `GET /api/share/qr` | owner | `{"wifi": "WIFI:T:WPA;S:Truck-Share;P:...;;", "page": "http://atlas.local:3923/", "owner": "<owner login link>"}` |

## Commands

`POST /api/cmd/fob` (owner) `{"c": "start", "nonce": "<random 16+ chars>", "exp": <unix seconds>}`

- `c` is `start`, `lock`, `unlock_driver` or `unlock_all`.
- The phone asks for a confirm before a start.
- `exp` at most 30 s ahead; each nonce works once.
- truckd sends it to the bridge on the UART (`{"m":"bridge","t":"fob","a":"start"}`),
  which checks its start rules (docs/remote-start.md), presses the fob and
  answers with a `fob` line.
- Over Bluetooth the phone talks to the bridge directly; the bridge presses
  the fob and logs it to truckd.
- The bridge's `fob` line: `{"m":"bridge","t":"fob","a":"start","via":"app|ble|schedule","ok":1,"msg":"done","ts":...}`.
  A bad action answers `{"m":"bridge","t":"fob","ok":0,"msg":"unknown action"}`
  (no `a`).
- Answers `202 {"id": "c_..."}`; the result is published on `dash/v1/atlas/cmd`:
  `{"m":"atlas","t":"cmd","id":"c_...","c":"start","ok":1,"err":""}`.

## Fob schedule

| Route | Does |
| --- | --- |
| `GET /api/fob` | last action, schedule, pauses, clock age (as last reported), shape below |
| `PUT /api/fob/schedule` `[{"days": "mon-fri", "at": "07:40", "c": "start"}]` | up to 8 entries; the bridge confirms before it answers 200 |
| `POST /api/fob/pause` `{"skip_next": true}`, `{"skip": "2026-12-04"}` or `{"until": "2026-12-28"}` | pause; `{"clear": true}` removes pauses |

`GET /api/fob` answers:

```json
{"last": {"c": "start", "at": 1795000000, "ok": 1, "err": ""},
 "schedule": [{"days": "mon-fri", "at": "07:40", "c": "start"}],
 "pauses": {"skip_next": false, "skip": ["2026-12-04"], "until": "2026-12-28"},
 "clock_age_s": 120}
```

`at` is unix seconds; `until` is `""` when not set;
`clock_age_s` is seconds since the bridge last got the time from truckd.

The fob runs off the bridge's 3.3 V, so there's no fob battery. truckd works
out `clock_age_s` from when it last sent the bridge `ts`.

### Schedule frame to the bridge

truckd turns the API's `"mon-fri"`, `"07:40"` and `"2026-12-04"` into the bridge's
own form (D.A.S.H `bridge/lib/fob_core`):

```json
{"m":"bridge","t":"sched","e":[[62,460,"start"]],"skip":0,"until":0,"off":[20261204]}
```

- `e`: up to 8 entries of `[days, minute, action]`. `days` is a bitmask, bit 0
  Sunday to bit 6 Saturday (`mon-fri` = 62). `minute` is minutes after local
  midnight (07:40 = 460).
- `skip`: 1 skips the next one. `until`: unix seconds, 0 = none. `off`: up to 4
  days as `yyyymmdd`.
- The bridge answers `{"m":"bridge","t":"sched","ok":1,"n":<entries>}`.
