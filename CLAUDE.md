# mm — Mattermost CLI · Claude Code Handoff

## Context

Go CLI + MCP server to interact with a self-hosted Mattermost Server 11.6.1.
Single-binary, Cobra-based, PAT auth, persistent session via `mm login`.
Built as a dual-mode tool: same functionality is
exposed via the CLI (for humans) and via MCP (for AI clients like Claude
Desktop / Claude Code).

## Dependencies

```
github.com/mattermost/mattermost/server/public/model     ← official MM Go client (v11)
github.com/modelcontextprotocol/go-sdk                   ← MCP server (v1.5.0)
github.com/spf13/cobra
golang.org/x/term                                        ← password prompt for `mm login`
```

**Go toolchain:** 1.25.8+ (required by `mattermost/server/public` v0.3.1).

Run after cloning:
```bash
task tidy   # or: go mod tidy
task build  # or: go build -o bin/mm .
```

## Authentication

Two ways, with this precedence:

1. **Saved session** — `mm login` writes `$XDG_CONFIG_HOME/mm/config.json`
   (mode `0600`). Default for human users. It holds a Personal Access Token, or,
   with `mm login --password` (username/email + password + MFA code), the
   session token the server issues (`client.PasswordLogin`, `auth: "session"`
   in the config). That session expires: `client.New` then says so and points
   to `mm login --password`, and `mm logout` revokes it on the server.
2. **Environment variables** — `MM_URL`, `MM_TOKEN`, `MM_TEAM`. Override the
   saved session, useful for CI / one-off shells.

Generate a PAT in Mattermost → **Profile → Security → Personal Access Tokens → Create**.

## CLI ↔ MCP parity (LOAD-BEARING RULE)

The CLI and the MCP server expose the **same functionality**. Whenever you
add, modify or remove a CLI command, you must apply the equivalent change to
the MCP server (and vice versa). PRs that break parity should be rejected.

Mapping table (keep in sync with the code):

| CLI command            | MCP tool          | MCP resource(s)                              | MCP prompt(s)                                   |
|------------------------|-------------------|----------------------------------------------|-------------------------------------------------|
| `mm channels`          | `list_channels`   | `mm://team/channels`                         | —                                               |
| `mm users`             | `list_users`      | `mm://team/users`                            | —                                               |
| `mm read -c X\|-u U -n N` (`--ids`/`--mine`/`--json`) | `read_channel` (`user`, `mine_only`; returns `post_id` and `files`) | `mm://channel/{name}/messages?limit=N` | feeds `summarize_channel`, `draft_reply`, `daily_digest` |
| `mm unread` (`--mentions`/`--counts`/`--ids`/`--json`) | `list_unread` (`mentions_only`, `counts_only`) | `mm://team/unread` | `catch_up` |
| `mm status [online\|away\|dnd\|offline]` (`--until`, `--text`, `--emoji`, `--clear`, `--json`) | `get_status` / `set_status` (`status`, `until`, `text`, `emoji`, `clear_custom`) | — | — |
| `mm react <emoji>` (`--post` id/permalink \| `-c X\|-u U`, `--remove`) | `react_message` (`emoji`, `post_id`/`channel`/`user`, `remove`) | — | — |
| `mm pending` (`--older 4h`/`--days`/`-n`/`--ids`/`--json`) | `list_pending` (`older`, `days`, `limit`) | — | — |
| `mm search [text] --from U -c X\|-u U --after/--before/--on D` (`--ids`/`--json`) | `search_messages` (`query`, …; returns `channel`, `permalink`) | _none: a parameterised search has no stable URI_ | — |
| `mm send …` (`-f` files) | `send_message` (`files`) | —                                     | —                                               |
| `mm edit …` (`--post` id/permalink, `--nth`) | `edit_message` (`post_id`, `nth`) | —                          | —                                               |
| `mm delete\|rm …` (confirms, `-y` skips) | `delete_message` (requires `confirm: true`) | —                | —                                               |
| `mm download\|dl <post\|permalink\|file>… \| -c X\|-u U` (`-o dir`) | `download_file` (`file_id`/`post_id`/`channel`/`user`, `dir`) | — | —                          |
| `mm schedule add` (`-f` files) | `schedule_message` (`files`) | —                                            | —                                               |
| `mm schedule list/rm/run` (`--max-late`) | `manage_scheduled` (`list`, `cancel`, `run`, `max_late`) | —                                            | —                                               |
| `mm alias add/rm/list` | `manage_alias`    | —                                            | —                                               |
| `mm whoami`            | `whoami`          | —                                            | —                                               |
| `mm login` / `logout`  | _intentionally not exposed_ — auth is host-side, the MCP server reuses the saved session | — | — |
| `mm skill install/show/path` | _intentionally not exposed_ — installs the agent skill on the host; MCP clients get the tool descriptions instead | — | — |

