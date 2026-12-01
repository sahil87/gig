#!/usr/bin/env bash
set -euo pipefail

./scripts/build.sh

DEST="${HOME}/.local/bin/gig"
mkdir -p "$(dirname "$DEST")"
cp -f ./bin/gig "$DEST"
echo "installed: $DEST"
