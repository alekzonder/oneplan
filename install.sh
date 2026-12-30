#!/bin/sh
# Installer for oneplan: https://github.com/alekzonder/oneplan
#
#   curl -fsSL https://raw.githubusercontent.com/alekzonder/oneplan/main/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --version 0.1.0
set -eu

REPO="alekzonder/oneplan"
API="${ONEPLAN_GITHUB_API:-https://api.github.com}"
DOWNLOAD="${ONEPLAN_DOWNLOAD_URL:-https://github.com/$REPO/releases/download}"

usage() {
	cat <<EOF
Install oneplan from GitHub releases.

Usage: install.sh [options]

Options:
  --version <v>      version to install, e.g. 0.1.0 (default: the latest release)
  --bin-dir <dir>    destination for oneplan (default ~/.local/bin)
  --modules-dir <d>  module directory (default ONEPLAN_MODULES_DIR or <bin-dir>/modules)
  --no-modules       skip the Yandex Tracker module
  -h, --help         show this help
EOF
}

say() { printf '%s\n' "$*"; }
die() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

need_value() { [ $# -ge 2 ] || die "option $1 needs a value"; }

VERSION="${ONEPLAN_VERSION:-}"
BIN_DIR="$HOME/.local/bin"
MODULES_DIR="${ONEPLAN_MODULES_DIR:-}"
WITH_MODULES=1

while [ $# -gt 0 ]; do
	case "$1" in
	--version) need_value "$@"; VERSION="$2"; shift 2 ;;
	--bin-dir) need_value "$@"; BIN_DIR="$2"; shift 2 ;;
	--modules-dir) need_value "$@"; MODULES_DIR="$2"; shift 2 ;;
	--no-modules) WITH_MODULES=0; shift ;;
	-h | --help) usage; exit 0 ;;
	*) die "unknown option: $1 (see --help)" ;;
	esac
done

# --- platform -------------------------------------------------------------

case "$(uname -s)" in
Linux) OS=linux ;;
Darwin) OS=darwin ;;
*) die "unsupported system: $(uname -s) (oneplan is released for Linux and macOS)" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
arm64 | aarch64) ARCH=arm64 ;;
*) die "unsupported architecture: $(uname -m) (oneplan is released for amd64 and arm64)" ;;
esac

ASSET="oneplan_${OS}_${ARCH}"

# --- tools ----------------------------------------------------------------

have() { command -v "$1" >/dev/null 2>&1; }

# fetch <url> <file>
fetch() {
	if have curl; then
		curl -fsSL -o "$2" "$1"
	elif have wget; then
		wget -q -O "$2" "$1"
	else
		die "curl or wget is required"
	fi
}

sha256() {
	if have sha256sum; then
		sha256sum "$1" | awk '{print $1}'
	elif have shasum; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		die "sha256sum or shasum is required to verify the download"
	fi
}

mkdir -p "$BIN_DIR"
TARGET="$BIN_DIR/oneplan"
[ ! -d "$TARGET" ] || die "$TARGET is a directory"
TMP="$(mktemp -d "$BIN_DIR/.oneplan.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

# --- version --------------------------------------------------------------

if [ -z "$VERSION" ]; then
	fetch "$API/repos/$REPO/releases/latest" "$TMP/latest.json" ||
		die "cannot ask GitHub for the latest release of $REPO (rate limit? pass --version)"
	VERSION="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP/latest.json" | head -n 1)"
	[ -n "$VERSION" ] || die "GitHub did not name a latest release of $REPO; pass --version"
fi
VERSION="${VERSION#v}"
case "$VERSION" in
"" | . | .. | *[!0-9A-Za-z.+-]*) die "invalid version: $VERSION" ;;
esac


say "downloading oneplan $VERSION for $OS/$ARCH"
fetch "$DOWNLOAD/v$VERSION/$ASSET" "$TMP/oneplan" ||
	die "cannot download $ASSET of version $VERSION: no such release, or no build for $OS/$ARCH"
fetch "$DOWNLOAD/v$VERSION/checksums.txt" "$TMP/checksums.txt" ||
	die "cannot download checksums.txt of version $VERSION"

want="$(awk -v name="$ASSET" '$2 == name || $2 == "*" name {print $1; exit}' "$TMP/checksums.txt")"
[ -n "$want" ] || die "checksums.txt of version $VERSION has no entry for $ASSET"
got="$(sha256 "$TMP/oneplan")"
[ "$want" = "$got" ] || die "checksum mismatch for $ASSET: expected $want, got $got"

chmod 0755 "$TMP/oneplan"
"$TMP/oneplan" --version >/dev/null 2>&1 || die "the downloaded oneplan $VERSION does not run on this machine"

mv -f "$TMP/oneplan" "$TARGET"
say "installed: $TARGET"

if [ "$WITH_MODULES" = 1 ]; then
	: "${MODULES_DIR:=$BIN_DIR/modules}"
	"$TARGET" module install "$REPO" "yandex-tracker@$VERSION" --modules-dir "$MODULES_DIR" ||
		die "oneplan $VERSION is installed, but module installation failed"
fi

case ":$PATH:" in
*":$BIN_DIR:"*) ;;
*)
	say ""
	say "note: $BIN_DIR is not in your PATH. Add this line to your shell profile (~/.zshrc, ~/.bashrc):"
	say "  export PATH=\"$BIN_DIR:\$PATH\""
	;;
esac

say ""
"$TARGET" --version
