<div align="center">

<img src="apps/macos/Resources/AppIcon-source.jpg" alt="Take4Prune icon" width="128">

# Take4Prune

**A disk cleaner for developers that tells what can be rebuilt from what needs your review.**

macOS menu bar app and CLI · Experimental CLI for Linux and Windows

[Quick start](#quick-start) · [What it cleans](#what-it-cleans) · [Safety](#safety) · [CLI](#cli) · [Settings](#settings) · [Development](#development)

</div>

Agent worktrees, `node_modules`, build output, Docker layers and package caches pile up quickly. Take4Prune finds them and sorts every item into one of two groups:

- **Safe:** tools can recreate it, or git confirms nothing would be lost. **Clean what's safe** removes all of these at once.
- **Review:** it may hold your work or be slow to get back. It is only removed when you choose it.

## Features

- **16 cleanup categories**, scanned concurrently.
- **Apps (macOS):** uninstall apps with their data, or delete only parts of that data.
- **What grew?** compares each scan with an earlier one.
- **Daily safe auto-clean (macOS)**, off by default.
- **Low-disk alerts, launch at login and a configurable menu bar counter** in the macOS app.
- **History** of every clean, with the total reclaimed.
- **Ignore list** for paths the scans should skip.
- **Small and native:** SwiftUI and Go, with no third-party dependencies. The app is about 8 MB.
- **English and Brazilian Portuguese** in the macOS app.

## Quick start

There are no prebuilt downloads yet, so build from source. You need Go 1.24 or later and, for the macOS app, macOS 14 or later with the Xcode Command Line Tools.

```bash
git clone https://github.com/abnersiqueira/take4prune.git
cd take4prune
```

### macOS app

```bash
make macos
open dist/Take4Prune.app
```

Take4Prune opens in the menu bar, not in the Dock. Grant it **Full Disk Access** in System Settings so it can read the Trash and remove app sandbox containers.

### CLI

```bash
make cli-all
```

This builds every platform into `dist/cli/`.

> [!WARNING]
> Linux and Windows support is experimental: those binaries compile, but have not been tested on real machines. Always start with `--dry-run`.


| System | Binary |
|---|---|
| macOS, Apple silicon | `take4prune-darwin-arm64` |
| macOS, Intel | `take4prune-darwin-amd64` |
| Linux | `take4prune-linux-amd64`, `take4prune-linux-arm64` |
| Windows | `take4prune-windows-amd64.exe` |

Copy yours to a folder in your `PATH` as `take4prune`, then preview a clean:

```bash
take4prune scan
take4prune clean --safe --dry-run
```

## What it cleans

The periods and sizes below are defaults; most can be changed in [Settings](#settings).

| Category | `--category` ID | Classification | What it covers |
|---|---|---|---|
| **Agent worktrees** | `worktrees` | Safe (clean, pushed and idle for 7 days) / Review (anything else, standalone repositories, or any doubt about the git state) | Claude Code, Codex, Cursor, Conductor, T3, Orca (`~/.orca/worktrees`, `~/orca/workspaces`), Antigravity (1- & 2-level layouts). Review items are removed after a `.patch` backup of changes and untracked files. |
| **App caches** | `app_caches` | Safe / Review (JetBrains and Android Studio caches with Local History, Claude VM bundles, and everything in the Windows `%TEMP%`) | `~/Library/Caches` (macOS), `~/.cache` (Linux), `%TEMP%` (Windows), VS Code/Cursor VSIX caches, Google updater cache, Claude VM bundles, Logs. |
| **Electron & browser caches** | `electron_caches` | Safe (app closed) / Review (app open, or no way to tell) | HTTP cache, `Code Cache`, `GPUCache`, and Service Worker caches of any Electron app or Chromium browser, found by the structure of its data folder, including `Partitions` and browser profiles. Cookies, `IndexedDB`, `Local Storage` and the rest of the profile are never touched. |
| **Large files** | `large_files` | Review | Files ≥ 250 MB in Downloads, Desktop, Documents, Movies. |
| **Old installers** | `installers` | Review | Forgotten `.dmg`, `.pkg`, `.iso`, `.msi`, `.AppImage`, `.deb`, `.rpm` in Downloads/Desktop older than 7 days. In electron-builder output folders that git ignores, the installers of every version below the newest one. |
| **Package caches** | `package_caches` | Safe (Maven: Review) | Homebrew, npm, pnpm, Yarn, Bun, pip, uv, Cargo, Go modcache, CocoaPods, Gradle, Maven. |
| **Dev runtimes & browsers** | `dev_runtimes` | Safe (caches & idle `.venv`) / Review (old NVM Node, `.venv` with a git repository inside, Android SDK, agent CLIs) | Playwright, Puppeteer, Cypress, Electron binary caches, idle Python `.venv`/`venv`, inactive NVM Node versions. Android system images no virtual device uses, and the emulator when there are no devices. Old versions of Codex and Claude Code, and `.old`/`.bak` binaries in `~/.local/bin`. |
| **Docker** | `docker` | Safe (build cache) / Review (stopped containers, images, volumes, Colima VMs and disks) | Unused build cache, stopped containers, images and volumes. Keeps 2 GB of recent build cache (`buildx_keep_gb`). Stopped Colima profiles and data disks without a VM, **with their volumes and databases**. When Docker runs in Colima, a clean also returns the freed space to the system (`fstrim`) and reports what the disk really gained. |
| **Idle `node_modules`** | `node_modules` | Safe / Review (with a git repository inside) | Only inside projects untouched for ≥ 14 days (configurable). Active projects are never touched. |
| **Build output** | `build_output` | Safe / Review (with a git repository inside; `dist` or `build` with files git does not ignore, outside git, or with electron-builder installers) | `target` (Rust/Maven), `.next`, `.nuxt`, `.turbo`, `dist`, `build`, `.build`, `__pycache__` in idle projects. |
| **Xcode** *(macOS)* | `xcode` | Safe (DerivedData, Sim caches, DeviceSupport, unavailable sims) / Review (Archives) | DerivedData, Simulator caches, iOS DeviceSupport, Archives and simulators whose runtime is gone. |
| **Time Machine snapshots** *(macOS)* | `tm_snapshots` | Review | Lists local APFS snapshots holding System Data space and thins them via `tmutil thinlocalsnapshots`. The size shown is an estimate. |
| **Git debris** | `git_debris` | Safe | Compacts repos with ≥ 15 MB of loose `.git/objects` via `git gc`, keeping git's default grace period for unreachable objects. |
| **Old projects** | `old_projects` | Review | Software repos untouched for ≥ 90 days. |
| **Local AI models** | `ai_models` | Review | Ollama, Hugging Face Hub snapshots, LM Studio models. |
| **Trash** | `trash` | Review | System Trash / FreeDesktop Trash / Windows Recycle Bin. Emptied only on request (**Empty Trash** on the macOS main screen), permanently. |

## Managing apps (macOS)

**Apps**, on the main screen, lists the apps in `/Applications` and `~/Applications` with the size of the app and its data in `~/Library`. The total includes data that only matches the app's name, and says so.

### Data

Shows what an app's data is made of and deletes the parts you choose. Nothing is preselected, and the app is closed first.

- **Media:** videos, photos, audio and documents, for example from chat apps, with an optional age limit (30, 90 or 365 days). A file's age counts from when it arrived or last changed on this Mac. Only folders made mostly of media count, so the images of a program are never touched.
- **Big folders and files:** anything of 100 MB or more, such as Chrome's AI model, a virtual disk or a database. Databases, virtual disks and git repositories carry a warning.
- **Other** is the rest: small pieces and settings. It cannot be deleted here.
- Media that arrives after the screen was shown stays. Folders are deleted whole. An app may not be able to download deleted media again.

### Uninstall

- **Preselected:** the app and what is named after an identifier it declares. What only matches the app's name, or contains a git repository, is listed but left for you to check.
- **Never removed:** `~/<app>` and `~/.<app>` folders, which often hold code, and services in `/Library`. They are only shown.
- **Deleted at once, for good.** macOS asks for the password when an app belongs to the administrator, and only the app itself is deleted as administrator. Sandbox containers need Full Disk Access.
- **The app goes first:** if it stays, so does its data. Whatever fails afterwards is kept under **Pending**.
- **With *Move to Trash instead of deleting* on:** Finder moves everything, so **Put Back** works. Only sandbox containers, which Finder may not touch, are moved directly.
- **Leftovers from removed apps** are a guess, so nothing is preselected.
- Nothing on this screen is part of `Clean what's safe` or the daily auto-clean.

Idle dependencies and build output are also searched inside agent worktrees and `~/.t3/projects`, besides your `scan_roots`. In a worktree, activity anywhere in it counts.

The overall totals count once the space of an item that is inside another one, such as the `node_modules` of a worktree that is also listed.

## Safety

1. **Strict Safe vs Review separation:** `Clean what's safe` only removes caches, logs, idle dependencies, build output and clean, pushed, idle worktrees, and compacts git objects — never user files, never dirty worktrees, never AI models, never Trash.
2. **Checked again before removal:** Scans can be old, so right before deleting something marked safe, the engine checks again that it holds no work of yours. If in doubt, it stays and the reason is shown. The Android, Colima, electron-builder and agent CLI items are also searched again, and stay if they came into use or changed since the scan. Caches of an open app are never removed.
3. **Automatic `.patch` backup:** Removing a worktree with changes or untracked files first saves them to a `.patch` file in `~/.take4prune/patches/`; if the backup fails or would be incomplete, nothing is removed. A folder git cannot read is removed without a patch, and git-ignored files are never in it. The repository still lists a removed worktree; run `git worktree prune` to release its branch, but first create a branch for any commits made on a detached HEAD.
4. **Trash is optional:** What you choose to remove is deleted permanently: the app asks for confirmation first, the CLI does not. Turn on **Move to Trash instead of deleting** in Settings (`use_trash`) to send review items and uninstalled apps to the Trash / Recycle Bin.
5. **Hardcoded path guardrails:** Refuses to operate on `/`, `$HOME`, `/System`, `/Applications`, `/Library`, `~/Desktop`, `~/Documents`, `~/Downloads`, etc.
6. **Audit log:** Every clean operation is recorded in `~/.take4prune/history.jsonl`.

## CLI

```bash
# Scan
take4prune scan
take4prune scan --category docker
take4prune scan --json                      # includes the item IDs

# Clean
take4prune clean --safe --dry-run           # preview
take4prune clean --safe
take4prune clean --safe --fresh             # scan again first
take4prune clean --ids <id1,id2> --dry-run

# Ignore list, history and state
take4prune exclude --add ~/Projects/keep-me
take4prune exclude --remove ~/Projects/keep-me
take4prune history
take4prune status
take4prune settings                         # print the current settings
```

`clean` uses the last full scan unless you pass `--fresh`. A scan with `--category` is not saved, so take IDs from a full `scan --json`.

On macOS, the CLI also manages apps:

```bash
# Uninstall. The IDs come from the last `apps --app` or `leftovers`.
take4prune apps
take4prune apps --app "/Applications/Some App.app"
take4prune leftovers
take4prune uninstall --ids <id1,id2> --dry-run

# Delete parts of an app's data. The IDs come from the last `apps --app --data`.
# `id@90` only takes media older than 90 days.
take4prune apps --app "/Applications/Some App.app" --data
take4prune data --ids <id1,id2@90> --dry-run
```

Remove `--dry-run` to delete for real. The CLI does not ask for confirmation.

## Settings

The macOS app has a Settings screen. Every system reads the same options from `~/.take4prune/settings.json`; anything you leave out uses its default.

| Key | Default | Meaning |
|---|---|---|
| `scan_roots` | Common folders that exist, such as `~/Projects`, `~/Developer` and `~/Documents` | Where to look for projects |
| `exclude_paths` | None | Paths the scans skip. App data in them is not offered under **Apps** either |
| `worktree_auto_days` | `7` | Idle days before a worktree can be safe |
| `idle_project_days` | `14` | Idle days before dependencies and build output are offered |
| `old_project_days` | `90` | Idle days before a project counts as old |
| `installer_old_days` | `7` | Age before an installer is offered |
| `large_file_min_mb` | `250` | Minimum size of a large file |
| `buildx_keep_gb` | `2` | Docker build cache to keep |
| `use_trash` | `false` | Move what you choose to the Trash instead of deleting it |
| `patch_backup_dir` | `~/.take4prune/patches` | Where worktree backups go |

Turn the daily auto-clean on in the macOS app, which also installs its background job; editing the file alone does not.

## Development

```bash
make test       # Go tests
make run-macos  # build and open the macOS app
make clean      # remove build/ and dist/
```

| Path | Contents |
|---|---|
| `core/` | Go engine and CLI: scanners, cleaner, app management and per-system adapters |
| `apps/macos/` | SwiftUI and AppKit menu bar app, which runs the Go engine bundled inside it |
| `scripts/` | macOS app packaging and icon generation |
| `docs/superpowers/` | Design documents and plans, in Portuguese |

## License

[MIT](LICENSE)
