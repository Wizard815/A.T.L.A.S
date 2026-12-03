# Agents on Atlas (MCP)

Any AI that speaks MCP can use Atlas through one tool list: FAITH, Hermes,
the phone's offline brain, Claude, a model on Argos. The idea came from
Muhammad Zulali's "Claude built my 1994 Jeep a brain" video: give the truck
an MCP server, and keep the safety rules in code and hardware, not in the
prompt.

Code: `brain/truckd/internal/mcp` (endpoint, rules, tools) and
`internal/actionlog` (the log). Try it with no truck:
`go run ./cmd/atlas-dashboard-demo` (owner key `demo-owner-key`, read key
`demo-read-key`, `-mph 40` for a truck on the road).

## Connect

`POST http://atlas.local:8080/mcp`, or the Pi's WireGuard address when away.
It is MCP's Streamable HTTP transport, plain JSON answers, no streaming.

```json
{
  "mcpServers": {
    "atlas": {
      "type": "http",
      "url": "http://atlas.local:8080/mcp",
      "headers": { "Authorization": "Bearer atl_..." }
    }
  }
}
```

Two kinds of token:

| Token | Sees | Give it to |
| --- | --- | --- |
| read | reading tools only; changing tools are not even listed | FAITH, Hermes, Mattermost bot, Overseer |
| owner (a paired phone, `atl_...`) | everything | the DASH app and its offline brain, you |

A request with a browser `Origin` that isn't Atlas's own page is refused, so a
web page can't reach the truck through someone's browser.

## Tools

Reading: `truck_status`, `weather`, `water`, `mesh_nodes`, `lights`,
`energy_check` (battery maths done by code; models get it wrong),
`action_log`.

Changing (owner token, `confirm: true`):

| Tool | Refused while moving | Allowed in mechanic mode |
| --- | --- | --- |
| `fob` `start` | yes | no |
| `fob` `lock` | no | yes |
| `fob` `unlock_driver`, `unlock_all` | no | no |
| `lights_set` | the lights' own speed locks apply | turning off only |
| `hotspot`, `share_mode` | no | turning off only |
| `emergency_mode` | no | yes |
| `sync_now` | no | yes |
| `mechanic_mode_on` | no | yes |

A truck without a module offers no tool for it.

## The rules

1. **Confirm.** Every changing tool needs `"confirm": true`, and the tool says
   to ask the owner first. A model can still set it without asking, so this is
   a nudge, not a lock. The real locks are below.
2. **Not while moving.** Start is refused above 2 mph, and also when Atlas has
   no fresh OBD2 or GPS speed ("can't tell whether the truck is moving").
   Under that, Lil_Guy refuses a start with the ignition on, and the truck's
   own remote start needs Park and a closed hood
   ([remote-start.md](remote-start.md)).
3. **Mechanic mode.** Agents may only lock and turn things off. An agent can
   turn it on but never off: that's the owner's switch on the dashboard's
   Logs page. A hidden hardware switch on Lil_Guy is planned, not built.
4. **Read tokens can't change anything,** whatever the model asks for.
5. **Everything is logged.** Every call, done or refused, with who, what and
   why, goes to the action log. Secrets in arguments are left out.

## Action log

`/srv/atlas/truckd/actions.jsonl (outside the share folder)`, one JSON line per call:

```json
{"id":"a_1796270724420_1","ts":"2026-12-03T04:05:24Z","who":"faith","role":"owner","tool":"fob","change":true,"args":{"action":"start"},"ok":false,"why":"The truck is moving (40 mph); that waits until it's parked.","ms":0}
```

- The dashboard's Logs page shows the newest eight under **Agents**.
- Sync sends unsent lines to Overseer (`POST /api/ingest?name=truck`,
  `kind: "truck_agent"`, ids `truck-a_...`), so resends are harmless. That is
  training data on how agents use the truck, refusals included.
- Lines are marked sent only after Overseer says yes. Once everything is sent
  and the file is over 8 MB, it starts over. Unsent lines are never dropped.

## What goes wrong

- **401:** no token or a wrong one. Pair a phone or make a read token.
- **A changing tool isn't listed:** you're using a read token.
- **"can't tell whether the truck is moving":** no OBD2 and no GPS fix. Start
  from the DASH app instead; it uses the fob path with its own confirm.
- **Agents can't do anything but lock:** mechanic mode is on. Turn it off on
  the dashboard.
- **The truck is asleep:** the Pi is off, so `/mcp` doesn't answer. Bluetooth
  start from the phone still works.

## Not built yet

- truckd's `main` wiring (the endpoint runs in the demo).
- The mechanic switch on Lil_Guy (a pin read at boot and on change).
- Engine tools (live data, codes) once the MCP2515 CAN board is fitted.
