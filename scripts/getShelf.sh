#!/bin/sh
# Shelf installer for macOS and Linux. Windows users: scripts/getShelf.ps1 instead.
#
#   curl -fsSL https://raw.githubusercontent.com/hariharen9/Shelf/master/scripts/getShelf.sh | sh
#
set -eu

REPO="hariharen9/Shelf"
VERSION=""
CLI_ONLY=0
INSTALL_DIR="${HOME:-/tmp}/.local"
MODIFY_PATH=1
DRY_RUN=0

usage() {
  cat <<'EOF'
Shelf installer (macOS / Linux)

Usage: getShelf.sh [options]

  --version vX.Y.Z   Install a specific release (default: latest)
  --cli-only         Install only the `shelf` CLI, not the desktop app
  --dir PATH         Install root (default: ~/.local)
  --no-modify-path   Do not edit ~/.profile or ~/.zshrc
  --dry-run          Show what would be downloaded, then exit
  -h, --help         Show this help

Installs the app to /Applications on macOS (falling back to ~/Applications),
and to <dir>/bin on Linux with a desktop-menu entry. The CLI goes to <dir>/bin.
EOF
}

die() { printf 'error: %s\n' "$*" >&2; exit 1; }
warn() { printf 'warning: %s\n' "$*" >&2; }

while [ $# -gt 0 ]; do
  case "$1" in
    --version) shift; [ $# -gt 0 ] || die "--version needs a value"; VERSION="$1" ;;
    --version=*) VERSION="${1#*=}" ;;
    --cli-only) CLI_ONLY=1 ;;
    --dir) shift; [ $# -gt 0 ] || die "--dir needs a value"; INSTALL_DIR="$1" ;;
    --dir=*) INSTALL_DIR="${1#*=}" ;;
    --no-modify-path) MODIFY_PATH=0 ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (try --help)" ;;
  esac
  shift
done

BIN_DIR="$INSTALL_DIR/bin"
SHARE_DIR="$INSTALL_DIR/share"

if [ "$VERSION" = "latest" ]; then
  VERSION=""
fi
if [ -n "$VERSION" ]; then
  case "$VERSION" in
    v*) ;;
    *) VERSION="v$VERSION" ;;
  esac
fi

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "this installer supports macOS and Linux; on Windows run scripts/getShelf.ps1" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 || \
  die "curl or wget is required"

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t shelf)
trap 'rm -rf "$tmp"' EXIT INT TERM

