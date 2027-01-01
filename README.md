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

- **Local-first, zero cloud baggage** — No accounts, no forced cloud sync, and
  no SaaS bloatware. Everything runs locally on your machine, and your request
  history stays encrypted outside your repo.
- **Unintrusive Git collaboration** — Requests, collections, and presets live as
  clean, separate JSON files so you aren't committing clutter. Pull, switch
  branches, selectively commit with a built-in diff viewer, and open PRs right
  from the app—while secrets stay encrypted per file so they can safely live in
  Git.
- **Swap presets without breaking your setup** — Stop manually fiddling with
  values like `userId` every time you test a different account or scenario.
  Switch between reusable variable presets and environment overrides cleanly,
  backed by `{{var}}` templates and runtime helpers (UUIDs, timestamps, random
  values).
- **Companion CLI for scripts & AI agents** — Run saved requests, apply presets
  or overrides, and get clean `--json` or `--response-only` output (with secrets
  redacted) straight from the terminal—making your workspace easy to use in CI,
  shell scripts, or with AI agents.
- **Organized requests & collections** — Group requests with inherited
  variables, headers, auth (Bearer & Basic), timeouts, and proxy/TLS defaults,
  paired with a CodeMirror 6 JSON/raw editor.
- **OpenAPI & cURL ready** — Import OpenAPI 2.0–3.2 specs with non-destructive
  sync diffs, import or copy requests as cURL (masked or resolved), and export
  workspaces as bundles.

## Storage & Security

```text
<workspace>/
  manifest.json
  .pendulum
  globals.json
  collections/
  requests/
  presets/
  envs/
```

- Structure and keys stay readable in Git; secrets, raw Bearer tokens, raw Basic
  auth passwords, and (optionally) preset descriptions are encrypted per file
  with Argon2id + AES-256-GCM.
- Idle auto-lock wipes the in-memory key.
- The CLI talks to the unlocked desktop app over local IPC only (Unix socket
  `0600` on macOS/Linux; current-user named pipe on Windows). `--response-only`
  omits request metadata and redacts secrets.

## Git Collaboration

- Open the top-bar **Workspace** menu and select **Add Workspace…** to create a
  workspace inside a repo (defaults to the OS config dir), open a cloned folder,
  or clone directly from a Git URL. You can also use **Open Folder…** or **Clone
  Git…** on the lock screen.
- Share the master password out of band to decrypt secrets. Execution history
  stays outside the repo in your OS config dir.
- After `git pull`, the CLI reads from disk immediately. The desktop app reloads
  automatically on window focus (or via **Workspace -> Reload from Disk** /
  `⌘⇧R`) without overwriting unsaved edits.
- When a workspace is inside a Git repo, use the top-bar **Git** menu to pull,
  fetch (pruning deleted remote refs), push, or switch, create, delete, and
  clean up merged/gone local branches. **Commit & Push** adds a diff viewer,
  selective file checkboxes, per-file discard, optional auto-branching off
  `main`/`master` (**Settings -> Security & Git**), and an **Open PR** toast (or
  auto-opening the pre-filled PR page) after pushing a feature branch (GitHub,
  GitLab, Bitbucket). Use **Workspace -> Reveal Folder** to open the workspace
  in your file manager.
- Each request, collection, preset, and environment is its own JSON file, and
  unchanged secrets keep the same ciphertext on save. If the same file
  conflicts, resolve it like normal JSON; for conflicting `enc:v1:...` lines,
  pick one side or re-enter the value in Pendulum.

## Installation

Grab the latest build from
[GitHub Releases](https://github.com/olinone/pendulum/releases).

- **macOS:** Open `Pendulum-<version>-darwin-universal.dmg` and drag
  `Pendulum.app` to `/Applications`. The app is unsigned; on first launch run
  `xattr -cr /Applications/Pendulum.app` or allow it in **System Settings ->
  Privacy & Security -> Open Anyway**. To put the CLI on `PATH`, open **Settings
  -> General -> Install CLI** (symlinks `/usr/local/bin/pendulum`).
- **Windows:** Run `Pendulum-<version>-windows-amd64-installer.exe` (adds
  `pendulum` to `PATH`), or extract `Pendulum-<version>-windows-amd64.zip` and
  use **Settings -> General -> Install CLI**.
- **Linux:** Install `pendulum_<version>_amd64.deb` or
  `pendulum_<version>_amd64.rpm` (installs `pendulum-desktop` and `pendulum` to
  `/usr/bin`).

### From Source

Requires Go 1.26+, Node.js 22+, and `libgtk-4-dev` + `libwebkitgtk-6.0-dev` on
Linux.

```bash
make build-cli
make build-desktop
```

## Companion CLI

Requires the desktop app to be running and unlocked. Workspace lookup order:
`--workspace` -> `PENDULUM_WORKSPACE` -> `.pendulum` walk-up -> OS registry.

```bash
pendulum version
pendulum status
pendulum workspaces
pendulum list --envs --presets
pendulum run get-invoice -preset negative-balance -env dev -override customerId=cust_123 --response-only --json
pendulum import ./openapi.yaml --sync --dry-run --fail-on-breaking
pendulum export workspace --mode placeholders --output workspace.pendulum.json
```

| Exit Code | Meaning                                         |
| --------- | ----------------------------------------------- |
| `0`       | Success                                         |
| `1`       | HTTP, timeout, or TLS error                     |
| `2`       | Workspace locked or app not running             |
| `3`       | Invalid args, not found, or unresolved variable |
| `4`       | Breaking OpenAPI diff (`--fail-on-breaking`)    |

## Development

```bash
make test
make test-frontend
make lint
make check-version
make sync-version
make build-cli
make build-desktop
make check-cross
make bindings
make dev
```

## Releasing

1. Update [`VERSION`](./VERSION).
2. Run `make sync-version`.
3. Push to `main`.

CI verifies sync, tags `v<VERSION>`, and publishes the GitHub Release.
Hyphenated versions (e.g. `0.9.0-rc.1`) publish as pre-releases.

## License

[MIT](./LICENSE)
