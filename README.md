# A.T.L.A.S: Adventure Tech: Link, Archive, Sync

[![License: PolyForm Shield 1.0.0](https://img.shields.io/badge/license-PolyForm%20Shield%201.0.0-blue)](LICENSE)

A small homelab that lives in the truck. A Raspberry Pi 3B sleeps fully off while
parked, wakes to look for home, and syncs the trip to the home lab: records into
Overseer, files to Unraid, live state into Home Assistant. While driving or in
Share mode it runs the truck's own Wi-Fi, a guest photo and video share, GPS,
weather and OBD2.

Design plan: https://claude.ai/artifact/9NbqhnBu763WGw4LTWEkMh

## Parts of the system

| Part | What | Status |
| --- | --- | --- |
| Brain | Pi 3B+ (owned) + Atlas carrier HAT (bridge ESP32-C3 switches power), mSATA SSD, two Wi-Fi radios, USB LTE modem | planned |
| `truckd` | Go service on the Pi: store, sync, API, GPIO | planned |
| OBD2 | MeatPi WiCAN (bought), or the DIY ESP32 in `modules/obd2` | planned |
| Home scanner | ESP32-C3 that scans for home Wi-Fi while the Pi is off and wakes it; also the ESP-NOW bridge for DASH (firmware lives in D.A.S.H) | planned |
| Meshtastic | RAK4631 on USB, runs on its own | planned |
| Fob | a spare fob wired to the bridge ESP32: scheduled and manual start, lock, unlock (`modules/fob`) | firmware written, untested |
| Truck Share | copyparty on the Pi: guests browse, play and upload, can't delete; owner tools in the DASH app's Atlas mod | planned |
| Overland modules | ESP32 modules (power, water, fridge, level, loads, camp watch) | later |
| Atlas Lite, Atlas-PAC | a one-Pi Atlas; the packs: S.A.R.G.E (Wizard's Pi Zero 2 W admin pack with 4G, Meshtastic and HaLow) and G.R.U.N.T (friends' ESP32 handhelds) ([docs/editions.md](docs/editions.md)) | planned |

## Layout

```
docs/        start-here, editions, mattermost, system-map, uplinks, dashboard, agents, architecture, power, sync, protocol, api, share, remote-start, tilt, home-assistant, mods, security, antennas, lte-data, parts, updates
protocol/    message envelope schema (C header and Go types generated from it)
brain/
  truckd/    Go service
  os/        Pi setup scripts: power and awake pins, USB boot, Wi-Fi radios, WireGuard
modules/
  lib/       shared ESP32 library: ring log, MQTT, pairing, OTA
  obd2/      WiCAN config and DIY ESP32 firmware
hardware/    wiring and enclosure notes
home/        Overseer token, Home Assistant package, Unraid share, mesh gateway
```

## Connects to

- **Overseer**: `POST /api/ingest?name=truck`, record ids `truck:<module>:<seq>`.
- **Mattermost**: the `atlas` bot posts alerts to `~truck` and answers the owner's questions in a DM ([docs/mattermost.md](docs/mattermost.md)).
- **Home Assistant**: MQTT bridge with discovery; car care and travel book package.
- **Unraid**: trip and share files to the home copyparty (WebDAV) under `trips/<date>-<name>/`.
- **D.A.S.H**: the Atlas mod, `dash/v1/atlas/<type>` (spec in D.A.S.H `docs/mods/atlas-protocol.md`).
- **DASH phone app**: the Atlas mod is the phone app (owner tools, remote start with a confirm), built against [docs/api.md](docs/api.md). No separate Atlas app.
- **[S.C.R.E.E.N](https://github.com/Wizard815/S.C.R.E.E.N)**: the in-dash touchscreen, on the same API and MQTT with its own owner key; its Ask FAITH tab uses `POST /api/ask`.
- **FAITH**: can ask for a Yes on remote start when home.
- **Any MCP client** (FAITH, Hermes, the phone's offline brain, Claude): `POST /mcp` with a read or owner token; every call is logged and synced to Overseer ([docs/agents.md](docs/agents.md)).
- **Forgejo**: Atlas updates itself from this repo's signed releases, only parked on home Wi-Fi or a cable ([docs/updates.md](docs/updates.md)).

## License

A.T.L.A.S is source-available under the
[PolyForm Shield License 1.0.0](LICENSE). You can read, run, change and share
it for free, including at work. You can't sell it or offer it as a competing
product or hosted service without permission: open an issue titled
"License request" to ask. [docs/LICENSING.md](docs/LICENSING.md) explains it
in plain English. Versions published before the switch stay under MIT.
