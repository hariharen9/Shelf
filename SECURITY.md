# Security Policy

Shelf is a local-network tool. It is designed to be run by a trusted host on a trusted network, such as a home or small-office Wi-Fi. It is not a hardened internet-facing service.

## Supported versions

Security fixes are made on the current release line.

| Version | Supported |
| :--- | :--- |
| `1.0.x` | Yes |
| Older / unreleased commits | Best effort only |

If you are running a build from `master`, please reproduce the issue on the latest commit before reporting it.

## Reporting a vulnerability

**Please do not open a public GitHub issue for security problems.**

Use GitHub's private vulnerability reporting:

- [Open a private security advisory](https://github.com/hariharen9/Shelf/security/advisories/new)

If you cannot use that form, contact the maintainer through the GitHub profile [@hariharen9](https://github.com/hariharen9) and ask for a private channel. Do not include exploit details in a public message.

Please include:

- A description of the issue and its impact.
- The affected component (server, web portal, desktop app, CLI, Android app) and version/commit.
- Reproduction steps or a minimal proof of concept.
- The network setup required (same LAN, guest vs host, PIN enabled or disabled).
- Any suggested fix or mitigation.

## What to expect

- **Acknowledgement:** best effort within 7 days.
- **Assessment:** we will confirm the issue, identify affected versions, and agree on a disclosure timeline with you.
- **Fix and disclosure:** we aim to release a fix and publish an advisory within 90 days of confirmation. We will credit you in the advisory unless you prefer to remain anonymous.
- **No bug bounty:** this is a volunteer project and does not offer monetary rewards.

Please give us a reasonable opportunity to fix the issue before publishing details. Good-faith research that follows this policy will not be pursued or reported.

## Scope

In scope:

- Authentication or authorisation bypass (host/guest gates, PIN sessions, session persistence).
- Access to files, notes, watched paths, or audit data that should be redacted or restricted.
- Path traversal, unsafe bundle extraction, filename handling, or arbitrary file write/read.
- Remote code execution, command injection, or memory-safety issues in the Go server, desktop shell, CLI, or Android client.
- Cross-site scripting or request forgery in the web portal that has meaningful impact.
- Denial-of-service issues that are remotely triggerable and disproportionate to the tool's purpose.
- Vulnerabilities in the update, installer, or release pipeline.

Out of scope or expected by design:

- **Self-signed HTTPS on the LAN.** Shelf terminates TLS with an auto-generated certificate and publishes its
  SHA-256 fingerprint for pinning. A browser warning on first use, and the absence of a public CA behind it,
  are documented trade-offs. Use `-cert`/`-key` with a locally trusted certificate (for example `mkcert`) to
  remove the warning; Android and CLI pinning continue to work in either mode.
- **Optional PIN.** Without a PIN, any device that can reach the host on the LAN can use the portal subject to guest permissions. Enabling a PIN is the intended mitigation.
- **Guest upload/delete being enabled.** Those permissions are explicit host settings.
- **No encryption at rest.** Items are stored in the host's data directory and rely on operating-system file permissions.
- **The host's own local IP being treated as host.** Host detection is based on loopback and local interface addresses by design.
- **Service worker caching the app shell.** The PWA caches only static shell assets (HTML, fonts, icons). Item data,
  downloads, and the event stream are always fetched from the network and are never cached.
- **Reports that require an already-compromised host, physical access, or a malicious browser extension.**
- **Social engineering, spam, or issues in third-party dependencies that do not affect Shelf.**

If you are unsure whether something is in scope, report it privately and ask.

## Hardening recommendations

- Run Shelf only on networks you trust.
- Enable a PIN when other people share the network.
- Disable guest upload and guest delete when you do not need them.
- Keep Windows, WebView2, the Android app, and Shelf itself up to date.
- Do not expose the Shelf port directly to the internet; use a trusted VPN if you need remote access.
- Treat the Shelf data directory as sensitive; it contains uploaded files, notes, settings, sessions, and audit history.
