# Shelf

**A fast, self-contained local-network portal for sharing files, folders, and text across your devices.**

Run Shelf on your PC, scan the terminal QR code with your phone, and immediately push or pull files, folders, and notes over your Wi-Fi—no cloud, no accounts, no cables, and no app install required.

---

## Highlights

- **Single-Binary, Zero-Config Portal** — Embedded HTML/CSS/JS UI (`//go:embed`) with automatic light/dark mode and a custom, popup-free native-feeling interface.
- **QR Code + Live Sync** — Prints a scannable ASCII QR code in the terminal and serves `/qr.png` in the host UI. Connected devices stay in sync in real time via Server-Sent Events (`/api/events`).
- **Folder & Multi-File Bundles** — Pick a folder or drop multiple files to group them into a single collapsible bundle, downloadable file-by-file or streamed on the fly as a `.zip`.
- **Chunked & Resumable Uploads** — Files larger than 8 MB automatically upload in 4 MiB chunks with automatic retries and `localStorage` resume across dropped Wi-Fi connections.
- **Burn-After-Pull (`🔥`)** — Mark sensitive files or notes as one-time: files self-destruct after the first download, and one-time notes stay hidden until revealed once.
- **In-Browser Previews** — Preview images, stream video/audio (with HTTP `Range` seeking), view PDFs, and read syntax-highlighted code/text files right in the browser.
- **TTL Auto-Expiration** — Keep items until removed, or set them to auto-expire in 10 minutes, 1 hour, 24 hours, or 7 days.
- **Storage Quotas & Limits** — Cap maximum single-file size (`-max-file`) and total disk budget (`-max-storage`) with optional oldest-first eviction (`-evict-oldest`).
- **Host Controls, PIN Auth & Audit Log** — The host PC (`localhost` or local LAN IPs) can toggle guest add/remove permissions live, require a PIN (`-pin auto` or custom), and inspect the persisted activity log.

---

## Quick Start

### Prerequisites
- Go **1.22+**

### Run from source
```powershell
go run ./cmd/shelf
```

### Build & Install on Windows
```powershell
# Build Shelf.exe (Windows tray/desktop app) and shelf-cli.exe into .\dist\
.\build.ps1

# Install Shelf as a dedicated Windows app (Start Menu, Installed Apps, optional -Desktop / -Startup)
.\install.ps1 -Startup
```

Or run the CLI directly from source:
```powershell
go run ./cmd/shelf
```

Then open **`http://localhost:7373`** on your PC, or scan the terminal QR code from any phone or tablet on the same Wi-Fi network.

> **Windows Firewall tip:** If your phone can't connect, allow `shelf` through Windows Defender Firewall for **Private networks**.

---

## CLI Flags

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
| `-qr-invert` | `false` | Invert terminal QR colors if your phone camera struggles to scan it |

Set `NO_COLOR=1` in your environment to disable ANSI terminal colors.

### Examples
```powershell
# Require an auto-generated 4-digit PIN and cap storage at 5 GB
go run ./cmd/shelf -pin auto -max-storage 5GB

# Pull-only kiosk mode on port 9090
go run ./cmd/shelf -port 9090 -guest-upload=false

# Strict 100 MB per-file cap, 1 GB total without auto-eviction
go run ./cmd/shelf -max-file 100MB -max-storage 1GB -evict-oldest=false
```

---

## Architecture

Shelf is structured as a modular Go core so it can power the CLI today and future desktop, tray, or mobile apps without rewriting the storage or HTTP engine:

```text
shelf/
├── cmd/shelf/         # CLI entrypoint, flag parsing, signal handling, interactive TUI
├── cmd/shelf-desktop/ # Windows system tray + native Edge WebView2 desktop app
├── server/            # Decoupled HTTP/SSE server, REST handlers, Range/ZIP streaming
├── store/           # Disk-backed item store, chunked upload sessions, audit log
├── auth/            # Host IP detection, guest permission gates, persistent PIN sessions
├── hub/             # Pub/sub event bus for SSE pings and in-process subscribers
├── netutil/         # LAN IP discovery, MIME classification, byte parsing, sanitization
└── web/             # Embedded UI assets (index.html, login.html) via go:embed
```

### Core Data Flow

```mermaid
flowchart LR
    Client["Phone / Browser"] -->|HTTP / Multipart / Chunked| Server["server.Server"]
    Server -->|Gate & PIN Check| Auth["auth.Manager"]
    Server -->|Read / Write / Sweep| Store["store.Store"]
    Server -->|Emit Activity| Hub["hub.Hub"]
    Hub -->|SSE /api/events| Client
    Hub -->|In-Process Events| TUI["cmd/shelf TUI"]
    Hub -->|Persist| Audit["store.AuditLog"]
```

---

## HTTP API

| Method & Path | Access | Purpose |
| :--- | :--- | :--- |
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
| `GET /dl/{id}` | Authed | Downloads a file (supports `Range` & `?inline=1`) or streams a bundle `.zip` (`?file=<fid>` for a single bundle entry) |
| `GET /zip` | Authed | Streams all stored files and bundles as `shelf.zip` |
| `GET /qr.png` | Authed | Returns a 360×360 PNG QR code for the share URL |

---

## Development & Testing

Run static checks and the full test suite:
```powershell
go vet ./...
go test -v ./...
```
