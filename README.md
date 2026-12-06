<div align="center">

<img src="assets/icon.png" alt="Shelf Icon" width="96" height="96" />

# Shelf

**Your personal, zero-cloud local-network dropbox for instant file, folder, and note transfers across PC, Browser, Android, and CLI.**

Run Shelf on your PC, pair once, and move files, folders, live builds, and snippets across every device on your Wi-Fi — **no cloud, no accounts, no cables, no compression, no limits.**

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![Windows](https://img.shields.io/badge/Windows-WebView2%20%2B%20Tray-0078D6?style=for-the-badge&logo=windows&logoColor=white)](#windows-desktop--tray-app)
[![Android](https://img.shields.io/badge/Android-Kotlin%20%2B%20Compose-3DDC84?style=for-the-badge&logo=android&logoColor=black)](#android-companion-app)
[![LAN Only](https://img.shields.io/badge/Privacy-100%25%20Local%20Wi--Fi-F97316?style=for-the-badge)](#architecture)
[![Zero Cloud](https://img.shields.io/badge/Cloud-None-18181B?style=for-the-badge)](#the-idea-a-shared-shelf-not-another-push-popup)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue?style=for-the-badge&logo=apache&logoColor=white)](LICENSE)
[![Website](https://img.shields.io/badge/Website-shelfthis.netlify.app-FF6A2C?style=for-the-badge&logo=netlify&logoColor=white)](https://shelfthis.netlify.app)

<br />

[The Idea](#-the-idea-a-shared-shelf-not-another-push-popup) · [Quick Start](#-quick-start) · [Windows App](#-windows-desktop--tray-app) · [Android App](#-android-companion-app) · [CLI](#-shelf-cli) · [Architecture](#-architecture) · [API](#-http--discovery-api) · [Website](https://shelfthis.netlify.app)

</div>

---

## ✨ The Idea: A Shared Shelf, Not Another Push Popup

Most local-transfer tools (**LocalSend**, AirDrop, Quick Share) are built around **synchronous push**:

> *"Open the app on Device B → Wait for discovery → Send from Device A → Tap Accept on Device B → Keep both screens awake until it finishes."*

That's fine for a one-off photo, but annoying the moment you're working across devices:
- You have to **initiate from the sender** and **be ready on the receiver at the exact same second**.
- Want to grab a file from your PC while walking away with your phone? You can't *pull* — you have to walk back and push it.
- Want to share a folder, 3 links, and an updated file with two devices? You have to push it twice.
- The other person doesn't have the app installed? You're stuck.

**Shelf flips the model to an asynchronous, pull-first shared board on your Wi-Fi:**

1. **Drop it on the shelf** from your PC (`Shelf.exe`), terminal (`shelf add`), browser, or Android (`Share → Shelf`).
2. **Pull it whenever you're ready** from any device on your network — no "Accept" prompts, no keeping both apps open, no resending.
3. **Zero-install for guests** — any phone or laptop without the app just scans the QR code and uses the full portal in its browser.
4. **Live Sync (Active Folders & Live Files)** — pick a folder or file on your PC and Shelf automatically keeps the newest version ready (`LIVE · v2`, `v3`…) whenever you save or add files.
5. **Self-cleaning** — set a TTL (`10m` / `1h` / `24h` / `7d`) or mark sensitive items **Burn-After-Pull (`🔥`)** so they vanish after one download.

### Shelf vs. LocalSend / Traditional Push Tools

| | **Shelf** | **LocalSend / AirDrop / Push Tools** |
| :--- | :--- | :--- |
| **Transfer model** | **Pull + Push** (shared Wi-Fi shelf) | **Push-only** (both devices must be active together) |
| **Receiving device** | Pulls anytime — **zero accept popups** | Must be open and manually tap **Accept** |
| **App required on other device?** | **No** — any browser works via QR | **Yes** — sender & receiver both need the app |
| **Live folders & auto-updating files** | **Built-in** (`Live Sync` tab & `LIVE · vN`) | Not supported — must re-send manually |
| **Notes & Links** | First-class text/link shelf + one-click copy | Awkward or requires separate clipboard/text flow |
| **1-to-Many sharing** | Drop once, any number of devices can pull | Must push separately to each device |
| **Auto-cleanup** | Built-in TTL expiry & **Burn-After-Pull (`🔥`)** | Manual cleanup in Downloads |

---

## 🧩 One Ecosystem, Every Screen

| Surface | What it does |
| :--- | :--- |
| **🖥️ Windows Desktop & Tray (`Shelf.exe`)** | Always-ready system tray host with a split-pane Edge WebView2 window, live **Connected devices** sidebar, in-app **Settings (`⚙`)**, Windows notifications, **Send to → Shelf** in Explorer, native file clipboard copy (`Ctrl+V`), and native pickers for **Live Sync**. |
| **📱 Android Companion (`Shelf.apk`)** | **2.4 MB** release-signed Kotlin + Compose app with a 4-tab floating dock (**Shelf**, **Live**, **Devices**, **Settings**), `+` speed dial, swipe-to-download/delete, **Item Detail** & **Share → Shelf** sheets, CameraX QR scanner, and **zero background drain**. |
| **🌐 Zero-Install Web Portal** | Any phone, tablet, or laptop on your Wi-Fi can scan the QR code and use the full UI in its browser — complete with rendered Markdown, PDF, media, and code previews. |
| **⌨️ `shelf` CLI & TUI** | Dedicated subcommand CLI (`shelf ls`, `shelf add`, `shelf pull`, `shelf watch-dir`, `shelf devices`, `shelf qr`, …) plus an interactive Bubble Tea terminal dashboard (`shelf start`). |

---

## 🚀 Key Features

- **Pair Once, Auto-Connect on Wi-Fi** — Shelf's server runs a lightweight UDP LAN discovery responder (`:7374`), so the Android app finds your PC automatically even if your router reassigns its local IP.
- **Live Sync (Active Folders & Live Files)** — Dedicated **Live Sync** tab lets you watch a local folder (Dropbox-style auto-upload of new/updated files) or a single file (atomic in-place replacement with `LIVE · vN` versioning).
- **Native Android Share Sheet (`Share → Shelf`)** — Send photos, videos, documents, or links directly from Gallery, Chrome, WhatsApp, or Files without opening a browser.
- **Rich Previews (including Rendered Markdown)** — Preview `.md`/`.markdown` files (with a Rendered/Raw toggle), images, `Range`-seeked video/audio, PDFs, and syntax-highlighted code right in the UI.
- **Folder & Multi-File Bundles** — Drop a folder or multiple files to group them into a single collapsible bundle, downloadable file-by-file or streamed on the fly as a `.zip`.
- **Chunked & Resumable Uploads** — Files larger than **8 MiB** automatically upload in **4 MiB** chunks with retry/offset resume across flaky Wi-Fi.
- **Burn-After-Pull (`🔥`) & TTL Expiration** — Keep items until removed or auto-expire in 10m / 1h / 24h / 7d; one-time items self-destruct after the first pull.
- **In-App Settings & Persisted Quotas** — Manage PIN lock, guest permissions, max storage/file size, oldest-first eviction (`settings.json`), upload defaults, themes, and Windows desktop integration right from `⚙` in the UI.
- **Live Connected Devices** — Real-time SSE peer tracking (`server/peers.go`) shows connected phones (`Shelf-Android/<Model>`) and browsers in the host sidebar.
- **Multi-Select & Keyboard Shortcuts** — Hover checkboxes + floating bulk bar (`Download .zip` / `Remove`), right-click / `⋯` menu, click-to-preview, `Ctrl+V` file clipboard copy in `Shelf.exe`, and `P` / `D` / `C` / `Del` / `/` / `Ctrl+A` shortcuts.

---

## ⚡ Quick Start

### Download Prebuilt Releases

Grab the latest builds directly from [**GitHub Releases**](https://github.com/hariharen9/Shelf/releases):
- **`Shelf-Setup.exe`** — Windows installer (Start Menu, Startup, **Send to → Shelf** in Explorer)
- **`Shelf.exe`** — Portable Windows Desktop & Tray app
- **`Shelf.apk`** — Android companion app

### Build & Install from Source

Requires **Go 1.24+** (and Android Studio / JDK 17 if building the Android APK):

```powershell
# Build Windows Desktop app into .\dist\ (Shelf.exe + Shelf.ico)
.\build.ps1

# Also build Android APK into .\dist\Shelf.apk
.\build.ps1 -Android

# Build Windows + Android AND install the `shelf` CLI to %USERPROFILE%\go\bin\shelf.exe
.\build.ps1 -All
```

To install **Shelf** as a registered Windows app (Start Menu, Windows Installed Apps, optional `-Desktop` / `-Startup`):
```powershell
.\install.ps1 -Startup
```
Remove anytime with `.\uninstall.ps1`.

### Where Everything Lands

| Artifact | Location | Purpose |
| :--- | :--- | :--- |
| **Windows Desktop App** | `.\dist\Shelf.exe` (installed to `%LOCALAPPDATA%\Programs\Shelf\Shelf.exe`) | System tray + WebView2 desktop app |
| **Android App** | `.\dist\Shelf.apk` | **2.4 MB** release-signed APK (`adb install -r .\dist\Shelf.apk`) |
| **CLI Tool** | `%USERPROFILE%\go\bin\shelf.exe` | Run `shelf` commands from any terminal |

> **Windows Firewall tip:** If your phone cannot reach your PC, allow `Shelf.exe` through Windows Defender Firewall for **Private networks**.

---

## 🖥️ Windows Desktop & Tray App

`cmd/shelf-desktop` wraps the Shelf server inside a lightweight native Windows host:
- **System Tray Resident**: Lives quietly in the tray; click to open/focus the Edge WebView2 window, close to minimize back to tray.
- **Split-Pane Desktop UI**: Pinned left panel for QR / Wi-Fi address / Host Controls / **Connected devices**, independent scrollable items area on the right.
- **Live Sync Tab**: Native Windows file (`GetOpenFileNameW`) and folder (`SHBrowseForFolderW`) pickers for watching live files and active folders.
- **In-App Settings (`⚙`) & Clipboard**: Persisted storage limits, PIN, startup/Explorer toggles, and `Copy` in row `⋯` menus puts files directly onto the Windows clipboard (`CF_HDROP`) so `Ctrl+V` pastes them anywhere.
- **Native Notifications**: Pops a Windows notification when a connected device uploads a file or note while the window is minimized.

---

## 📱 Android Companion App

Built in `android/` with **Kotlin**, **Jetpack Compose**, **OkHttp**, and **CameraX** (`2.4 MB` R8-minified release APK):
- **Zero Background Drain**: No `Service`, no `ForegroundService`, no `WorkManager`. Connects only while open (or via Share Sheet) and closes its SSE stream on exit.
- **Floating Dock & `+` Speed Dial**: Switch between **Shelf**, **Live**, **Devices**, and **Settings** (with 5 live accent swatches & compact rows), or tap **`+`** to upload files, add a note, or scan a QR code.
- **Swipe Actions & Item Detail Sheet**: Swipe right to download/copy, swipe left to delete, long-press to multi-select `.zip`, or tap any row for an in-app Image / Rendered Markdown preview and 4-column stats.
- **Share → Shelf Sheet**: Stacked preview, `Keep for` TTL pills (`10m`–`Forever`), **Burn after pull**, and **Bundle into one** switches.

---

## ⌨️ `shelf` CLI

Install via `go install ./cmd/shelf` (or `.\build.ps1 -All`). Client subcommands talk to your running `Shelf.exe` or `shelf start` at `$SHELF_URL` (default `http://127.0.0.1:7373`, override with `-url`).

### Subcommands

| Command | Description |
| :--- | :--- |
| `shelf start` *(or `shelf`)* | Start the Shelf server & interactive Bubble Tea TUI |
| `shelf ls` | List active items (`ID`, `TYPE`, `NAME`, `SIZE`, `FROM`, `LIVE vN` / `burn`), or `-json` |
| `shelf add <path...>` | Upload files or folders (auto-bundles directories; supports `--ttl 1h`, `--burn`, `--bundle`, `-` for stdin) |
| `shelf note <text...>` | Add a text note or link (`--ttl`, `--burn`, or piped stdin) |
| `shelf watch <file>` | Watch a local file and auto-update it in place when changed |
| `shelf unwatch <id\|name>` | Stop watching a live file without removing it |
| `shelf watch-dir <dir>` | Auto-sync any file added or updated in a local folder |
| `shelf unwatch-dir <id>` | Stop watching a live folder |
| `shelf pull <id\|name>` | Download a file/bundle `.zip` (or reveal a note); `--all` downloads `shelf.zip` |
| `shelf rm <id\|name...>` | Remove items by ID prefix or name |
| `shelf clear` | Remove all items from Shelf |
| `shelf status` | Show share URL, storage usage, PIN, and guest permissions |
| `shelf devices` | List devices seen on Shelf and their recent activity |
| `shelf qr` | Print a scannable ASCII QR code in the terminal |
| `shelf open` | Open Shelf in your default browser |
| `shelf settings` | Toggle `-guest-upload=true/false` and `-guest-delete=true/false` live |

### `shelf start` Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-port` | `7373` | TCP port to listen on (`0.0.0.0`) |
| `-dir` | `./shelf-data` | Directory for `index.json`, `watch_folders.json`, `files/`, `tmp/`, `sessions.json`, and `audit.json` |
| `-guest-upload` | `true` | Allow other devices to upload files/notes (`false` for pull-only mode) |
| `-guest-delete` | `false` | Allow other devices to remove individual items |
| `-pin` | `""` | Require a PIN on non-host devices (`"auto"` generates a random 4-digit PIN) |
| `-max-file` | `""` | Max single file upload size (e.g. `"500MB"`, `"2GB"`) |
| `-max-storage` | `""` | Max total storage budget (e.g. `"5GB"`) |
| `-evict-oldest` | `true` | Evict oldest items when `-max-storage` is full (`false` rejects new uploads) |
| `-watch` | `""` | Local file path to watch and auto-update on startup |
| `-watch-dir` | `""` | Local folder path to auto-sync on startup |
| `-qr-invert` | `false` | Invert terminal QR colors if a camera struggles to scan it |
| `-open` | `true` | Open `http://localhost:<port>` in your browser on startup |
| `-plain` | `false` | Plain scrolling log output instead of the interactive TUI |

```powershell
# Start with auto-PIN, 5 GB storage cap, and a live-watched APK
shelf start -pin auto -max-storage 5GB -watch .\dist\Shelf.apk

# Push a folder with 1-hour expiry to your running Shelf.exe
shelf add .\photos --ttl 1h
```

---

## 🧱 Architecture

```text
shelf/
├── .github/workflows/ # Automated GitHub Releases (Shelf.exe, Shelf-Setup.exe, Shelf.apk)
├── android/           # Native Kotlin + Jetpack Compose Android app (Share Sheet + CameraX QR)
├── assets/            # Brand icons (icon.png, icon-nobg.png)
├── auth/              # Host IP detection, guest permission gates, persistent PIN sessions
├── cmd/shelf/         # `shelf` CLI subcommands, flag parsing, signal handling, Bubble Tea TUI
├── cmd/shelf-desktop/ # Windows system tray + native Edge WebView2 desktop app
├── hub/               # Pub/sub event bus for SSE pings and in-process subscribers
├── netutil/           # LAN IP discovery, MIME classification, byte parsing, sanitization
├── packaging/         # Windows Inno Setup installer script
├── server/            # HTTP/SSE server, REST handlers, Range/ZIP streaming, watcher, live peers, UDP :7374 discovery
├── store/             # Disk-backed item store, watched files/folders, settings.json, chunked uploads, audit log
└── web/               # Embedded web UI assets (index.html, login.html, icon.png) via go:embed
```

### Core Data Flow

```mermaid
flowchart LR
    Android["Android App (Share Sheet / Compose)"] -->|UDP :7374 Probe| Discovery["server.runDiscovery"]
    Android -->|HTTP / Chunked / SSE| Server["server.Server (:7373)"]
    CLI["shelf CLI"] -->|HTTP REST| Server
    Browser["Phone / Browser"] -->|HTTP / Multipart / Chunked| Server
    Watcher["server.runWatcher"] -->|Atomic Swap| Store["store.Store"]
    Server -->|Gate & PIN Check| Auth["auth.Manager"]
    Server -->|Read / Write / Sweep| Store
    Server -->|Emit Activity| Hub["hub.Hub"]
    Hub -->|SSE /api/events| Browser
    Hub -->|SSE /api/events| Android
    Hub -->|In-Process Events| Desktop["Shelf.exe Tray / TUI"]
    Hub -->|Persist| Audit["store.AuditLog"]
```

---

## 🔌 HTTP & Discovery API

| Endpoint | Access | Purpose |
| :--- | :--- | :--- |
| `UDP :7374` (`SHELF_DISCOVER_V1`) | LAN | Responds with `{ proto, name, url, port, pinRequired }` for zero-config Wi-Fi discovery |
| `GET /` | Public (or PIN) | Serves the web UI (or PIN login page when unauthenticated) |
| `POST /login` | Public | Validates PIN and sets an `HttpOnly` 7-day `shelf` session cookie |
| `GET /api/state` | Authed | Returns `{ me, items, watchFolders, peers, now, storage }` (host paths & one-time note text redacted for guests) |
| `GET /api/events` | Authed | Server-Sent Events stream (`data: u`) for live UI updates |
| `GET /api/audit` | Host only | Returns up to 200 recent activity events |
| `POST /api/upload` | `AddGate` | Multipart file or bundle (`?bundle=1&ttl=...&maxHits=...`) upload |
| `POST /api/upload/init` | `AddGate` | Starts or resumes a chunked upload session |
| `PUT /api/upload/chunk/{id}` | `AddGate` | Appends a chunk at `?offset=...` (returns `409` with server offset on mismatch) |
| `POST /api/upload/finish/{id}` | `AddGate` | Finalizes a chunked upload into the store |
| `POST /api/note` | `AddGate` | Creates a text note (`{ text, ttl, maxHits }`) |
| `POST /api/items/{id}/reveal` | Authed | Reveals a one-time note and burns it if `maxHits` is reached |
| `POST /api/watch` | Host only | Registers a local file (`{ path }`) for live atomic updates |
| `DELETE /api/items/{id}/watch` | Host only | Stops watching a live file without deleting it |
| `POST /api/watch-folder` | Host only | Registers a local folder (`{ path }`) for Dropbox-style live sync |
| `DELETE /api/watch-folder/{id}` | Host only | Stops watching a live folder |
| `POST /api/settings` | Host only | Updates & persists `pin`, `guestUpload`, `guestDelete`, `maxStorage`, `maxFileSize`, `evictOldest` |
| `DELETE /api/items/{id}` | `DelGate` | Removes a single item and its backing files |
| `DELETE /api/items` | Host only | Clears all items and backing files |
| `GET /dl/{id}` | Authed | Downloads a file (supports `Range` & `?inline=1`) or streams a bundle `.zip` (`?file=<fid>`) |
| `GET /zip` | Authed | Streams all (or `?ids=id1,id2`) stored files and bundles as `.zip` |
| `GET /qr.png` | Authed | Returns a 360×360 PNG QR code for the share URL |
| `GET /icon.png` | Public | Serves the embedded Shelf app icon |

---

## 🧪 Development & Testing

```powershell
go vet ./...
go test -v ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full development setup, build commands, project layout, and pull-request guidelines.

---

## 🤝 Contributing

Contributions are welcome — bug reports, docs fixes, tests, and focused pull requests. Start with the [bug report](https://github.com/hariharen9/Shelf/issues/new?template=bug_report.yml) or [feature request](https://github.com/hariharen9/Shelf/issues/new?template=feature_request.yml) forms, and read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a PR.

## 🔐 Security

Shelf is a trusted-LAN tool, not a hardened internet-facing service. Please report vulnerabilities privately through [GitHub Security Advisories](https://github.com/hariharen9/Shelf/security/advisories/new), not in a public issue. See [SECURITY.md](SECURITY.md) for scope, the threat model, and response expectations.

## 📄 License

Shelf is released under the [Apache License 2.0](LICENSE).

```text
Copyright 2026 Hariharen

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0
```

Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the [LICENSE](LICENSE) file for the full text, and [NOTICE](NOTICE) for attribution.
