# fwd

Port forwarding between a Mac and a remote dev box over one ssh control socket, with a live terminal view.

- Forwards dev servers on the box to `localhost` as they start, and drops them when they stop.
- Exposes laptop ports on the box (`fwd -R`).
- Serves local stdio MCP servers to the box over HTTP ("bridges").
- `q` closes the tunnel, the forwards and the bridges together.

## Install

```sh
brew install jelias/tap/fwd
```

Homebrew builds it from source, so the first install also fetches Go. With Go 1.26+ already installed:

```sh
go install github.com/jelias/fwd@latest
```

## First run

```sh
fwd
```

The first run asks three questions, then opens the TUI:

```
 fwd setup

 Which ssh host is your dev box?
 › devbox
   staging
   Another host…

 ↑↓ move   ↵ select   esc cancel
```

```
 ✓ Dev box             devbox
 ✓ Code on the box     /workspace
 ✓ Code on this Mac    ~/Developer

 saved to ~/.config/fwd/config (change it with: fwd setup)
```

- **Host**: the list comes from `~/.ssh/config`. "Another host…" takes any ssh destination, such as
  `me@devbox.example.com`. `fwd` checks that ssh connects without a prompt, since it never asks for a
  password or passphrase. If the check fails, run `ssh <host>` once to accept the host key and load your
  key, then pick it again.
- **Code on the box**: dev servers started under this directory are forwarded automatically.
- **Code on this Mac**: dev servers started under this directory are listed too.

Both directories come with a suggestion, and each answer is checked to exist.

Leave the TUI open in a terminal pane. Start a dev server on the box and it shows up within 15 seconds at
the same port on `localhost`, or the next free port when that one is taken. `q` shuts everything down.

## Use

```sh
fwd                # the TUI: open the tunnel, auto-forward, show everything
fwd menu           # the same from the menu bar, with no terminal pane
fwd 3000 5173      # forward devbox ports here
fwd -R 9000        # expose laptop port 9000 on the devbox
fwd ls             # forwards, bridges and local dev servers, with URLs
fwd scan           # your listeners on the devbox
fwd rm 3000        # drop a forward (or: fwd rm all)
fwd kill 3000      # stop the dev server behind localhost:3000, on the box or here
fwd setup          # answer the first-run questions again
fwd --help
```

Keys in the TUI: `↑↓` move, `↵` open in the browser, `x` stop the server (asks first), `↵` on a server with pages unfolds them (`o` still opens it), `r` reconcile now,
`l` log, `q` quit. `x` on a laptop port you exposed with `fwd -R` removes that forward.

`x` and `fwd kill` send SIGTERM to the server's process group, the same as ctrl-c in its terminal. They only
touch servers under `FWD_REMOTE_ROOT` or `FWD_LOCAL_ROOT`; a forward to anything else is dropped and the
process left running.

### Menu bar

`fwd menu` does what the TUI does from the macOS menu bar, and returns your prompt. Run one or the other, not
both.

