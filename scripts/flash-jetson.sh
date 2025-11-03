#!/usr/bin/env bash

set -euo pipefail

TARBALL=$(ls -1 out/*tegraflash*.tar.gz | head -n1)

[ -n "$TARBALL" ] || { echo "No tegraflash bundle found in ./out"; exit 2; }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

cp "$TARBALL" "$TMP/"

cd "$TMP"

tar -xzf "$(basename "$TARBALL")"

echo "To flash via USB recovery: sudo ./doflash.sh"
echo "To create SD image:        ./dosdcard.sh"
