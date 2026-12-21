---
title: Install
description: Ways to get a ClickClack binary running — from-source, Docker, or build-and-copy.
---

# Install

ClickClack ships as a single Go server binary that embeds the Svelte SPA and SQL
migrations, plus optional desktop clients for macOS, Windows, and Linux.

## From source

Use the [development prerequisites](development.md#prerequisites) and Node.js 24 or newer.

```sh
git clone https://github.com/openclaw/clickclack.git
cd clickclack
pnpm install --frozen-lockfile
pnpm build
go run ./apps/api/cmd/clickclack serve --addr 127.0.0.1:8080
# Open http://127.0.0.1:8080/app
```

`pnpm build` builds the SPA + the TypeScript SDK and copies
`apps/web/dist` into `apps/api/internal/webassets/dist` so `go:embed` can
bake it into the binary. Rebuild these assets after changing the frontend.

To produce a standalone binary instead of `go run`:

```sh
pnpm build
go build -o clickclack ./apps/api/cmd/clickclack
./clickclack serve --addr :8080 --data /var/lib/clickclack
```

## Docker

The repo ships a multi-stage `Dockerfile`:

```sh
docker build -t clickclack .
docker run --rm -p 8080:8080 -v clickclack-data:/app/data clickclack
```

The image runs as a non-root `clickclack` user, exposes `8080`, and mounts
`/app/data` as a volume. Override the entrypoint command to run admin
tasks:

```sh
docker run --rm -v clickclack-data:/app/data clickclack \
  admin bootstrap --name "Ari" --email ari@example.test
```

## Pre-built binaries

GitHub releases publish `clickclack` archives for Linux, macOS, Windows, and
FreeBSD on `amd64` and `arm64`, plus Linux `.deb` and `.rpm` packages.

The same release also includes ClickClack desktop apps: macOS `.dmg` and `.zip`
files for Intel and Apple silicon, a Windows x64 installer and `.zip`, and Linux
x64 `.AppImage` and `.deb` files. Match the installer name to your operating
system and architecture. Platform-specific `ClickClack-*-SHA256SUMS.txt` files
cover every desktop download.

```sh
# macOS/Linux tarball shape
tar -xzf clickclack_<version>_<os>_<arch>.tar.gz
./clickclack version

# Linux packages
sudo dpkg -i clickclack_<version>_amd64.deb
sudo rpm -i clickclack-<version>-1.x86_64.rpm
```

Release archives include `LICENSE`, `README.md`, `SPEC.md`, `CHANGELOG.md`,
and the docs tree. `sha256sums.txt` covers the Linux, Windows, and FreeBSD
archives and the Linux packages; the macOS server archives are listed in
`ClickClack-<version>-mac-server-SHA256SUMS.txt`.

## What you get

Either path produces the same `clickclack` binary with the SPA, migrations,
and assets baked in. Data lives in whatever directory you pass to `--data`
(default `./data`).

```
<data>/
  clickclack.db
  uploads/
  logs/
```

The desktop clients connect to that server; they do not replace or bundle it.
See [Desktop apps](desktop.md) for native features, self-hosted server setup,
preview installers, and local packaging commands.

## Next

- [Quickstart](quickstart.md) — the first 5 minutes.
- [Configuration](configuration.md) — flags, env vars, config file.
- [Deployment](deployment.md) — reverse proxy, OAuth, backups.
