# Herdr's UI: provenance and port map

Why this repository's window is shaped the way it is, and where each part of
the original lives here. The measurements themselves are **not** in this file:
every height, gap, radius and color is a literal in the Go source that draws
it, so the code is the only copy that cannot drift. Read `internal/ui/app.go`,
`internal/ui/sidebar.go`, `internal/ui/theme.go` and the table below.

Read from [herdr-app](https://github.com/herdrdev/herdr-app) (Herdr 2,
`herdr-app 0.1.11`, herdr-core 0.1.16): its Rust and JavaScript sources, its
shipped `defaults/`, and screenshots taken with `herdr-app shot` (2× pixels for
a 1280×820 window). The graphite palette, type sizes and panel widths trace
back to those screenshots; the Go code is their current, authoritative form.

## Two programs

- **herdr-core (`hc`)** owns every PTY and keeps terminals alive after the
  window closes. It stores the shared world as one versioned document per
  machine, named `herdr-app`. Terminals carry labels (`herdr.space`,
  `herdr.tab`, `herdr.pinned`, `herdr.seen`, `herdr.right-click`); a labelled
  terminal appears in the window even when started elsewhere.
- **this app** is the window: spaces, tabs, pane splits, focus, the agents
  list, panels, dialogs. The original drew its panels as JavaScript "mods"
  through `gpui-kit` from a layout JSON; this port draws the same shapes with
  MyGo `ui.Row/Column/Text/Icon/Scroll`, so the layout JSON is gone.

The shape both share — space → tab → block tree of rows/columns — is in
`internal/herdr/model.go`. Splitting a lone pane turns its root into a row of
two weight-0.5 blocks with fresh `p…` ids; ids for spaces and tabs are `sp…`
and `tb…`.

Agents are terminals whose program reported through OSC 7501 (`working`,
`blocked`, `done`, `idle`, `error`). Attention order is blocked > done >
working > idle, and `done` becomes `idle` once looked at. Grouping, ordering
and the folding shelf are pinned by `internal/ui/agent_grouping_test.go`; treat
that test as the description.

## Core versions

This repository bundles herdr-core 0.1.22 (`cmd/prepare-hc/release.json`). It is
still protocol generation 1; the methods and frame kinds are those in
`internal/core/client.go`. 0.1.19–0.1.22 added only chunked upload
(`terminal.put_begin`/`put_chunk`/`put_finish`/`put_abort`, feature
`put_chunks`), the `restart_environment` feature, and
`keeps_running_after_logout`/`logout_linger_user`/`login_session` on
`machine.list`, `hello` and `server.status`. Only the linger fields change what
the window shows: a remote Linux core that would end its programs at logout is
marked in Settings → Machines, in the Add a machine sheet and in the sidebar's
machine header, with the `sudo loginctl enable-linger` command to copy.

## Where this port puts it

| Original | Here |
|---|---|
| `src/hc.rs` | `internal/core/client.go` |
| `src/model.rs` | `internal/herdr/model.go`, `internal/herdr/session.go` |
| `src/mirror.rs` document | `internal/herdr/model.go` (identical JSON in and out) |
| `src/settings.rs` theme | `internal/ui/theme.go` |
| `src/programs.rs` | `internal/herdr/program.go` |
| `layouts/main.json` + frame | `internal/ui/app.go` |
| `mods/spaces`, `mods/agents` | `internal/ui/sidebar.go` |
| `mods/files`, `mods/changes` | `internal/ui/panel.go` |
| `frame/palette`, `mods/picker`, `mods/new-menu`, `mods/menu` | `internal/ui/overlays.go` |
| `frame/welcome`, `frame/settings`, `mods/help` | `internal/ui/overlays.go`, `internal/ui/settings.go` |
| `src/terminal.rs` | `internal/herdr/attach.go`, `internal/ui/peek_conn.go`, `internal/ui/peek.go` |
| `keys.macos.json` + `src/keys.rs` | `internal/ui/keys.go` |

The port's luckiest shortcut is MyGo's terminal plugin, which wraps
libghostty-vt — the same Ghostty emulator the original uses — and takes an
`io.ReadWriteCloser` with `Resize`/`ResizePixels`/`UseTheme`, exactly what a
core attach stream needs.

### Machines

Each machine owns its own `herdr-app` document, read and written with
`on: "<name>"`; ids inside it are that machine's own (`sp…`, `t3`), and the
window qualifies them (`rohan/sp…`, `rohan/t3`) so two machines never collide.
Terminal methods take the qualified address, so attach, send, resize and focus
work unchanged, while `terminal.run` takes `on`. `events.subscribe` carries
remote terminals and document changes in the same stream. Git in Changes and
the sidebar, and the Files panel's listing and preview, run through
`machine.exec` on that machine; a space whose folder is a machine's home is
named `~`.

## Not ported

The layout/mod engine itself (JSON layouts and JavaScript panels), worktrees,
pane and tab drag, `--via` and temporary machines, session settling, updates
from herdr's own channel, and telemetry. See the README for what the app does
expose.