fetch() {
  url="$1"
  dest="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fL --retry 3 --retry-delay 2 -o "$dest" "$url"
  else
    wget -q -O "$dest" "$url"
  fi
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

verify() {
  file="$1"
  name=$(basename "$file")
  [ -n "$SUMS" ] && [ -f "$SUMS" ] || { warn "SHA256SUMS unavailable; skipping verification"; return 0; }
  expected=$(awk -v n="$name" '$2==n || $2=="*"n {print $1; exit}' "$SUMS")
  [ -n "$expected" ] || { warn "no checksum published for $name"; return 0; }
  actual=$(sha256_of "$file")
  [ "$expected" = "$actual" ] || die "checksum mismatch for $name"
}

resolve_version() {
  if [ -n "$VERSION" ]; then
    BASE="https://github.com/$REPO/releases/download/$VERSION"
    return
  fi
  tag=""
  if command -v curl >/dev/null 2>&1; then
    tag=$(curl -fsSL --max-time 10 "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1) || true
  fi
  if [ -n "$tag" ]; then
    VERSION="$tag"
    BASE="https://github.com/$REPO/releases/download/$VERSION"
  else
    VERSION="latest"
    BASE="https://github.com/$REPO/releases/latest/download"
  fi
}

CLI_ASSET="shelf-${os}-${arch}"

resolve_version

if [ "$DRY_RUN" -eq 1 ]; then
  echo "Shelf installer (dry run)"
  echo "  os:      $os"
  echo "  arch:    $arch"
  echo "  version: $VERSION"
  echo "  base:    $BASE"
  echo "  cli:     $BASE/$CLI_ASSET"
  if [ "$CLI_ONLY" -eq 0 ] && [ "$os" = "darwin" ]; then
    echo "  app:     $BASE/Shelf-macOS.zip"
  elif [ "$CLI_ONLY" -eq 0 ] && [ "$os" = "linux" ]; then
    if [ "$arch" = "amd64" ]; then
      echo "  app:     $BASE/Shelf-linux-amd64.tar.gz"
    else
      echo "  app:     unavailable (linux/amd64 only)"
    fi
  fi
  exit 0
fi

printf '\n  Shelf Installer\n  A pull-first board on your Wi-Fi\n\n'
echo "  [1/3] Resolving release ($VERSION)..."
echo "  [2/3] Downloading..."

SUMS="$tmp/SHA256SUMS"
if ! fetch "$BASE/SHA256SUMS" "$SUMS" 2>/dev/null; then
  SUMS=""
fi

APP_MODE=none
if [ "$CLI_ONLY" -eq 0 ]; then
  if [ "$os" = "darwin" ]; then
    APP_MODE=macos
  elif [ "$arch" = "amd64" ]; then
    APP_MODE=linux
  else
    warn "the desktop app is published for linux/amd64 only; installing the CLI alone"
  fi
fi

# Download and verify everything before touching the install directory, so a
# failed checksum cannot leave a half-upgraded install behind.
if [ "$APP_MODE" = "macos" ]; then
  APP_ZIP="$tmp/Shelf-macOS.zip"
  fetch "$BASE/Shelf-macOS.zip" "$APP_ZIP"
  verify "$APP_ZIP"
elif [ "$APP_MODE" = "linux" ]; then
  APP_TGZ="$tmp/Shelf-linux-amd64.tar.gz"
  fetch "$BASE/Shelf-linux-amd64.tar.gz" "$APP_TGZ"
  verify "$APP_TGZ"
  mkdir -p "$tmp/pkg"
  tar -C "$tmp/pkg" -xzf "$APP_TGZ"
fi
fetch "$BASE/$CLI_ASSET" "$tmp/$CLI_ASSET"
verify "$tmp/$CLI_ASSET"

install_macos_app() {
  dest="/Applications"
  if [ ! -w "$dest" ]; then
    dest="$HOME/Applications"
    mkdir -p "$dest"
  fi
  rm -rf "$dest/Shelf.app"
  ditto -x -k "$APP_ZIP" "$dest"
  xattr -dr com.apple.quarantine "$dest/Shelf.app" 2>/dev/null || true
  echo "  app: $dest/Shelf.app"
}

install_linux_app() {
  mkdir -p "$BIN_DIR"
  cp "$tmp/pkg/usr/bin/shelf-desktop" "$BIN_DIR/shelf-desktop"
  chmod +x "$BIN_DIR/shelf-desktop"

  apps="$SHARE_DIR/applications"
  icons="$SHARE_DIR/icons/hicolor/512x512/apps"
  mkdir -p "$apps" "$icons"
  cp "$tmp/pkg/usr/share/icons/hicolor/512x512/apps/shelf.png" "$icons/shelf.png"
  cat > "$apps/shelf.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Shelf
Comment=Share files and notes on your Wi-Fi
Exec=$BIN_DIR/shelf-desktop
Icon=$icons/shelf.png
Terminal=false
Categories=Utility;FileTransfer;
EOF
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$apps" >/dev/null 2>&1 || true
  fi
  echo "  app: $BIN_DIR/shelf-desktop (menu entry installed)"
}

install_cli() {
  mkdir -p "$BIN_DIR"
  cp "$tmp/$CLI_ASSET" "$BIN_DIR/shelf"
  chmod +x "$BIN_DIR/shelf"
  echo "  cli: $BIN_DIR/shelf"
}

if [ "$APP_MODE" = "macos" ]; then
  install_macos_app
elif [ "$APP_MODE" = "linux" ]; then
  install_linux_app
fi
install_cli

if [ "$MODIFY_PATH" -eq 1 ]; then
  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *)
      marker="# added by Shelf installer"
      touched=0
      for rc in "$HOME/.profile" "$HOME/.zshrc"; do
        [ -f "$rc" ] || continue
        touched=1
        grep -qF "$marker" "$rc" 2>/dev/null && continue
        printf '\n%s\nexport PATH="%s:$PATH"\n' "$marker" "$BIN_DIR" >> "$rc"
      done
      if [ "$touched" -eq 0 ]; then
        printf '%s\nexport PATH="%s:$PATH"\n' "$marker" "$BIN_DIR" >> "$HOME/.profile"
      fi
      echo "  path: $BIN_DIR added (open a new terminal)"
      ;;
  esac
fi

echo "  [3/3] Done."
echo
echo "  Shelf $VERSION installed."
if [ "$CLI_ONLY" -eq 0 ]; then
  if [ "$os" = "darwin" ]; then
    echo "  Launch Shelf from Applications, or run: open -a Shelf"
  else
    echo "  Launch Shelf from your app menu, or run: shelf-desktop"
  fi
fi
echo "  CLI: shelf start | shelf ls | shelf qr"
echo
