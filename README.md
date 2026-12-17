# Upgopher

<p align="center">
  <img width="180" alt="Upgopher, a gopher carrying files" src="./static/logopher.webp">
</p>

<p align="center">
  <strong>A single self-contained binary to share files and clipboard content between devices—no database, dependencies, or mandatory configuration.</strong>
</p>

<p align="center">
  <a href="https://github.com/wanetty/upgopher/actions/workflows/ci.yml"><img alt="CI status" src="https://github.com/wanetty/upgopher/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/wanetty/upgopher/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/wanetty/upgopher"></a>
  <a href="https://github.com/wanetty/upgopher/blob/main/LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/wanetty/upgopher"></a>
  <a href="https://github.com/wanetty/upgopher/pkgs/container/upgopher"><img alt="Container image" src="https://img.shields.io/badge/container-GHCR%20%2B%20Docker%20Hub-1d2733"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="./docs/assets/file-manager.png">
    <img width="960" alt="Upgopher demo: browse files, upload content, and share clipboard text" src="./docs/assets/upgopher-demo.gif">
  </picture>
</p>

<p align="center">
  <a href="#interface-preview">View screenshots</a> ·
  <a href="#start-sharing-in-three-steps">Get started</a> ·
  <a href="https://wanetty.github.io/upgopher/">Visit the website</a>
</p>

## New in v1.23.2 · HTTPS proxy uploads and security fixes

Uploads now work behind TLS-terminating proxies that preserve Host and browser Fetch Metadata.

Deletion now requires POST and cannot target the shared root. Upgopher skips
symbolic links below the shared root and applies the hidden-file policy to direct access.
Copy raw links again after upgrading. Uploads remain unlimited in size by default.
Read and write timeouts now default to 30 minutes.

```bash
upgopher report.pdf -once -expire 10m
upgopher -drop -dir ./incoming -expire 30m
```

Open a file by name to preview supported text files or download other formats.
Use **More actions** (⋯) beside an item or right-click its row to manage it.
All interface assets work offline.

