# Installing yeth

yeth is distributed as prebuilt binaries, a container image, and source. The
first release is tagged `v0.1.0`; the container image uses the semver tag
`0.1.0` (without the `v` prefix). Examples below use `v0.1.0` / `0.1.0`.

## Binary releases

Artifacts follow GoReleaser naming: `yeth_<version>_<os>_<arch>.tar.gz`, with a `.zip` on Windows for the two Windows rows.

Linux and macOS:

```bash
curl -fLO https://github.com/Arsolitt/yeth/releases/download/v0.1.0/yeth_0.1.0_linux_amd64.tar.gz
tar xzf yeth_0.1.0_linux_amd64.tar.gz
sudo mv yeth /usr/local/bin/
```

Windows (extract `yeth_0.1.0_windows_amd64.zip` and move `yeth.exe` onto your
`PATH`):

```powershell
Invoke-WebRequest -Uri "https://github.com/Arsolitt/yeth/releases/download/v0.1.0/yeth_0.1.0_windows_amd64.zip" -OutFile yeth_0.1.0_windows_amd64.zip
Expand-Archive -Path yeth_0.1.0_windows_amd64.zip -DestinationPath .\yeth
```

| Platform | Artifact |
| -------- | -------- |
| Linux x86-64 | `yeth_<version>_linux_amd64.tar.gz` |
| Linux ARM64 | `yeth_<version>_linux_arm64.tar.gz` |
| macOS x86-64 | `yeth_<version>_darwin_amd64.tar.gz` |
| macOS ARM64 | `yeth_<version>_darwin_arm64.tar.gz` |
| Windows x86-64 | `yeth_<version>_windows_amd64.zip` |
| Windows ARM64 | `yeth_<version>_windows_arm64.zip` |

## Verifying checksums

Each release ships `yeth_<version>_checksums.txt`. Verify a download against it:

Linux and macOS:

The checksums file lists every artifact, so verify a single download with
`--ignore-missing` (missing entries are reported as OK):

```bash
curl -fLO https://github.com/Arsolitt/yeth/releases/download/v0.1.0/yeth_0.1.0_checksums.txt
sha256sum --ignore-missing -c yeth_0.1.0_checksums.txt
```

Windows (PowerShell):

```powershell
$expected = (Select-String -Path yeth_0.1.0_checksums.txt -Pattern windows_amd64).Line.Split()[0]
$actual   = (Get-FileHash yeth_0.1.0_windows_amd64.zip -Algorithm SHA256).Hash.ToLower()
if ($actual -eq $expected) { "OK" } else { "FAILED" }
```

## Install with Go

```bash
# Pin the first release
go install github.com/Arsolitt/yeth/cmd/yeth@v0.1.0

# Or the latest tagged release
go install github.com/Arsolitt/yeth/cmd/yeth@latest
```

The binary is placed in `$GOBIN` (or `$HOME/go/bin` if `GOBIN` is unset).

## Install with Docker

```bash
docker pull ghcr.io/arsolitt/yeth:0.1.0

docker run --rm -v "$(pwd)":/workspace -w /workspace \
    ghcr.io/arsolitt/yeth:0.1.0 --root .
```

`--write-versions` writes `yeth.version` files into the workspace, so the mount
must be writable. Bind a writable directory, or pass `--user` so the container
runs as the current user and can write into it:

```bash
docker run --rm -v "$(pwd)":/workspace -w /workspace \
    --user "$(id -u):$(id -g)" \
    ghcr.io/arsolitt/yeth:0.1.0 --root . --write-versions
```

## Build from source

```bash
git clone https://github.com/Arsolitt/yeth.git
cd yeth

# Build the binary
go build -o yeth ./cmd/yeth

# Or run without building
go run ./cmd/yeth --root demo
```

## Verify the installation

```bash
# Print the build version
yeth --version

# Hash a single application, output only the digest
yeth --root demo --app backend --hash-only
```

The `--hash-only` output is exactly the digest followed by a newline, with
nothing on stderr. See [README.md](README.md) for the full flag reference, the
`yeth.toml` schema, the exclude rules, and the v2 hash algorithm.
