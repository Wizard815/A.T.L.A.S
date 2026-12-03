# Atlas in Mattermost

Wizard's AI stack already lives in Mattermost (FAITH's bot, F.A.I.T.H
`docs/mattermost.md`), so Atlas joins it too, as its own bot `atlas`.

| Chat | Who | What Atlas does there |
| --- | --- | --- |
| `~truck` (private channel) | the owner(s) | alerts (alarm, tilt, low battery, The_Juice taking over, 4G at 80 % and 95 %), trip start and end, "synced home", a daily line while the truck is out |
| DM with the owner | the owner | ask the truck in words ("battery?", "how much 4G is left?", "where's the truck?"); answers come from the truck brain (phone, home or cloud, [api.md](api.md) "Offline brain") |
| `~faith-family` | the family | nothing by default. With `mattermost.family_trips: true`, one line when a trip starts and ends, without the position |

## What it may change

- From the DM only, and only for owners in `mattermost.owners` (Mattermost user
  ids, not names): hotspot on/off, 4G on/off, sync now, lights off. Atlas
  repeats the change and waits for **yes**, like FAITH.
- Start, lock and unlock never run from Mattermost. They stay buttons in the
  DASH app.
- Anyone else who messages the bot gets "This truck only answers its owner".

## Over 4G and with no signal

- Atlas posts through the bot's REST API (`POST /api/v4/posts`); a post is
  about 1 KB. It doesn't keep a WebSocket open over a metered link; it checks
  the DM for questions once a minute instead, and stops checking (posting
  alerts only) once the link's cap is at 80 %.
- With no internet, posts wait in truckd's queue and go out when a link comes
  back, marked with the time they happened. Alarms also go over Meshtastic.
- The Mattermost server must be reachable from the truck: over WireGuard to
  home (`http://mattermost.lan:8065`), or its public address.

## Settings

```yaml
mattermost:
  url: http://mattermost.lan:8065
  token_env: ATLAS_MM_TOKEN      # the atlas bot's token; never in the file
  team: home
  channel: truck
  owners: [abc123userid]         # Mattermost user ids allowed to change things
  family_trips: false
```

What goes wrong:

- "Atlas isn't posting": the truck has no route home and the server isn't
  public. Posts are queued; check the dashboard's Links page.
- Answers about readings are slow on 4G: the brain may be the phone's model,
  which takes a few seconds ([D.A.S.H docs/app/offline-brain.md]).
