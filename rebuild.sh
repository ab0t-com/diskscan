#!/bin/sh
# Build the diskscan binary in the script's own directory.
# Usage: ./rebuild.sh   (no args)
set -eu
cd "$(dirname "$0")"
echo "go build -o diskscan diskscan.go"
go build -o diskscan diskscan.go
echo "built: $(pwd)/diskscan ($(stat -c%s diskscan 2>/dev/null || stat -f%z diskscan) bytes)"
