#!/usr/bin/env sh
# notifier installer: detects your OS/arch, downloads the matching release
# binary from GitHub, verifies its SHA-256 against the release's SHA256SUMS,
# and installs it.
#
#   curl -fsSL https://raw.githubusercontent.com/kevinafarrow/notifier/main/install.sh | sh
#
# Environment overrides:
#   NOTIFIER_VERSION   release tag to install (default: latest)
#   NOTIFIER_BINDIR    install directory (default: /usr/local/bin, or ~/.local/bin if not writable)
#   NOTIFIER_REPO      owner/repo (default: kevinafarrow/notifier)
set -eu

say() { printf '%s\n' "$*" >&2; }
die() { say "error: $*"; exit 1; }

# fetch URL DEST — download URL to DEST using curl or wget.
fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$2" "$1"
  else
    die "need curl or wget"
  fi
}

# sha256 FILE — print the file's lowercase SHA-256 hex digest, or fail.
sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    return 1
  fi
}

# The entire installer runs inside main() so that a truncated download of this
# script (via curl | sh) can never execute a partial sequence of commands.
main() {
  REPO="${NOTIFIER_REPO:-kevinafarrow/notifier}"
  VERSION="${NOTIFIER_VERSION:-latest}"

  # --- detect platform -------------------------------------------------------
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$os" in
    linux) os=linux ;;
    darwin) os=darwin ;;
    *) die "unsupported OS: $os (use the Windows release manually)" ;;
  esac

  arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "unsupported architecture: $arch" ;;
  esac

  asset="notifier-${os}-${arch}"

  # --- resolve download URLs -------------------------------------------------
  if [ "$VERSION" = "latest" ]; then
    base="https://github.com/${REPO}/releases/latest/download"
  else
    base="https://github.com/${REPO}/releases/download/${VERSION}"
  fi
  url="${base}/${asset}"
  sumsurl="${base}/SHA256SUMS"

  # --- choose an install dir -------------------------------------------------
  bindir="${NOTIFIER_BINDIR:-/usr/local/bin}"
  if [ ! -d "$bindir" ] || [ ! -w "$bindir" ]; then
    if [ "$(id -u)" != "0" ] && command -v sudo >/dev/null 2>&1 && [ "$bindir" = "/usr/local/bin" ]; then
      SUDO="sudo"
    else
      bindir="$HOME/.local/bin"
      mkdir -p "$bindir"
      SUDO=""
    fi
  else
    SUDO=""
  fi

  tmp="$(mktemp)"
  sums="$(mktemp)"
  trap 'rm -f "$tmp" "$sums"' EXIT

  say "downloading $asset ($VERSION)..."
  fetch "$url" "$tmp" || die "download failed: $url"

  # --- verify checksum -------------------------------------------------------
  say "verifying checksum..."
  fetch "$sumsurl" "$sums" || die "could not download SHA256SUMS: $sumsurl"
  # Accept both "<hash>  file" (text) and "<hash> *file" (binary) formats.
  expected="$(awk -v f="$asset" '$2==f || $2=="*"f {print $1; exit}' "$sums")"
  [ -n "$expected" ] || die "no checksum for $asset in SHA256SUMS"
  actual="$(sha256 "$tmp")" || die "cannot verify: need sha256sum or shasum"
  if [ "$expected" != "$actual" ]; then
    die "checksum mismatch for $asset
  expected: $expected
  actual:   $actual
Refusing to install. The download may be corrupt or tampered with."
  fi

  # --- install ---------------------------------------------------------------
  chmod +x "$tmp"
  $SUDO mv "$tmp" "$bindir/notifier"
  trap - EXIT
  rm -f "$sums"

  say "installed notifier -> $bindir/notifier"
  case ":$PATH:" in
    *":$bindir:"*) ;;
    *) say "note: $bindir is not on your PATH; add it to use 'notifier' directly." ;;
  esac
  say "next: notifier init  &&  notifier test"
}

main "$@"
