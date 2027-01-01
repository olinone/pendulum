<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="./docs/assets/logo-light.svg">
    <img alt="Pendulum" src="./docs/assets/logo-light.svg" width="320">
  </picture>
</p>

<p align="center">
  Local, Git-friendly REST client with encrypted secrets and a companion CLI.
</p>

<p align="center">
  <a href="https://github.com/olinone/pendulum/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/olinone/pendulum/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/olinone/pendulum/releases/latest"><img alt="Latest Release" src="https://img.shields.io/github/v/release/olinone/pendulum"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white">
  <a href="./LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./docs/assets/screenshot-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="./docs/assets/screenshot-light.png">
    <img alt="Pendulum" src="./docs/assets/screenshot-light.png" width="900">
  </picture>
</p>

## Features

- **Local-first, no cloud required:** No accounts, forced cloud sync, or SaaS
  bloatware. Everything runs locally on your machine, and request history stays
  encrypted outside your repo.
- **Clean Git collaboration:** Requests, collections, and presets live as
  separate JSON files so you aren't committing clutter. Pull, switch branches,
  selectively commit with a built-in diff viewer, and open PRs from the app.
  Secrets are encrypted per file so they can safely live in Git.
- **Reusable presets & helpers:** Stop manually changing values like `userId`
  every time you test a different account or scenario. Switch between variable
  presets and environment overrides without breaking your setup, with `{{var}}`
  templates and parameterized runtime helpers (UUIDs, ranges, date offsets,
  Base64/URL encoding, SHA-256/HMAC).
- **Plugins & 1Password integration:** Enable built-in plugins like
  **1Password** (`{[op:Vault/Item/field]}`) to fetch secrets on demand via the
  `op` CLI—cached in memory with configurable TTL, wiped automatically on lock,
  and redacted across history, logs, and cURL exports.
- **Companion CLI:** Run saved requests, apply presets or overrides, and get
  `--json` or `--response-only` output (with secrets redacted) from the
  terminal. Useful for CI, shell scripts, and AI agents.
- **Organized requests & collections:** Group requests with inherited variables,
  headers, auth (Bearer & Basic), timeouts, and proxy/TLS defaults, with a
  CodeMirror 6 JSON/raw editor.
- **OpenAPI & cURL support:** Import OpenAPI 2.0-3.2 specs with non-destructive
  sync diffs, import or copy requests as cURL (masked or resolved), and export
  workspaces as bundles.

## Installation

Download the latest build from
[GitHub Releases](https://github.com/olinone/pendulum/releases).

### macOS

1. Open `Pendulum-<version>-darwin-universal.dmg` and drag `Pendulum.app` to
   `/Applications`.
2. Since the app is unsigned, run `xattr -cr /Applications/Pendulum.app` on
   first launch (or allow it in **System Settings -> Privacy & Security -> Open
   Anyway**).
3. _(Optional)_ Add the CLI to `PATH` via **Settings -> General -> Install CLI**
   (symlinks `/usr/local/bin/pendulum`).

### Windows

- **Installer (recommended):** Run
  `Pendulum-<version>-windows-amd64-installer.exe` (automatically adds
  `pendulum` to `PATH`).
- **Portable zip:** Extract `Pendulum-<version>-windows-amd64.zip` and use
  **Settings -> General -> Install CLI**.

### Linux

Install the `.deb` or `.rpm` package (`pendulum_<version>_amd64.deb` / `.rpm`).
This installs both `pendulum-desktop` and `pendulum` to `/usr/bin`.

### From Source

Requires **Go 1.26+**, **Node.js 22+**, and `libgtk-4-dev` +
`libwebkitgtk-6.0-dev` on Linux.

```bash
make build-cli
make build-desktop
```

## Security & Git Workflow

### Clean Diffs, Encrypted Secrets

Each request, collection, preset, and environment is its own JSON file. Secrets,
Bearer tokens, Basic auth passwords, and (optionally) preset descriptions are
encrypted per file with Argon2id + AES-256-GCM, and unchanged secrets keep the
same ciphertext on save.

### Built-in Git & Auto-Reload

Pull, fetch, manage branches, selectively commit with a diff viewer, and open
PRs right from the app. After a `git pull`, the CLI reads from disk immediately
and the desktop app reloads automatically on focus without overwriting unsaved
edits.

### Local-Only & Auto-Lock

Share the master password out of band to decrypt secrets. Request history stays
local in your OS config directory. Idle auto-lock wipes the in-memory vault key
and any cached plugin secrets, and the CLI talks only to the unlocked desktop
app over local IPC (`0600` Unix socket on macOS/Linux; current-user named pipe
on Windows).

## Companion CLI

Requires the desktop app to be running and unlocked.\
**Workspace lookup order:** `--workspace` -> `PENDULUM_WORKSPACE` -> `.pendulum`
walk-up -> OS registry.

```bash
# Inspect status and workspace contents
pendulum version
pendulum status
pendulum workspaces
pendulum list --envs --presets

# Run a saved request with presets, env, and overrides
pendulum run get-invoice -preset negative-balance -env dev -override customerId=cust_123 --response-only --json

# Sync OpenAPI specs or export a workspace
pendulum import ./openapi.yaml --sync --dry-run --fail-on-breaking
pendulum export workspace --mode placeholders --output workspace.pendulum.json
```

<details>
<summary>CLI Exit Codes</summary>

| Exit Code | Meaning                                         |
| --------- | ----------------------------------------------- |
| `0`       | Success                                         |
| `1`       | HTTP, timeout, or TLS error                     |
| `2`       | Workspace locked or app not running             |
| `3`       | Invalid args, not found, or unresolved variable |
| `4`       | Breaking OpenAPI diff (`--fail-on-breaking`)    |

</details>

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md) for local setup, `make` targets, and PR
guidelines.

## License

[MIT](./LICENSE)
