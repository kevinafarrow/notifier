#!/usr/bin/env sh
# notifier installer: detects your OS/arch, downloads the matching release
# binary from GitHub, and installs it.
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

  # --- resolve download URL --------------------------------------------------
  if [ "$VERSION" = "latest" ]; then
    url="https://github.com/${REPO}/releases/latest/download/${asset}"
  else
    url="https://github.com/${REPO}/releases/download/${VERSION}/${asset}"
  fi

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
  trap 'rm -f "$tmp"' EXIT

  say "downloading $asset ($VERSION)..."
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$tmp" || die "download failed: $url"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$tmp" "$url" || die "download failed: $url"
  else
    die "need curl or wget"
  fi

  chmod +x "$tmp"
  $SUDO mv "$tmp" "$bindir/notifier"
  trap - EXIT

  say "installed notifier -> $bindir/notifier"
  case ":$PATH:" in
    *":$bindir:"*) ;;
    *) say "note: $bindir is not on your PATH; add it to use 'notifier' directly." ;;
  esac
  say "next: notifier init  &&  notifier test"
}

main "$@"
