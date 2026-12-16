# Atlas Server (`app.atlas.server`) — v1.2.1

A lightweight, server-only Android & Android TV companion app extracted from [atlas-android](https://github.com/Deniz-1114/atlas-android).

It runs only the embedded Go media engine (`anthology-dav`) inside an Android Foreground Service with a simple Material 3 control UI — no ExoPlayer, playback screens, TMDB browsing UI, image loader, or client profile stack. Because it uses its own application ID (`app.atlas.server`), it can also be installed side-by-side with **Atlas** (`app.atlas.tv`).

---

## Features

- **Simple 4-tab UI + Quick Settings Tile** (Soft Sunrise & Midnight Navy theme with Dark/Light modes, 4 accent palettes synced live to the embedded Web UI, English & Turkish strings, Android Quick Settings tile for one-tap start/stop, and D-pad focus support for Android TV boxes):
  - **Status**: One-tap **Start / Stop / Restart** (plus **Resume Now** with 15-minute snooze when paused by the thermal/battery guard), live uptime counter, active badges (**HTTPS / TLS**, **Admin Token**, live **mDNS** service name, **Awake Lock**), compact **battery / temperature / crash-recovery** chips, engine health counts (**Providers**, **Live Channels**, **Library**, plus inline summary pills linking to extra mirrors and local media/radio), network interface switcher (**Wi-Fi / LAN**, **Ethernet**, **Tailscale**, **VPN**, **Localhost**), and one-tap **QR Code / Copy / Share / Open** actions for every endpoint (automatically switching between `http://` and `https://`).
  - **Streams (`Live TV & EPG` + `Media & Radio`)**:
    - **Live TV & EPG**: Live channel backup & playlist manager (also manageable remotely from the **Web UI → Live TV → Akış Listeleri** modal) — toggle curated public free-to-air (FTA) playlists (`iptv-org` Turkey/Azerbaijan and `Free-TV/IPTV` Turkey/Azerbaijan, plus a Seir Sanduk scraper (currently using `seirsanduk.us`) that keeps ~65 Bulgarian channels working by renewing their signed HLS links on demand), or pick any of the ~200 countries `iptv-org` publishes a playlist for from the **Uluslararası kanallar** screen (grouped by region, searchable, one toggle per country), add custom remote M3U/M3U8 URLs, or import/upload local `.m3u`/`.m3u8` files (up to 6 MB), run background **Stream Health Checks** that prioritize working HTTPS mirrors ahead of geo-blocked/offline URLs, set **Auto-Refresh Schedules** (`Off / 6h / 12h / 24h` + optional post-refresh health check), toggle regional **XMLTV EPG** guides (`TR` always on, plus `AZ` / `BG` / `CY` auto-matched to enabled playlists or forced manually + custom XMLTV URLs; no bundled BG/CY playlist ships any more, so those regions are manual), choose whether unmatched channels are appended or merged as backups only, and hot-reload without restarting. Also includes expanded built-in official broadcaster CDN backup mirrors (`verifiedLiveBackups`), plus per-channel **Favorites, Hiding, Renaming & Custom Groups** (and bulk `[Geo-blocked]` / offline cleanup) applied across `/live.m3u`, WebDAV `Canli_TV`, and the Web UI. **Per-channel source pinning**: a channel with several stream URLs can be pinned to one of them from the app (*Akışlar → Kanal seç*, which searches the catalog by name so no channel id has to be known, then lists that channel's sources), which is what every player receives — a pin outlives a failed health probe, and `?sources=all` publishes each alternative as its own playlist entry (`<channel> · <source>`, addressed by `&src=<n>`) so a player's own source switcher can cycle them. **Connected clients**: *İstemciler* tab and `GET /clients` show every player that has asked for a manifest or segment — address, client name derived from the User-Agent (TiviMate, VLC, Kodi, Infuse, ExoPlayer…), the channel it opened, request/byte counts and last-seen time, with a 30-minute log so a player that just disconnected is still visible.
    - **Media & Radio**: Built-in **Local Media & Music Server** serving imported/uploaded audio & video files (`.mp3`, `.flac`, `.m4a`, `.aac`, `.ogg`, `.opus`, `.wav`, `.mp4`, `.mkv`, `.webm`, `.mov`, `.avi`, `.ts`) with full HTTP `Range` seeking at `/media.m3u` and optional extra read-only directory support (e.g. `/sdcard/Music` or USB on TV boxes), plus **Internet Radio** backed by the **Radio Browser** community directory ([radio-browser.info](https://www.radio-browser.info), the same API family the open-source *Frekio* app uses): the built-in list is fetched server-side for the country selected in **Settings → Radio catalog country** (default `TR`, or `ALL` for worldwide), ranked by popularity with broken stations filtered out, and served at `/radio.m3u`. The catalog is **cached on disk for 6 hours** and served from that cache on every request, so `/radio.m3u` and `/health` never block on the network and keep working offline; a background refresh updates it when stale. The directory is discovered by resolving `all.api.radio-browser.info` and reverse-resolving the returned addresses, with `de1` / `de2` / `fi1` / `at1` mirror failover. You can **search the directory worldwide** by name/tag from the app's **Media & Radio** tab or the Web UI and **import** any station into your saved list (custom station CRUD stays available, and plays are reported back to the directory for popularity ranking) — all playable directly in the Web UI's **Medya & Radyo** HTML5 / `hls.js` player.
  - **Settings**: Bind address toggle (`0.0.0.0` LAN vs `127.0.0.1` localhost), configurable port (`1024–65535`, default `8085`), optional **HTTP Basic Auth** for non-loopback clients (with password visibility toggle, random password generator, **per-IP failed login rate limiting** returning HTTP `429` after 10 bad attempts in 5 min, and an optional **LAN IP / CIDR allowlist** with one-tap `192.168.0.0/16`, `10.0.0.0/8`, and Tailscale `100.64.0.0/10` chips), optional **Read-Only vs Admin API Token** (`X-Atlas-Token` / `Authorization: Bearer` keeps playback routes open to viewers while gating reloads, uploads, backups, radio/media edits, and WebDAV writes), **mDNS / Zeroconf** LAN advertising (`_http._tcp` / `_webdav._tcp` or `_https` / `_webdavs` via Android `NsdManager`), optional **HTTPS / TLS** (auto-generated self-signed ECDSA P-256 cert covering all detected LAN/Tailscale IPs, SHA-256 fingerprint copy, regenerate, `.crt` export, and custom PEM `.crt`+`.key` import; local `/health` polls use cert-pinned loopback TLS), **Thermal & Low-Battery Guards** (with hysteresis auto-resume and automatic bypass for battery-less Android TV boxes), **Crash Recovery Stats** (tracking total starts & unexpected `START_STICKY` / crash recoveries with reset), auto-start on app launch, opt-in start on device boot, CPU & Wi-Fi wake locks, **JSON Backup & Restore** (including custom radio stations & Tier 4 settings, excluding secrets unless opted in), and a quick link to Android battery optimization settings.
  - **Logs**: Searchable, category-filtered live monospace tail of up to **2,000 lines** emitted by the embedded `anthology-dav` engine (`All / Errors / Live / Auth / Schedule`), with auto-scroll, copy visible lines, **SAF `.log` export**, and clear.
- **Always-On Foreground Service**: Uses Android 14+/15+ `specialUse` foreground service type (avoiding Android 15's 6-hour `dataSync` cap), listens to `ConnectivityManager.NetworkCallback` to refresh LAN/Tailscale URLs, notification text, and the **Quick Settings Tile** automatically on network changes, provides **Restart** and **Stop** actions in the notification, and handles `START_STICKY` restarts using saved settings.
- **Embedded Web UI Theme Sync & Language Toggle**: Automatically inherits the Android app's theme (Dark/Light), accent color (`Coral / Ocean / Forest / Violet`), and locale (`EN / TR`) from `/api/ui-prefs`, with an in-header popover for per-browser overrides and one-click re-sync.

---

## Served Endpoints

When bound to `http://<device-ip>:8085`:

| Endpoint | Purpose |
| --- | --- |
| `http://<ip>:8085` | External Server URL for **Atlas** (`atlas-android`) |
| `http://<ip>:8085/` | Built-in Atlas Web UI |
| `http://<ip>:8085/dav/` | WebDAV root (Kodi, Infuse, Nova, VidHub) |
| `http://<ip>:8085/playlist.m3u` | VOD M3U playlist (VLC & M3U players) |
| `http://<ip>:8085/live.m3u` | Live TV M3U playlist |
| `http://<ip>:8085/media.m3u` | Local media & music M3U playlist (`?type=audio` / `?type=video`) |
| `http://<ip>:8085/media/file/{id}/{name}` | Direct local audio/video file stream (HTTP `Range` seeking) |
| `http://<ip>:8085/radio.m3u` | Internet radio M3U playlist (official FTA + custom stations) |
| `http://<ip>:8085/guide.xml.gz` | XMLTV EPG guide |
| `http://<ip>:8085/api/media` | `GET` list local media; `POST .../upload` upload; `DELETE .../{id}` remove |
| `http://<ip>:8085/api/radio` | `GET` list the radio catalog + custom stations (includes `catalog` metadata); `POST` add custom; `PUT`/`DELETE .../{id}` toggle/remove |
| `http://<ip>:8085/api/radio/browse` | `GET` search the Radio Browser directory (`?q=&country=&tag=&limit=`) |
| `POST http://<ip>:8085/api/radio/import/{uuid}` | Pin a directory station into the saved radio list |
| `POST http://<ip>:8085/api/radio/click/{uuid}` | Report a play to the directory (fire-and-forget) |
| `POST http://<ip>:8085/api/radio/catalog/refresh` | Force a catalog refresh, returns the station count & cache state |
| `http://<ip>:8085/api/radio/country` | `GET` current catalog country; `PUT` `{"country":"DE"}` to switch (triggers a refresh) |
| `http://<ip>:8085/api/live/extra-sources` | `GET` status / `PUT` update extra M3U playlists config |
| `POST http://<ip>:8085/api/live/extra-sources/upload` | Upload local `.m3u` playlist (JSON `{name, content}`, up to 6 MB) |
| `DELETE http://<ip>:8085/api/live/extra-sources/{id}` | Remove a custom extra M3U playlist & local file |
| `POST http://<ip>:8085/api/live/reload` | Force-refresh extra M3U playlists and invalidate live resolver cache |
| `http://<ip>:8085/api/live/health` | `GET` cached stream health summary & per-channel badges (`POST .../check` to scan) |
| `http://<ip>:8085/api/live/prefs` | `GET` channel overrides; `PUT`/`DELETE .../{id}` & `POST .../bulk` (favorites, hide, rename, group) |
| `http://<ip>:8085/api/live/epg/status` | `GET` regional EPG status (`POST .../refresh` to reload TR/AZ/BG/CY + custom XMLTV feeds) |
| `GET http://<ip>:8085/api/live/scheduler` | Auto-refresh schedule status & next run timestamp |
| `GET http://<ip>:8085/api/backup` | Export portable JSON backup (`?download=1`); `POST /api/backup/restore` to restore |
| `http://<ip>:8085/api/ui-prefs` | `GET` / `PUT` default Web UI theme (`dark`/`light`), palette, and language (`tr`/`en`) |
| `http://<ip>:8085/health` | JSON health, provider & extra-stream counts |

> **Security note:** HTTP Basic Auth does not encrypt traffic over plain HTTP. Enable credentials in **Settings -> LAN Authentication** when sharing on a Wi-Fi network, and only expose the server on trusted LAN or Tailscale networks. Loopback (`127.0.0.1`) access stays open locally without credentials.

---

## Connecting from Stremio

Atlas Server exposes a Stremio addon manifest at:

```text
http://<device-ip>:8085/stremio/manifest.json
```

In Stremio, install it using **Add-ons → Install from URL**. Use the HTTPS URL instead when TLS is enabled. The addon exposes Atlas live TV (including favorites, channel groups, pinned/alternate sources), TMDB movie/series/anime catalogs and search, episode listings, the configured local video/audio library, and enabled internet-radio stations. VOD playback uses Atlas's multi-provider resolver and exposes automatic/provider-specific choices, audio/quality preferences, and Turkish/English subtitle tracks when providers have them.

Stremio is a read-and-play addon protocol: server lifecycle controls, settings, playlist editing, media uploads/deletion, client monitoring, backups, and log management remain in the Atlas Server app or web UI.

---

## Connecting from Atlas (`atlas-android`)

1. Start **Atlas Server** on your spare Android phone, tablet, or TV box.
2. Ensure the client device is on the same Wi-Fi or Tailscale network.
3. In **Atlas -> Settings -> Server**, choose **External Server**, tap **Auto Discover**, or enter the `http://<ip>:<port>` URL shown in **Atlas Server** (along with username/password if Basic Auth is enabled).

For 24/7 operation on a dedicated device, open **Settings -> Battery Optimization** inside Atlas Server and set the app to **Unrestricted**.

---

## Building from Source

### GitHub Actions (Automatic)
The workflow in `.github/workflows/build-apk.yml` runs Go & Android unit tests, downloads the latest `anthologycore.aar` from the public `Deniz-1114/atlas-server` GitHub Release and verifies its SHA-256 digest, computes monotonic per-ABI `versionCode` / `versionName` values (`v1.2.3` → `102030+`; branch builds → `1.2.1-ci.<run>`), and builds **split-ABI** (`arm64-v8a`, `armeabi-v7a`) plus **universal** Release APKs (and a universal Debug APK):
- **Push to `main` / Pull Requests / Manual trigger**: Uploads `atlas-server-android-apks` as a workflow artifact.
- **Push a version tag** (e.g. `git tag v1.2.1 && git push origin v1.2.1`): Publishes the APKs to **GitHub Releases**.
- **Optional persistent release signing**: Add repository secrets `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, and `ANDROID_KEY_PASSWORD` so release APKs are signed with your own keystore for seamless in-place upgrades. Without those secrets, CI falls back to debug signing automatically.

### Local Build Requirements
- JDK 17
- Go 1.26+ (for Go tests)
- Android SDK (API 35) & Gradle 8.11+
- GitHub CLI (`gh`) to download the server AAR

```bash
mkdir -p app/libs
gh release download --repo Deniz-1114/atlas-server --pattern anthologycore.aar --dir app/libs
gradle testDebugUnitTest assembleRelease
```

The Android APK packages the downloaded AAR. Updating the Go server release does not modify an already-installed APK; build and install a new APK to use a newer server version.

---

## Project Structure

```text
atlas-server-android/
├── app/                                 # Server-only Kotlin + Jetpack Compose Android app
│   └── src/main/java/app/atlas/server/
│       ├── AtlasServerApp.kt            # Application container (settings & /health client)
│       ├── MainActivity.kt              # Edge-to-edge activity, notification prompt, auto-start
│       ├── data/                        # Settings DataStore, models, network IP discovery, /health client
│       ├── service/                     # Foreground service & opt-in boot receiver
│       └── ui/                          # Simple Status / Streams / Settings / Logs Compose UI & theme
├── core/                                # Embedded anthology-dav Go engine (from atlas-android)
│   └── mobile/                          # gomobile bindings (Start/Stop/Auth, uptime, log ring buffer)
└── .github/workflows/
    └── build-apk.yml                    # CI workflow for tests, .aar, APKs & GitHub Releases
```
