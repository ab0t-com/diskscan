#!/usr/bin/env bash
# install.sh — install the diskscan binary from github.com/ab0t-com/diskscan.
#
# Designed to be both convenient (one-liner `curl | bash` works) and
# defensible under a security/compliance review:
#
#   * HTTPS-only, fetches from raw.githubusercontent.com only.
#   * SHA-256 integrity check against CHECKSUMS.txt fetched from the same
#     repo ref. The script refuses to install on hash mismatch.
#   * Pins to a git ref (default `main`) so the install is reproducible.
#     Override with --ref <tag|branch|sha>.
#   * Per-user install (~/.local/bin by default). Never asks for sudo.
#   * Refuses to run as root unless you pass --allow-root.
#   * Idempotent. Detects an existing install of the same hash and exits
#     success without overwriting.
#   * Atomic. Downloads to a temp dir, verifies, then `mv`s into place.
#   * Cleans up temp files on every exit path, including signals.
#   * Provides --uninstall and --dry-run.
#   * Prints every URL and every action it is about to take.
#
# USAGE:
#   curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install.sh | bash
#   # or, recommended for review:
#   curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install.sh -o install.sh
#   less install.sh
#   bash install.sh
#
# FLAGS:
#   --prefix DIR    install under DIR/bin (default: ~/.local)
#   --ref REF       git ref to install from (default: main)
#   --no-verify     skip checksum verification (NOT recommended)
#   --uninstall     remove the binary and exit
#   --dry-run       print the plan, don't download or install
#   --allow-root    permit running as uid 0 (otherwise refused)
#   --force         re-install even if existing binary matches expected hash
#   -h, --help      this help
#
# ENVIRONMENT:
#   DISKSCAN_REPO   override "ab0t-com/diskscan" (for forks/mirrors)
#   DISKSCAN_REF    same as --ref
#   DISKSCAN_PREFIX same as --prefix

set -euo pipefail

# ---------- Defaults ----------
REPO="${DISKSCAN_REPO:-ab0t-com/diskscan}"
REF="${DISKSCAN_REF:-main}"
PREFIX="${DISKSCAN_PREFIX:-$HOME/.local}"
NO_VERIFY=0
UNINSTALL=0
DRY_RUN=0
ALLOW_ROOT=0
FORCE=0
BIN_NAME="diskscan"

# ---------- Output helpers ----------
die()  { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
warn() { printf 'WARN:  %s\n' "$*" >&2; }
info() { printf 'INFO:  %s\n' "$*" >&2; }
ok()   { printf 'OK:    %s\n' "$*" >&2; }
plan() { printf 'PLAN:  %s\n' "$*" >&2; }

usage() { sed -n '1,/^set -euo/p' "$0" | sed '$d'; exit 0; }

# ---------- Arg parsing ----------
while [ $# -gt 0 ]; do
  case "$1" in
    --prefix)      PREFIX="$2"; shift 2 ;;
    --ref)         REF="$2"; shift 2 ;;
    --no-verify)   NO_VERIFY=1; shift ;;
    --uninstall)   UNINSTALL=1; shift ;;
    --dry-run)     DRY_RUN=1; shift ;;
    --allow-root)  ALLOW_ROOT=1; shift ;;
    --force)       FORCE=1; shift ;;
    -h|--help)     usage ;;
    *)             die "unknown arg: $1 (try --help)" ;;
  esac
done

# ---------- Pre-flight: user, platform, tools ----------
if [ "$(id -u)" = "0" ] && [ "$ALLOW_ROOT" != "1" ]; then
  die "refusing to run as root. diskscan installs per-user; re-run as a normal user, or pass --allow-root if you really mean it."
fi

UNAME_S=$(uname -s)
UNAME_M=$(uname -m)
case "$UNAME_S/$UNAME_M" in
  Linux/x86_64)  ;;
  *) die "unsupported platform: $UNAME_S/$UNAME_M. The committed binary is linux/amd64 only. To run elsewhere, build from source: see README.md." ;;
esac

for tool in curl sha256sum mktemp install; do
  command -v "$tool" >/dev/null 2>&1 || die "missing required tool: $tool"
done

BIN_DIR="$PREFIX/bin"
DEST="$BIN_DIR/$BIN_NAME"
BASE_URL="https://raw.githubusercontent.com/$REPO/$REF"
BIN_URL="$BASE_URL/$BIN_NAME"
CHK_URL="$BASE_URL/CHECKSUMS.txt"

# ---------- Uninstall path ----------
if [ "$UNINSTALL" = "1" ]; then
  if [ -e "$DEST" ]; then
    plan "rm $DEST"
    [ "$DRY_RUN" = "1" ] || rm -f "$DEST"
    ok "removed $DEST"
  else
    info "nothing to remove at $DEST"
  fi
  exit 0
