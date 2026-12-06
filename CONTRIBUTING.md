# Contributing to Shelf

Thanks for your interest in Shelf. This project is a local-network, pull-first file and note board with a Go server, a Windows tray app, a web portal, a CLI/TUI, and an Android client. Contributions of all sizes are welcome — bug reports, docs fixes, design feedback, tests, and code.

By participating, you agree to keep discussion respectful and focused on improving the project. There is no separate CLA; contributions are accepted under the project's license (see [License](#license)).

## Ways to contribute

- **Report a bug** with the [bug report form](https://github.com/hariharen9/Shelf/issues/new?template=bug_report.yml).
- **Request a feature** with the [feature request form](https://github.com/hariharen9/Shelf/issues/new?template=feature_request.yml).
- **Improve docs** — README, website copy, API tables, screenshots, or this guide.
- **Send a pull request** for a focused fix or feature. For large changes, open an issue first so we can agree on the approach.
- **Test on real devices** — Windows versions, Android models, browsers, and mixed networks are all useful.

## Development setup

### Requirements

- **Go 1.24+** for the server, CLI, and desktop app.
- **Windows 10/11** for the native desktop app (WebView2 runtime is required; it ships with current Windows).
- **macOS** and **Linux** build the tray app too: macOS needs cgo (Xcode command line tools), Linux builds
  with `CGO_ENABLED=0` because the tray talks to DBus directly and needs no GTK headers. At runtime the tray
  needs a StatusNotifier host; on GNOME that means an AppIndicator extension.
- **JDK 17** and **Android SDK 35** for the Android app.
- **Inno Setup 6** (optional) to build `Shelf-Setup.exe`.
- PowerShell 7+ is recommended on Windows.

`go build ./...`, `go vet ./...`, and `go test ./...` must pass on Windows, macOS, and Linux. Platform code
belongs behind build tags: `host_windows.go`, `host_unix.go`, `clip_darwin.go`, `clip_linux.go`.

### Run from source

```powershell
# Start the server + interactive TUI
go run ./cmd/shelf start

# Or start with a separate data directory and an auto-generated PIN
go run ./cmd/shelf start -dir .\shelf-data -pin auto
```

Open the printed LAN URL (or scan the terminal QR) from another device on the same network.

### Build artifacts

```powershell
# Windows desktop app only -> .\dist\Shelf.exe + Shelf.ico
.\scripts\build.ps1

# Desktop app + release APK -> .\dist\Shelf.apk
.\scripts\build.ps1 -Android

# Desktop app + APK + install the CLI
.\scripts\build.ps1 -All
```

On macOS or Linux:

```bash
./scripts/build-unix.sh    # -> dist/shelf and dist/Shelf (Shelf.app on macOS)
```

The Android module can also be built directly:

```powershell
cd android
.\gradlew.bat assembleDebug
```

Release signing is optional for local builds. It reads `android/keystore.properties` and the keystore referenced there; do not commit either file.

### Checks

Run these before opening a pull request:

```powershell
gofmt -w .        # or gofmt -w on the files you changed
go vet ./...
go test ./...
```

For UI changes, also build and smoke-test the affected client manually. Automated tests cover the Go core; web and Android UI are currently validated by hand.

## Project layout

| Path | Responsibility |
| :--- | :--- |
| `cmd/shelf/` | CLI subcommands, flags, Bubble Tea TUI, plain log mode |
| `cmd/shelf-desktop/` | Windows tray, WebView2 host, native Win32 helpers |
| `server/` | HTTP/SSE API, uploads/downloads, ZIP, discovery, watcher |
| `store/` | Disk-backed item store, quotas, watched files/folders, audit, settings |
| `auth/` | Host detection, PIN sessions, guest permission gates |
| `hub/` | In-process change pings and structured events |
| `netutil/` | Filename sanitising, byte parsing, MIME, LAN IP helpers |
| `web/` | Embedded portal (`index.html`, `login.html`) |
| `android/` | Kotlin + Jetpack Compose client |
| `packaging/` | Inno Setup installer script |
| `website/` | Static marketing site (Tailwind CDN) |

## Coding guidelines

- **Go**: keep it idiomatic and `gofmt`-clean. Prefer the standard library. Discuss new dependencies in an issue first. Preserve the existing package boundaries — `store` owns state, `server` owns transport, `hub` decouples side effects, `auth` owns access.
- **API compatibility**: the web, desktop, CLI, and Android clients share the same HTTP contract. Avoid breaking routes, JSON fields, or event names without a migration plan. Add tests for new behaviour where practical.
- **Web UI**: plain HTML/CSS/JS with no build step. Match the existing visual language and keep the desktop bridge checks (`window.shelf*`) optional so browser use still works.
- **Android**: Kotlin + Compose, Material 3. Keep the foreground-only design — no `Service`, `WorkManager`, or background polling. Respect `minSdk 26`.
- **Windows native code**: keep it isolated behind `//go:build windows` and provide sensible fallbacks where possible.
- **Errors and logs**: return useful errors, avoid leaking PINs, session cookies, or full host paths in guest-visible responses.

## Pull requests

1. Fork the repository and create a branch from `master`.
2. Keep the change focused; separate refactors from behaviour changes.
3. Include a clear description: the problem, the approach, and how you tested it.
4. Add or update tests when changing server, store, auth, or CLI behaviour.
5. Include screenshots or a short recording for visible UI changes.
6. Reference the related issue, if any (`Fixes #123`).
7. Make sure `go vet ./...` and `go test ./...` pass.

Maintainers may ask for changes or suggest a smaller scope. Please do not take it personally — the goal is to keep the project small, reliable, and easy to maintain.

## Security

Please do **not** open a public issue for a security vulnerability. Follow [SECURITY.md](SECURITY.md) and use GitHub's private vulnerability reporting.

## License

Shelf is licensed under the [Apache License 2.0](LICENSE). By submitting a contribution, you agree that it may be distributed under the same license, as described in Section 5 of the license. You retain copyright over your contributions.
