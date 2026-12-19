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
- **Lil_Guy firmware:** truckd sends it to the bridge over the UART, the
  same wire it already talks on, so no Wi-Fi is needed:
  1. `{"m":"bridge","t":"ota","p":"bridge-c3","v":"v0.3.0","size":N,"sha":"<64 hex>"}`
  2. `{"m":"bridge","t":"otad","o":<offset>,"d":"<base64 of up to 128 bytes>"}`, one at a time.
  3. The bridge answers each with `{"m":"bridge","t":"ota","ok":1,"next":<bytes so far>}`,
     or `ok` 0 with `err`. A lost line is sent again after 3 s; a wrong offset
     just gets `next` again.
  4. The image goes into the bridge's spare OTA slot. Only when every byte is
     in and the SHA-256 matches does it switch slots, answer `"done":1` and
     restart. Anything else leaves the old firmware running.

  About 1 MB takes 4 to 5 minutes at 115200. The bridge doesn't ask the Pi to
  shut down while an update runs, and gives up after 30 s of silence.
  The file is the app image (`bridge-c3-ota.bin`, PlatformIO's
  `firmware.bin`), not the merged image Flash writes at 0x0.

  **What goes wrong:** there is no automatic rollback on the ESP. If new
  firmware boots but is broken, flash it by hand (Flash on the bench page,
  BOOT held). A bridge with firmware from before this doesn't answer `ota`;
  flash it by hand once.

## Setting it up

1. Make the key once: `go run ./cmd/atlas-sign keygen` in `brain/truckd`.
   It prints `ATLAS_UPDATE_KEY` (public) and `ATLAS_SIGN_KEY` (secret).
2. On Forgejo, add repo secrets `ATLAS_SIGN_KEY` and `FORGE_TOKEN` (a token
   that can write releases). Back up `ATLAS_SIGN_KEY`: a new key means every
   truck needs the new public key by hand.
3. On the Pi, put `ATLAS_UPDATE_KEY=...` in `/opt/atlas/update.env`. For a
   private repo, add `ATLAS_FORGE_TOKEN=` with a read-only token.
4. Tag a release: `git tag v0.3.0 && git push forge v0.3.0`.
   `.forgejo/workflows/release.yml` tests, builds `atlas-bench-linux-arm64`
   and the bridge firmware from D.A.S.H `bridge/` (`bridge-c3-ota.bin`), signs
   both and publishes the release. `FORGE_TOKEN` must be able to read D.A.S.H.

Flags: `-update-forge` (empty turns updates off), `-update-repo`
(default `Wizard815/A.T.L.A.S`), `-update-every` (default 6 h).

## What goes wrong

- **"no update key set":** `update.env` is missing or the key is wrong.
- **"bad signature":** the release was signed with another key, or by hand
  without `atlas-sign`.
- **"not found":** no release yet, or the repo is private and there's no token.
- **It keeps putting the old one back:** the new version crashes on start.
  Look at `journalctl -u atlas-bench`. State is in `/opt/atlas/update.json`.
