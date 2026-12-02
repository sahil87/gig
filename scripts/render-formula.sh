#!/usr/bin/env bash
# Render the Homebrew formula for a release to stdout.
#
# The release workflow (.github/workflows/release.yml) writes this output to
# the tap's Formula/gig.rb; src/cmd/gig/formula_test.go renders it with sample
# values and checks it, so the template is tested the way it is published.
#
# Usage: render-formula.sh <version> <sha-darwin-arm64> <sha-darwin-amd64> <sha-linux-arm64> <sha-linux-amd64>
#   <version> is the bare semver, without the leading v (e.g. 0.1.1).
set -euo pipefail

# Run from the repo root regardless of caller CWD.
cd "$(dirname "$0")/.."

TEMPLATE=".github/formula-template.rb"

if [ "$#" -ne 5 ]; then
  echo "Usage: render-formula.sh <version> <sha-darwin-arm64> <sha-darwin-amd64> <sha-linux-arm64> <sha-linux-amd64>" >&2
  exit 2
fi

formula="$(sed \
  -e "s/VERSION_PLACEHOLDER/$1/" \
  -e "s/SHA_DARWIN_ARM64/$2/" \
  -e "s/SHA_DARWIN_AMD64/$3/" \
  -e "s/SHA_LINUX_ARM64/$4/" \
  -e "s/SHA_LINUX_AMD64/$5/" \
  "$TEMPLATE")"

if left="$(grep -oE 'VERSION_PLACEHOLDER|SHA_(DARWIN|LINUX)_[A-Z0-9_]*' <<<"$formula")"; then
  echo "render-formula.sh: placeholders left unsubstituted in ${TEMPLATE}: $(tr '\n' ' ' <<<"$left")" >&2
  exit 1
fi

printf '%s\n' "$formula"
