# brain/truckd

The Go service on the Pi. See [docs/architecture.md](../../docs/architecture.md).

| Package | What | Status |
| --- | --- | --- |
| `internal/attitude` | pitch, roll and slip ball from the IMU; warnings; `att` frame ([docs/tilt.md](../../docs/tilt.md)) | written, tested |
| `internal/power` | which supply runs Atlas (truck, house, reserve), warnings, hours left, `power` frame | written, tested |
| `internal/mesh` | last known place of each Meshtastic node, `node` frame | written, tested |
| `internal/lights` | light channels, road-speed and parked-off rules, `lights` frame | written, tested |
| `internal/uplink` | picks the uplink (home Wi-Fi, wired, Wi-Fi, Starlink, LTE, phone), failover, metered rules ([docs/uplinks.md](../../docs/uplinks.md)) | written, tested |
| `internal/dashboard` | the page at `http://atlas.local`: status for anyone, links, mods, power, 4G data and controls, Wi-Fi, brain and logs for the owner ([docs/dashboard.md](../../docs/dashboard.md)); `cmd/atlas-dashboard-demo` runs it with made-up data | written, tested |
| `internal/water` | water tanks: scale or strips, tare, days left, `water` frame | written, tested |
| `internal/power` `Energy` | battery maths for assistants (W × h → % of a battery) | written, tested |
| `internal/weather` | sensors + Open-Meteo forecast, kept on disk, `wx` frame | written, tested |
| `internal/dashboard` | the web dashboard, including Weather and Truck Share pages | written, tested |
| `internal/mcp` | `POST /mcp` for any AI: tool list, read and owner tokens, confirm, moving-truck block, mechanic mode ([docs/agents.md](../../docs/agents.md)) | written, tested; runs in the demo |
| `internal/actionlog` | every agent call on disk, unsent lines to Overseer | written, tested |
| `internal/update` | updates from Forgejo releases: signed list (`cmd/atlas-sign`), parked on home Wi-Fi only, swap and roll back, Lil_Guy `ota` offer ([docs/updates.md](../../docs/updates.md)); `atlas-bench` uses it | written, tested |
| `internal/frame` | dash-mod v1 encoding (240-byte limit) | written |

```sh
cd brain/truckd && go test ./...
```
