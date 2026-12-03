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
| `POST /api/emergency` `{"on": true}` | owner | emergency mode: keep going below 15 % on short wakes, down to 3 % ([power.md](power.md#emergency-mode-below-15-)) |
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

## Dashboard

The page at `http://atlas.local` ([dashboard.md](dashboard.md)) uses two routes.

| Route | Who | Does |
| --- | --- | --- |
| `GET /api/dashboard` | anyone; owner sees all | `{"status": {...}}` for strangers; links, mods, power, 24 h graph, brain, `lte`, `wifi` and logs for the owner |
| `POST /api/dashboard/act` | owner | one change, checked before truckd does it (below). Answers `{"words": "done"}` or `400 {"words": "<what's wrong>"}` |

| `do` | Fields | Does |
| --- | --- | --- |
| `lte` | `on` | 4G modem on or off (off = powered down, sync waits for Wi-Fi) |
| `lte_cap` | `cap_gb` (0.1 to 1000), `day` (1 to 28) | the monthly cap and billing day |
| `hotspot` | `on` | share the uplink on the truck Wi-Fi |
| `guests_net` | `on` | `Truck-Share` guests get internet (throttled) |
| `antenna` | `antenna` | which antenna is plugged into the modem, one of `lte.antennas` |
| `diversity` | `on` | use the second LTE lead (MIMO) |
| `wifi_hidden` | `on` | hide the truck network's name |
| `wifi_show` | `minutes` (1 to 60) | show the name for a while, then hide it again |
| `wifi_pass` | `password` (8 to 63 plain characters) | new WPA2 password; never sent back |
| `sync_now`, `restart` | none | sync now; restart truckd |

Anything else is refused. The owner key goes in `Authorization: Bearer`, never
a cookie, so other pages can't send these.

## Agents (MCP)

`POST /mcp`: one tool list for any MCP client, with read and owner tokens,
confirm, a moving-truck block, mechanic mode and an action log. See
[agents.md](agents.md).

## Offline brain

Questions from DASH, S.C.R.E.E.N and voice, answered at home when home can be
reached and by the owner's phone when it can't (no LTE, or LTE kept for data).
The Pi 3B runs no model. The phone side is the DASH app
(D.A.S.H `docs/app/offline-brain.md`): Gemma 4 E2B/E4B in Termux, a lean agent
with read-only truck tools.

| Route | Who | Does |
| --- | --- | --- |
| `POST /api/ask` `{"text": "...", "from": "dash", "conv": "c1"}` | owner | ask; waits up to 60 s. `200 {"text": "...", "brain": "home", "ok": true}` |
| `GET /api/brain/next?wait=25&model=gemma-4-e4b` | owner (the phone) | long poll: `200 {"id": "q_...", "text": "...", "from": "screen", "history": [...]}`, or `204` after `wait` s (at most 30) |
| `POST /api/ask/voice?from=screen&conv=c1` (body: a 16 kHz mono WAV, 2 MB at most) | owner | a spoken question; answered like `/api/ask`, plus `"heard": "what the phone made of it"` |
| `GET /api/brain/audio/{id}` | owner (the phone) | the recording of a spoken question (`audio/wav`), until it's answered |
| `POST /api/brain/answer` `{"id": "q_...", "text": "...", "ok": true, "tools": ["engine_codes"], "heard": "..."}` | owner (the phone) | the answer; `204`, or `404` for an unknown or late id |

`from` is `dash`, `screen`, `voice` or `phone`; it tells the brain how to answer
(two short sentences on a screen, spoken words for voice). `conv` is optional:
truckd keeps the last 6 messages of each `from` + `conv` for 30 minutes and
sends them as `history` (`[{"role": "user"|"assistant", "content": "..."}]`).
A spoken question comes to the phone with `"text": ""` and `"audio": true`;
the phone fetches the recording and transcribes it with Whisper on the phone.

Which brain answers:

1. **The phone**, when a phone polled `/api/brain/next` in the last 60 s.
   truckd queues the question for it and waits for the answer. The DASH app
   picks the brain itself: home (Argos), its own model, then the cloud
   (OpenRouter) over 4G if the owner allowed it.
2. **Home**, when `brain.home_url` is set and answers within 5 s: an
   OpenAI-compatible chat endpoint (FAITH's `/v1/chat/completions` with a
   `faith token` for the truck, or Argos). With `brain.home_over_lte: false`,
   home is used only on home Wi-Fi, never over LTE. A question is a few KB.
3. **Cloud**, only when `brain.cloud_url` is set (https only) and the 4G data
   is under 95 % of the cap: an OpenAI-style API such as OpenRouter, with the key
   from `brain.cloud_key_env`. Off by default. It gets no position, mesh or
   family data, just the question and the truck readings the question needs.
   A question is a few KB, and it shows on the 4G page as "brain (cloud)".
4. **Nobody**: `503 {"error": "No brain right now: home can't be reached and no phone is answering. Turn on Offline truck brain in the DASH app."}`.

```yaml
brain:
  home_url: http://argos.lan:8080/v1
  home_over_lte: true
  cloud_url: ""                 # e.g. https://openrouter.ai/api/v1; empty = off
  cloud_key_env: ATLAS_CLOUD_KEY
  cloud_model: google/gemma-4-26b-a4b-it
```

A phone answer with `ok: false` (its model is still loading, say) is passed on
as `200 {"ok": false, "text": "<its words>"}`. The phone's brain only looks:
its tools read reports and fob status; lock, unlock and start stay owner
buttons. `GET /api/status` adds `"brain": {"phone": "pixel-8", "model":
"gemma-4-e4b", "seen_s": 3}` while a phone is polling.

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
