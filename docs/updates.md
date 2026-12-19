# Updates

Atlas updates itself from the Forgejo releases of this repo. Phones use
Obtainium for their apps; this is the same idea for the Pi and Lil_Guy.

## When it runs

Only when all of these are true. Otherwise it waits and says why.

- The truck is parked.
- The uplink is home Wi-Fi or a cable. Never LTE, the phone or the mesh, even
  if someone marks LTE as unmetered.
- The reserve battery is at 50 % or more, or Atlas is on house power.

The bench (`atlas-bench`) counts as parked at home on house power.

## What it checks

1. `GET /api/v1/repos/<owner>/<repo>/releases/latest` on the forge. Drafts,
   pre-releases, older versions and versions that were rolled back are
   skipped.
2. The release must carry `SHA256SUMS` and `SHA256SUMS.sig`. The signature
   must match the Atlas update key (`ATLAS_UPDATE_KEY`). No key, no updates.
3. Each file Atlas uses must be in that list and match its SHA-256. Files
   must come from the forge's own address; a release can't point elsewhere.
   The read token (if any) only goes to the forge.

## Installing

- **Pi program:** the new file goes next to the old one, the old one becomes
  `.old`, and Atlas restarts (systemd starts the new one). If the new one
  doesn't stay up for 2 minutes over 2 starts, Atlas puts the `.old` one back
  and never tries that version again.
- **Lil_Guy firmware:** the file is staged. truckd offers it to the bridge
  over the UART with an `ota` frame:
  `{"m":"bridge","t":"ota","p":"lilguy","v":"v0.3.0","url":"http://10.42.0.1:8080/fw/lilguy.bin","sha":"<64 hex>"}`.
  The bridge downloads it over the truck Wi-Fi, checks `sha`, writes its spare
  OTA slot and boots it.
  **Not built yet:** the bridge firmware lives in D.A.S.H (`bridge/`) and
  doesn't answer `ota`. On the bench, press Flash on the page (BOOT held).

## Setting it up

1. Make the key once: `go run ./cmd/atlas-sign keygen` in `brain/truckd`.
   It prints `ATLAS_UPDATE_KEY` (public) and `ATLAS_SIGN_KEY` (secret).
2. On Forgejo, add repo secrets `ATLAS_SIGN_KEY` and `FORGE_TOKEN` (a token
   that can write releases). Back up `ATLAS_SIGN_KEY`: a new key means every
   truck needs the new public key by hand.
3. On the Pi, put `ATLAS_UPDATE_KEY=...` in `/opt/atlas/update.env`. For a
   private repo, add `ATLAS_FORGE_TOKEN=` with a read-only token.
4. Tag a release: `git tag v0.3.0 && git push forge v0.3.0`.
   `.forgejo/workflows/release.yml` tests, builds `atlas-bench-linux-arm64`,
   signs it and publishes the release.

Flags: `-update-forge` (empty turns updates off), `-update-repo`
(default `Wizard815/A.T.L.A.S`), `-update-every` (default 6 h).

## What goes wrong

- **"no update key set":** `update.env` is missing or the key is wrong.
- **"bad signature":** the release was signed with another key, or by hand
  without `atlas-sign`.
- **"not found":** no release yet, or the repo is private and there's no token.
- **It keeps putting the old one back:** the new version crashes on start.
  Look at `journalctl -u atlas-bench`. State is in `/opt/atlas/update.json`.
