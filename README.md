<div align="center">

<img src="assets/icon.png" alt="Shelf" width="110" height="110" />

# Shelf

### Stop _sending_ files. Start _shelving_ them.

**A zero-cloud, pull-first dropbox on your Wi-Fi.**<br/>
Drop it once. Grab it from any device, any time. No accounts, no cables, no "Accept" popups.

<br/>

[![Download](https://img.shields.io/badge/Download-Latest_Release-F97316?style=for-the-badge&logo=github&logoColor=white)](https://github.com/hariharen9/Shelf/releases)
[![Website](https://img.shields.io/badge/Website-shelfthis.netlify.app-18181B?style=for-the-badge&logo=netlify&logoColor=FF6A2C)](https://shelfthis.netlify.app)

[![Platforms](https://img.shields.io/badge/Platforms-Windows_macOS_Linux_Android_iOS-18181B?style=flat-square)](#-every-screen)
[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Privacy](https://img.shields.io/badge/Privacy-100%25_LAN_and_zero_cloud-F97316?style=flat-square)](#-how-it-works)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue?style=flat-square&logo=apache&logoColor=white)](LICENSE)

<br/>

<!-- 🎬 HERO: drop a 10–15s GIF/MP4 here (PC drop → phone pull → burn-after-pull). This one asset does 80% of the selling. -->
<!-- <img src="assets/demo.gif" alt="Shelf demo" width="820" /> -->

<sub>**[Why Shelf](#-why-shelf)** · **[Every screen](#-every-screen)** · **[Quick Start](#-quick-start)** · **[Live Sync](#-live-sync)** · **[Features](#-features)** · **[Desktop](#-desktop-apps)** · **[Mobile](#-mobile)** · **[CLI](#-cli)** · **[How it works](#-how-it-works)** · **[Security](#-security)** · **[API](#-api)**</sub>

</div>

<br/>

## 🎯 Why Shelf

Almost every local-transfer tool (LocalSend, AirDrop, Quick Share) is **push**:

> Open the app on both devices → wait for discovery → send → tap **Accept** → keep both screens awake.

Full device-linking suites (**KDE Connect**, **Microsoft Phone Link**, **NectarLink**) go to the opposite extreme. They wire your whole phone to your PC (notifications, calls, SMS, mirroring, webcam) through an always-connected background service that drains battery even when all you wanted was to move a file or copy a link.

**Shelf sits in the middle.** It is a shared board on your Wi-Fi for files, folders, notes, links and clipboard. No always-on pairing, no background drain, no feature bloat. Drop it once, pull it whenever, disconnect when you're done.

<table>
<tr>
<td width="33%" valign="top">

### 1 · Drop

From the desktop app, `shelf add`, a browser, or **Share → Shelf** on Android. Files, folders, notes, links.

</td>
<td width="33%" valign="top">

### 2 · Pull

From _any_ device, _any_ time. No accept prompts. No resending. Drop once, pull from as many devices as you want.

</td>
<td width="33%" valign="top">

### 3 · Vanish

Set a TTL (`10m` → `7d`) or mark it **🔥 Burn-After-Pull**. Shelf cleans up after itself.

</td>
</tr>
</table>

### How Shelf compares

|                                | **Shelf**                                           | **LocalSend / AirDrop / Quick Share** | **KDE Connect / Phone Link / NectarLink**                  |
| :----------------------------- | :-------------------------------------------------- | :------------------------------------ | :--------------------------------------------------------- |
| Scope                          | **Choose what you share** (files, notes, clipboard) | Files & quick sends                   | Full device link (calls, notifications, mirroring, webcam) |
| Model                          | **Pull + Push**, shared board                       | Push only                             | Always-on paired link                                      |
| Background & battery           | **Zero background drain** (connects on demand)      | On-demand                             | Always connected (background service / daemon)             |
| Receiver must be present       | **No**, pull whenever                               | Yes, and must tap Accept              | Both devices must stay paired & online                     |
| App needed on the other device | **No.** Scan a QR, use the browser                  | Yes, on both ends                     | Yes, on both ends                                          |
| One drop, many devices         | **Yes**                                             | Push separately to each               | Paired devices only                                        |
| Auto-updating files & folders  | **Built-in** (`LIVE`)                               | Re-send by hand                       | Manual                                                     |
| Notes, links & clipboard       | First-class, one-click copy                         | Awkward                               | Always-on clipboard sync                                   |
| Self-cleaning                  | **TTL + Burn-After-Pull**                           | Manual                                | Manual                                                     |

---

## 📦 Every screen

Shelf has **hosts** and **clients**. A host runs the server (usually your PC). Everything else just connects to it.

|     | Surface                   | Role           | Highlights                                                                                                   |
| :-: | :------------------------ | :------------- | :----------------------------------------------------------------------------------------------------------- |
| 🖥️  | **Windows** `Shelf.exe`   | Host           | System tray, WebView2 window, connected-devices sidebar, Explorer **Send to → Shelf**, global clipboard drop |
| 🍎  | **macOS** `Shelf.app`     | Host           | Menu-bar app, launch at login, **universal** (Apple Silicon + Intel)                                         |
| 🐧  | **Linux** `shelf-desktop` | Host           | Tray icon over DBus, `.deb` and tarball, **no GTK build dependency**                                         |
| ⌨️  | **CLI + TUI** `shelf`     | Host or client | Scriptable subcommands and a Bubble Tea dashboard on Windows, macOS and Linux                                |
| 📱  | **Android** `Shelf.apk`   | Client         | **2.4 MB**, Kotlin + Compose, Share sheet, swipe actions, QR scanner, **zero background drain**              |
| 📲  | **iOS** PWA               | Client         | Add to Home Screen from Safari, standalone, offline shell, no App Store needed                               |
| 🌐  | **Web portal**            | Client         | Zero install. Scan the QR and the full UI runs in any browser, with rich previews                            |

---

## ⚡ Quick Start

### 1 · Install the host (your PC)

**Windows** (PowerShell). Installs the desktop app, the `shelf` CLI on your `PATH`, Explorer **Send to → Shelf**, Startup, and bundles `Shelf.apk` for phones:

```powershell
irm https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/install.ps1 | iex
```

**macOS / Linux.** Installs the app and the `shelf` CLI, verifying every download against the release's `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/install.sh | sh
```

Options: `--cli-only`, `--version vX.Y.Z`, `--dir PATH`, `--no-modify-path`, `--dry-run`.

<details>
<summary><b>Prefer manual downloads?</b></summary>

<br/>

Grab a build from [**Releases**](https://github.com/hariharen9/Shelf/releases):

| Platform | Files                                                           |
| :------- | :-------------------------------------------------------------- |
| Windows  | `Shelf-Setup.exe` (installer) · `Shelf.exe` (portable tray app) |
| macOS    | `Shelf.dmg` (universal) · `Shelf-macOS.zip`                     |
| Linux    | `Shelf-amd64.deb` · `Shelf-linux-amd64.tar.gz`                  |
| Android  | `Shelf.apk`                                                     |
| Any OS   | `shelf-<os>-<arch>` CLI binary                                  |

</details>

### 2 · Run it

Open Shelf from the tray or menu bar, or run `shelf start`. A **QR code** and your Wi-Fi address appear.

### 3 · Connect a device

| Device  | How                                                                                                                 |
| :------ | :------------------------------------------------------------------------------------------------------------------ |
| Any     | Scan the QR with the camera. The full portal opens in the browser, nothing to install.                              |
| Android | Install the [app](#android). It finds your PC automatically over UDP discovery, even if your router changes its IP. |
| iPhone  | Open the URL in Safari, then **Share → Add to Home Screen**. See [iOS](#ios).                                       |

### 4 · Drop something. Pull it from the other device. Done.

> [!TIP]
> Phone can't reach your PC? On Windows, allow `Shelf.exe` through Defender Firewall on **Private networks**. First-launch notes for macOS and Linux, and the one-time certificate prompt, are covered in the [platform guides](#-desktop-apps) and [Security](#-security).

---

## 🔴 Live Sync

The feature push-tools simply can't do.

|                      |                                                                                                                                                   |
| :------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------ |
| 📄 **Live File**     | Point Shelf at a file. Every time you save, it is atomically replaced in place and tagged `LIVE · v2`, `v3`… Phones always pull the newest build. |
| 📁 **Active Folder** | Point Shelf at a folder. New and updated files appear on the shelf automatically, Dropbox-style.                                                  |

```powershell
# Serve your freshly built APK to every phone in the house, always up to date
shelf start -watch .\dist\Shelf.apk

# Or watch a whole folder
shelf watch-dir .\exports
```

---

## ✨ Features

<table>
<tr>
<td width="50%" valign="top">

**🔌 Zero-config pairing**<br/>
UDP discovery on `:7374`. Pair once, reconnect automatically.

**📲 Share sheet (Android)**<br/>
Send from Gallery, Chrome, WhatsApp or Files straight to the shelf.

**👀 Rich previews**<br/>
Rendered Markdown (with Raw toggle), images, `Range`-seekable video/audio, PDFs, syntax-highlighted code.

**🗂️ Bundles**<br/>
Drop a folder or many files as one collapsible bundle. Download per file, or streamed as a `.zip` on the fly.

**🎯 Action Cards & one-off captures**<br/>
Auto-detected URL cards, scannable Wi-Fi QR & contact vCards, **Snap photo** (no gallery clutter), and **Voice memo** with inline playback.

</td>
<td width="50%" valign="top">

**🚚 Chunked, resumable uploads**<br/>
Files over **8 MiB** upload in **4 MiB** chunks and resume with offset-checks across flaky Wi-Fi.

**🔥 Burn-After-Pull & masked secrets**<br/>
Keep until removed, or expire in 10m / 1h / 24h / 7d. Mark `.env` snippets or OTPs as masked secrets, or burn after first pull.

**🛡️ Controls**<br/>
PIN lock, guest upload/delete permissions, max file size, storage budget with oldest-first eviction. Rename items, change their expiry, and lock individual items with their own download password. All persisted, all in `⚙`.

**🏷️ Named devices**<br/>
Rename or revoke a connected phone from the Devices list, so "Pixel 9 Pro" reads "Sam's phone".

**🔒 HTTPS by default**<br/>
Self-signed cert with SHA-256 pinning through the QR and discovery, or bring your own with `-cert` / `-key`. See [Security](#-security).

**🖱️ Power-user UX**<br/>
Multi-select with bulk bar, right-click menus, `Ctrl+V` file/screenshot/note paste, `Ctrl+Alt+V` global clipboard drop on Windows, `P` `D` `C` `Del` `/` `Ctrl+A` shortcuts, live connected-devices list.

</td>
</tr>
</table>

---

## 💻 Desktop apps

Every desktop app is a **host**: it runs the Shelf server, shows the QR and address, and lives quietly in your tray or menu bar. `shelf start` does the same from a terminal. On Windows the app also opens its own native window; on macOS and Linux it opens the portal in your browser.

### Windows

`cmd/shelf-desktop` wraps the server in a lightweight native host.

- **Lives in the tray.** Click to open, close to minimize back.
- **Split-pane UI.** Pinned panel with QR, address, host controls and **Connected devices**; scrollable items on the right.
- **Native pickers** (`GetOpenFileNameW`, `SHBrowseForFolderW`) for Live Files and Active Folders.
- **Real clipboard.** `Copy` puts files on the Windows clipboard (`CF_HDROP`), so `Ctrl+V` pastes them anywhere. Press **`Ctrl+Alt+V`** anywhere in Windows (or use the tray menu) to drop clipboard files, screenshots or text straight onto Shelf.
- **Notifications** when a device uploads while the window is minimized.
- **Explorer integration:** right-click → **Send to → Shelf**.

### macOS

- **Install:** open `Shelf.dmg` and drag Shelf to Applications. It is a **universal** build (Apple Silicon + Intel).
- **Lives in the menu bar,** with launch-at-login.
- **First launch:** the build is unsigned, so use **right-click → Open**, or run:

```bash
xattr -d com.apple.quarantine /Applications/Shelf.app
```

### Linux

- **Install:** `sudo dpkg -i Shelf-amd64.deb`, or extract the tarball. The app is `shelf-desktop` (the CLI is `shelf`).
- **Tray over DBus** (StatusNotifier / AppIndicator), so it appears on most desktops. On GNOME, enable an AppIndicator extension.
- **Clipboard paste** needs `wl-clipboard` on Wayland, or `xclip` on X11.
- Builds with `CGO_ENABLED=0`: no GTK dependency.

---

## 📱 Mobile

Phones are **clients**. They never need to stay paired, and they use no battery while Shelf is closed.

### Android

`android/` · Kotlin · Jetpack Compose · OkHttp · CameraX · **2.4 MB** R8-minified release APK

- **Zero background drain.** No `Service`, no `ForegroundService`, no `WorkManager`. It connects while open (or via Share) and closes its SSE stream on exit.
- **Offline shelf browsing & Outbox.** Browse your cached board even when disconnected from Wi‑Fi, and share links or files with no connection into app storage — the moment the app is open and your PC is reachable, the Outbox syncs automatically. The phone is still a client, not a host: one real board, one PIN, one authority.
- **Multi-host switching & auto URL titles.** Switch between saved Shelf hosts without re-scanning, and shared links automatically resolve and display their page titles.
- **Floating dock:** **Shelf · Live · Devices · Settings**, with a `+` speed dial (upload, **Snap photo**, **Voice memo**, **Paste clipboard**, new note/card, scan QR) plus a **Paste to Shelf** Quick Settings Tile.
- **Gestures:** swipe right to download/copy, swipe left to delete, long-press to multi-select as `.zip`.
- **Item Detail sheet:** image / rendered-Markdown preview and a 4-column stat row.
- **Share → Shelf sheet:** stacked preview, `Keep for` TTL pills (`10m`–`Forever`), **Burn after pull**, **Bundle into one**.
- 5 accent colors and compact rows in Settings.

### iOS

No App Store, no install. Shelf runs as a PWA.

1. Open the LAN URL in **Safari** and accept the certificate prompt (see [Security](#-security) to remove it).
2. Tap **Share → Add to Home Screen**.
3. Launch it like any app: standalone, with an offline shell.

> [!NOTE]
> iOS has no Web Share Target, so use the in-app upload, camera or paste instead of sharing from other apps.

---

## 🔧 CLI

Works on Windows, macOS and Linux.

```powershell
go install ./cmd/shelf          # or .\scripts\build.ps1 -All on Windows
```

Client commands talk to your running desktop app / `shelf start` at `$SHELF_URL` (default `http://127.0.0.1:7373`, override with `-url`).

```powershell
shelf add .\photos --ttl 1h                        # push a folder, expires in an hour
echo "https://example.com" | shelf note --burn     # one-time link
shelf pull report.pdf                              # grab it from another machine
shelf qr                                           # QR right in the terminal
```

<details>
<summary><b>All commands</b></summary>

<br/>

| Command                                      | Description                                                                                |
| :------------------------------------------- | :----------------------------------------------------------------------------------------- |
| `shelf start` _(or `shelf`)_                 | Start the server and interactive Bubble Tea TUI                                            |
| `shelf ls`                                   | List items (`ID`, `TYPE`, `NAME`, `SIZE`, `FROM`, `LIVE vN` / `burn`); `-json` for scripts |
| `shelf add <path...>`                        | Upload files/folders (`--ttl`, `--burn`, `--bundle`, `-` for stdin)                        |
| `shelf note <text...>`                       | Add a note, link, or masked secret (`--ttl`, `--burn`, `--secret`, or piped stdin)         |
| `shelf wifi <ssid> [pw]`                     | Add a scannable Wi-Fi QR card (`--auth WPA\|WEP\|nopass`, `--ttl`)                         |
| `shelf contact <name>`                       | Add a contact vCard (`--phone`, `--email`, `--ttl`)                                        |
| `shelf paste`                                | Paste clipboard files, screenshot, or text to Shelf (`--ttl`, `--burn`)                    |
| `shelf watch <file>` / `unwatch <id\|name>`  | Live-sync a single file, or stop                                                           |
| `shelf watch-dir <dir>` / `unwatch-dir <id>` | Live-sync a folder, or stop                                                                |
| `shelf pull <id\|name>`                      | Download a file/bundle `.zip` or reveal a note; `--all` → `shelf.zip`                      |
| `shelf rm <id\|name...>`                     | Remove by ID prefix or name                                                                |
| `shelf clear`                                | Remove everything                                                                          |
| `shelf status`                               | Share URL, storage, PIN, guest permissions                                                 |
| `shelf devices`                              | Devices seen and their recent activity                                                     |
| `shelf qr`                                   | ASCII QR in the terminal                                                                   |
| `shelf open`                                 | Open in your default browser                                                               |
| `shelf settings`                             | Toggle `-guest-upload` / `-guest-delete` live                                              |

</details>

<details>
<summary><b>`shelf start` flags</b></summary>

<br/>

| Flag            | Default        | Description                                                                                   |
| :-------------- | :------------- | :-------------------------------------------------------------------------------------------- |
| `-port`         | `7373`         | TCP port (`0.0.0.0`)                                                                          |
| `-dir`          | `./shelf-data` | Data dir: `index.json`, `watch_folders.json`, `files/`, `tmp/`, `sessions.json`, `audit.json` |
| `-guest-upload` | `true`         | Let other devices upload (`false` = pull-only)                                                |
| `-guest-delete` | `false`        | Let other devices delete items                                                                |
| `-pin`          | `""`           | Require a PIN on non-host devices (`auto` = random 6 digits)                                  |
| `-max-file`     | `""`           | Max single upload, e.g. `500MB`                                                               |
| `-max-storage`  | `""`           | Total storage budget, e.g. `5GB`                                                              |
| `-evict-oldest` | `true`         | Evict oldest when full (`false` rejects new uploads)                                          |
| `-watch`        | `""`           | File to live-sync on startup                                                                  |
| `-watch-dir`    | `""`           | Folder to live-sync on startup                                                                |
| `-tls`          | `true`         | Serve HTTPS on LAN with an auto-generated self-signed cert and SHA-256 QR/UDP pinning         |
| `-cert`         | `""`           | Use your own TLS certificate PEM (e.g. from `mkcert`) instead of the self-signed one          |
| `-key`          | `""`           | Private key PEM for `-cert` (required together)                                               |
| `-qr-invert`    | `false`        | Invert QR colors if a camera struggles                                                        |
| `-open`         | `true`         | Open the browser on startup                                                                   |
| `-plain`        | `false`        | Plain log output instead of the TUI                                                           |

```powershell
shelf start -pin auto -max-storage 5GB -watch .\dist\Shelf.apk
```

</details>

---

## 🧱 How it works

Shelf is a single Go server. Every surface is just a client of the same HTTP + SSE API.

```mermaid
flowchart LR
    Android["📱 Android<br/>Share Sheet · Compose"] -->|UDP :7374 probe| Discovery["runDiscovery"]
    Android -->|HTTP · chunked · SSE| Server["server.Server :7373"]
    CLI["⌨️ shelf CLI"] -->|REST| Server
    Browser["🌐 Browser · iOS PWA"] -->|HTTP · multipart · chunked| Server
    Watcher["runWatcher"] -->|atomic swap| Store["store.Store"]
    Server -->|gate + PIN| Auth["auth.Manager"]
    Server -->|read · write · sweep| Store
    Server -->|emit| Hub["hub.Hub"]
    Hub -->|SSE /api/events| Browser
    Hub -->|SSE /api/events| Android
    Hub -->|in-process| Desktop["🖥️ Desktop host<br/>tray · menu bar · TUI"]
    Hub -->|persist| Audit["AuditLog"]
```

<details>
<summary><b>Project layout</b></summary>

<br/>

```text
shelf/
├── android/           Kotlin + Compose app (Share Sheet, CameraX QR)
├── assets/            Brand icons
├── auth/              Host detection, guest gates, persistent PIN sessions
├── cmd/shelf/         CLI subcommands, flags, signals, Bubble Tea TUI
├── cmd/shelf-desktop/ Desktop host: Windows tray + WebView2, macOS menu bar, Linux DBus tray
├── hub/               Pub/sub bus for SSE and in-process subscribers
├── netutil/           LAN IP discovery, MIME, byte parsing, sanitizing
├── packaging/         Windows Inno Setup installer script
├── scripts/           Build, install and one-line installer scripts
├── server/            HTTP/SSE, REST, Range/ZIP streaming, watcher, peers, UDP discovery
├── store/             Disk-backed items, watches, settings.json, chunked uploads, audit
├── web/               Embedded UI and PWA assets (go:embed)
└── .github/workflows/ Automated release builds
```

</details>

---

## 🔌 API

<details>
<summary><b>HTTP & discovery endpoints</b></summary>

<br/>

| Endpoint                                                   | Access       | Purpose                                                                                                    |
| :--------------------------------------------------------- | :----------- | :--------------------------------------------------------------------------------------------------------- |
| `UDP :7374` (`SHELF_DISCOVER_V1`)                          | LAN          | Replies `{ proto, name, url, port, pinRequired, fingerprint }`                                             |
| `GET /`                                                    | Public / PIN | Web UI, or PIN login page                                                                                  |
| `POST /login`                                              | Public       | Validate PIN, set `HttpOnly` 7-day `shelf` cookie                                                          |
| `GET /api/state`                                           | Authed       | `{ me, items, watchFolders, peers, now, storage }` (host paths and one-time note text redacted for guests) |
| `GET /api/events`                                          | Authed       | SSE stream (`data: u`) for live updates                                                                    |
| `GET /api/audit`                                           | Host         | Up to 200 recent events                                                                                    |
| `POST /api/upload`                                         | `AddGate`    | Multipart file/bundle (`?bundle=1&ttl=...&maxHits=...`)                                                    |
| `POST /api/upload/init`                                    | `AddGate`    | Start or resume a chunked upload                                                                           |
| `PUT /api/upload/chunk/{id}`                               | `AddGate`    | Append chunk at `?offset=` (`409` + server offset on mismatch)                                             |
| `POST /api/upload/finish/{id}`                             | `AddGate`    | Finalize chunked upload                                                                                    |
| `POST /api/note`                                           | `AddGate`    | Create note / action card `{ text, subKind, secret, ttl, maxHits }`                                        |
| `POST /api/items/{id}/reveal`                              | Authed       | Reveal a one-time note; burns at `maxHits`                                                                 |
| `PATCH /api/items/{id}`                                    | Host         | Rename (`name`) and/or change expiry (`ttl` seconds; `0` = never)                                          |
| `POST /api/items/{id}/password`                            | Host         | Set (`password: "..."`) or clear (`password: ""`) a per-item download password                            |
| `POST /api/items/{id}/unlock`                              | Authed       | Check an item password; sets a scoped cookie so the client may download that item                         |
| `POST /api/devices/{token}`                                | Host         | Rename (`name`) or hide (`hidden`) a guest device session                                                  |
| `DELETE /api/devices/{token}`                              | Host         | Revoke one guest device session ("sign out this device")                                                   |
| `GET /api/items/{id}/qr.png`                               | Authed       | 320×320 QR for Wi-Fi, vCard, note, or item download                                                        |
| `POST /api/watch` · `DELETE /api/items/{id}/watch`         | Host         | Start / stop live file                                                                                     |
| `POST /api/watch-folder` · `DELETE /api/watch-folder/{id}` | Host         | Start / stop live folder                                                                                   |
| `POST /api/settings`                                       | Host         | `pin`, `guestUpload`, `guestDelete`, `maxStorage`, `maxFileSize`, `evictOldest`                            |
| `DELETE /api/items/{id}`                                   | `DelGate`    | Remove one item                                                                                            |
| `DELETE /api/items`                                        | Host         | Clear everything                                                                                           |
| `GET /dl/{id}`                                             | Authed       | Download (`Range`, `?inline=1`, `?dl=1` to count a pull) or bundle `.zip` (`?file=<fid>`)                  |
| `GET /zip`                                                 | Authed       | All (or `?ids=a,b`) as `.zip`                                                                              |
| `GET /qr.png`                                              | Authed       | 360×360 QR for the share URL                                                                               |
| `GET /icon.png`                                            | Public       | App icon                                                                                                   |
| `GET /manifest.webmanifest`                                | Public       | PWA manifest                                                                                               |
| `GET /sw.js`                                               | Public       | Service worker (caches the shell only)                                                                     |
| `GET /pwa/{name}`                                          | Public       | PWA icons (192, 512, maskable, apple-touch-icon)                                                           |
| `GET /fonts/{name}`                                        | Authed       | Self-hosted Geist woff2 files (no CDN, no external requests)                                               |

</details>

---

## 🔐 Security

Shelf is built for a **trusted LAN**, not the open internet. Traffic never leaves your network and nothing is sent to any cloud. Use `-pin`, disable guest upload/delete, and set storage limits when sharing a network with people you don't fully trust. **Do not expose Shelf to the public internet.**

By default Shelf serves HTTPS with a self-signed certificate and pins its SHA-256 fingerprint in the QR code and UDP discovery. iOS and some browsers show a warning once; that is expected. To remove it, use a locally trusted certificate:

```bash
mkcert -install                 # creates a local CA (install its root on your phone too)
mkcert 192.168.0.10 localhost   # writes 192.168.0.10+1.pem and -key.pem
shelf start -cert ./192.168.0.10+1.pem -key ./192.168.0.10+1-key.pem
```

The fingerprint is still computed and published, so Android and CLI pinning keep working either way.

Found a vulnerability? Please report it privately via [GitHub Security Advisories](https://github.com/hariharen9/Shelf/security/advisories/new). See [SECURITY.md](SECURITY.md) for the threat model and scope.

---

## 🧪 Development

Requires **Go 1.24+** (plus Android Studio / JDK 17 for the APK).

```powershell
go vet ./...
go test -v ./...
```

<details>
<summary><b>Build from source</b></summary>

<br/>

**Windows**

```powershell
.\scripts\build.ps1            # Windows app   -> .\dist\Shelf.exe
.\scripts\build.ps1 -Android   # + Android APK -> .\dist\Shelf.apk
.\scripts\build.ps1 -All       # + installs the `shelf` CLI to %USERPROFILE%\go\bin
```

Register as a proper Windows app (Start Menu, Installed Apps), and remove it anytime:

```powershell
.\scripts\install-local.ps1 -Startup
.\scripts\uninstall.ps1
```

**macOS / Linux**

```bash
./scripts/build-unix.sh        # ./dist/shelf + ./dist/shelf-desktop (.app on macOS)
go install ./cmd/shelf         # CLI on PATH
```

The tray builds with `CGO_ENABLED=0` on Linux (DBus, no GTK) and needs cgo on macOS (Cocoa). `go build ./...` works on all three platforms; keep it that way.

| Artifact    | Location                                                           |
| :---------- | :----------------------------------------------------------------- |
| Windows app | `.\dist\Shelf.exe` (installed to `%LOCALAPPDATA%\Programs\Shelf\`) |
| Android app | `.\dist\Shelf.apk` (`adb install -r .\dist\Shelf.apk`)             |
| CLI         | `%USERPROFILE%\go\bin\shelf.exe`                                   |

</details>

## 🤝 Contributing

Bug reports, docs fixes, tests and focused PRs are all welcome. Start with the [bug report](https://github.com/hariharen9/Shelf/issues/new?template=bug_report.yml) or [feature request](https://github.com/hariharen9/Shelf/issues/new?template=feature_request.yml) form, then read [CONTRIBUTING.md](CONTRIBUTING.md).

## 📄 License

[Apache License 2.0](LICENSE) · Copyright 2026 Hariharen · see [NOTICE](NOTICE) for attribution.

<br/>

<div align="center">

**If Shelf saved you one cable or one "Accept" tap, drop it a ⭐**

<sub>Built by <a href="https://github.com/hariharen9">Hariharen</a> · <a href="https://hariharen.space">hariharen.space</a></sub>

</div>