Tools = explicit RPC actions. Resources = pull-model addressable data.
Prompts = templates that hydrate themselves with live data and return ready-to-reason context.

When in doubt about which surface to use:
- **Side effect or write** → tool only.
- **Read with parameters** → tool + resource template (compatibility).
- **Read of a fixed dataset** → resource (and optionally a tool wrapper).
- **Common workflow that combines reads + framing** → prompt.

## Project layout

```
mm/
├── Taskfile.yml
├── main.go
├── cmd/
│   ├── root.go        — Cobra root, Execute()
│   ├── channels.go    — `mm channels`
│   ├── read.go        — `mm read -c <channel>|-u <user> [-n N] [--ids|--mine|--json]`
│   ├── unread.go      — `mm unread [-n N] [--mentions|--counts|--ids|--json]` — what did I miss
│   ├── status.go      — `mm status [presence] [--until T] [--text S --emoji E|--clear]` — show or set status
│   ├── react.go       — `mm react <emoji> [--post <id|permalink>|-c X|-u U] [--remove]`
│   ├── pending.go     — `mm pending [--older D] [--days N] [-n N]` — who is waiting for your reply
│   ├── search.go      — `mm search [text] [--from U] [-c X|-u U] [--after|--before|--on D]` — server search
│   ├── send.go        — `mm send [-c <channel>|-u <username>] -m <message>`
│   ├── edit.go        — `mm edit [-c <channel>|-u <username>] [--post <id|permalink>|--nth N] -m <message>`
│   ├── delete.go      — `mm delete|rm [-c X|-u U] [--post <id|permalink>|--nth N] [-y]`
│   ├── postref.go     — resolvePost: shared --post/--nth targeting for edit & delete
│   ├── download.go    — `mm download|dl [refs…] [-c X|-u U] [-o dir]` — save attachments
│   ├── skill.go       — `mm skill install|show|path` — the embedded SKILL.md (never writes through a symlink)
│   ├── schedule.go    — `mm schedule add|list|rm|run` — client-side scheduled posts; `run` delivers what is due
│   ├── users.go       — `mm users`
│   ├── alias.go       — `mm alias add|rm|list` — short handles → usernames
│   ├── login.go       — `mm login [--password]` interactive auth (token or password session) + persisted session
│   ├── logout.go      — `mm logout`
│   ├── whoami.go      — `mm whoami`
│   ├── mcp.go         — `mm mcp` → MCP server on stdio
│   ├── tui.go         — `mm tui` → interactive terminal UI (Bubble Tea)
│   └── version.go     — `mm version`
└── internal/
    ├── alias/
    │   └── alias.go       — alias→username store (aliases.json, 0644), Resolve()
    ├── client/
    │   ├── mattermost.go  — MM struct, New(), env+config precedence
    │   ├── login.go       — PasswordLogin (session token, MFA), Logout, AuthToken/AuthSession
    │   ├── files.go       — UploadFiles (attachments), MaxFilesPerPost
    │   ├── download.go    — Attachment (from post metadata), Resolve/LastAttachments, DownloadFile (no-overwrite, .part), DefaultDownloadDir (XDG)
    │   ├── postref.go     — ParsePostRef: post ID or permalink → post ID
    │   ├── read.go        — Message, ReadMessages (Since/SkipSystem), OwnPostIDs/NthOwnPostID (shared reader)
    │   ├── unread.go      — Unread (read-only: never marks read), ChannelTypeLabel
    │   ├── search.go      — Search (newest first), BuildSearchTerms (query modifiers), Permalink
    │   ├── status.go      — GetStatus, SetStatus (presence + custom status), StatusChange.Validate (nothing sent if invalid)
    │   ├── react.go       — ReactTo (latest message from others or --post), EmojiName (SystemEmojis + server custom), Unreact
    │   ├── pending.go     — Pending (DMs not answered + @mentions after your last post), MentionsUser, ParseAge
    │   └── messaging.go   — Target, ResolveChannelID, Send(Files), EditPost (shared by CLI/TUI/MCP)
    ├── config/
    │   └── config.go      — XDG-aware credential persistence (0600)
    ├── schedule/
    │   ├── schedule.go    — client-side scheduled-message store (scheduled.json, 0600); Update (file lock), Deliver (ordered, once)
    │   ├── files.go       — attachment copies under $XDG_DATA_HOME/mm/scheduled/<id>/ (copied at Add, removed when sent/cancelled)
    │   ├── lock_unix.go / lock_windows.go — exclusive lock on scheduled.json.lock
    │   └── time.go        — ParseTime (shared by CLI/TUI/MCP)
    ├── mcp/
    │   ├── server.go      — wires up tools/resources/prompts
    │   ├── tools.go       — 10 tools (+ list_unread, download_file, search_messages, list_pending, react_message, get_status, set_status in their own files)
    │   ├── resources.go   — 4 resources (3 fixed + 1 templated)
    │   ├── prompts.go     — 3 prompts (+ catch_up in unread.go)
    │   ├── unread.go      — list_unread tool, mm://team/unread, catch_up prompt
    │   ├── download.go    — download_file tool
    │   ├── search.go      — search_messages tool
    │   ├── pending.go     — list_pending tool
    │   ├── react.go       — react_message tool
    │   └── status.go      — get_status, set_status tools
    └── tui/               — interactive terminal UI (Bubble Tea)
        ├── model.go       — root model, focus, channelItem, edit/alias/emoji state
        ├── update.go      — Update loop + async tea.Cmds (polling), layout
        ├── view.go        — lipgloss layout (sidebar + messages + emoji popup + composer + footer)
        ├── keys.go        — app-level keymap
        ├── messages.go    — tea.Msg types
        ├── emoji.go       — emoji dataset + ":query" search (model.SystemEmojis)
        └── styles.go      — lipgloss styles
```

