<div align="center">
  <img src="internal/assets/files/img/rove.png" alt="Rove logo" width="112">
  <h1>Rove</h1>
  <p><strong>A little more room for your terminals and agents.</strong></p>
  <p>A desktop workspace for local sessions, remote machines, and the work in between.</p>
  <p>
    <a href="https://github.com/TengYangTuoHai/rove/releases"><strong>Download</strong></a> ·
    <a href="#features">Features</a> ·
    <a href="#development">Development</a> ·
    <a href="README_CN.md">简体中文</a>
  </p>
  <p>
    <a href="https://github.com/TengYangTuoHai/rove/actions/workflows/build.yml"><img src="https://github.com/TengYangTuoHai/rove/actions/workflows/build.yml/badge.svg?branch=master" alt="Build packages"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-8ab8a9" alt="MIT license"></a>
    <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-647d7b" alt="macOS, Windows and Linux">
  </p>
  <img src="docs/rove-workspace.svg" alt="Illustration of a Rove workspace with a sidebar and split terminal panes" width="100%">
  <p><sub>Workspace illustration</sub></p>
</div>

Built with Go and [MyGo](https://github.com/egoist/mygo), Rove uses [herdr-core](https://github.com/herdrdev/herdr-core) to run terminals in the background. Close the window and your sessions keep running while the computer stays on.

## Features

**Make space to focus.** Organize work into spaces, tabs, and split panes. Resize, focus, or zoom panes and search terminal output and scrollback.

**Bring your machines together.** Connect over SSH and work with remote terminals, files, and Git changes alongside local sessions.

**Keep up with your agents.** See agent status, inspect background workers, and receive system notifications and optional sounds when an agent finishes or needs attention.

**Make it yours.** Customize themes, fonts, appearance, and shortcuts. Browse files, preview changes, create Git commits, and find actions in the command palette. The interface supports English, Simplified Chinese, Traditional Chinese, and Japanese.

**Stay current.** Rove checks GitHub Releases for signed updates, can install them in the background, and restarts into the new version when you are ready.

## Install

Download a package for your system from [GitHub Releases](https://github.com/TengYangTuoHai/rove/releases):

| Platform | Supported architectures | Release package |
| --- | --- | --- |
| macOS | Apple silicon, Intel | `.dmg` |
| Windows | x86-64 | installer `.exe` |
| Linux | x86-64, ARM64 | `.deb` |

Release packages include the app, `herdr-core`, and the required native libraries. Linux users of other distributions can build a portable archive or an Arch package from source.

### macOS

The current macOS build is ad hoc signed and is not notarized. After installing Rove, macOS may block its first launch. If you trust the download, attempt to open it, then go to **System Settings → Privacy & Security → Open Anyway** and confirm. See [Apple's instructions](https://support.apple.com/en-us/102445) for details.

### Notifications

Clicking a notification opens the agent it belongs to, also when Rove has to be brought back first. On macOS, system notifications require a packaged app or `go tool mygo dev`, and permission must be granted when requested. Linux uses `notify-send` (`libnotify-bin` on Debian/Ubuntu, `libnotify` on Fedora/Arch) in a graphical session. Windows uses native notifications; allow Rove in **Settings → System → Notifications** if needed.

## Development

Install Go 1.27.3 or later and [herdr-core](https://github.com/herdrdev/herdr-core#install), then run:

```sh
git clone https://github.com/TengYangTuoHai/rove.git
cd rove
go run .
```

Rove looks for its bundled core first, then `hc` or `herdr-core` on `PATH`, followed by the standard core installation locations. `go run .` and `go tool mygo dev` require an installed core unless a development bundle has been prepared.

### Goroutine dumps

When the window hangs, send it SIGUSR1 to write the stacks of every goroutine, which a macOS stackshot cannot unwind:

```sh
kill -USR1 $(pgrep -x Rove)   # rove on Linux
```

The dump replaces `<log dir>/goroutines.txt`: `~/Library/Logs/Rove` on macOS, the configuration directory's `Rove/logs` elsewhere. Windows has no SIGUSR1, so it writes none.

### Build packages

Build for a specific target:

```sh
go tool mygo build -platform darwin/arm64
```

Replace the platform with one of `darwin/amd64`, `windows/amd64`, `linux/arm64`, or `linux/amd64` as needed. To build all five targets:

```sh
./scripts/build-all.sh
```

Use Bash or Git Bash on Windows. Builds are written to `build/<os>-<arch>/`. The build hook downloads the pinned core releases, verifies their SHA-256 checksums, and stages them with the app. Builds need network access; download or verification errors stop packaging. The pinned release and checksums are in [cmd/prepare-hc/release.json](cmd/prepare-hc/release.json).

MyGo builds macOS `.app` bundles, Windows app directories, and Linux packages. DMG creation requires macOS; Windows installer creation requires NSIS (MyGo can install it automatically on Windows). On other hosts, install NSIS to generate Windows installers. Distribute the complete app directory or installer, including its `bin/` directory and native libraries; the Windows `.exe` alone is insufficient. Windows ARM64 is not supported by the bundled core releases.

### Configuration

Rove stores `settings.json`, `keys.json`, and `view.json` in `~/.config/rove` by default. Set `XDG_CONFIG_HOME` to use its `rove` subdirectory, or set `ROVE_HOME` to choose the configuration directory directly. Settings and shortcuts can be changed in the app.

Updates are managed in **Settings → Updates**. **Stable** follows stable releases; **Preview** also includes development builds. Automatic installs and background checks can be turned off there. Builds started with `go run .` and installs managed by a package manager cannot update themselves; use the package manager that installed them.

Dragged space order, the agents grouping choice and the working shelf's fold are saved in `view.json` and `settings.json` and restored after restarts.

Rove supports Kitty graphics and sets `DSH_TUI_IMAGE_PROTOCOL=kitty` in new terminals so dsh-tui can use images even when the core's query replies arrive before the window's graphics reply. Explicit protocol choices in Rove's launch environment are preserved. Existing terminals keep their original environment; open a new terminal or launch with `DSH_TUI_IMAGE_PROTOCOL=kitty dsh-tui`.

### Rex server

By default Rove shows a [herdr-core](https://github.com/herdrdev/herdr-core) server. Set `ROVE_SERVER=rex` to show a running [Rex](https://github.com/superlogical/rex) server instead; the window and its shortcuts are the same either way. Rove finds the server's socket in `REX_SERVER`, which holds a URL such as `unix:///run/user/1000/rex/server.sock` or `tcp://127.0.0.1:7123`; without it, Rove checks `XDG_RUNTIME_DIR` and the usual install locations.

```sh
ROVE_SERVER=rex go run .
```

Rex runs its own blocks on its own machine, so a few herdr features have no Rex equivalent: there is no remote-machine list to add to, no branch or Git status to show, and no file-upload command. The app disables those actions rather than pretending they worked. Everything else — spaces, tabs, panes, agents, notifications, search, and rendering — works against a Rex server.

| Action | macOS | Linux (Omarchy) | Windows |
| --- | --- | --- | --- |
| Command palette | `Cmd+Shift+P` | `Super+Shift+P` | `Ctrl+Shift+P` |
| New space | `Cmd+N` | `Super+N` | `Ctrl+Shift+N` |
| New tab | `Cmd+T` | `Super+T` | `Ctrl+Shift+T` |
| Close tab | `Cmd+Shift+W` | `Super+W` | `Ctrl+Shift+W` |
| Split right | `Cmd+D` | `Super+D` | `Ctrl+Shift+O` |
| Split down | `Cmd+Shift+D` | `Super+Shift+D` | `Ctrl+Shift+E` |
| Find in terminal | `Cmd+F` | `Ctrl+Shift+F` | `Ctrl+Shift+F` |
| Settings | `Cmd+,` | `Super+,` | `Ctrl+,` |
| Switch space | `Ctrl+1…9` | `Super+1…0` | `Alt+1…9` |
| Switch tab | `Ctrl+Tab` | `Super+Tab` | `Ctrl+Tab` |
| Focus pane | `Cmd+Alt+←↑→↓` | `Super+←↑→↓` | `Alt+H/J/K/L` |
| Quit | `Cmd+Q` | `Super+Q` | — |

On Omarchy, Rove follows the desktop's `SUPER` (Command) chords instead of
keeping an Alt/Ctrl scheme of its own. Hyprland claims those chords before a
window sees them, so add the short pass-through in
[docs/omarchy.md](docs/omarchy.md) once; it lets Rove receive its chords while
focused and leaves every other window's Omarchy shortcut unchanged. `Super+F`
stays fullscreen, so terminal search remains `Ctrl+Shift+F`.

When a terminal program takes the mouse (btop, tmux and other full-screen TUIs), hold `Shift` while dragging to select text locally. You can also right-click the pane header and choose Copy terminal text, or run the same command from the command palette. This works the same in local and remote spaces.

### Translations

Add a message to every catalog in `internal/i18n/locales`. CI regenerates the accessors, fails on a stale `catalog_gen.go`, and fails on any message a language is missing.

### Signed updates

Release builds are signed for the in-app updater. The public key is in the `updates` section of [mygo.json](mygo.json); the matching private key must stay out of the repository. Set `MYGO_UPDATER_PRIVATE_KEY` to the contents of `mygo-update.key` as a GitHub Actions secret.

With that secret present, `go tool mygo build` writes `update-<target>.json`, a signed archive, and optional delta updates for each platform. `scripts/collect-installers.sh` copies them next to the installers, and the release workflow publishes all of them under the `v<version>` tag. The app reads the manifest of the newest matching release. Without the secret, the release job fails rather than publishing an install that cannot update.

## Releases

The [build workflow](.github/workflows/build.yml) tests and builds the five supported targets. A push to `master` publishes a development prerelease; a `v*` tag matching the version in `mygo.json` publishes a versioned release. Manual runs upload build artifacts without publishing a release.

The planned version is stored in `mygo.json`; `go run ./cmd/version` prints its own usage. A preview stays on the version it previews: when `0.1.5` is the next release, previews are `0.1.5-preview.1`, `0.1.5-preview.2`, and so on, and only the preview counter moves until `0.1.5` ships.

## License

Rove is licensed under the [MIT License](LICENSE). Third-party assets and dependencies retain their own licenses and notices.
