<h1 align="center">Tickarr</h1>
<p align="center"><img src="./static/logo-col.png" alt="Tickarr logo" width="160" /></p>

<p align="center">
  <a href="https://github.com/tdebuilt/tickarr/releases/latest"><img src="https://img.shields.io/github/v/release/tdebuilt/tickarr?style=for-the-badge" alt="Latest release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/tdebuilt/tickarr?style=for-the-badge" alt="License: GPL-3.0" /></a>
</p>

A self-hosted list of the movies and TV shows you watch: add what you plan to see, tick episodes and
films as you go, rate them and see what airs next. Tickarr is a fork of
[Watcharr](https://github.com/sbondCo/Watcharr) and keeps all of it (movies, shows, anime, games with
IGDB, imports, the Jellyfin webhook, sign-in with Jellyfin, Emby or Plex, multiple users, proxy
authentication).

What Tickarr adds:

- **A mobile interface** at `/m`, built for the phone: your list in two tabs (to watch, up to date),
  search inside your own list, sort and filters, a browse grid to add titles, an airing schedule, show,
  movie and person pages with trailers, resume at the last season you opened, and imports.
- **English and French throughout**: the classic interface, the mobile interface, the handbook, and
  titles and overviews from TMDB in your language. The language follows each user's settings.
- **Automatic sync from Plex or Silo** (optional, off by default): what you watch there is marked as
  watched in your list every 15 minutes. Read only: nothing is written back. See
  [`docs/sync.md`](docs/sync.md).

<p>
  <img src="docs/images/mobile-list.png" alt="Your shows, with the next episode to watch" width="240">
  <img src="docs/images/mobile-add.png" alt="Browse grid to add titles" width="240">
  <img src="docs/images/mobile-schedule.png" alt="Airing schedule" width="240">
</p>

The mobile interface, with invented titles.

## Install

Tickarr runs as a single container and keeps everything (database and cache) in `./data`.

```yaml
services:
  tickarr:
    image: ghcr.io/tdebuilt/tickarr:latest
    container_name: tickarr
    ports:
      - 3080:3080
    volumes:
      - ./data:/data
    restart: unless-stopped
```

Run `docker compose up -d`, open `http://<host>:3080` and create the admin account. Pin a version tag
(for example `ghcr.io/tdebuilt/tickarr:v1.0.2`) rather than `latest` if you want to choose when to update.
Images are built for `linux/amd64` and `linux/arm64`.

Server settings (TMDB key, IGDB, Jellyfin, proxy authentication, …) are the same as Watcharr's: see the
[Watcharr documentation](https://watcharr.app/docs/category/installation). On a phone, open `/m`, then add
it to the home screen.

### Coming from Watcharr

Tickarr reads the `data` folder of Watcharr 4.5.1 or older as it is: stop Watcharr, back up `data`, point Tickarr at the same
folder and start it. Its migrations run on first start, so keep the backup if you may go back. You can also
move through an export: export your list from Watcharr, then pick **Watcharr Export** in Tickarr's import
page.

## Build from source

```sh
docker build -t tickarr .
```

The server is Go (`server/`), the interface SvelteKit (`src/`). For development, see
[`CONTRIBUTING.md`](CONTRIBUTING.md), written for Watcharr and valid here.

## Upstream

Tickarr follows Watcharr releases: each new upstream version is merged, then released here. Bugs that also
happen in Watcharr belong [upstream](https://github.com/sbondCo/Watcharr/issues); anything about the mobile
interface, the translations or the syncs belongs [here](https://github.com/tdebuilt/tickarr/issues).

## License

GPL-3.0, like Watcharr: see [`LICENSE`](LICENSE). Watcharr © sbondCo and contributors. Tickarr changes ©
2026 tdelix. Tickarr is not affiliated with Watcharr or sbondCo. Credits for the libraries and data
sources: [`ATTRIBUTION.md`](ATTRIBUTION.md).

More from the same author: [github.com/tdebuilt](https://github.com/tdebuilt).
