# Atlas Server (`app.atlas.server`)

A lightweight, server-only Android & Android TV companion app extracted from [atlas-android](https://github.com/Deniz-1114/atlas-android).

It runs only the embedded Go media engine (`anthology-dav`) inside an Android Foreground Service with a simple Material 3 control UI — no ExoPlayer, playback screens, TMDB browsing UI, image loader, or client profile stack. Because it uses its own application ID (`app.atlas.server`), it can also be installed side-by-side with **Atlas** (`app.atlas.tv`).

---

## Features

- **Simple 4-tab UI** (Soft Sunrise & Midnight Navy theme with Dark/Light modes, 4 accent palettes, English & Turkish strings, and D-pad focus support for Android TV boxes):
  - **Status**: One-tap **Start / Stop / Restart**, live uptime counter, engine health counts (**Providers**, **Live Channels**, **Library**, plus an inline summary pill linking to extra backup mirrors/channels), network interface switcher (**Wi-Fi / LAN**, **Ethernet**, **Tailscale**, **VPN**, **Localhost**), and one-tap **Copy / Share / Open** actions for every endpoint.
  - **Streams**: Live channel backup & playlist manager — toggle curated public free-to-air (FTA) playlists (`iptv-org` Turkey/Azerbaijan/Cyprus and `Free-TV/IPTV` Turkey/Azerbaijan/Bulgaria), add custom remote M3U/M3U8 URLs, or import local `.m3u`/`.m3u8` files (up to 6 MB), choose whether unmatched channels are appended or merged as backups only, and hot-reload the live catalog without restarting the server. Also includes expanded built-in official broadcaster CDN backup mirrors (`verifiedLiveBackups`).
  - **Settings**: Bind address toggle (`0.0.0.0` LAN vs `127.0.0.1` localhost), configurable port (`1024–65535`, default `8085`), optional **HTTP Basic Auth** for non-loopback clients (with password visibility toggle and random password generator), auto-start on app launch, opt-in start on device boot, CPU & Wi-Fi wake locks, and a quick link to Android battery optimization settings.
  - **Logs**: Live monospace tail of the last 250 lines emitted by the embedded `anthology-dav` engine with auto-scroll, copy, and clear.
- **Persistent Foreground Service**: Keeps running in the background with **Restart** and **Stop** actions right in the notification, handles `START_STICKY` restarts using saved DataStore settings, and handles Android 15 `dataSync` timeout callbacks cleanly.

---

## Served Endpoints

When bound to `http://<device-ip>:8085`:

| Endpoint | Purpose |
| --- | --- |
| `http://<ip>:8085` | External Server URL for **Atlas** (`atlas-android`) |
| `http://<ip>:8085/` | Built-in Anthology Web UI |
| `http://<ip>:8085/dav/` | WebDAV root (Kodi, Infuse, Nova, VidHub) |
| `http://<ip>:8085/playlist.m3u` | VOD M3U playlist (VLC & M3U players) |
| `http://<ip>:8085/live.m3u` | Live TV M3U playlist |
| `http://<ip>:8085/guide.xml.gz` | XMLTV EPG guide |
| `http://<ip>:8085/api/live/extra-sources` | JSON extra playlist merge status & mirror counts |
| `POST http://<ip>:8085/api/live/reload` | Force-refresh extra M3U playlists and invalidate live resolver cache |
| `http://<ip>:8085/health` | JSON health, provider & extra-stream counts |

> **Security note:** HTTP Basic Auth does not encrypt traffic over plain HTTP. Enable credentials in **Settings -> LAN Authentication** when sharing on a Wi-Fi network, and only expose the server on trusted LAN or Tailscale networks. Loopback (`127.0.0.1`) access stays open locally without credentials.

---

## Connecting from Atlas (`atlas-android`)

1. Start **Atlas Server** on your spare Android phone, tablet, or TV box.
2. Ensure the client device is on the same Wi-Fi or Tailscale network.
3. In **Atlas -> Settings -> Server**, choose **External Server**, tap **Auto Discover**, or enter the `http://<ip>:<port>` URL shown in **Atlas Server** (along with username/password if Basic Auth is enabled).

For 24/7 operation on a dedicated device, open **Settings -> Battery Optimization** inside Atlas Server and set the app to **Unrestricted**.

---

## Building from Source

### GitHub Actions (Automatic)
The workflow in `.github/workflows/build-apk.yml` runs Go & Android unit tests, compiles `anthologycore.aar` with `gomobile`, and builds universal (`arm64-v8a` + `armeabi-v7a`) Debug & Release APKs:
- **Push to `main` / Pull Requests / Manual trigger**: Uploads `atlas-server-android-apks` as a workflow artifact.
- **Push a version tag** (e.g. `git tag v1.0.0 && git push origin v1.0.0`): Publishes the APKs to **GitHub Releases**.

### Local Build Requirements
- JDK 17
- Go 1.26+ with `gomobile` and `gobind`
- Android SDK (API 35) & Android NDK (r27+)
- Gradle 8.11+

```bash
cd core
gomobile bind -v -androidapi 24 -target=android/arm64,android/arm -ldflags="-s -w" -o ../app/libs/anthologycore.aar ./mobile
cd ..
gradle testDebugUnitTest assembleRelease
```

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
