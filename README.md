<div align="center">

<img src="assets/icon.png" alt="Shelf" width="110" height="110" />

# Shelf

### Stop _sending_ files. Start _shelving_ them.

**A zero-cloud, pull-first dropbox on your Wi-Fi.**<br/>
Drop it once. Grab it from any device, any time. No accounts, no cables, no "Accept" popups.

<br/>

[![Download](https://img.shields.io/badge/Download-Latest_Release-F97316?style=for-the-badge&logo=github&logoColor=white)](https://github.com/hariharen9/Shelf/releases)
[![Website](https://img.shields.io/badge/Website-shelfthis.netlify.app-18181B?style=for-the-badge&logo=netlify&logoColor=FF6A2C)](https://shelfthis.netlify.app)

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Windows](https://img.shields.io/badge/Windows-Tray_+_WebView2-0078D6?style=flat-square&logo=windows&logoColor=white)](#-windows)
[![macOS](https://img.shields.io/badge/macOS-Menu_Bar_(Universal)-18181B?style=flat-square&logo=apple&logoColor=white)](#macos--linux)
[![Linux](https://img.shields.io/badge/Linux-Tray_+_CLI-FCC624?style=flat-square&logo=linux&logoColor=black)](#macos--linux)
[![Android](https://img.shields.io/badge/Android-Kotlin_+_Compose-3DDC84?style=flat-square&logo=android&logoColor=black)](#-android)
[![iOS](https://img.shields.io/badge/iOS-Safari_PWA-007AFF?style=flat-square&logo=safari&logoColor=white)](#one-shelf-every-screen)
[![Privacy](https://img.shields.io/badge/Traffic-100%25_LAN-F97316?style=flat-square)](#-how-it-works)
[![Cloud](https://img.shields.io/badge/Cloud-None-18181B?style=flat-square)](#-why-shelf)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue?style=flat-square&logo=apache&logoColor=white)](LICENSE)

<br/>

<!-- 🎬 HERO: drop a 10–15s GIF/MP4 here (PC drop → phone pull → burn-after-pull). This one asset does 80% of the selling. -->
<!-- <img src="assets/demo.gif" alt="Shelf demo" width="820" /> -->

<sub>**[Why Shelf](#-why-shelf)** · **[Quick Start](#-quick-start)** · **[Live Sync](#-live-sync)** · **[Windows](#-windows)** · **[Android](#-android)** · **[CLI](#-cli)** · **[How it works](#-how-it-works)** · **[API](#-api)**</sub>

</div>

<br/>

## 🎯 Why Shelf

Almost every local-transfer tool (LocalSend, AirDrop, Quick Share) is **push**:

> Open the app on both devices → wait for discovery → send → tap **Accept** → keep both screens awake.

And full device-linking suites (**KDE Connect**, **Microsoft Phone Link**, **NectarLink**) go the opposite extreme — wiring your whole phone to your PC (notifications, calls, SMS, screen mirroring, webcam) through an **always-connected background service** that drains battery even when you just want to move a file or copy a link.

**Shelf is a shared board on your Wi-Fi.** No always-on pairing, no background battery drain, no bloated feature set you don't need. It's a lightweight shared board on your Wi-Fi for files, folders, notes, links, and clipboard — drop it once, pull it whenever, and disconnect when you're done.

<table>
<tr>
<td width="33%" valign="top">

### 1 · Drop

From `Shelf.exe`, `shelf add`, a browser, or **Share → Shelf** on Android. Files, folders, notes, links.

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
| Notes, links & clipboard       | First-class, one-click copy (`CF_HDROP`)            | Awkward                               | Always-on clipboard sync                                   |
| Self-cleaning                  | **TTL + Burn-After-Pull**                           | Manual                                | Manual                                                     |

---

## 📦 One shelf, every screen

|     | Surface                     | Highlights                                                                                                        |
| :-: | :-------------------------- | :---------------------------------------------------------------------------------------------------------------- |
| 🖥️  | **Windows app** `Shelf.exe` | System-tray host, WebView2 window, connected-devices sidebar, Explorer **Send to → Shelf**, native clipboard copy |
| 🍎  | **macOS app** `Shelf.app`   | Menu-bar host, opens the portal in your browser, launch-at-login, **universal** (Apple Silicon + Intel)           |
| 🐧  | **Linux app** `shelf-desktop` | Tray icon over DBus, opens the portal in your browser, `.deb` and tarball, **no GTK build dependency**            |
| 📱  | **Android app** `Shelf.apk` | **2.4 MB**, Kotlin + Compose, Share sheet, swipe actions, QR scanner, **zero background drain**                   |
| 📲  | **iOS PWA**                 | Add to Home Screen from Safari, standalone, offline shell, no App Store needed                                     |
| 🌐  | **Web portal**              | Zero install. Scan the QR and the full UI runs in any browser, with rich previews                                 |
| ⌨️  | **CLI + TUI** `shelf`       | Scriptable subcommands and a Bubble Tea dashboard, on Windows, macOS, and Linux                                   |

---

## ⚡ Quick Start

**1. One-line Windows install (recommended)** — installs Desktop app, `shelf` CLI (in `PATH`), Explorer **Send to → Shelf**, Startup, and bundles `Shelf.apk` for phones:

```powershell
irm https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/getShelf.ps1 | iex
```

Or grab a build manually from [**Releases**](https://github.com/hariharen9/Shelf/releases):

| File              | What it is                                                   |
| :---------------- | :----------------------------------------------------------- |
| `Shelf-Setup.exe` | Windows installer (Start Menu, Startup, **Send to → Shelf**) |
| `Shelf.exe`       | Portable Windows tray app                                    |
| `Shelf.apk`       | Android companion                                            |

**2. Run it.** Open `Shelf.exe` (or run `shelf start`). A QR code and your Wi-Fi address appear.

**3. Connect.** Scan the QR with any phone. Or install the Android app, which finds your PC automatically over UDP discovery and keeps finding it even if your router changes its IP.

**4. Drop something. Pull it from the other device. Done.**

> [!TIP]
> Phone can't reach your PC? Allow `Shelf.exe` through Windows Defender Firewall on **Private networks**.

### macOS & Linux

**One-line install (recommended)** — installs the app and the `shelf` CLI, verifying every download
against the release's `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/getShelf.sh | sh
```

Options: `--cli-only`, `--version vX.Y.Z`, `--dir PATH`, `--no-modify-path`, `--dry-run`.

Or grab a build manually from [**Releases**](https://github.com/hariharen9/Shelf/releases):

| Platform | Download |
| :--- | :--- |
| macOS | `Shelf.dmg` (universal, Apple Silicon + Intel) or `Shelf-macOS.zip` |
| Linux | `Shelf-amd64.deb` or `Shelf-linux-amd64.tar.gz` |
| Any | `shelf-<os>-<arch>` CLI binary |

**macOS:** open the dmg and drag Shelf to Applications. The build is unsigned, so the first launch needs
**right-click → Open** (or `xattr -d com.apple.quarantine /Applications/Shelf.app`). Shelf lives in the menu bar.

**Linux:** `sudo dpkg -i Shelf-amd64.deb`, or extract the tarball. The app is `shelf-desktop`
(the CLI is `shelf`). The tray uses the StatusNotifier/AppIndicator DBus protocol, so it appears on most
desktops (on GNOME, enable an AppIndicator extension). On Wayland, clipboard paste needs `wl-clipboard`;
on X11, `xclip`.

**Either:** `shelf start` serves the portal and opens your browser. No native window is created off Windows.

### iOS

Open the LAN URL in **Safari**, accept the certificate prompt, then **Share → Add to Home Screen**.
It runs standalone with an offline shell. iOS has no Web Share Target, so use the in-app upload,
camera, or paste instead of sharing from other apps.

<details>
<summary><b>🛠️ Build from source</b></summary>

<br/>

Requires **Go 1.24+** (plus Android Studio / JDK 17 for the APK).

```powershell
.\scripts\build.ps1            # Windows app  -> .\dist\Shelf.exe
.\scripts\build.ps1 -Android   # + Android APK -> .\dist\Shelf.apk
.\scripts\build.ps1 -All       # + installs the `shelf` CLI to %USERPROFILE%\go\bin
```

On macOS or Linux:

```bash
./scripts/build-unix.sh        # .\dist\shelf + .\dist\shelf-desktop (.app on macOS)
go install ./cmd/shelf         # CLI on PATH
```

The tray builds with `CGO_ENABLED=0` on Linux (DBus, no GTK) and needs cgo on macOS (Cocoa).
`go build ./...` works on all three platforms — keep it that way.

Register as a proper Windows app (Start Menu, Installed Apps):

```powershell
.\scripts\install.ps1 -Startup     # remove anytime with .\scripts\uninstall.ps1
```

| Artifact    | Location                                                           |
| :---------- | :----------------------------------------------------------------- |
| Windows app | `.\dist\Shelf.exe` (installed to `%LOCALAPPDATA%\Programs\Shelf\`) |
| Android app | `.\dist\Shelf.apk` (`adb install -r .\dist\Shelf.apk`)             |
| CLI         | `%USERPROFILE%\go\bin\shelf.exe`                                   |

</details>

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

## ✨ Everything else

<table>
<tr>
<td width="50%" valign="top">

**🔌 Zero-config pairing**<br/>
UDP discovery on `:7374`. Pair once, reconnect automatically.

**📲 Native Share sheet**<br/>
Send from Gallery, Chrome, WhatsApp or Files straight to the shelf.

**👀 Rich previews**<br/>
Rendered Markdown (with Raw toggle), images, `Range`-seekable video/audio, PDFs, syntax-highlighted code.

**🗂️ Bundles**<br/>
Drop a folder or many files as one collapsible bundle. Download per file, or streamed as a `.zip` on the fly.

</td>
<td width="50%" valign="top">

**🚚 Chunked, resumable uploads**<br/>
Files over **8 MiB** upload in **4 MiB** chunks and resume with offset-checks across flaky Wi-Fi.

**🔥 Burn-After-Pull & Masked Secrets**<br/>
Keep until removed, or expire in 10m / 1h / 24h / 7d. Mark `.env` snippets or OTPs as masked secrets, or burn after first pull.

**🛡️ Controls**<br/>
PIN lock, guest upload/delete permissions, max file size, storage budget with oldest-first eviction. All persisted, all in `⚙`.

**🖱️ Power-user UX**<br/>
Multi-select with bulk bar, right-click menus, `Ctrl+V` file/screenshot/note paste, `Ctrl+Alt+V` global Windows clipboard drop, `P` `D` `C` `Del` `/` `Ctrl+A` shortcuts, live connected-devices list.

**🎯 Action Cards & One-Off Captures**<br/>
Auto-detected URL cards, scannable Wi-Fi QR & Contact vCards, **Snap photo** (no gallery clutter), and **Voice memo** with inline playback.

</td>
</tr>
</table>

---

## 🖥️ Windows

`cmd/shelf-desktop` wraps the server in a lightweight native host.

- **Lives in the tray.** Click to open, close to minimize back.
- **Split-pane UI.** Pinned panel with QR, address, host controls and **Connected devices**; scrollable items on the right.
- **Native pickers** (`GetOpenFileNameW`, `SHBrowseForFolderW`) for Live Files and Active Folders.
- **Real clipboard.** `Copy` puts files on the Windows clipboard (`CF_HDROP`), so `Ctrl+V` pastes them anywhere. Press **`Ctrl+Alt+V`** anywhere in Windows (or click the tray menu) to drop clipboard files, screenshots, or text straight onto Shelf.
- **Notifications** when a device uploads while the window is minimized.
- **Explorer integration:** right-click → **Send to → Shelf**.

## 📱 Android

`android/` · Kotlin · Jetpack Compose · OkHttp · CameraX · **2.4 MB** R8-minified release APK

- **Zero background drain.** No `Service`, no `ForegroundService`, no `WorkManager`. It connects while open (or via Share) and closes its SSE stream on exit.
- **Floating dock:** **Shelf · Live · Devices · Settings**, with a `+` speed dial (upload, **Snap photo**, **Voice memo**, **Paste clipboard**, new note/card, scan QR) plus a **Paste to Shelf** Quick Settings Tile.
- **Gestures:** swipe right to download/copy, swipe left to delete, long-press to multi-select as `.zip`.
- **Item Detail sheet:** image / rendered-Markdown preview and a 4-column stat row.
- **Share → Shelf sheet:** stacked preview, `Keep for` TTL pills (`10m`–`Forever`), **Burn after pull**, **Bundle into one**.
- 5 accent colors and compact rows in Settings.

---

## ⌨️ CLI

```powershell
go install ./cmd/shelf          # or .\scripts\build.ps1 -All
```

Client commands talk to your running `Shelf.exe` / `shelf start` at `$SHELF_URL` (default `http://127.0.0.1:7373`, override with `-url`).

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
| `-qr-invert`    | `false`        | Invert QR colors if a camera struggles                                                        |
| `-open`         | `true`         | Open the browser on startup                                                                   |
| `-plain`        | `false`        | Plain log output instead of the TUI                                                           |
| `-tls`          | `true`         | Serve HTTPS on LAN with auto-generated self-signed cert &amp; SHA-256 QR/UDP pinning          |
| `-cert`         | `""`           | Use your own TLS certificate PEM (e.g. from `mkcert`) instead of the self-signed one          |
| `-key`          | `""`           | Private key PEM for `-cert` (required together)                                               |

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
    Browser["🌐 Browser / Phone"] -->|HTTP · multipart · chunked| Server
    Watcher["runWatcher"] -->|atomic swap| Store["store.Store"]
    Server -->|gate + PIN| Auth["auth.Manager"]
    Server -->|read · write · sweep| Store
    Server -->|emit| Hub["hub.Hub"]
    Hub -->|SSE /api/events| Browser
    Hub -->|SSE /api/events| Android
    Hub -->|in-process| Desktop["🖥️ Shelf.exe tray / TUI"]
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
├── cmd/shelf-desktop/ Windows tray + Edge WebView2 app
├── hub/               Pub/sub bus for SSE and in-process subscribers
├── netutil/           LAN IP discovery, MIME, byte parsing, sanitizing
├── packaging/         Inno Setup installer script
├── server/            HTTP/SSE, REST, Range/ZIP streaming, watcher, peers, UDP discovery
├── store/             Disk-backed items, watches, settings.json, chunked uploads, audit
├── web/               Embedded UI (go:embed)
└── .github/workflows/ Automated releases (exe, installer, apk)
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
| `GET /api/items/{id}/qr.png`                               | Authed       | 320×320 QR for Wi-Fi, vCard, note, or item download                                                        |
| `POST /api/watch` · `DELETE /api/items/{id}/watch`         | Host         | Start / stop live file                                                                                     |
| `POST /api/watch-folder` · `DELETE /api/watch-folder/{id}` | Host         | Start / stop live folder                                                                                   |
| `POST /api/settings`                                       | Host         | `pin`, `guestUpload`, `guestDelete`, `maxStorage`, `maxFileSize`, `evictOldest`                            |
| `DELETE /api/items/{id}`                                   | `DelGate`    | Remove one item                                                                                            |
| `DELETE /api/items`                                        | Host         | Clear everything                                                                                           |
| `GET /dl/{id}`                                             | Authed       | Download (`Range`, `?inline=1`, `?dl=1` to count a pull) or bundle `.zip` (`?file=<fid>`)                   |
| `GET /zip`                                                 | Authed       | All (or `?ids=a,b`) as `.zip`                                                                              |
| `GET /qr.png`                                              | Authed       | 360×360 QR for the share URL                                                                               |
| `GET /icon.png`                                            | Public       | App icon                                                                                                   |
| `GET /manifest.webmanifest`                                | Public       | PWA manifest                                                                                               |
| `GET /sw.js`                                               | Public       | Service worker (caches the shell only)                                                                     |
| `GET /pwa/{name}`                                          | Public       | PWA icons (192, 512, maskable, apple-touch-icon)                                                           |
| `GET /fonts/{name}`                                        | Authed       | Self-hosted Geist woff2 files (no CDN, no external requests)                                               |

</details>

---

## 🔐 Security model

Shelf is built for a **trusted LAN**, not the open internet. Traffic never leaves your network and nothing is sent to any cloud. Use `-pin`, disable guest upload/delete, and set storage limits when sharing a network with people you don't fully trust. **Do not expose Shelf to the public internet.**

By default Shelf serves HTTPS with a self-signed certificate and pins its SHA-256 fingerprint in the QR code and UDP discovery. iOS and some browsers will show a warning once; that is expected. To remove it, use a locally trusted certificate:

```bash
mkcert -install                 # creates a local CA (install its root on your phone too)
mkcert 192.168.0.10 localhost   # writes 192.168.0.10+1.pem and -key.pem
shelf start -cert ./192.168.0.10+1.pem -key ./192.168.0.10+1-key.pem
```

The fingerprint is still computed and published, so Android and CLI pinning keep working either way.

Found a vulnerability? Please report it privately via [GitHub Security Advisories](https://github.com/hariharen9/Shelf/security/advisories/new). See [SECURITY.md](SECURITY.md) for the threat model and scope.

## 🧪 Development

```powershell
go vet ./...
go test -v ./...
```

## 🤝 Contributing

Bug reports, docs fixes, tests and focused PRs are all welcome. Start with the [bug report](https://github.com/hariharen9/Shelf/issues/new?template=bug_report.yml) or [feature request](https://github.com/hariharen9/Shelf/issues/new?template=feature_request.yml) form, then read [CONTRIBUTING.md](CONTRIBUTING.md).

## 📄 License

[Apache License 2.0](LICENSE) · Copyright 2026 Hariharen · see [NOTICE](NOTICE) for attribution.

<br/>

<div align="center">

**If Shelf saved you one cable or one "Accept" tap, drop it a ⭐**

<sub>Built by <a href="https://github.com/hariharen9">Hariharen</a> · <a href="https://shelfthis.netlify.app">shelfthis.netlify.app</a></sub>

</div>
