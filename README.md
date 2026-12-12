# LayerFerry

**Move images. Bridge registries.**

English | [简体中文](README.zh-CN.md)

LayerFerry is a standalone Windows desktop manager for Docker and OCI container images. Browse registries, download images, exchange offline archives, and synchronize registries without installing Docker Engine or running a Docker daemon.

![LayerFerry registry manager in dark mode](docs/screenshots/registry.png)

**Windows AMD64 · Portable · Native Go + Viva GUI · Beta**

[Getting started](#getting-started) · [Features](#features) · [Screenshots](#screenshots) · [Build from source](#build-from-source) · [Limitations](#limitations)

## Features

| Area | Capabilities |
| --- | --- |
| Registry management | Docker Registry V2, Docker Hub, Harbor and Nexus; saved credentials, custom CA certificates and trusted token service origins |
| Image discovery | Search by repository and tag, automatic registry matching, Docker Hub `library/` completion, manifest and platform details |
| Local image store | OCI Image Layout, SHA-256 content-addressed storage (CAS), shared blob reuse, full multi-platform pulls, retagging and garbage collection |
| Batch transfer | Import Docker/OCI archives, export each selected image as its own `.tar` or `.tar.gz`, and upload multiple images while retaining their repository names and tags |
| Registry synchronization | Direct streaming or local staging, reusable templates, paired namespace mappings, digest-pinned plans and explicit conflict policies |
| Reliability | Bounded task queue, cancellation, safe retries, resumable blob downloads, storage quotas and network idle timeouts |
| Desktop experience | Native file dialogs, dark/light/system themes, portable executable and persistent settings |

## Getting started

### Run the portable application

1. Check the [GitHub Releases page](https://github.com/meilonme/layer-ferry/releases) for a Windows AMD64 package. If no package is published, [build from source](#build-from-source).
2. Extract the entire ZIP into a writable directory.
3. Open `LayerFerry.exe`. No Docker Engine, Go installation or separate runtime is required.

The project is currently in beta. Back up existing data and test with a non-production registry before performing large migrations.

### Browse and pull images

Open **Remote registries (远程仓库)**, add a registry and choose its provider and authentication settings. For Docker Hub, use `https://registry-1.docker.io` and the Docker Hub provider. Its public namespace can be set to `library`.

Open **Remote images (远程镜像)** and search using `[registry/]repository[:tag]`:

```text
nginx:latest
library/nginx:alpine
registry-1.docker.io/nginx:latest
harbor.example.com/project/backend:v1
```

A registry address selects a matching configured registry. Repository and tag filters support partial matching where catalog access is available; exact repository lookup is also supported when a catalog is unavailable. Select a tag to view details, then pull the image into the local store. The GUI keeps the full source reference and all available platforms.

### Transfer images

In **Image transfer (镜像传输)**, select one or more local images. Import starts after files are selected. Export creates one archive per selected reference, and upload preserves source repository names and tags at the chosen destination.

| Archive format | Use case |
| --- | --- |
| Docker Archive | Single-platform images; Docker-style archives |
| OCI Archive | Multi-platform images and original OCI digests |

Both support `.tar` and `.tar.gz`. Export names follow `{repository}_{tag}.{extension}`, replacing namespace slashes with underscores, for example `library_nginx_latest.tar.gz`. Existing files are not overwritten.

### Synchronize registries

Choose source and destination registries, then enter one selection expression per line:

```text
library/nginx:latest
library/redis:*
project/*
library/nginx:1.28 => mirror/nginx:stable
```

Add paired prefix mappings when needed:

| Remove source prefix | Add target prefix | Example result |
| --- | --- | --- |
| `library` | `mirror` | `library/nginx:latest` → `mirror/nginx:latest` |
| `project` | `backup` | `project/backend:v1` → `backup/backend:v1` |

The longest matching source prefix wins; only its paired target prefix is applied. Explicit mappings bypass prefix rules. Blank source prefixes are fallback rules, blank targets only remove the source prefix, and duplicate source prefixes are rejected.

Save configurations as reusable templates, including a persistent temporary template. Choose direct streaming or local staging and a conflict policy. **Preview the synchronization plan before confirming execution.** Identical digests are skipped; conflicting tags are not overwritten unless explicitly allowed.

## Screenshots

Captured from the actual Viva GUI using isolated test registries and synthetic image data. The application UI is currently Chinese; the documentation is available in English and Chinese.

### Remote image discovery

![Remote image search, tags and multi-platform manifest details](docs/screenshots/remote-images.png)

### Batch image transfer

![Multi-selection image transfer page](docs/screenshots/transfer.png)

| Export archives | Upload images |
| --- | --- |
| ![Batch export dialog](docs/screenshots/export.png) | ![Batch upload dialog](docs/screenshots/upload.png) |

### Registry synchronization

![Synchronization templates and paired prefix mappings](docs/screenshots/sync.png)

![Digest-pinned synchronization plan preview](docs/screenshots/sync-plan.png)

### Local storage and appearance

| Garbage collection | Light theme |
| --- | --- |
| ![Local image garbage collection confirmation](docs/screenshots/local-gc.png) | ![Registry management in light mode](docs/screenshots/registry-light.png) |

## Storage and security

- Registry credentials are kept in Windows Credential Manager rather than SQLite. HTTPS is required for credentials; cross-origin token services require an explicit trusted origin, except the built-in Docker Hub authentication endpoint.
- The local image store verifies blob lengths and SHA-256 digests before publishing references. Deleting a reference does not immediately delete shared blobs; garbage collection requires confirmation.
- Downloads can resume using HTTP Range when supported. Queued tasks can be cancelled, and unfinished tasks are marked interrupted on restart rather than automatically replayed.
- The default application data directory is `data/` next to the executable. Set `LAYERFERRY_DATA_DIR` to override it. A custom image storage directory can be configured separately.

| Resource protection | Default |
| --- | --- |
| Local image store limit | 100 GiB |
| Single pull limit | 20 GiB |
| Minimum free disk space | 2 GiB |
| Response-body read idle timeout | 60 seconds |

These limits can be changed in Settings and take effect after restarting. The storage limit is application-level, not an OS disk quota.

### Upgrade from Docker UI

Close the old application, back up the data directory, and place `LayerFerry.exe` beside the former `DockerUI.exe`. Keep the existing `data/` directory. The legacy `DOCKER_UI_DATA_DIR` environment variable, credential service identifier and storage locks remain compatible. No automatic image migration or deletion is performed.

## Build from source

Requirements: Windows AMD64 and Go 1.26 or later. The scripts also recognize a portable Go installation at `.tools/go/bin/go.exe`.

```powershell
git clone https://github.com/meilonme/layer-ferry.git
cd layer-ferry
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

The build creates `build/LayerFerry.exe` and `build/LayerFerry.ico`.

To build a versioned portable ZIP with a SHA-256 checksum:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/release.ps1 -Version 0.9.0-beta.18
```

Run regression tests and vulnerability checks:

```powershell
go test ./...
go vet ./...
powershell -ExecutionPolicy Bypass -File scripts/audit.ps1 -BinaryPath build/LayerFerry.exe
```

The release scripts run with CGO disabled and add Windows icon and version resources using Viva. Dependency scanning uses govulncheck and covers known Go vulnerabilities within the configured scan scope.

## Project structure

```text
cmd/layerferry/       Desktop application and GUI tests
cmd/winresources/    Windows executable resource generation
internal/registry/   Registry protocol, authentication and providers
internal/store/      OCI content store, archive handling and transfers
internal/syncer/     Synchronization plans and execution
internal/task/       Task scheduling, cancellation and history
internal/database/   SQLite metadata and templates
scripts/             Build, release and vulnerability audit scripts
docs/                Guides, acceptance reports and screenshots
```

## Limitations

- The supported desktop target is Windows AMD64; Docker Engine/container runtime management is outside the scope of this project.
- Docker Archive export supports single-platform images only. Use OCI Archive for complete multi-platform images. Untagged archive import, OCI referrers and some layer encodings are not supported.
- Private Docker Hub catalog enumeration is not implemented; known private image paths can be queried directly with appropriate credentials.
- Synchronization is not an atomic compare-and-swap operation at the registry. Use immutable-tag policies when concurrent writers are possible.
- Resume support applies to local blob downloads, not remote uploads or direct streaming. Full Nexus, production write compatibility and physical disk exhaustion acceptance remain pending.
- The executable is not code-signed. A successful vulnerability scan does not prove the absence of all security issues.

## Documentation

- [简体中文 README](README.zh-CN.md)
- [Detailed user guide (Chinese)](docs/user-guide.zh-CN.md)
- [Development roadmap](docs/roadmap.md)
- [Security review](docs/security-review.md)
- [Dependency audit](docs/dependency-audit.md)
- [P1 acceptance report](docs/p1-acceptance.md)

## Acknowledgements

Built with [Go](https://go.dev/), [Viva](https://github.com/vivaui/viva), [go-containerregistry](https://github.com/google/go-containerregistry) and SQLite. The desktop layout is inspired by [Motty](https://github.com/t8y2/motty).
