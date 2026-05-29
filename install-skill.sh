#!/usr/bin/env bash
# install-skill.sh — install the diskscan Claude Code skill with one command.
#
# Downloads dist/diskscan-skill.zip from the repo and unpacks it into your
# Claude Code skills directory so the skill (and its bundled scanner binary,
# installer, prompt, and workflow) is ready to use. No build, no thinking.
#
#   curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install-skill.sh | bash
#
# Installs to ~/.claude/skills/diskscan by default. Override the destination:
#   DEST=./.claude/skills  bash install-skill.sh      # project-local skill
# Pin a ref (branch/tag/sha):
#   DISKSCAN_REF=v1.0  bash install-skill.sh

set -euo pipefail

REPO="${DISKSCAN_REPO:-ab0t-com/diskscan}"
REF="${DISKSCAN_REF:-main}"
DEST="${DEST:-$HOME/.claude/skills}"
URL="https://raw.githubusercontent.com/$REPO/$REF/dist/diskscan-skill.zip"

for tool in curl unzip; do
  command -v "$tool" >/dev/null 2>&1 || { echo "ERROR: need '$tool' installed" >&2; exit 1; }
done

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM HUP

echo "downloading $URL"
curl -fsSL --proto '=https' --tlsv1.2 -o "$TMP/diskscan-skill.zip" "$URL" \
  || { echo "ERROR: download failed (is dist/diskscan-skill.zip committed on '$REF'?)" >&2; exit 1; }

mkdir -p "$DEST"
unzip -oq "$TMP/diskscan-skill.zip" -d "$DEST"
chmod +x "$DEST/diskscan/assets/diskscan" 2>/dev/null || true

echo "installed skill -> $DEST/diskscan"
echo "Open a new Claude Code session (or reload) and ask it to scan your disk."
