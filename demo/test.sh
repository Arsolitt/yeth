#!/usr/bin/env bash

# Test script for yeth demo
# This script demonstrates various yeth features

set -euo pipefail

# Resolve directories from this script's location so it works from any cwd.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
DEMO_DIR="$SCRIPT_DIR"

# Build the binary once into a temporary directory.
BIN_DIR="$(mktemp -d)"

# Best-effort restore of mutated fixtures and removal of generated artifacts
# on every exit path (normal, error, or signal). Absolute paths only.
cleanup() {
  rm -rf "$BIN_DIR"
  rm -rf "$DEMO_DIR/frontend/node_modules"
  rm -f "$DEMO_DIR/config/database.json.bak"
  find "$DEMO_DIR" -name "yeth.version" -type f -delete
  git -C "$DEMO_DIR" checkout -- shared/utils.js 2>/dev/null || sed -i '$d' "$DEMO_DIR/shared/utils.js"
}
trap 'cleanup' EXIT

echo "=== Building yeth ==="
(
  cd "$REPO_DIR"
  go build -o "$BIN_DIR/yeth" ./cmd/yeth
)

YETH="$BIN_DIR/yeth"

echo ""
echo "=== Test 1: Show all application hashes ==="
(
  cd "$DEMO_DIR"
  "$YETH" --root .
)

echo ""
echo "=== Test 2: Show dependency graph ==="
(
  cd "$DEMO_DIR"
  "$YETH" --root . --show-graph
)

echo ""
echo "=== Test 3: Get specific app hash ==="
echo -n "Frontend hash: "
(
  cd "$DEMO_DIR"
  "$YETH" --root . --app frontend --hash-only
)

echo ""
echo "=== Test 4: Test dependency change propagation ==="
echo -n "Initial backend hash: "
INITIAL_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app backend --hash-only
)
echo "$INITIAL_HASH"

echo "Modifying shared/utils.js..."
echo "// Test comment" >> "$DEMO_DIR/shared/utils.js"

echo -n "New backend hash: "
NEW_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app backend --hash-only
)
echo "$NEW_HASH"

if [ "$INITIAL_HASH" != "$NEW_HASH" ]; then
    echo "✓ Hash changed correctly (dependency change detected)"
else
    echo "✗ Hash didn't change (unexpected)"
fi

# Revert change
git -C "$DEMO_DIR" checkout -- shared/utils.js 2>/dev/null || sed -i '$d' "$DEMO_DIR/shared/utils.js"

echo ""
echo "=== Test 5: Test path dependency change ==="
echo -n "Initial backend hash: "
INITIAL_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app backend --hash-only
)
echo "$INITIAL_HASH"

echo "Modifying config/database.json..."
cp "$DEMO_DIR/config/database.json" "$DEMO_DIR/config/database.json.bak"
echo '  "test": true' >> "$DEMO_DIR/config/database.json"

echo -n "New backend hash: "
NEW_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app backend --hash-only
)
echo "$NEW_HASH"

if [ "$INITIAL_HASH" != "$NEW_HASH" ]; then
    echo "✓ Hash changed correctly (path dependency change detected)"
else
    echo "✗ Hash didn't change (unexpected)"
fi

# Revert
mv "$DEMO_DIR/config/database.json.bak" "$DEMO_DIR/config/database.json"

echo ""
echo "=== Test 6: Test exclusion patterns ==="
echo -n "Initial frontend hash: "
INITIAL_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app frontend --hash-only
)
echo "$INITIAL_HASH"

echo "Creating node_modules (should be excluded)..."
mkdir -p "$DEMO_DIR/frontend/node_modules/test-package"
echo "console.log('test');" > "$DEMO_DIR/frontend/node_modules/test-package/index.js"

echo -n "Hash after adding node_modules: "
NEW_HASH=$(
  cd "$DEMO_DIR"
  "$YETH" --root . --app frontend --hash-only
)
echo "$NEW_HASH"

if [ "$INITIAL_HASH" = "$NEW_HASH" ]; then
    echo "✓ Hash unchanged (node_modules correctly excluded)"
else
    echo "✗ Hash changed (exclusion not working)"
fi

# Cleanup
rm -rf "$DEMO_DIR/frontend/node_modules"

echo ""
echo "=== Test 7: Verify version file contents ==="
echo "Creating version files..."
(
  cd "$DEMO_DIR"
  "$YETH" --root . --write-versions > /dev/null
)

for app in shared common backend frontend admin; do
    if [ -f "$DEMO_DIR/$app/yeth.version" ]; then
        hash=$(cat "$DEMO_DIR/$app/yeth.version")
        computed=$(
          cd "$DEMO_DIR"
          "$YETH" --root . --app "$app" --hash-only
        )
        if [ "$hash" = "$computed" ]; then
            echo "✓ $app: version file matches computed hash"
        else
            echo "✗ $app: version file mismatch"
        fi
    else
        echo "✗ $app: version file not created"
    fi
done

# Cleanup version files
find "$DEMO_DIR" -name "yeth.version" -delete

echo ""
echo "=== Test 8: Save version files ==="
(
  cd "$DEMO_DIR"
  "$YETH" --root . --write-versions
)
echo "Version files created:"
find "$DEMO_DIR" -name "yeth.version" -type f | while read -r f; do
    echo "  $f: $(head -c 16 "$f")..."
done

# Cleanup version files
find "$DEMO_DIR" -name "yeth.version" -delete

echo ""
echo "=== All tests completed ==="
