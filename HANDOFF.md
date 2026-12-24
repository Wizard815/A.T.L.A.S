# Handoff: A.T.L.A.S

For any model or person picking this repo up without the earlier chats. Written 2026-12-24. Code and docs in this repo win over this page when they differ.

The truck system: a Pi brain, an ESP32 sister board, radios and power.

## Read first
- `docs/start-here.md`, `docs/system-map.md`, `docs/api.md`, `docs/power.md`.
- Handoff share: `memory/truck-and-dash.md`, `threads/electronics-parts.md`.

## Where things stand
- `truckd` and the dashboard are built and tested with fakes. Nothing is confirmed on the truck.
- Signed self-updates are on `main`, not installed on the Pi.

## Next steps
- Bench test the Pi with the bench image, then the sister board.
- Port the fob code to the new sister board when it arrives.

## Build and check
- `cd brain/truckd && go test ./...`.

## Don't
- Don't let anything start the engine while moving.
- Don't remove the confirm step on tools that change something.
- Don't put addresses, hostnames, logins, people's names or keys in this repo. Secrets live in environment files on the servers; docs name the variable only.
- Don't deploy, restart or change live settings without Wizard's OK. Tag the running image first so there is a way back.

## The rest of the notes
The full handoff (all systems, live paths, per-topic notes, project memory) is on the homelab NAS share: `HomeLab/handoff/START-HERE.md`. It isn't in this repo because it holds private details.
