#!/bin/sh
# Build the diskscan binary in the script's own directory, then sync the
# bundled copies into the diskscan skill (Skills/diskscan) so the skill always
# ships the freshly built binary, the current installer, and the latest prompts
# and agent workflow.
# Usage: ./rebuild.sh   (no args)
set -eu
cd "$(dirname "$0")"

echo "go build -o diskscan diskscan.go"
go build -o diskscan diskscan.go
echo "built: $(pwd)/diskscan ($(stat -c%s diskscan 2>/dev/null || stat -f%z diskscan) bytes)"

# ---- Sync the diskscan skill bundle ----
SKILL="Skills/diskscan"
mkdir -p "$SKILL/assets" "$SKILL/scripts" "$SKILL/references"

cp diskscan           "$SKILL/assets/diskscan"          # the binary
chmod +x              "$SKILL/assets/diskscan"
cp install.sh         "$SKILL/scripts/install.sh"        # the installer
cp diskscan-prompt.md "$SKILL/references/agent-prompt.md" # the analyst prompt
cp AGENT_WORKFLOW.md  "$SKILL/references/AGENT_WORKFLOW.md" # the system/workflow instructions

echo "synced skill bundle into $SKILL/ (binary, installer, prompt, workflow)"

# ---- Package the skill as a downloadable .zip ----
# The archive contains a top-level `diskscan/` directory so that unzipping it
# into ~/.claude/skills/ yields ~/.claude/skills/diskscan/SKILL.md — the layout
# Claude Code expects. Commit dist/diskscan-skill.zip so it is fetchable from
# raw.githubusercontent.com (see the install section at the bottom of README.md).
mkdir -p dist
rm -f dist/diskscan-skill.zip
( cd Skills && zip -r -q ../dist/diskscan-skill.zip diskscan )
echo "packaged: $(pwd)/dist/diskscan-skill.zip ($(stat -c%s dist/diskscan-skill.zip 2>/dev/null || stat -f%z dist/diskscan-skill.zip) bytes)"
