#!/usr/bin/env bash

# Quick test - just show hashes and graph

set -euo pipefail

# Resolve directories from this script's location so it works from any cwd.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
DEMO_DIR="$SCRIPT_DIR"

# Build the binary once into a temporary directory.
BIN_DIR="$(mktemp -d)"
trap 'rm -rf "$BIN_DIR"' EXIT

echo "Building yeth..."
(
  cd "$REPO_DIR"
  go build -o "$BIN_DIR/yeth" ./cmd/yeth
)

YETH="$BIN_DIR/yeth"

echo ""
echo "=== Application Hashes ==="
(
  cd "$DEMO_DIR"
  "$YETH" --root . --verbose
)

echo ""
echo "=== Dependency Graph ==="
(
  cd "$DEMO_DIR"
  "$YETH" --root . --show-graph
)