- The menu bar shows `fwd` and the number of live servers, or `fwd ○` while the tunnel is down.
- Click a server to open it. A server with [pages](#pages) opens a submenu of them.
- **Stop** lists the servers to stop and the `fwd -R` forwards to remove. There is no second prompt.
- **Quit fwd** closes the tunnel, the forwards and the bridges, like `q`.

Groups show as headings; arrange them in the TUI or in `~/.config/fwd/groups`. `fwd menu --foreground` stays
attached to the terminal.

### Groups

Put servers that belong together under one heading:

```
 devbox → laptop
  design lab
    ●  http://localhost:3001    ← :3001   next-server  design-lab/app
    ●  http://localhost:3002    ← :3002   vite         design-lab/docs
  stagehand viewer
    ●  http://localhost:3004    ← :3004   next-server  stagehand/viewer
  -
    ●  http://localhost:3006    ← :3006   node         stagehand/api
```

- `g` asks for a group name for the selected server. Type a new one, or press `↑` / `↓` to step through the
  groups already on that machine; `-` at the end of that list takes it out of its group.
- `⇧↑` / `⇧↓` (or `K` / `J`) move the server up and down. At the edge of a group it moves into the next group;
  past the last group it becomes ungrouped.

Groups are saved by local port in `~/.config/fwd/groups`, one per line (`design lab: 3001 3002`), so a
server that restarts on the same port goes back to its group. Edit the file to rename a group.

### Pages

A server whose branch added pages since it left `origin`'s default branch, committed or not, shows `▶` in place of its
dot. `↵` on it lists them, like `/trace-lab/c2`, and `↵` again folds them away (`→` and `←` do the same). `↵` or
⌘-click on a page opens it; `o` opens the server itself.
It works the same for servers on the box and on the laptop.

Pages are found from the files the branch added, by the router the project uses:

| Project has | Pages read from |
|---|---|
| `next.config.*`, or an `app/` folder | `app/**/page.*` and `pages/**` |
| `svelte.config.*` | `src/routes/**/+page.svelte` |
| `app/root.tsx` (Remix, React Router) | `app/routes/*` |
| `astro.config.*` | `src/pages/**` |
| `nuxt.config.*` | `pages/**.vue` |
| none of these | `*.html` |

A Next.js `[segment]` in a folder new on the branch is filled from the `slug: "..."` values in that folder.
Routes with a segment it can't fill are shown but not opened. `fwd pages <port>:<directory>` prints what it
finds for one directory. Routes defined in code, not by files, are not found.

A devbox listener is forwarded automatically when its working directory is under `FWD_REMOTE_ROOT` and its
port is in `FWD_AUTO_PORTS`. Forward anything else by hand with `fwd <port>`.

## Configuration

`fwd setup` writes `~/.config/fwd/config`:

```
host=devbox
remote_root=/workspace
local_root=/Users/me/Developer
```

Everything else has a default. An environment variable overrides both:

| Variable | Default | Meaning |
| --- | --- | --- |
| `FWD_HOST` | from setup | ssh host of the dev box |
| `FWD_REMOTE_ROOT` | from setup | Auto-forward listeners running under this directory on the box |
| `FWD_LOCAL_ROOT` | from setup | List local dev servers running under this directory |
| `FWD_AUTO_PORTS` | `3000-3999 4000-4999 5000-5999 8000-8999` | Port ranges that are auto-forwarded |
| `FWD_INTERVAL` | `15` | Seconds between reconcile passes |
| `FWD_BRIDGES` | `~/.config/fwd/bridges` | Bridge list |
| `FWD_GROUPS` | `~/.config/fwd/groups` | Server groups |
| `FWD_STATE` | `~/.cache/fwd` | Forward map, pid files and log |
| `FWD_NOTIFY_PORT` | `8703` | Port of the notification listener |

## Bridges (optional)

A bridge runs a local stdio MCP server behind [supergateway](https://github.com/supercorp-ai/supergateway)
and reverse-forwards its port, so an agent on the box can reach a tool that only runs on the laptop.
Nothing starts until you create `~/.config/fwd/bridges`, one bridge per line (see
[`bridges.example`](bridges.example)):

```
# name  port  command...
paper   8701  $HOME/.paper/bin/paper mcp
```

Or let `fwd` write the line and start the bridge:

```sh
fwd bridge add paper 8701 '$HOME/.paper/bin/paper mcp'   # quote it so $HOME is kept for the file
fwd bridge rm paper                                      # stop it and delete its line
```

Then run `fwd bridge register` and paste the `claude mcp add` lines it prints into a shell on the box
(`fwd bridge add` prints the line for the new bridge).
Bridges need `npx` (Node.js); `fwd` runs a pinned version of supergateway with it.

## Notifications (optional)

With `terminal-notifier` and `python3` installed, `fwd` listens on `FWD_NOTIFY_PORT` and reverse-forwards
it. On the box, this shows a macOS banner on the laptop:

```sh
curl -d '{"title": "build", "message": "done"}' localhost:8703
```

## Security notes

- Bridges and the notification listener accept connections from the laptop itself only (`127.0.0.1`).
  They have no authentication, so any program on the laptop can reach them.
- Reverse-forwarded ports (bridges, notifications, `fwd -R`) are open to every user on the box. On a shared
  box, other users can reach them.
- The command column of the bridges file is run through your shell.

## Requirements

macOS on the laptop (`lsof`, `ssh`), Linux on the box (`ss`). Building needs cgo (the Xcode command line
tools), for the menu bar.

## Development

```sh
go test ./...
go test ./... -update   # rewrite the golden files in testdata/
go build -o fwd .
```

The engine is the bash script `core/fwd-core`. It is embedded in the binary and written to
`$FWD_STATE/bin` on each run.

## Releasing

Push a `v*` tag, then update `url` and `sha256` in `Formula/fwd.rb` in `jelias/homebrew-tap`.
