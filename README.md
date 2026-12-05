<div align="center">

<img src="assets/icon.png" alt="Shelf Icon" width="96" height="96" />

# Shelf

**Your personal, zero-cloud local-network dropbox for instant file, folder, and note transfers across PC, Browser, and Android.**

Run Shelf on your PC, pair once, and move files, folders, and snippets across every device on your Wi-Fi — **no cloud, no accounts, no cables, no compression, no limits.**

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![Windows](https://img.shields.io/badge/Windows-WebView2%20%2B%20Tray-0078D6?style=for-the-badge&logo=windows&logoColor=white)](#windows-desktop--tray-app)
[![Android](https://img.shields.io/badge/Android-Kotlin%20%2B%20Compose-3DDC84?style=for-the-badge&logo=android&logoColor=black)](#android-companion-app)
[![LAN Only](https://img.shields.io/badge/Privacy-100%25%20Local%20Wi--Fi-F97316?style=for-the-badge)](#architecture)
[![Zero Cloud](https://img.shields.io/badge/Cloud-None-18181B?style=for-the-badge)](#the-idea-a-shared-shelf-not-another-push-popup)

<br />

[Quick Start](#-quick-start) · [Windows App](#-windows-desktop--tray-app) · [Android App](#-android-companion-app) · [CLI & Flags](#-cli-flags) · [Architecture](#-architecture) · [HTTP API](#-http-api)

</div>

---

## ✨ The Idea: A Shared Shelf, Not Another Push Popup

Most local-transfer tools (**LocalSend**, AirDrop, Quick Share) are built around **synchronous push**:

> *"Open the app on Device B → Wait for discovery → Send from Device A → Tap Accept on Device B → Keep both screens awake until it finishes."*

That's fine for a one-off photo, but annoying the moment you're working across devices:
- You have to **initiate from the sender** and **be ready on the receiver at the exact same second**.
- Want to grab a file from your PC while walking away with your phone? You can't *pull* — you have to walk back and push it.
- Want to share a folder, 3 links, and an APK with two devices? You have to push it twice.
- The other person doesn't have the app installed? You're stuck.

**Shelf flips the model to an asynchronous, pull-first shared board on your Wi-Fi:**

1. **Drop it on the shelf** from your PC (`Shelf.exe`), terminal, browser, or Android (`Share → Shelf`).
2. **Pull it whenever you're ready** from any device on your network — no "Accept" prompts, no keeping both apps open, no resending.
3. **Zero-install for guests** — any phone or laptop without the app just scans the QR code and uses the full portal in its browser.
4. **Self-cleaning** — set a TTL (`10m` / `1h` / `24h` / `7d`) or mark sensitive items **Burn-After-Pull (`🔥`)** so they vanish after one download.

### Shelf vs. LocalSend / Traditional Push Tools

| | **Shelf** | **LocalSend / AirDrop / Push Tools** |
| :--- | :--- | :--- |
| **Transfer model** | **Pull + Push** (shared Wi-Fi shelf) | **Push-only** (both devices must be active together) |
| **Receiving device** | Pulls anytime — **zero accept popups** | Must be open and manually tap **Accept** |
| **App required on other device?** | **No** — any browser works via QR | **Yes** — sender & receiver both need the app |
| **Notes & Links** | First-class text/link shelf + one-click copy | Awkward or requires separate clipboard/text flow |
| **1-to-Many sharing** | Drop once, any number of devices can pull | Must push separately to each device |
| **Auto-cleanup** | Built-in TTL expiry & **Burn-After-Pull (`🔥`)** | Manual cleanup in Downloads |

---

## 🧩 One Ecosystem, Every Screen

| Surface | What it does |
| :--- | :--- |
| **🖥️ Windows Desktop & Tray (`Shelf.exe`)** | Always-ready system tray host with a native Edge WebView2 window, Windows toast notifications on guest uploads, tray PIN toggle, and **Send to → Shelf** right-click integration in File Explorer. |
| **📱 Android Companion (`Shelf.apk`)** | Native Kotlin + Jetpack Compose app. Pair once via CameraX QR scanner or Wi-Fi auto-discovery, share files/links straight from **any** Android app (`Share → Shelf`), and transfer both ways with **zero background battery drain**. |
| **🌐 Zero-Install Web Portal** | Any phone, tablet, or laptop on your Wi-Fi can just scan the QR code and use the full UI in its browser — no app required. |
| **⌨️ Terminal CLI & TUI (`shelf-cli.exe`)** | Lightweight Bubble Tea terminal dashboard with an ASCII QR code, live transfer feed, and headless/kiosk flags for servers or power users. |

---

## 🚀 Key Features

- **Pair Once, Auto-Connect on Wi-Fi** — Shelf's server broadcasts a lightweight UDP LAN discovery responder (`:7374`), so the Android app finds your PC automatically even if your router reassigns its local IP.
- **Native Android Share Sheet (`Share → Shelf`)** — Send photos, videos, documents, or links directly from Gallery, Chrome, WhatsApp, or Files without opening a browser.
- **Folder & Multi-File Bundles** — Drop a folder or multiple files to group them into a single collapsible bundle, downloadable file-by-file or streamed on the fly as a `.zip`.
- **Chunked & Resumable Uploads** — Files larger than **8 MiB** automatically upload in **4 MiB** chunks with retry/offset resume across flaky Wi-Fi.
- **Burn-After-Pull (`🔥`)** — Mark sensitive files or notes as one-time: files self-destruct after the first download, and one-time notes stay hidden until revealed once.
- **In-Browser Previews** — Preview images, stream video/audio (with HTTP `Range` seeking), view PDFs, and inspect text/code right in the UI.
- **TTL Auto-Expiration & Quotas** — Keep items until removed or auto-expire in 10m / 1h / 24h / 7d; enforce `-max-file` and `-max-storage` caps with optional oldest-first eviction.
- **PIN Lock, Host Controls & Audit Log** — Toggle guest upload/delete permissions live, lock access behind a 4-digit PIN (`-pin auto` or custom), and review persisted activity logs.

---

## ⚡ Quick Start

### Option 1: Windows Desktop + Android App (Recommended)

1. **Build the Windows binaries** (requires Go **1.24+**):
   ```powershell
   .\build.ps1
   ```
   Outputs to `.\dist\`: `Shelf.exe` (desktop/tray app), `shelf-cli.exe` (CLI/TUI), and `Shelf.ico`.

2. **Install Shelf as a Windows app** *(optional)*:
   ```powershell
   .\install.ps1 -Startup
   ```
   Registers **Shelf** in Start Menu / Installed Apps (and optionally Desktop / Run-on-Startup). Remove anytime with `.\uninstall.ps1`.

3. **Build or install the Android APK**:
   ```powershell
   Push-Location .\android
   .\gradlew.bat assembleDebug --no-daemon
   Pop-Location
   ```
   Install `android\app\build\outputs\apk\debug\app-debug.apk` (or `dist\Shelf.apk`) on your phone (`adb install -r .\dist\Shelf.apk`), open **Shelf**, and tap **Scan QR** or pick your PC from **Discovered on Wi-Fi**.

---

### Option 2: Run CLI / TUI from Source

```powershell
go run ./cmd/shelf
```

Then open **`http://localhost:7373`** on your PC, or scan the terminal QR code from any device on the same Wi-Fi network.

> **Windows Firewall tip:** If your phone cannot reach your PC, allow `Shelf.exe` / `shelf-cli.exe` through Windows Defender Firewall for **Private networks**.

---

## 🖥️ Windows Desktop & Tray App

`cmd/shelf-desktop` wraps the Shelf server inside a lightweight native Windows host:
- **System Tray Resident**: Lives quietly in the tray; click to open/focus the Edge WebView2 window, close to minimize back to tray.
- **Native Notifications**: Pops a Windows notification when a connected phone uploads a file or note while the window is minimized.
- **Tray PIN Toggle**: Generate, view, or clear a 4-digit guest PIN right from the tray menu.
- **Explorer Integration**: Toggle **Send to → Shelf** in the tray menu to right-click any file or folder in Windows Explorer and push it straight onto your shelf.

---

## 📱 Android Companion App

Built in `android/` with **Kotlin**, **Jetpack Compose**, **OkHttp**, and **CameraX**:
- **Zero Background Drain**: No `Service`, no `ForegroundService`, no `WorkManager`. Connects only while open (or when invoked via Share Sheet) and closes its SSE stream on exit.
- **Modern CameraX QR Scanner**: Custom dark viewfinder with Shelf's orange frame and torch toggle.
- **Native File & Note Feed**: Search, `All / Files / Notes / Bundles` filter pills, real-time SSE sync, one-tap copy/reveal for notes, and direct downloads to `Downloads/Shelf`.

---

## 🎛️ CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-port` | `7373` | TCP port to listen on (`0.0.0.0`) |
| `-dir` | `./shelf-data` | Directory for `index.json`, `files/`, `tmp/`, `sessions.json`, and `audit.json` |
| `-guest-upload` | `true` | Allow other devices to upload files/notes (`false` for pull-only mode) |
| `-guest-delete` | `false` | Allow other devices to remove individual items |
| `-pin` | `""` | Require a PIN on non-host devices (`"auto"` generates a random 4-digit PIN) |
| `-max-file` | `""` | Max single file upload size (e.g. `"500MB"`, `"2GB"`) |
| `-max-storage` | `""` | Max total storage budget (e.g. `"5GB"`) |
| `-evict-oldest` | `true` | Evict oldest items when `-max-storage` is full (`false` rejects new uploads) |
| `-qr-invert` | `false` | Invert terminal QR colors if a camera struggles to scan it |

Set `NO_COLOR=1` in your environment to disable ANSI terminal colors.

```powershell
# Auto-generated 4-digit PIN with a 5 GB storage cap
go run ./cmd/shelf -pin auto -max-storage 5GB

# Pull-only kiosk mode on port 9090
go run ./cmd/shelf -port 9090 -guest-upload=false

# Strict 100 MB per-file cap, 1 GB total without auto-eviction
go run ./cmd/shelf -max-file 100MB -max-storage 1GB -evict-oldest=false
```

---

## 🧱 Architecture

```text
shelf/
├── android/           # Native Kotlin + Jetpack Compose Android companion app (Share Sheet + CameraX QR)
├── assets/            # Shared brand icon (icon.png)
├── auth/              # Host IP detection, guest permission gates, persistent PIN sessions
├── cmd/shelf/         # CLI entrypoint, flag parsing, signal handling, Bubble Tea TUI
├── cmd/shelf-desktop/ # Windows system tray + native Edge WebView2 desktop app
├── hub/               # Pub/sub event bus for SSE pings and in-process subscribers
├── netutil/           # LAN IP discovery, MIME classification, byte parsing, sanitization
├── packaging/         # Windows installer packaging assets
├── server/            # HTTP/SSE server, REST handlers, Range/ZIP streaming, UDP :7374 LAN discovery
├── store/             # Disk-backed item store, chunked upload sessions, audit log
└── web/               # Embedded web UI assets (index.html, login.html, icon.png) via go:embed
```

### Core Data Flow

```mermaid
flowchart LR
    Android["Android App (Share Sheet / Compose)"] -->|UDP :7374 Probe| Discovery["server.runDiscovery"]
    Android -->|HTTP / Chunked / SSE| Server["server.Server (:7373)"]
    Browser["Phone / Browser"] -->|HTTP / Multipart / Chunked| Server
    Server -->|Gate & PIN Check| Auth["auth.Manager"]
    Server -->|Read / Write / Sweep| Store["store.Store"]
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
| `GET /api/state` | Authed | Returns `{ me, items, now, storage }` (one-time note text is redacted) |
| `GET /api/events` | Authed | Server-Sent Events stream (`data: u`) for live UI updates |
| `GET /api/audit` | Host only | Returns up to 200 recent activity events |
| `POST /api/upload` | `AddGate` | Multipart file or bundle (`?bundle=1&ttl=...&maxHits=...`) upload |
| `POST /api/upload/init` | `AddGate` | Starts or resumes a chunked upload session |
| `PUT /api/upload/chunk/{id}` | `AddGate` | Appends a chunk at `?offset=...` (returns `409` with server offset on mismatch) |
| `POST /api/upload/finish/{id}` | `AddGate` | Finalizes a chunked upload into the store |
| `POST /api/note` | `AddGate` | Creates a text note (`{ text, ttl, maxHits }`) |
| `POST /api/items/{id}/reveal` | Authed | Reveals a one-time note and burns it if `maxHits` is reached |
| `POST /api/settings` | Host only | Toggles `guestUpload` and `guestDelete` at runtime |
| `DELETE /api/items/{id}` | `DelGate` | Removes a single item and its backing files |
| `DELETE /api/items` | Host only | Clears all items and backing files |
| `GET /dl/{id}` | Authed | Downloads a file (supports `Range` & `?inline=1`) or streams a bundle `.zip` (`?file=<fid>`) |
| `GET /zip` | Authed | Streams all stored files and bundles as `shelf.zip` |
| `GET /qr.png` | Authed | Returns a 360×360 PNG QR code for the share URL |
| `GET /icon.png` | Public | Serves the embedded Shelf app icon |

---

## 🧪 Development & Testing

```powershell
go vet ./...
go test -v ./...
```
