# Automatic sync from Plex or Silo

Tickarr can mark what you watch in Plex or in Silo as watched in your list, every 15 minutes, without
anyone signing in through Plex. Both syncs are **off by default**: they start only once their settings
are in `data/watcharr.json`, and they only read: nothing is ever written back to Plex or Silo.

What a viewing changes is the same for both:

- an episode or a movie seen is marked watched, with its date (a movie planned again for a rewatch
  after that date stays planned);
- a season is finished when all its aired episodes are seen;
- a show you had not started moves to *Watching*. A show is never set to *Finished* by a sync: a new
  season would leave it there;
- anything you removed from your list is never brought back.

Each pass can report to an [Uptime Kuma](https://github.com/louislam/uptime-kuma) push monitor (optional
`*_PUSH_URL`): `status=up` when it went through, `status=down` with the reason otherwise. A silent sync
looks the same as one with nothing new, so this is the way to know it still runs.

Edit `watcharr.json` with the server stopped, then start it again.

## Plex

```json
{
  "PLEX_HOST": "http://plex:32400",
  "PLEX_SYNC_TOKEN": "<token of the Plex server owner>",
  "PLEX_SYNC_PUSH_URL": "https://kuma.example/api/push/<id>?msg=OK"
}
```

- `PLEX_SYNC_TOKEN` is the **owner's** account token (see Plex's support article *Finding an
  authentication token*). It is a secret: the settings API never returns it.
- Each user then picks which Plex account is theirs, in **Me → Plex** of the mobile interface (`/m`). Any user can, local accounts
  included.
- Plex history only records plays. Items marked watched by hand are also read, but only for the owner's
  account.

## Silo

```json
{
  "SILO_HOST": "http://silo:8090",
  "SILO_SYNC_API_KEY": "<API key of a Silo admin account>",
  "SILO_SYNC_PUSH_URL": "https://kuma.example/api/push/<id>?msg=OK",
  "SILO_SYNC_USERS": {
    "alice": { "ProfileID": "<profile of the key's own account>" },
    "bob": { "UserID": "2", "Since": "2026-11-08T17:42:00Z" }
  }
}
```

- Keys of `SILO_SYNC_USERS` are Tickarr user names. Give each exactly one source:
  - `ProfileID`, a profile of the API key's own account: its progress is read, plays and items marked
    watched by hand alike;
  - `UserID`, another Silo account: only its completed plays are read, from the admin playback history.
- `Since` (optional) ignores what Silo dates before it, for example a history import whose items all
  carry the date of the import.
- The API key is a secret: the settings API never returns it.