## Agent skill (`SKILL.md`)

`SKILL.md` at the repo root is the skill agents learn `mm` from; `main.go`
embeds it (`//go:embed` cannot reach outside its package) and `mm skill install`
writes it to `~/.claude/skills/mm/`. **It is part of the parity rule**: any
command, flag, JSON field or behaviour change must be reflected there too.
`TestSkillMentionsEveryCommand` fails when a command or subcommand is missing
from it. Write it for an agent, with placeholders only (the repo is public).

## TUI (`mm tui`)

A third surface alongside the CLI and MCP, built on Bubble Tea + bubbles +
lipgloss, with Markdown rendered by glamour. It reuses `client.MM` and the
shared messaging service; it does **not** introduce its own Mattermost logic.
Auth is host-side (saved session / env), like `mm mcp`, so it has no MCP
counterpart. Updates are **real-time over WebSocket** (`client.ConnectWS` /
`model.WebSocketClient`): `posted`/`post_edited`/`post_deleted` events refetch
the active channel and bubble unread in the sidebar. A forwarder goroutine
drains the ping/response channels; on disconnect the TUI reconnects with a
short backoff. The 20s schedule tick doubles as a safety refresh while the
socket is down.

- **Help popup**: `?` (outside the composer/filter) toggles a modal listing
  every keybinding by section (Global / Channel list / Pickers / Messages /
  Composer). Any key closes it. TUI-only input affordance, like the emoji
  picker — no CLI/MCP counterpart. Keep `internal/tui/help.go` in sync with the
  handlers in `update.go`.

Layout invariants (see `internal/tui/view.go` + `layout()`): `View()` is hard-
clamped to the terminal size and `layout()` reserves the bottom row — a frame
that fills the full height scrolls the terminal and eats the panes' top border.
Panes carry minimum sizes of their own (the sidebar list is ~8 rows whatever the
budget; the composer never shrinks), and content wider than a pane *wraps*, which
grows it just as extra lines do. `clampBody(s, rows, width)` therefore clamps on
both axes and is applied to the sidebar, to every modal body, and finally to the
assembled body against `dims.contentH`. Without it any terminal under ~12 rows —
or any modal with content — broke the invariant. `TestViewFitsTerminal`,
`TestViewFitsTerminalWithModalContent` and `TestClampBody` guard this.
Sidebar item titles run through `sanitizeLabel` (emoji grapheme clusters →
width-1 `·`) and `truncateDisplay`: emoji are painted at a terminal-dependent
width that disagrees with what lipgloss/uniseg measures, which otherwise drifts
the right border. `TestViewFitsTerminal` / `TestSanitizeLabel` guard both.

TUI extras that stay leveled with the other surfaces:
- **Edit** your own messages with `↑` (same as `mm edit` / `edit_message`).
- **Alias** a DM's user with `a` — writes the same `aliases.json` as
  `mm alias` / `manage_alias`.
- **Emoji picker** on a trailing `:query` in the composer (fuzzy search via
  `model.SystemEmojis` — the exact names Mattermost accepts); inserts the glyph.
- **Favorites + unread-first sidebar**: favorited channels/DMs (★) pin to the
  top via `client.FavoriteChannels` (`favorite_channel` preferences), then
  unread (`●` + mention count) via `client.ChannelMembers` (LastViewedAt vs
  channel LastPostAt). Order key in `channelLess`: favorite → unread → recency →
  type → name. Opening a channel calls `client.MarkChannelRead`
  (`ViewChannel`) — a server-side side effect that also clears unread on
  web/mobile. The sidebar reloads on the schedule tick (selection preserved).