[What's new](.github/release-notes/v1.23.2.md) · [All 23 flags](#command-line-options) · [Encrypted transfers](https://wanetty.github.io/upgopher/security.html#transfers)

## Start sharing in three steps

```bash
# 1. Install
go install github.com/wanetty/upgopher@latest

# 2. Share a directory
upgopher -dir ./shared

# 3. Open http://localhost:9090 here, or scan the terminal QR on another device
```

Upgopher binds to all interfaces by default. Use Basic Auth, a trusted local
network, a VPN, or a properly configured reverse proxy before exposing it beyond
your machine.

## Interface preview

Choose a screenshot to see it at full size.

| File actions | Uploads | Files on mobile |
| :---: | :---: | :---: |
| <a href="./docs/assets/actions.png"><img width="410" alt="File menu with preview, search, sharing, rename, move and copy options" src="./docs/assets/actions.png"></a> | <a href="./docs/assets/picker.png"><img width="410" alt="Upload panel with file and folder pickers and a drop zone" src="./docs/assets/picker.png"></a> | <a href="./docs/assets/mobile.png"><img width="138" alt="Phone view with file names, sizes and direct download buttons" src="./docs/assets/mobile.png"></a> |

| Folder navigation | Shared clipboard | Mobile actions |
| :---: | :---: | :---: |
| <a href="./docs/assets/directory-tree.png"><img width="410" alt="Expanded folder tree beside the file list" src="./docs/assets/directory-tree.png"></a> | <a href="./docs/assets/clipboard.png"><img width="410" alt="Clipboard editor with tabs, history and automatic saving" src="./docs/assets/clipboard.png"></a> | <a href="./docs/assets/mobile-actions.png"><img width="138" alt="Bottom sheet of file actions on a phone with encrypted transfers enabled" src="./docs/assets/mobile-actions.png"></a> |

## Quick sharing

```bash
upgopher -bind 127.0.0.1 -dir ./shared -on-conflict rename
upgopher -clipboard-history -clipboard-ttl 15m
```

- **Connect device** displays locally generated QR codes. Use a reachable LAN
  address on the same network. The first detected address may belong to a VPN.
  Loopback URLs only work on the host. Use `-bind` with a specific IP to select
  an interface or `-q` to suppress startup output.
- A positional file exposes just that file and its download page. With `-once`,
  the server closes after writing one full response. This cannot confirm a
  browser saved the file. Use HTTPS for encrypted one-shot transfers.
  `-encrypt-transfers` stages responses before browser delivery and cannot be
  combined with `-once`. The independent `-expire` timer allows up to ten
  seconds for active requests to finish.
- **Drop mode** accepts uploads at the root and keeps both copies on conflict.
  It cannot be combined with read-only or single-file mode. Use a dedicated
  folder, set upload limits and monitor available space.
- The manager queues uploads individually. Retry starts the affected file
  from the beginning. On duplicate names, choose Skip, Keep both or Replace.
  Set `-on-conflict skip|rename|overwrite` to enforce one policy. Legacy uploads
  without a policy still replace files. Upload size limits apply per request.
- Use **Upload** to choose files or a folder, or drop them into Files.
  **Browse** opens the directory tree. **Preferences** contains the theme,
  hidden files setting and terminal upload example when available.
- Use checkboxes to build a ZIP selection across directories. **Clear selection**
  resets the entire selection. Row actions always target the named item only.
- **More actions** opens properties, sharing options and SHA-256 checks.
  **Rename** keeps the parent folder. **Move to…** and **Copy to…** let you
  browse existing folders or type a folder path relative to Home. Choose an
  unused destination name. Folder copies include their contents.
- **Create temporary link** accepts a lifetime of 1–10080 minutes and 1–10000 downloads.
  Links retain the server's authentication, expire on restart and count
  successful server writes (encrypted transfers count at staging). Expiration
  only limits that URL. Anyone with file manager access can still browse the
  original file. ZIP downloads stream directly to the response, with encrypted
  responses still using the existing staging area.
- **Clipboard** keeps unsaved edits in memory per tab when auto-save is off.
  Save before reloading, leaving the page or locking a protected tab.
- **History** retains the last ten previous nonempty text values per tab in
  memory when enabled. The optional TTL runs from the last text write and
  clears current and previous text while preserving tab protection. It does
  not expire screenshots or copies already received by clients.

## Install

| Method | Command |
| --- | --- |
| Homebrew | `brew install --cask wanetty/tap/upgopher` |
| Scoop | `scoop bucket add wanetty https://github.com/wanetty/scoop-bucket` then `scoop install upgopher` |
| Docker | `docker run --rm -p 9090:9090 -v "$PWD:/data" wanetty/upgopher:1.23.2` |
| Go | `go install github.com/wanetty/upgopher@latest` |
| Binary | Download the archive for your OS from [GitHub Releases](https://github.com/wanetty/upgopher/releases/latest) and verify it with `checksums.txt` |

The project-maintained container is also published as
`ghcr.io/wanetty/upgopher`. See the
[installation guide](https://wanetty.github.io/upgopher/getting-started.html)
for platform-specific instructions and persistent Docker examples.

## What it is good at

- **Move files across a LAN.** Open a browser on a phone, laptop, VM, or lab
  machine and upload or download without setting up a client.
- **Share text and screenshots between devices.** The built-in shared clipboard
  supports multiple tabs and optional per-tab protection.
- **Expose a development folder temporarily.** Serve build output, logs, or test
  artifacts with one command.
- **Publish a read-only download portal.** Keep browsing and downloads available
  while disabling uploads and deletion with `-readonly`.
- **Run a small homelab file drop.** Put Upgopher behind your VPN, tunnel, or
  reverse proxy when you need a compact browser-based tool instead of a storage
  platform.

## Included

**Files:** drag-and-drop file and folder uploads, download, directory creation
and deletion, ZIP downloads, search inside text files, breadcrumbs, and a
directory tree.

**Sharing:** copyable direct links, custom path aliases, and a shared clipboard
for text and screenshots.

**Controls:** optional Basic Auth, built-in HTTPS with a self-signed or custom
certificate, read-only mode, hidden-file controls, upload limits, server
timeouts, and optional browser-to-server file encryption.

Everything required by the UI is embedded in the binary. Upgopher uses only the
Go standard library and does not require a database or configuration file.

## Choosing the right tool

Comparison checked for Upgopher v1.20.0 in July 2026. Projects evolve; follow
the linked sources for their current feature sets.

| Tool | Artifact / runtime | Upload and management | Auth model | Users / roles | HTTPS | WebDAV | Resumable uploads | Shared clipboard | Best fit |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Upgopher** | Self-contained Go binary | Browser file manager | Optional global Basic Auth | No | Built in | No | No | Text and screenshots | The smallest step from a folder to a practical browser sharing UI |
| [`python -m http.server`](https://docs.python.org/3/library/http.server.html) | Python runtime | Browse and download | No built-in access control | No | CLI TLS options in current Python | No | No | No | Temporary, read-only serving during local development |
| [Dufs](https://github.com/sigoden/dufs) | Single Rust binary | Upload, edit, search, archive | Access controls | Account rules | Built in | Yes | Yes | No | A compact server when WebDAV or resumable transfers matter |
| [File Browser](https://filebrowser.org/) | Binary or container with persistent state | Full web file administration | Login and persistent auth | Yes | Commonly via proxy | No | No | No | Multi-user file management with administration and permissions |
| [Copyparty](https://github.com/9001/copyparty) | Python runtime or self-extracting bundle | Extensive file and media features | Accounts and per-volume permissions | Yes | Built in | Yes | Yes | No | Advanced transfers, protocols, indexing, deduplication, and media workflows |

Upgopher deliberately does **not** provide WebDAV, resumable uploads,
multi-user roles, storage backends, or a persistent administration database. If
one of those is central to your setup, one of the alternatives above is likely
a better choice.

## Common commands

```bash
# Protect access
upgopher -dir ./shared -user admin -pass 'choose-a-strong-password'

# Download-only portal
upgopher -dir ./public -readonly

# Built-in HTTPS with an ephemeral self-signed certificate
upgopher -dir ./shared -ssl

# Encrypt file content before it crosses an HTTPS tunnel
upgopher -dir ./shared -encrypt-transfers -user admin -pass 'choose-a-strong-password'
# In another terminal: cloudflared tunnel --url http://localhost:9090

# Custom port and a 1 GiB upload limit
upgopher -dir ./shared -port 8080 -max-upload-size 1
```

## Command-line options

```text
upgopher [flags] [file]
```

Run `upgopher -h` or `upgopher -help` for the same groups. Existing flag names
and defaults are unchanged. A positional file replaces directory sharing and
cannot be combined with `-dir` or `-drop`. Durations accept values such as
`10s`, `30m` and `1h30m`.

### Sharing modes

| Flag | Default | Purpose |
| --- | --- | --- |
| `-dir` | `./uploads` | Share this directory |
| `-readonly` | `off` | Allow browsing and downloads without file changes |
| `-drop` | `off` | Accept uploads only and keep both copies on conflicts |
| `-disable-hidden-files` | `off` | Hide dotfiles and disable the visibility toggle |
| `-once` | `off` | Stop after one complete single-file download (incompatible with `-encrypt-transfers`) |
| `-expire` | `0` | Stop accepting connections after this duration (0 disables expiry) |

### Network and logging

| Flag | Default | Purpose |
| --- | --- | --- |
| `-bind` | `0.0.0.0` | Listen on this IP address |
| `-port` | `9090` | Listen on this port (443 with `-ssl` unless explicitly set) |
| `-q` | `off` | Suppress routine logs and the terminal QR code |

### Authentication and encryption

| Flag | Default | Purpose |
| --- | --- | --- |
| `-user` | `unset` | Basic Auth username (requires `-pass`) |
| `-pass` | `unset` | Basic Auth password (requires `-user`) |
| `-ssl` | `off` | Enable HTTPS with a self-signed certificate unless both `-cert` and `-key` are set |
| `-cert` | `unset` | Path to the HTTPS certificate |
| `-key` | `unset` | Path to the HTTPS private key |
| `-encrypt-transfers` | `off` | Encrypt file content in the browser (HTTPS or localhost, passive observers only) |

### Uploads

| Flag | Default | Purpose |
| --- | --- | --- |
| `-max-upload-size` | `0` | Limit each upload request in GiB (0 means unlimited) |
| `-on-conflict` | `unset` | Choose rename, skip or overwrite (unset lets the browser ask and legacy clients overwrite) |

### Shared clipboard

| Flag | Default | Purpose |
| --- | --- | --- |
| `-max-tabs` | `10` | Maximum number of clipboard tabs |
| `-clipboard-history` | `off` | Keep the ten most recent previous text entries per tab |
| `-clipboard-ttl` | `0` | Clear text and history after this duration since the last write (0 disables expiry) |

### File access and resource limits

Use `POST /delete/?path=...` to delete a file or subdirectory. GET requests cannot delete files.
Copy raw links again after upgrading. They now use `/raw/?path=...` with a URL-escaped Base64 relative path.
Symbolic links below the shared root are excluded. Keep the shared directory under trusted local control because path checks and filesystem operations are separate.

For HTTPS reverse proxies, preserve the public Host (including any non-default port)
and the browser's Sec-Fetch-Site header. If the proxy rewrites Host or the browser
omits Fetch Metadata, set `UPGOPHER_PUBLIC_ORIGIN=https://share.example.com`
in the server environment or Compose .env file and restart. This replaces the
automatic origin check for all browser writes. Use one origin without a path.
Forwarded headers alone are not trusted.

Uploads and file searches have no file size limit by default. Text previews remain limited to 1 MiB.
Searches and ZIP generation share four concurrent slots.
Additional requests receive HTTP 503 with a retry interval of five seconds.

### HTTP timeouts

| Flag | Default | Purpose |
| --- | --- | --- |
| `-read-header-timeout` | `10s` | Time allowed to read request headers |
| `-read-timeout` | `30m` | Time allowed to read the entire request, including uploads (0 means unlimited) |
| `-write-timeout` | `30m` | Time allowed to write the response, including downloads (0 means unlimited) |

See also the [configuration reference](https://wanetty.github.io/upgopher/configuration.html).

## Security and limits

- Treat an unauthenticated instance as public to every device that can reach
  its port.
- Prefer a VPN or a reverse proxy with trusted TLS for internet-facing use.
- `-ssl` without `-cert` and `-key` creates a new self-signed certificate at
  startup; clients will not trust it automatically.
- `-encrypt-transfers` adds browser-to-server application encryption to uploads,
  downloads, ZIPs, file previews/search results, and shared images. Open the HTTPS
  tunnel URL or localhost in a browser with Web Crypto to use it.
- The browser and server encrypt file content with AES-256-GCM and exchange
  protected transfer keys using RSA-OAEP. Shared links handle decryption through
  a browser download page. Uploaded files are saved in their original format.
- Encrypted transfers include upload progress, cancellation, automatic temporary
  transfer cleanup, and direct-to-disk downloads in supported browsers.
- Basic Auth is global. Upgopher does not provide separate user accounts or
  per-folder permissions.
- Clipboard data and custom path aliases are held in memory and disappear when
  the process restarts.
- A read-only instance prevents uploads and deletion through Upgopher; it does
  not change host filesystem permissions.

See the [security guide](https://wanetty.github.io/upgopher/security.html).
Report vulnerabilities privately to [@gm_eduard](https://twitter.com/gm_eduard);
do not open a public issue.

## Documentation

- [Website and overview](https://wanetty.github.io/upgopher/)
- [Getting started](https://wanetty.github.io/upgopher/getting-started.html)
- [Configuration reference](https://wanetty.github.io/upgopher/configuration.html)
- [Security](https://wanetty.github.io/upgopher/security.html)
- [Troubleshooting](https://wanetty.github.io/upgopher/troubleshooting.html)
- [Contributing](./CONTRIBUTING.md)

Upgopher is available under the [MIT License](./LICENSE).
