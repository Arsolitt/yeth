# Quick Start Guide

## 🚀 Run Demo in 30 seconds

```bash
# Build the binary from project root
go build -o /tmp/yeth ./cmd/yeth
cd demo
./quick-test.sh
```

## 📊 What you'll see

The demo includes **5 applications** with various dependency types:

1. **shared** - Base library (no dependencies)
2. **common** - Utilities (→ shared)
3. **backend** - API service (→ common, shared, config files)
4. **frontend** - Web app (→ backend, shared, config dir)
5. **admin** - Admin panel (→ frontend, backend, common, shared dir)

> Hash values use the v2 framing, so any previously committed `yeth.version`
> short hashes no longer match. Re-run `--write-versions` to regenerate them.

## 🧪 Run Full Tests

```bash
./test.sh
```

Tests verify:
- ✅ Hash calculation for all apps
- ✅ Dependency graph building
- ✅ Change propagation through dependencies
- ✅ Path dependency detection
- ✅ Exclusion patterns (node_modules, dist, etc.)
- ✅ Version file generation

## 📝 Try Individual Commands

```bash
# Show all hashes
/tmp/yeth --root .

# Show dependency graph
/tmp/yeth --root . --show-graph

# Get specific app hash
/tmp/yeth --root . --app frontend --hash-only

# Save version files
/tmp/yeth --root . --write-versions
```

## 🔍 Explore More

- **[README.md](README.md)** - Full documentation
- **[test.sh](test.sh)** - Automated test scenarios

## 💡 Quick Experiments

### 1. See hash propagation
```bash
# Get frontend hash
/tmp/yeth --root . --app frontend --hash-only

# Modify dependency
echo "// change" >> shared/utils.js

# Check hash again (will be different!)
/tmp/yeth --root . --app frontend --hash-only

# Revert
git checkout shared/utils.js
```

### 2. Test exclusions
```bash
# Create excluded directory
mkdir -p frontend/node_modules
echo "test" > frontend/node_modules/test.js

# Hash won't change (node_modules is excluded)
/tmp/yeth --root . --app frontend --hash-only

# Cleanup
rm -rf frontend/node_modules
```

v2 exclusion patterns match path globs, so `*.log`, `dist/`, and `node_modules/`
all work. Prefix matching (matching a path's leading characters) is no longer
supported; use explicit globs or directory names instead.

### 3. CI/CD simulation
```bash
# Save current hash
HASH=$(/tmp/yeth --root . --app backend --hash-only)
echo $HASH > .last-build-hash

# Make change
echo "// update" >> backend/main.rs

# Compare hashes
NEW_HASH=$(/tmp/yeth --root . --app backend --hash-only)
if [ "$HASH" != "$NEW_HASH" ]; then
    echo "Changes detected - rebuild needed!"
fi

# Cleanup
git checkout backend/main.rs
rm .last-build-hash
```

## 📦 Demo Structure

```
demo/
├── shared/           # JS library - base dependency
├── common/           # Utility library - depends on shared
├── config/           # Config files - used as path dependencies
├── backend/          # API service - depends on common, shared, config
├── frontend/         # Web app - depends on backend, shared, config
└── admin/            # Admin panel - depends on all apps + shared dir
```

## 🎯 Key Features Demonstrated

- **Application dependencies** - Apps depending on other apps
- **File dependencies** - Direct file references (`config/database.json`)
- **Directory dependencies** - Entire directory tracking (`../config`)
- **Exclusion patterns** - Ignore build artifacts (`node_modules`, `dist`, `target`)
- **Circular dependency detection** - Automatic validation
- **Hash propagation** - Changes cascade through dependency chain
- **Version tracking** - Save hashes to `yeth.version` files

---

**Need help?** Check [README.md](README.md) for detailed documentation.