- **Scheduled-messages viewer**: `s` from the sidebar lists pending scheduled
  messages from `internal/schedule`; `x` cancels the selected one.
- **Scroll & copy**: the message pane preserves scroll position across polling
  reloads (only `GotoBottom` when already at bottom). `y` opens a copy picker
  that writes a message's Markdown source to the clipboard via
  `github.com/atotto/clipboard` (xclip/xsel/wl-copy backends).
- **Accumulated history**: the message pane keeps a growing `[]postLine`
  (chronological). `loadPostsCmd` replaces it (open/refresh); scrolling up at the
  top calls `loadOlderCmd` (`GetPostsBefore`) and prepends, pushing `YOffset`
  down by the added line count to keep position; live `posted` events call
  `loadNewerCmd` (`GetPostsAfter`) and append. `markdownFor`/`renderPosts`
  re-render the blob from `m.posts`. A sliding window caps `m.posts` at
  `maxLoadedPosts` (400): older-prepend drops the newest beyond the cap
  (`keepOldest`), live-append drops the oldest but only while at the bottom
  (`keepNewest`), so reading history is never yanked.
- **Reactions**: `+` opens a two-phase flow (pick message → search emoji) and
  calls `client.React` (`SaveReaction`), like `mm react` / `react_message`. Existing reactions are rendered under
  each message from `post.Metadata.Reactions` (no extra calls), glyphs resolved
  via `emojiGlyph`.
- **Download / view attachments**: `i` opens a picker of every attachment in the loaded posts
  (`postLine.files`, from `client.AttachmentsOf` = post metadata, no extra
  calls), windowed with `visibleWindow` since it opens on the newest, at the
  bottom. `enter` saves via `client.DownloadFile` to `DefaultDownloadDir` (same
  as `mm download` / `download_file`). `v` on an `image/*` downloads to a temp
  file and renders it with `chafa` via `tea.ExecProcess` — the TUI is suspended
  so chafa's sixel/kitty/iterm output isn't clobbered by the renderer; the temp
  file is removed on return. External binary dependency: `chafa`.
- **Delete**: `d` on the message pane opens a picker built from
  `ownPostIndices()` — **only your own messages are selectable**, so a stray key
  can't aim at someone else's — then `enter` shows a confirmation and only `y`
  deletes (`client.DeletePost`). Any other key backs out. Same capability as
  `mm delete` / `delete_message`. The list is windowed around the cursor
  (`visibleWindow`) so the message you are about to delete is always visible.
- **Attachments**: `ctrl+o` opens a path prompt that queues files onto the next
  message (`internal/tui/attach.go`: quoted/escaped spaces, `~`, globs; every
  path validated at queue time by `client.ValidateAttachment`, the same rule the
  upload applies). `ctrl+s` then sends via `client.SendFilesToChannelID` — a body
  is optional, like `mm send -f`. Confirming an empty prompt clears the queue;
  the queue is also dropped on channel switch. Refused while editing (Mattermost
  edits can't change attachments). `ctrl+t` schedules the message together with
  the queue (copies taken by `schedule.Store.Add`, same as CLI/MCP). Chosen key: `ctrl+o` is *not* bound by the composer
  textarea, unlike `ctrl+u`/`ctrl+k`.
- **Schedule** the composed message with `ctrl+t` (same store as `mm schedule` /
  `schedule_message`). This server has no scheduled-posts license, so delivery
  is **client-side**: `schedule.Deliver` sends due items, run by
  `mm schedule run` (a systemd user timer every minute), by `manage_scheduled`
  `run`, and by the TUI's delivery loop (`scheduleTickCmd` → `deliverDueCmd`)
  while it runs. Same-time items go out in scheduling order, each is removed as
  soon as it is sent, a failure or an expiry (more than `DefaultMaxLate`, 2h,
  overdue: kept as `Expired`, not sent) holds back the rest of that conversation, and
  every store change goes through `schedule.Update` under a file lock.
`internal/tui/emoji.go` holds the emoji dataset + search; it is a TUI-only
input affordance (the resulting text is sent like any other), so it needs no
CLI/MCP counterpart.

## Conventions

- Code and comments in English. Conversation in Spanish.
- Errors wrapped with `fmt.Errorf("context: %w", err)`.
- No global state beyond Cobra flag vars.
- Do not auto-push or add co-author attributions.
- Branching: feature branches off `develop`; PR to `develop`; release-time PR
  to `main` + tag → GoReleaser publishes.
