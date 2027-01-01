#!/bin/bash
set -e
echo "Updating all Go dependencies..."
go get -u ./...
go mod tidy
echo "✓ Go deps updated. Run 'just build' to verify."
