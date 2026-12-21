# Take4Prune

**Take4Prune** is an ultra-lightweight, open & free developer disk cleaner for **macOS (v1 native Menu Bar app + CLI)**, **Linux**, and **Windows** — engineered for developers running tight on disk space.

## Architecture

- **`core/` (Go, zero external dependencies):** Fast concurrent disk scanning & safety-hardened cleaning engine compiling natively for macOS (`arm64`/`amd64`), Linux (`arm64`/`amd64`), and Windows (`amd64`), with OS-specific adapters (`platform_darwin.go`, `platform_linux.go`, `platform_windows.go`).
- **`apps/macos/` (SwiftUI + AppKit, macOS 14+):** Native menu bar popover app (`LSUIElement = true`, dark glass UI, ~6 MB total bundle — no 300 MB Electron bloat!).

## 16 Disk Cleanup Categories

| # | Category | Default Safety | Details |
|---|----------|---------------|---------|
| 1 | **Agent worktrees** | Safe (clean, pushed and idle for 7 days) / Review (anything else, standalone repositories, or any doubt about the git state) | Claude Code, Codex, Cursor, Conductor, T3, Orca, Antigravity (1- & 2-level layouts). Review items are removed after a `.patch` backup of changes and untracked files. |
| 2 | **App caches** | Safe / Review (JetBrains and Android Studio caches with Local History) | `~/Library/Caches` (macOS), `~/.cache` (Linux), `%TEMP%` (Windows), VS Code/Cursor VSIX caches, Claude VM bundles, Logs. |
| 3 | **Electron & browser caches** | Safe | `Code Cache`, `GPUCache`, and Service Worker caches for Slack, Discord, Figma, Spotify, Notion, Linear, Teams, WhatsApp, Obsidian, Cursor, VS Code. |
| 4 | **Large files** | Review | Files ≥ 250 MB in Downloads, Desktop, Documents, Movies. |
| 5 | **Old installers** | Review | Forgotten `.dmg`, `.pkg`, `.iso`, `.msi`, `.AppImage`, `.deb`, `.rpm` in Downloads/Desktop older than 7 days. |
| 6 | **Package caches** | Safe (Maven: Review) | Homebrew, npm, pnpm, Yarn, Bun, pip, uv, Cargo, Go modcache, CocoaPods, Gradle, Maven. |
| 7 | **Dev runtimes & browsers** | Safe (caches & idle `.venv`) / Review (old NVM Node, `.venv` with a git repository inside) | Playwright, Puppeteer, Cypress, Electron binary caches, idle Python `.venv`/`venv`, inactive NVM Node versions. |
| 8 | **Docker** | Safe (build cache) / Review (stopped containers, images, volumes) | Respects configurable `buildxKeepGB`. |
| 9 | **Idle `node_modules`** | Safe / Review (with a git repository inside) | Only inside projects untouched for ≥ 14 days (configurable). Active projects are never touched. |
| 10 | **Build output** | Safe / Review (with a git repository inside; `dist` or `build` with files git does not ignore, or outside git) | `target` (Rust/Maven), `.next`, `.nuxt`, `.turbo`, `dist`, `build`, `.build`, `__pycache__` in idle projects. |
| 11 | **Xcode** *(macOS)* | Safe (DerivedData, Sim caches, DeviceSupport, unavailable sims) / Review (Archives) | Full macOS Xcode storage hygiene. |
| 12 | **Time Machine snapshots** *(macOS)* | Review | Lists local APFS snapshots holding System Data space and thins safely via `tmutil thinlocalsnapshots`. |
| 13 | **Git debris** | Safe | Compacts repos with ≥ 15 MB of loose `.git/objects` via `git gc`, keeping git's default grace period for unreachable objects. |
| 14 | **Old projects** | Review | Software repos untouched for ≥ 90 days. |
| 15 | **Local AI models** | Review | Ollama, Hugging Face Hub snapshots, LM Studio models. |
| 16 | **Trash** | Review | System Trash / FreeDesktop Trash / Windows Recycle Bin. Emptied only on request (**Empty Trash** on the macOS main screen), permanently. |

## Apps (macOS)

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

## v0.2.0 Highlights
- **Launch at Login** (`SMAppService.mainApp`) + **Daily Safe Auto-Clean** (`LaunchAgent` + background timer)
- **Native Low-Disk Alerts** (`UNUserNotificationCenter` + menu bar warning indicator when free space drops below threshold)
- **Growth Radar ("What grew?")** comparing scans against baseline
- **History & Total Reclaimed** dashboard reading `~/.take4prune/history.jsonl`
- **1-Click Ignore (`exclude_paths`)** on any item + management in Settings
- **Bilingual UI (PT-BR / EN)** + configurable Menu Bar counter (`Safe` / `Total` / `Free`)

## Safety Guarantees

1. **Strict Safe vs Review separation:** `Clean what's safe` only touches regeneratable caches and idle dependencies — never user files, never dirty worktrees, never AI models, never Trash.
2. **Checked again before removal:** Scans can be old, so right before deleting something marked safe, the engine checks again that it holds no work of yours. If in doubt, it stays and the reason is shown.
3. **Automatic `.patch` backup:** Removing a worktree with changes or untracked files first saves them to a `.patch` file in `~/.take4prune/patches/`; if the backup fails or would be incomplete, nothing is removed. A folder git cannot read is removed without a patch, and git-ignored files are never in it. The repository still lists a removed worktree; run `git worktree prune` to release its branch, but first create a branch for any commits made on a detached HEAD.
4. **Trash is optional:** What you choose to remove is deleted permanently, after a confirmation. Turn on **Move to Trash instead of deleting** in Settings (`use_trash`) to send review items and uninstalled apps to the Trash / Recycle Bin.
5. **Hardcoded path guardrails:** Refuses to operate on `/`, `$HOME`, `/System`, `/Applications`, `/Library`, `~/Desktop`, `~/Documents`, `~/Downloads`, etc.
6. **Audit log:** Every clean operation is recorded in `~/.take4prune/history.jsonl`.

## Build & Run

### macOS App (v1)
```bash
make macos
open dist/Take4Prune.app
```

### Cross-platform CLI binaries (macOS, Linux, Windows)
```bash
make cli-all
```

### CLI Usage
```bash
./build/take4prune scan
./build/take4prune scan --json
./build/take4prune clean --safe --dry-run
./build/take4prune clean --safe
./build/take4prune status

# macOS: uninstall apps. The IDs come from the last `apps --app` or `leftovers`.
./build/take4prune apps
./build/take4prune apps --app "/Applications/Some App.app"
./build/take4prune leftovers
./build/take4prune uninstall --ids <id1,id2> --dry-run

# macOS: what an app's data is made of. The IDs come from the last `apps --app --data`.
./build/take4prune apps --app "/Applications/Some App.app" --data
./build/take4prune data --ids <id1,id2@90> --dry-run
```

### Tests
```bash
make test
```
