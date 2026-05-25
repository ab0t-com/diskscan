#!/bin/sh
# regen-checksums.sh — maintainer helper. Recomputes CHECKSUMS.txt for the
# committed binary. Run this whenever you `./rebuild.sh` before pushing.
set -eu
cd "$(dirname "$0")"
[ -x ./diskscan ] || { echo "no ./diskscan to checksum; run ./rebuild.sh first" >&2; exit 1; }
sha256sum diskscan > CHECKSUMS.txt
echo "wrote CHECKSUMS.txt:"
cat CHECKSUMS.txt
