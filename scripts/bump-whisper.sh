#!/bin/bash
set -e

JUSTFILE="justfile"

echo "Looking up latest whisper.cpp release..."
LATEST=$(curl -fsSL "https://api.github.com/repos/ggml-org/whisper.cpp/releases/latest" \
    | grep '"tag_name"' | head -1 | sed 's/.*"tag_name": *"v\?\(.*\)".*/\1/')

CURRENT=$(grep '^whisper_version' "$JUSTFILE" | sed 's/.*:= *"\(.*\)"/\1/')

if [ "$CURRENT" = "$LATEST" ]; then
    echo "✓ Already at latest whisper.cpp v${CURRENT}"
    exit 0
fi

echo "Bumping whisper.cpp: v${CURRENT} → v${LATEST}"
sed -i "s/^whisper_version := \".*\"/whisper_version := \"${LATEST}\"/" "$JUSTFILE"

echo "Cleaning old whisper build..."
rm -rf data/whisper-src/ go.work go.work.sum

echo "✓ whisper_version updated to ${LATEST} in justfile"
echo "  Run 'just setup build' to rebuild."