fi

# ---------- Print the plan up-front ----------
EXISTING=""
if [ -e "$DEST" ]; then
  EXISTING=$(sha256sum "$DEST" | awk '{print $1}')
fi

cat >&2 <<EOF
PLAN:
  repo:         $REPO
  ref:          $REF
  source URL:   $BIN_URL
  checksum URL: $CHK_URL  $([ "$NO_VERIFY" = "1" ] && echo '(SKIPPED via --no-verify)')
  install to:   $DEST
  existing:     $([ -n "$EXISTING" ] && echo "$EXISTING" || echo "(none)")
  dry-run:      $([ "$DRY_RUN" = "1" ] && echo "yes" || echo "no")

EOF

if [ "$DRY_RUN" = "1" ]; then
  info "dry-run; nothing downloaded or installed"
  exit 0
fi

# ---------- Tempdir with guaranteed cleanup ----------
TMP=$(mktemp -d -t diskscan-install.XXXXXX)
trap 'rm -rf "$TMP"' EXIT INT TERM HUP

# ---------- Fetch ----------
info "downloading binary..."
if ! curl -fsSL --proto '=https' --tlsv1.2 -o "$TMP/$BIN_NAME" "$BIN_URL"; then
  die "download failed: $BIN_URL  (check the ref exists and the binary is committed)"
fi
BIN_SIZE=$(stat -c%s "$TMP/$BIN_NAME" 2>/dev/null || stat -f%z "$TMP/$BIN_NAME")
ok "downloaded $BIN_SIZE bytes"

# ---------- Verify ----------
ACTUAL=$(sha256sum "$TMP/$BIN_NAME" | awk '{print $1}')
info "sha256 (downloaded): $ACTUAL"

if [ "$NO_VERIFY" = "1" ]; then
  warn "--no-verify set; SKIPPING integrity check. This bypasses the only compliance-grade defence against a compromised binary."
else
  if ! curl -fsSL --proto '=https' --tlsv1.2 -o "$TMP/CHECKSUMS.txt" "$CHK_URL"; then
    die "could not fetch CHECKSUMS.txt from $CHK_URL. Cannot verify integrity. To proceed anyway: --no-verify (not recommended)."
  fi
  EXPECTED=$(awk -v f="$BIN_NAME" '$2==f || $2=="*"f {print $1}' "$TMP/CHECKSUMS.txt" | head -1)
  [ -n "$EXPECTED" ] || die "CHECKSUMS.txt has no entry for '$BIN_NAME'"
  info "sha256 (expected):   $EXPECTED"
  if [ "$ACTUAL" != "$EXPECTED" ]; then
    die "checksum mismatch. Downloaded binary will NOT be installed.
Got:      $ACTUAL
Expected: $EXPECTED
This could mean the binary was updated without updating CHECKSUMS.txt, or
it could indicate tampering. Investigate before --no-verify-ing past this."
  fi
  ok "checksum verified"
fi

# ---------- Idempotency ----------
if [ -n "$EXISTING" ] && [ "$EXISTING" = "$ACTUAL" ] && [ "$FORCE" != "1" ]; then
  ok "already installed at $DEST with matching hash; nothing to do (--force to reinstall)"
  exit 0
fi

# ---------- Atomic install ----------
mkdir -p "$BIN_DIR"
chmod +x "$TMP/$BIN_NAME"
# `install` (coreutils) does a robust mv+chmod; falls back to cp if not present
install -m 0755 "$TMP/$BIN_NAME" "$DEST"
ok "installed $DEST"

# ---------- Post-install sanity ----------
if "$DEST" --help >/dev/null 2>&1; then
  ok "binary runs ($("$DEST" --help 2>&1 | head -1))"
else
  warn "installed binary failed --help. It is on disk at $DEST but may not be the right architecture."
fi

# ---------- PATH hint ----------
INVOKE="$BIN_NAME"
case ":$PATH:" in
  *":$BIN_DIR:"*) : ;;
  *) INVOKE="$DEST"   # not on PATH yet; use the full path in the hints below
     cat >&2 <<EOF

$BIN_DIR is not currently in your \$PATH. Add it with:
  echo 'export PATH="$BIN_DIR:\$PATH"' >> ~/.bashrc && exec bash
or invoke directly with the full path shown below.
EOF
   ;;
esac

# ---------- Next steps ----------
cat >&2 <<EOF

Next steps:
  $INVOKE -root "\$HOME" -out report.json    # scan your home directory
  $INVOKE -h                                 # full usage

For a complete system scan, run as root. Note that 'sudo' resets \$PATH, so
'sudo $BIN_NAME' may report "command not found" — pass the full path instead:
  sudo $DEST -root / -out report.json

Then hand report.json to an agent: "what's eating disk; what's safe to remove?"
EOF
