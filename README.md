# mm — Mattermost CLI & MCP server

[![Release](https://img.shields.io/github/v/release/carlosprados/mm?style=flat-square)](https://github.com/carlosprados/mm/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/carlosprados/mm.svg)](https://pkg.go.dev/github.com/carlosprados/mm)
[![License](https://img.shields.io/github/license/carlosprados/mm?style=flat-square)](LICENSE)

A small, no-nonsense client for [Mattermost](https://mattermost.com/) that ships in
two flavors from a single binary:

- **CLI** — read and post from your terminal without leaving `tmux`.
- **MCP server** — same functionality exposed to AI assistants (Claude Desktop,
  Claude Code, MCP Inspector, …) via the [Model Context Protocol](https://modelcontextprotocol.io/).

> **Parity guarantee.** The CLI and the MCP server are kept at functional
> parity. Every CLI command has a tool / resource / prompt counterpart, and any
> change to one must be mirrored in the other. See the [parity table](#parity-cli--mcp).

Built against Mattermost Server **11.6.x** using the official
[`mattermost/server/public`](https://github.com/mattermost/mattermost) Go client.

---

## Features

- Persistent session via `mm login` — no need to re-export env vars per shell.
- List joined channels (public, private, DMs).
- List team members with their `@username` handle.
- Read the last *N* messages from a channel **or a DM**, with post IDs (`--ids` / `--json`) so they can be edited.
- **Pending replies**: the DMs and @mentions waiting for your answer, longest waiting first (`mm pending`, MCP `list_pending`).
- **Search** messages across channels and DMs by text, author, conversation and date, with permalinks (`mm search`, MCP `search_messages`).
- **What did I miss**: everything unread across channels and DMs, mentions first (`mm unread`, MCP `list_unread` / `catch_up`) — without marking anything as read.
- Send a message to a channel **or** a direct message to a user.
- Show or set your status: do not disturb until a time, custom status (`mm status`, MCP `get_status` / `set_status`).
- React to a message with an emoji (glyph, name or custom): `mm react`, MCP `react_message`, the TUI (`+`).
- Attach files to a message: `mm send -f`, the TUI (`ctrl+o`) or MCP `send_message.files`.
- Download the files people send you: `mm download`, the TUI (`i`) or MCP `download_file` — never overwrites.
- Resolves user IDs to `@usernames` in batch — no opaque UUIDs.
- Edit your own messages from the CLI, the TUI (`↑`) or MCP.
- Delete your own messages (CLI `mm delete`, TUI `d`, MCP `delete_message`) — always confirmed.
- Schedule messages for later delivery (CLI, TUI `ctrl+t`, MCP); delivered by the TUI while it runs.
- Configurable aliases: DM a colleague by a short handle (`alex` → `alexandra.hernandez`).
- Interactive TUI (`mm tui`) built on Bubble Tea: real-time over WebSocket, Markdown rendering, emoji picker, inline images.
- Agent skill embedded in the binary: `mm skill install` teaches Claude Code (or any agent that reads a skills directory) how to drive `mm`.
- MCP server (`mm mcp`) with **12 tools**, **4 resources** and **4 prompts**.

---

## Installation

### From a release (recommended)

Grab the binary for your platform from the
[releases page](https://github.com/carlosprados/mm/releases):

```bash
# Linux / macOS
curl -L https://github.com/carlosprados/mm/releases/latest/download/mm_Linux_x86_64.tar.gz \
  | tar -xz -C /usr/local/bin mm
chmod +x /usr/local/bin/mm
```

### With `go install`

```bash
go install github.com/carlosprados/mm@latest
```

### From source

```bash
git clone https://github.com/carlosprados/mm.git
cd mm
task build           # ./bin/mm
# or: go build -o mm .
```

Requires Go **1.25.8+**.

---

## Getting a Personal Access Token (PAT)

`mm` authenticates with a Mattermost **Personal Access Token**. Steps:

1. **Sign in** to your Mattermost web UI (e.g. `https://chat.example.com`).
2. Click your **avatar** (top-left) → **Profile** → **Security tab**.
3. Scroll to **Personal Access Tokens** → **Create Token**.
4. Give it a description (e.g. `mm CLI`) and **Save**.
5. **Copy the token now** — Mattermost displays it only once. If you lose it,
   you must revoke and create a new one.

> **Don't see the section?** Personal Access Tokens are admin-gated. Ask an
> admin to enable them under
> *System Console → Integrations → Integration Management →
> "Enable Personal Access Tokens" → true*. Your account also needs the
> built-in role `system_user_access_token` (admins typically grant it through
> a System Role).

Once you have the token, [log in](#first-time-setup-mm-login).

**No Personal Access Token?** Log in with your password instead (see
[below](#without-a-token-mm-login---password)); it works, but the session
expires.

---

## First-time setup: `mm login`

```bash
mm login
```

You'll be prompted for the server URL, the token (silent input — no echo) and
the team slug:

```text
Server URL (e.g. https://chat.example.com): https://chat.acme.com
Personal Access Token:
Team name (slug, optional, press enter to skip): acme
✓ Logged in as @jane.doe at https://chat.acme.com (team: acme)
Config saved to ~/.config/mm/config.json
```

`mm` validates the token against the server **before** saving. The config file
is written with mode `0600` at `$XDG_CONFIG_HOME/mm/config.json` (defaults to
`~/.config/mm/config.json`).

You can pass any field as a flag to skip its prompt:

```bash
mm login --url https://chat.acme.com --team acme
# only the token is asked interactively
```

To check or remove the active session:

```bash
mm whoami     # user, server, team, and how you authenticated
mm logout
```

### Without a token: `mm login --password`

If you cannot create a Personal Access Token (the server does not allow them,
or your account lacks the permission), log in with your username or email and
password. Accounts with multi-factor authentication are asked for the code:

```text
$ mm login --password --url https://chat.acme.com --team acme
Username or email: jane.doe
Password:
MFA code:
✓ Logged in as @jane.doe at https://chat.acme.com (team: acme)
```

`mm` stores the **session token** the server issues, not your password. Trade-offs:

- the session **expires** with the server's session length (System Console →
  Sessions), and then every command, and the delivery of scheduled messages,
  fails with `your mm session has expired…` until you run `mm login --password`
  again. A Personal Access Token does not expire, so prefer it when you can;
- `mm logout` also revokes the session on the server;
- the password is never a flag, so it stays out of your shell history: it is
  prompted, read from `$MM_PASSWORD`, or read from stdin when piped
  (`--user` and `--mfa` are flags);
- accounts that sign in through **SSO** (GitLab, SAML, OAuth) have no password.
  For them, `mm login --token` also accepts the `MMAUTHTOKEN` cookie of a browser
  session, which expires the same way.

### Alternative: environment variables

For CI or one-shot shells, env vars override the saved session:

| Variable    | Description                                                     |
|-------------|-----------------------------------------------------------------|
| `MM_URL`    | Base URL of the server, e.g. `https://chat.example.com`         |
| `MM_TOKEN`  | Personal Access Token                                           |
| `MM_TEAM`   | Team name slug, e.g. `engineering`                              |

```bash
export MM_URL="https://chat.example.com"
export MM_TOKEN="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
export MM_TEAM="engineering"
mm channels
```

Precedence: env vars → saved config → error.

---

## CLI usage

```text
mm [command] [flags]
```

### `mm channels` — list joined channels

```bash
mm channels
```

```text
[public ] town-square
[private] dev-backend
[dm     ] john.smith__jane.doe
```

### `mm users` — list team members

```bash
mm users
```

### `mm read` — read messages from a channel or DM

| Flag              | Default | Description                          |
|-------------------|---------|--------------------------------------|
| `-c, --channel`   | —       | Channel name (slug). Mutually exclusive with `--user`. |
| `-u, --user`      | —       | Username **or alias** whose DM to read. Mutually exclusive with `--channel`. |
| `-n, --limit`     | `20`    | Number of messages to fetch.         |
| `--ids`           | off     | Show each message's **post ID**.     |
| `--mine`          | off     | Only your own messages (the editable ones). |
| `--json`          | off     | Machine-readable output (always includes IDs). |

```bash
mm read -c town-square -n 10
mm read -u alex                    # a DM, by username or alias
```

Output is oldest → newest:

```text
[09:14] @john.smith: deploy listo en staging
[09:15] @jane.doe: probando ahora
[09:18] @sam.jones: 👍
[09:20] @john.smith: el informe 📎 informe.pdf (1.2 MB)
```

**Getting post IDs.** `mm edit --post <id>` needs an ID, and `--ids` (humans) or
`--json` (scripts, agents) is how you find one without copying links from the
web UI:

```bash
mm read -u alex --mine --ids -n 20
# [09:15] 4rmsfuwfafyuiq9qkbcgzjg73y @jane.doe: probando ahora

mm read -c dev-backend --json | jq -r '.[] | select(.own) | "\(.id) \(.text)"'
```

`--json` emits one array of objects with `id`, `time` (RFC3339), `from`, `text`,
`own`, and, when the message has attachments, `file_ids` plus `files` (each
with `id`, `name`, `size` in bytes and `mime`; the `id` is what `mm download`
takes). `--mine` filters the
fetched window, so combine it with a larger `-n` if you're looking further back.

### `mm unread` — what did I miss

Every channel and DM with unread activity, those that mention you first, then by
most recent activity, each with the messages you have not seen yet. **Read-only:**
nothing is marked as read, so the web and mobile clients keep their unread badges.

| Flag           | Default | Description                                       |
|----------------|---------|---------------------------------------------------|
| `-n, --limit`  | `20`    | Max unread messages shown per channel.            |
| `--mentions`   | off     | Only channels and DMs where you were mentioned.   |
| `--counts`     | off     | One line per channel, without the messages.       |
| `--ids`        | off     | Show each message's post ID.                      |
| `--json`       | off     | Machine-readable output (always includes IDs).    |

```bash
mm unread --counts
# #dev-backend — 12 unread, 1 mention(s)
# @alexandra.hernandez — 2 unread, 2 mention(s)
# #town-square — 5 unread

mm unread --mentions -n 5
```

The count is the server's, so a channel can say `12 unread` while showing only
the last `-n`; the output says how many older ones it left out. System posts
(joins, header changes) are not shown. `--json` emits an array of objects with
`channel` (the bare slug for `mm read -c`, or `@username` for `-u`), `type`,
`mentions`, `unread`, `truncated` and `messages` (same fields as `mm read --json`).

### `mm pending` — who is waiting for you

The conversations where someone is waiting for your answer, the longest waiting
first: DMs and group DMs whose latest messages are not yours, and channels where
you were `@mentioned` after your last message there. Read or unread does not
matter. DMs with bots and deactivated users are skipped. Read-only.

| Flag          | Default | Description                                                 |
|---------------|---------|-------------------------------------------------------------|
| `--older`     | —       | Only conversations waiting at least this long (`30m`, `4h`, `2d`). |
| `--days`      | `7`     | Look this many days back.                                   |
| `-n, --limit` | `5`     | Max unanswered messages shown per conversation.             |
| `--ids`       | off     | Show each message's post ID.                                |
| `--json`      | off     | Machine-readable output.                                    |

```bash
mm pending --older 4h
# @alexandra.hernandez — waiting 2d 3h (3 messages)
#   [2026-12-08 09:12] @alexandra.hernandez: ¿Lo revisas cuando puedas?
#
# #dev-backend — waiting 5h, @mention
#   [2026-12-10 07:00] @jane.doe: @you thoughts on the rollout?
```

`--json` emits `channel`, `type`, `mention`, `waiting_since`, `count`,
`truncated`, `permalink` and `messages` (same fields as `mm read --json`).

### `mm status` — presence, do not disturb, custom status

Without arguments, shows your status. With one (`online`, `away`, `dnd`,
`offline`) sets your presence; `dnd --until` silences notifications until then.
`--text` / `--emoji` set the custom status next to your name (emoji defaults to
💬) and `--until` also ends it; `--clear` removes it. Both can go in one call.
Times: `15:04` (today), `2006-01-02 15:04`, RFC3339 or `+2h`.

```bash
mm status dnd --until 13:00 --text "Concentrado" --emoji headphones
# dnd until 13:00
# 🎧 Concentrado (until 13:00)
mm status online --clear
```

### `mm react` — react with an emoji

Adds your reaction to the latest message from someone else in a channel (`-c`)
or DM (`-u`), or to any post with `--post` (ID or permalink). `--remove` takes it
away. The emoji is a glyph (`👍`), a name (`thumbsup`, `+1`), `:name:` or a
custom emoji of the server; names come from Mattermost's own emoji set, so an
unknown one is refused before anything is sent.

```bash
mm react 👍 -u alexandra.hernandez
# Reacted :+1: to @alexandra.hernandez: "¿Lo revisas cuando puedas?"
mm react white_check_mark --post https://chat.acme.com/acme/pl/4rmsfuwfafyuiq9qkbcgzjg73y
mm react 👍 -u alexandra.hernandez --remove
```

### `mm search` — find messages

The server's message search, newest first, across every channel and DM you can
see. The text takes Mattermost's syntax (`"exact phrase"`, `-excluded`,
`prefix*`); the flags add the usual filters. Read-only.

| Flag            | Default | Description                                                    |
|-----------------|---------|----------------------------------------------------------------|
| `--from`        | —       | Only messages by this user (username or alias).                |
| `-c, --channel` | —       | Only in this channel (slug).                                   |
| `-u, --user`    | —       | Only in the DM with this user (username or alias).             |
| `--after`       | —       | After this day, `YYYY-MM-DD` (the day itself excluded).        |
| `--before`      | —       | Before this day, `YYYY-MM-DD` (the day itself excluded).       |
| `--on`          | —       | On this day, `YYYY-MM-DD`.                                     |
| `-n, --limit`   | `20`    | Max results.                                                   |
| `--ids`         | off     | Show each message's post ID.                                   |
| `--json`        | off     | Machine-readable output.                                       |

```bash
mm search '"release notes"' --from alex --after 2026-12-01
# [2026-12-03 10:21] #dev-backend @alex: release notes for 2.4 are up
mm search -u alex factura
mm search --from alex --on 2026-12-03 --json
```

The server matches whole words (or prefixes with `*`) and ignores English
stopwords. Dates are local days. `--json` emits the `mm read --json` fields plus
`channel` (slug, or `@username` for a DM), `channel_type` and `permalink`.

### `mm send` — send a message (with optional attachments)

| Flag              | Description                                                |
|-------------------|------------------------------------------------------------|
| `-c, --channel`   | Target channel name. Mutually exclusive with `--user`.     |
| `-u, --user`      | Target username **or alias** for a DM. Mutually exclusive with `--channel`. |
| `-m, --message`   | Message body. Optional when `--file` is given.             |
| `-f, --file`      | Path to a local file to attach. Repeatable, up to 10 files per message. |

```bash
mm send -c dev-backend -m "Deploy listo, revisa logs"
mm send -u john.smith  -m "¿Tienes un momento?"
mm send -u alex         -m "¿Tienes un momento?"   # alex is an alias

# attachments
mm send -c dev-backend -m "Logs del fallo" -f ./error.log
mm send -u alex -f ./informe.pdf -f ./captura.png   # no body, attachments only
```

At least one of `--message` / `--file` is required. Files are uploaded to the
target channel first and then attached to the post, in the order given; if any
upload fails nothing is posted. Only the base name is sent, so local directory
paths are not leaked into the channel. Directories and empty files are rejected
(Mattermost does not accept them), and the server's own upload size limit still
applies.

### `mm edit` — edit one of your messages

Edits your most recent message in a channel or DM, an earlier one with `--nth`,
or a specific post with `--post`. You can only edit your own messages.

| Flag              | Description                                                |
|-------------------|------------------------------------------------------------|
| `-c, --channel`   | Target channel. Edits your last message there.             |
| `-u, --user`      | Target username or alias. Edits your last DM message there.|
| `--nth`           | Edit your Nth most recent message (`1` = the last, default). |
| `--post`          | Edit a specific post by **ID or permalink**. Mutually exclusive with `--nth`. |
| `-m, --message`   | **Required.** New message body.                            |

```bash
mm edit -c dev-backend -m "Deploy listo (corregido)"
mm edit -u alex        -m "Perdón, quería decir mañana"
mm edit -u alex --nth 3 -m "Corrijo el tercero por detrás"

# by post ID (from `mm read --ids`) or straight from Mattermost's "Copy link"
mm edit --post 4rmsfuwfafyuiq9qkbcgzjg73y -m "…"
mm edit --post https://chat.acme.com/acme/pl/4rmsfuwfafyuiq9qkbcgzjg73y -m "…"
```

Two limits, both from Mattermost rather than `mm`: an edit **never changes the
attachments** of a post (only its text), and if the admin has set
`PostEditTimeLimit` the server refuses edits past that window. `--nth` scans the
50 most recent posts of the channel looking for yours.

### `mm delete` (alias `mm rm`) — delete one of your messages

Deleting is **irreversible** and removes the message for everyone, attachments
included, so `mm` prints the message and asks before doing it.

| Flag              | Description                                                |
|-------------------|------------------------------------------------------------|
| `-c, --channel`   | Target channel. Deletes your last message there.           |
| `-u, --user`      | Target username or alias. Deletes your last DM message there. |
| `--nth`           | Delete your Nth most recent message (`1` = the last, default). |
| `--post`          | Delete a specific post by **ID or permalink**. Mutually exclusive with `--nth`. |
| `-y, --yes`       | Skip the confirmation prompt.                              |

```console
$ mm delete -c dev-backend
About to delete this message:
  [2026-07-28 09:15] @jane.doe: Deploy listo, revisa logs
Delete it? [y/N]: y
Message deleted.
```

```bash
mm delete -u alex --nth 2                                  # an earlier one
mm rm --post 4rmsfuwfafyuiq9qkbcgzjg73y --yes              # no prompt
```

Without `--yes` on a non-interactive stdin (a pipe, a cron job) `mm` refuses
rather than assume: a destructive default has no business being implicit. This is
also the way to replace a wrong attachment, since an **edit cannot change the
files** of a post — delete it and send it again.

### `mm download` (alias `mm dl`) — save attachments to disk

| Flag / argument   | Description                                                |
|-------------------|------------------------------------------------------------|
| `<ref>…`          | Post ID or **permalink** (all its files), or a **file ID** (that file). Repeatable. |
| `-c, --channel`   | No refs: the latest message with attachments in this channel. |
| `-u, --user`      | No refs: the latest message with attachments in the DM with this user or alias. |
| `-o, --output`    | Directory to save into (created if missing).               |

```bash
mm download -u alex                       # what alex just sent you
mm download -c dev-backend -o ~/tmp
mm dl https://chat.acme.com/acme/pl/4rmsfuwfafyuiq9qkbcgzjg73y
mm read -u alex --json | jq -r '.[].files[]? | "\(.id) \(.name)"'   # find file IDs
```

Files land in your desktop download directory (`XDG_DOWNLOAD_DIR` from
`~/.config/user-dirs.dirs`, e.g. `~/Descargas` on a Spanish desktop), falling
back to `~/Downloads` and then the current directory. **Nothing is ever
overwritten**: a name already taken is saved as `informe (1).pdf`. The name the
server reports is reduced to its base name, so a crafted `../../.bashrc` lands
as `.bashrc` inside the target directory. Each file is written under a
temporary `.mm-*.part` name and only appears under its real name once complete.
The whole file is held in memory while downloading.

### `mm schedule` — send messages later

> This server has no scheduled-posts license, so delivery is done by **mm
> itself**: `mm schedule add` stores the message locally
> (`$XDG_CONFIG_HOME/mm/scheduled.json`) and **`mm schedule run`** sends whatever
> is due and exits. Run it every minute from a timer (below) and messages go out
> with nothing open; a running `mm tui` delivers too. Overdue messages are sent
> on the next run.

```bash
mm schedule add -c dev-backend -m "Buenos días, recordad la demo" --at "2026-06-09 09:00"
mm schedule add -u alex -m "Te llamo en un rato" --at "+2h"
mm schedule add -u alex -m "El informe" -f informe.pdf -f datos.csv --at "09:00"
mm schedule list
mm schedule rm <id>
mm schedule run      # send what is due now (prints nothing when nothing is due)
mm schedule run --max-late 0   # no lateness limit: also sends expired messages
```

**Attachments** (`-f`, repeatable, max 10; the body is optional with files) are
**copied when you schedule** into `$XDG_DATA_HOME/mm/scheduled/<id>/` (default
`~/.local/share/mm/scheduled/`), so the message goes out with the files as they
were, even if you edit, move or delete the originals. The copies are removed once
the message is sent or cancelled. Empty files, directories and missing paths are
rejected when scheduling, not at delivery.

Delivery guarantees:
- messages due at the same time go out in the order they were scheduled;
- each one leaves the store as soon as it is sent, so a crash never sends it twice;
- a failed message stays for the next run, and later messages to the same
  conversation wait behind it, so a conversation never arrives out of order;
- a message more than **2 hours** overdue (`--max-late`, e.g. the machine was off
  at its time) is **not sent**: it stays, shown as `EXPIRED` by `mm schedule list`,
  and holds back the rest of its conversation. `mm schedule rm <id>` drops it;
  `mm schedule run --max-late 0` sends it anyway. Expiry is logged once;
- every change to the store is made under a file lock, so the timer, the TUI,
  the CLI and the MCP server can run at the same time.

**systemd user timer** (Linux), running every minute:

```ini
# ~/.config/systemd/user/mm-schedule.service
[Unit]
Description=Send due mm scheduled messages

[Service]
Type=oneshot
ExecStart=/path/to/mm schedule run

# ~/.config/systemd/user/mm-schedule.timer
[Unit]
Description=Run mm schedule run every minute

[Timer]
OnCalendar=*-*-* *:*:00
AccuracySec=1s
Persistent=true

[Install]
WantedBy=timers.target
```

```bash
systemctl --user daemon-reload
systemctl --user enable --now mm-schedule.timer
loginctl enable-linger "$USER"     # keep the timer running while you are logged out
journalctl --user -u mm-schedule   # what was sent
```

On macOS use a launchd agent with `StartInterval` 60; elsewhere, cron
(`* * * * * /path/to/mm schedule run`).

`--at` accepts `"2006-01-02 15:04"` (local), RFC3339, `"15:04"` (today), or a
relative `"+2h"` / `"+90m"`.

### `mm alias` — short handles for colleagues

Map a short handle to a canonical username so you can DM `alexandra.hernandez`
by typing `alex` (or `sandra`). Several aliases may point to the same user.
Aliases are resolved by `mm send -u`, by the TUI and by the MCP `send_message`
tool. They are stored in `$XDG_CONFIG_HOME/mm/aliases.json` (mode `0644`, no
secrets).

```bash
mm alias add alex alexandra.hernandez
mm alias add sandra alexandra.hernandez
mm alias list
mm alias rm sandra
```

### `mm skill` — teach an AI agent to use mm

`mm` carries a skill document ([`SKILL.md`](SKILL.md)) inside the binary: the
commands, the JSON shapes, the rules for writing to real people and the errors.
Installing it lets Claude Code, or any agent that reads a skills directory, use
`mm` correctly instead of improvising against the REST API.

```bash
mm skill install              # ~/.claude/skills/mm/SKILL.md
mm skill install --project    # ./.claude/skills/mm/SKILL.md
mm skill install --dir <dir>  # anywhere else
mm skill show                 # print it
mm skill path                 # where install would write
```

Re-run `mm skill install` after upgrading `mm` so the skill matches the binary.
An installed copy that differs from the embedded one (edited by hand) or that is
a symlink is never overwritten without `--force`.

### Other commands

| Command       | Purpose                                  |
|---------------|------------------------------------------|
| `mm login`    | Interactive auth + persisted session     |
| `mm logout`   | Remove the saved session                 |
| `mm whoami`   | Show the active session and its source  |
| `mm version`  | Print version, commit and build date     |
| `mm mcp`      | Run as MCP server on stdio               |
| `mm tui`      | Launch the interactive terminal UI       |

---

## TUI (`mm tui`)

A full-screen terminal client: a channel/DM sidebar on the left, a
Markdown-rendered message pane and a composer on the right. DMs are labelled by
the colleague's alias when one is configured. Same auth as the CLI. Updates are
**real-time over a WebSocket** (it reconnects automatically if the connection
drops); a `● live` indicator shows when the socket is up.

**Favorites & unread first.** The sidebar pins your **favorite** channels/DMs
to the top (marked `★`, the same favorites you set on web/mobile), then
prioritizes anything with messages you haven't read (`●` bullet, `(N)` mention
count, most recent first). Opening a channel marks it read (server-side, so it
also clears on web/mobile). New messages bubble channels up live.

**Scroll, history & copy.** `tab` to the message pane, then `j`/`k` /
`pgup`/`pgdn` to scroll; your position is kept as new messages arrive (it only
snaps to the bottom if you were already there). Scrolling up at the top **loads
older history** (paged), keeping your place. Press `y` to copy any message's
Markdown source to the clipboard — handy for code blocks and formatted text
alike. Clipboard needs `xclip`/`xsel` (X11) or `wl-copy` (Wayland).

**Attachments.** Press `i` on the message pane to list every attachment in the
channel (newest selected). `enter` saves it to your download directory, with the
same rules as `mm download` (the path shows in the status bar). On an image, `v`
renders it **inline** with [`chafa`](https://hpjansson.org/chafa/), which
auto-detects the best protocol your terminal supports (sixel / kitty / iTerm2 /
unicode symbols). The TUI is briefly suspended while the image is shown; press
Enter to return. Viewing requires `chafa` on `PATH`.

**Sending files.** Press `ctrl+o` and type a path to queue an attachment for
the next message. The prompt accepts **several paths on one line**, `~`, shell
**globs** and quoted/escaped spaces:

```text
attach: ~/Downloads/informe.pdf
attach: ./shots/*.png
attach: "/home/me/My Docs/nota.txt" ./log.txt
```

The footer shows what's queued (`[2 files: a.png, b.pdf]`); `ctrl+s` sends
message + attachments, and the body may be empty. Confirming an **empty** prompt
clears the queue, `esc` just closes it, and switching channel drops it. Paths are
checked as you add them (missing files, directories and empty files are rejected
right away), max 10 files per message. Attachments can't be added to an edit
(the same limit as `mm edit`). `ctrl+t` schedules the message **with** its queued
attachments, like `mm schedule add -f`.

| Key             | Action                                                       |
|-----------------|--------------------------------------------------------------|
| `tab`           | Cycle focus: sidebar → messages → composer                   |
| `j` / `k`       | Move within the focused pane (scroll the message pane when focused) |
| `d`             | On the message pane: delete one of **your** messages — pick it, then `y` confirms |
| `y`             | On the message pane: open the copy picker — pick a message, `enter`/`y` copies its **Markdown source** to the clipboard |
| `i`             | On the message pane: open the attachment picker — `enter` downloads, `v` renders an image inline with `chafa` |
| `+`             | On the message pane: react — pick a message, then search an emoji and `enter` to apply |
| `/`             | Filter the sidebar (matches alias and @handle)               |
| `enter`         | Open the selected channel (marks it read; focus → composer)  |
| `a`             | On a selected DM: assign an alias to that colleague          |
| `s`             | Open the scheduled-messages viewer (then `x` cancels one)    |
| `ctrl+s`        | Send the composed message (with any queued attachments)      |
| `ctrl+o`        | Attach file(s) to the next message — prompts for a path      |
| `ctrl+t`        | Schedule the composed message (prompts for a delivery time)  |
| `:` + text      | Emoji picker — fuzzy search, `↑`/`↓` to choose, `enter`/`tab` to insert |
| `↑` / `↓`       | In the composer: walk back/forward through **your** messages to edit them; `↓` past the newest restores your draft |
| `esc`           | Close the picker/viewer / cancel an edit (restores the draft) / back to sidebar |
| `r`             | Refresh                                                      |
| `q` / `ctrl+c`  | Quit (`ctrl+c` always; `q` is text while composing/filtering)|

- Editing your own messages (the `↑` flow) maps to the same capability as
  `mm edit` and the `edit_message` MCP tool.
- Attaching with `ctrl+o` uploads through the same path as `mm send -f` and the
  `send_message` MCP tool's `files` array.
- Assigning an alias with `a` writes the same `aliases.json` used by
  `mm alias` and the `manage_alias` MCP tool — the three surfaces stay in sync.

---

## MCP server

`mm` is also a Model Context Protocol server. Same auth, same data, exposed
to AI clients. Start it:

```bash
mm mcp
```

It speaks MCP over **stdio**, so it's meant to be invoked by an MCP client,
not run by a human directly.

### Wiring it into Claude Desktop

Add this to `~/Library/Application Support/Claude/claude_desktop_config.json`
(macOS) or `%APPDATA%\Claude\claude_desktop_config.json` (Windows):

```json
{
  "mcpServers": {
    "mattermost": {
      "command": "mm",
      "args": ["mcp"]
    }
  }
}
```

If you didn't run `mm login`, pass credentials via `env`:

```json
{
  "mcpServers": {
    "mattermost": {
      "command": "mm",
      "args": ["mcp"],
      "env": {
        "MM_URL": "https://chat.example.com",
        "MM_TOKEN": "...",
        "MM_TEAM": "engineering"
      }
    }
  }
}
```

> Recommended: do `mm login` once on your machine and let the MCP server reuse
> the saved session — no secrets in the JSON file.

### Wiring it into Claude Code

```bash
claude mcp add mattermost -- mm mcp
```

### Inspecting / smoke-testing

```bash
npx @modelcontextprotocol/inspector mm mcp
```

### Parity (CLI ↔ MCP)

| CLI              | MCP tool       | MCP resource                                | MCP prompt                                                |
|------------------|----------------|---------------------------------------------|-----------------------------------------------------------|
| `mm channels`    | `list_channels`| `mm://team/channels`                        | —                                                         |
| `mm users`       | `list_users`   | `mm://team/users`                           | —                                                         |
| `mm read` (`-u`, `--ids`, `--mine`, `--json`) | `read_channel` (`user`, `mine_only`) | `mm://channel/{name}/messages?limit={n}` | feeds `summarize_channel`, `draft_reply`, `daily_digest`  |
| `mm unread` (`--mentions`, `--counts`) | `list_unread` (`mentions_only`, `counts_only`) | `mm://team/unread` | `catch_up`                                 |
| `mm status`      | `get_status`, `set_status` | —                               | —                                                         |
| `mm react`       | `react_message`   | —                                        | —                                                         |
| `mm pending`     | `list_pending`    | —                                        | —                                                         |
| `mm search`      | `search_messages` | —                                        | —                                                         |
| `mm send`        | `send_message` | —                                           | —                                                         |
| `mm edit`        | `edit_message` | —                                           | —                                                         |
| `mm delete` / `rm` | `delete_message` | —                                        | —                                                         |
| `mm download` / `dl` | `download_file` | —                                         | —                                                         |
| `mm schedule add`| `schedule_message` | —                                       | —                                                         |
| `mm schedule list/rm/run` | `manage_scheduled` | —                                  | —                                                         |
| `mm alias`       | `manage_alias` | —                                           | —                                                         |
| `mm whoami`      | `whoami`       | —                                           | —                                                         |
| `mm login/logout`| _host-side only_ — MCP reuses the saved session | — | —                                                |
| `mm skill`       | _host-side only_ — installs the agent skill; MCP clients read the tool descriptions | — | —                     |

**Tools** — explicit RPC actions (write side effects, parameterized reads).
**Resources** — pull-model addressable data; some clients prefer them over tools.

`send_message` accepts an optional `files` array, mirroring `mm send -f`. The
paths are read from the filesystem of the **host running `mm mcp`**, not from
the MCP client's machine.

`download_file` is its mirror: give it a `file_id`, a `post_id` (ID or
permalink) or a `channel`/`user` for the latest message with attachments there,
plus an optional `dir`. Files are written on the **host running `mm mcp`**, with
the same no-overwrite rules as `mm download`, and the tool returns each saved
`path`. `read_channel` lists attachments in `files` (with `file_id`, `name`,
`size`, `mime`).

Every message returned by `read_channel` (and by the message resources) carries
its `post_id`, which is what `edit_message` needs to target a specific post —
the same role `mm read --ids` plays for the CLI. `edit_message` also takes `nth`
to reach an earlier message of your own, and accepts a permalink in `post_id`.

**Prompts** — templates that hydrate themselves with live channel data and
return ready-to-reason context.

Available prompts:

- `summarize_channel(channel, limit?)` — decisions, blockers, action items.
- `draft_reply(channel, intent, limit?)` — draft a reply matching tone.
- `daily_digest(channels, limit?)` — multi-channel digest.
- `catch_up(limit?, mentions_only?)` — what did I miss: everything unread, leading with what needs your action. Like `list_unread`, it marks nothing as read.

---

## Development

This project uses [Task](https://taskfile.dev) (`task` binary):

```bash
task            # list tasks
task tidy       # go mod tidy
task fmt        # gofmt -w .
task vet        # go vet ./...
task build      # ./bin/mm
task install    # go install
task run -- channels
task mcp        # run MCP server (for `mcp inspector`)
task test
task release:check
task release:snapshot
task clean
```

If you don't have Task installed, the underlying commands are trivial:

```bash
go build -o bin/mm .
go run . channels
```

### Project layout

```
mm/
├── Taskfile.yml
├── main.go
├── cmd/                  — Cobra commands (CLI surface)
│   ├── root.go
│   ├── login.go
│   ├── logout.go
│   ├── whoami.go
│   ├── channels.go
│   ├── read.go
│   ├── search.go
│   ├── pending.go
│   ├── react.go
│   ├── status.go
│   ├── unread.go
│   ├── send.go
│   ├── edit.go
│   ├── download.go
│   ├── skill.go      — `mm skill install|show|path` (SKILL.md embedded by main.go)
│   ├── schedule.go
│   ├── alias.go
│   ├── users.go
│   ├── mcp.go
│   ├── tui.go
│   └── version.go
└── internal/
    ├── alias/            — alias→username store (XDG, 0644)
    │   └── alias.go
    ├── client/           — Mattermost API wrapper
    │   ├── mattermost.go
    │   ├── messaging.go  — Target, Send, EditPost (shared by CLI/TUI/MCP)
    │   ├── download.go   — Attachment, DownloadFile (shared by CLI/TUI/MCP)
    │   ├── unread.go     — Unread: the "what did I miss" reader (shared by CLI/MCP)
    │   ├── search.go     — Search, BuildSearchTerms, Permalink (shared by CLI/MCP)
    │   ├── pending.go    — Pending, MentionsUser, ParseAge (shared by CLI/MCP)
    │   ├── react.go      — ReactTo, EmojiName, EmojiGlyph (shared by CLI/MCP)
    │   └── status.go     — GetStatus, SetStatus, StatusChange.Validate (shared by CLI/MCP)
    ├── config/           — Persisted session (XDG, 0600)
    │   └── config.go
    ├── schedule/         — client-side scheduled messages (XDG, 0600)
    │   ├── schedule.go   — store: Add/Remove/Due/Sorted
    │   └── time.go       — ParseTime
    ├── mcp/              — MCP server (parity with CLI)
    │   ├── server.go
    │   ├── tools.go
    │   ├── resources.go
    │   ├── prompts.go
    │   ├── unread.go     — list_unread, mm://team/unread, catch_up
    │   ├── download.go   — download_file
    │   ├── search.go     — search_messages
    │   ├── pending.go    — list_pending
    │   ├── react.go      — react_message
    │   └── status.go     — get_status, set_status
    └── tui/              — interactive terminal UI (Bubble Tea)
        ├── model.go
        ├── update.go
        ├── view.go
        ├── keys.go
        ├── messages.go
        ├── emoji.go
        └── styles.go
```

### Branching model

git-flow:

1. Branch from `develop`: `git checkout -b feat/<name> develop`
2. PR into `develop`.
3. Releases: PR `develop → main`, tag on `main` → GoReleaser publishes.

### Conventions

- Code, comments and identifiers in English.
- Errors wrapped with `fmt.Errorf("context: %w", err)`.
- No global state beyond Cobra flag vars.
- **CLI ↔ MCP parity is mandatory.** New CLI commands MUST add the MCP
  counterpart (and vice versa) in the same PR.

---

## Releases

Tagged releases are built and published automatically by
[GoReleaser](https://goreleaser.com/) via GitHub Actions:

```bash
git tag v0.2.0
git push origin v0.2.0
```

The workflow produces:

- Binaries for Linux, macOS and Windows (amd64 + arm64).
- `tar.gz` / `zip` archives.
- `checksums.txt` with SHA-256 sums.
- A GitHub Release with an auto-generated changelog.

See [`.goreleaser.yaml`](.goreleaser.yaml) for the full configuration.

---

## License

[MIT](LICENSE) © Carlos Prados
