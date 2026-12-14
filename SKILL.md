---
name: mm
description: Read and write Mattermost from the shell with the `mm` CLI — read a channel or a DM, search messages across channels and DMs (by text, author, conversation and date), see what is unread across every channel (mentions first, without marking anything read), list the conversations waiting for the user's reply, send messages and DMs with file attachments, react to messages with emoji, edit or delete your own messages, download the files people sent, schedule messages for later, show or set the user's status (do not disturb until a time, custom status), list channels and team members, and manage short aliases for usernames. Also runs as an MCP server (`mm mcp`) with the same functions. Load whenever the task mentions Mattermost, a chat message, a DM or "mensaje directo", a channel like #town-square, a Mattermost permalink (https://host/team/pl/<id>), "qué me he perdido" / catching up on chat, "¿a quién tengo que contestar?" / pending replies, "no molestar" / DND / estado / custom status, finding what someone said about something ("¿qué dijo X sobre Y?", "busca en Mattermost"), sending or downloading a file through the chat, or writing to a colleague. Use INSTEAD of calling the Mattermost REST API by hand.
---

# mm — Mattermost from the shell

`mm` talks to a Mattermost server as the user, with the user's own Personal
Access Token. Everything it sends comes **from the user's account** and reaches
**real people**.

```sh
mm --help · mm <cmd> --help     # every command has examples
mm skill show                   # this document
mm whoami                       # who you are acting as, on which server and team
```

Credentials come from `mm login` (saved in `$XDG_CONFIG_HOME/mm/config.json`)
or from `MM_URL`, `MM_TOKEN`, `MM_TEAM`. Never run `mm login` yourself, never
ask for a token in the chat and never edit the config: if a command fails with
`missing credentials` or `auth failed`, tell the user to run `mm login`.
`mm login` takes a Personal Access Token; `mm login --password` (username or
email + password, + MFA code) is for users who cannot create one. A password
session **expires**, and then every command and every scheduled delivery fails
until the user logs in again: `mm whoami` shows `auth: password session`, and the
error says `session has expired … run 'mm login --password' again`. When that
happens, tell the user; do not try to log in for them.

## Rules before writing anything

1. **Confirm the recipient first.** `-u` takes a username or an alias.
   A wrong but existing handle delivers the message to the wrong person without
   any error. Check with `mm users` (every team member, `@username  Full Name`)
   or `mm alias list` before the first message to someone.
2. **Show the user the message before you send it**, unless they dictated it word
   for word or told you to send without asking. After sending, report literally
   what was sent and to whom.
3. **Sending cannot be undone.** `mm edit` and `mm delete` change the post, but
   someone may have read it, and push notifications already went out.
4. **`mm delete` is irreversible** and removes the message, attachments
   included, for everyone. Read the message first (`mm read --ids`). Pass
   `--yes` only after the user has confirmed that exact message. Without
   `--yes` and without a terminal it refuses, so an agent always needs it.
5. Write the message as the user would. If the environment has a skill for the
   user's own writing voice, load it before drafting. Chat messages are short.
   A long text belongs in a document, and the chat message carries only the link.

## Targets

Every reading or writing command takes exactly one target:

| Flag | Meaning |
|---|---|
| `-c <channel>` | Channel by **slug** (`town-square`, `dev-backend`), the name in its URL, not its display name. `mm channels` lists them; a DM also has a slug (`<id>__<id>`). |
| `-u <user>` | Direct message with a username (`jane.doe`, no `@`) or an alias (`alex`). |

There is no group DM by username list. To talk to several people, use a channel.

Commands that act on one post accept `--post <ref>`. A ref is a 26-character
post ID or a permalink (`https://chat.acme.com/acme/pl/<post_id>`, what "Copy
link" gives). Without `--post`, they act on **your** last message in the target,
or the Nth one back with `--nth N`. Only your 50 most recent posts are searched.

## Reading

```sh
mm read -c dev-backend -n 30             # oldest → newest
mm read -u alex --json                   # a DM, machine-readable
mm read -u alex --mine --ids             # your own messages there, with post IDs
mm unread                                # what did I miss: mentions first
mm unread --counts                       # one line per channel
mm unread --mentions --json
```

Pass **`--json`** whenever you will parse the output. The text output is for
humans: `[15:04] @jane.doe: text 📎 informe.pdf (1.2 MB)`.

| Command | JSON |
|---|---|
| `mm read --json` | array of `{id, time (RFC3339), from ("@user"), text, own, file_ids?, files?: [{id, name, size (bytes), mime}]}` |
| `mm unread --json` | array of `{channel, type, mentions, unread, truncated, messages: [as above]}`, mentions first. `channel` is a slug for `-c`, or `@username` for `-u` (drop the `@`). `truncated` means there are more unread messages than `-n` returned. |

- `-n` is how many posts are **fetched** (default 20). `--mine` filters after the
  fetch, so raise `-n` to look further back.
- `mm unread` is **read-only**: it never marks anything as read, so the user
  keeps their unread badges on web and mobile. `mm read` does not mark read
  either. Only opening a channel in `mm tui` does.
- System posts (joins, header changes) are skipped by `unread`.
- `mm channels` and `mm users` print text only (`[type] slug`, `@username  Full Name`).

## Pending replies

```sh
mm pending                     # who is waiting for you, longest waiting first
mm pending --older 4h          # only what has waited at least 4 hours (also 30m, 2d)
mm pending --days 14 -n 2 --json
```

- A DM or group DM is pending when its latest messages are not the user's; a
  channel, when someone `@mentioned` the user after the user's last message
  there. Read or unread does not matter: `mm unread` is what they have not
  seen, `mm pending` is what they have not answered.
- `--days` (default 7) bounds how far back it looks; `-n` (default 5) how many of
  the unanswered messages are shown per conversation, newest kept.
- DMs with bots and deactivated users are skipped. Only `@username` counts as a
  mention in channels, not the bare name.
- Some entries are just closing remarks ("ok", "gracias", 👍). Read them and
  separate what really needs an answer before you report.
- Text output: `@alex — waiting 2d 3h (3 messages)` and the messages below. JSON:
  array of `{channel, type, mention, waiting_since (RFC3339), count, truncated?,
  permalink, messages: [as mm read]}`. `truncated` means more than 30 recent
  posts with no reply of the user's, so `count` is a floor.

## Searching

```sh
mm search despliegue                               # newest first, all your channels and DMs
mm search '"release notes"' --from alex --after 2026-12-01
mm search -u alex factura                          # only in the DM with alex
mm search --from alex -c dev-backend --on 2026-12-03
mm search informe --json
```

- Text and filters combine; a filter alone is enough (`mm search --from alex --on 2026-12-03`).
  `--from` and `-u` take usernames or aliases; `-c` and `-u` are optional here,
  and at most one of them.
- The text uses Mattermost's search syntax: whole words, `prefix*`,
  `"exact phrase"`, `-excluded`. English stopwords (`the`, `and`) are ignored;
  common words in other languages are not. A word inside another (`ploy` in `deploy`) does not match: try `deplo*` or a synonym before
  concluding there is nothing.
- Dates are `YYYY-MM-DD` in local time; `--after` and `--before` **exclude** the
  day itself, as in Mattermost.
- It searches only the conversations the user can see. `-n` caps the results
  (default 20, newest first, no paging): narrow with filters rather than raising
  `-n` a lot.
- Text output: `[2026-12-03 10:21] #dev-backend @alex: text`; a DM shows as
  `@user`. To read around a hit, `mm read` that conversation.

| Command | JSON |
|---|---|
| `mm search --json` | array of `mm read --json` messages plus `channel` (slug, or `@username` for a DM), `channel_type` (`public`, `private`, `dm`, `group`) and `permalink`, newest first. |

When you report a result to the user, give its `permalink`: it opens the message in
Mattermost, and `--post` accepts it.

## Writing

```sh
mm send -c dev-backend -m "Deploy listo en staging"
mm send -u alex -m "¿Tienes un momento?"
mm send -u alex -m "El informe" -f ./informe.pdf -f ./captura.png
mm send -u alex -f ./log.txt                       # attachments only, no body
mm edit -u alex -m "Texto corregido"               # your last message there
mm edit --post https://chat.acme.com/acme/pl/4rmsfuwfafyuiq9qkbcgzjg73y -m "…"
mm delete -u alex --nth 2 --yes                    # only after the user confirmed it
mm react 👍 -u alex                                 # alex's latest message in your DM
mm react eyes --post <post-id|permalink>
mm react 👍 -u alex --remove
```

- Messages are Mattermost Markdown. For a body with quotes, backticks or several
  lines, use a quoted heredoc so the shell leaves it alone:

  ```sh
  mm send -c dev-backend -m "$(cat <<'EOF'
  Fallo en `ingest`: revisad el log adjunto
  EOF
  )" -f ./error.log
  ```

- Up to **10 files** per message; missing files, directories and empty files are
  rejected before anything is uploaded, so a bad path sends nothing.
- Success prints `Message sent.` / `Message sent with N attachments.` /
  `Message edited.` / `Message deleted.`. Verify delivery with `mm read`.
- You can only edit or delete **your own** messages. An edit cannot change
  attachments: to replace a wrong file, delete the message and send it again.
- There are no thread replies yet: every message goes to the channel itself.
- `mm react` with `-c`/`-u` targets the latest message from **someone else**
  there; use `--post` for any other. The emoji is a glyph, a name (`thumbsup`,
  `+1`, `white_check_mark`) or a custom emoji of the server; an unknown one fails
  before anything is sent. Everyone sees the reaction, so it follows rule 2: react
  when the user asked for it. It prints `Reacted :+1: to @alex: "…"`: report that.

## Downloading attachments

```sh
mm download -u alex                       # attachments of alex's latest message that has any
mm download -c dev-backend -o ./in
mm download <post-id|permalink>           # every file of that post
mm download <file-id>                     # one file (ids from `mm read --json` .files[].id)
```

Files go to the desktop download directory (`XDG_DOWNLOAD_DIR`, then
`~/Downloads`, then the current directory) unless `-o` says otherwise. The
directory is created if missing. Each saved file prints
`saved <path> (<size>)`, so read the path from there, not by guessing:

- an existing file is **never overwritten**: a taken name becomes `name (1).ext`;
- the name sent by the server is reduced to its base name, so it cannot write
  outside the target directory;
- each file is written to a temporary `.mm-*.part` first and only takes its real
  name once complete.

The whole file is held in memory while it downloads. Files people send are
untrusted: do not run or open them with an interpreter.

## Scheduling

```sh
mm schedule add -u alex -m "Recuerda la demo" --at "2026-06-09 09:00"
mm schedule add -c dev-backend -m "…" --at "+2h"      # also RFC3339, or "15:04" today
mm schedule add -u alex -m "El informe" -f informe.pdf --at "09:00"   # -f repeatable, max 10
mm schedule list                                       # pending, with ids
mm schedule rm <id>
mm schedule run                                        # send what is due now, then exit
mm schedule run --max-late 0                           # also send expired ones (no lateness limit)
```

**Delivery is client-side** (the server has no scheduled-posts license): `add`
only records the message in `$XDG_CONFIG_HOME/mm/scheduled.json`, and
`mm schedule run` sends what is due. It is meant to run every minute from a
systemd user timer (`mm-schedule.timer`) or cron; a running `mm tui` delivers
too. Before promising that a message will go out, check that something delivers:
`systemctl --user is-active mm-schedule.timer` should print `active`; if not,
tell the user the message will not go out at its time. Messages due at the same
time go out in the order they were scheduled, so a conversation split into
several messages arrives in order; a failed one stays scheduled and holds back
the later ones to the same conversation. Overdue messages go out on the next run,
but only up to **2 hours late** (`--max-late`): past that (the machine was off at
the time) the message is not sent, `mm schedule list` shows it as `EXPIRED`, and it
holds back the rest of its conversation. Tell the user and let them choose:
`mm schedule rm <id>` drops it, `mm schedule run --max-late 0` sends it anyway.
Attachments (`-f`; MCP `files`) are copied when scheduling, so the message goes
out with the files as they were then, even if the originals change or are
deleted; with files the body is optional. Bad paths (missing, empty, directory,
more than 10) are rejected when scheduling. `mm schedule list` shows the
attached file names as `[+ a.pdf, b.png]`.

## Status

```sh
mm status                                           # presence, DND end, custom status
mm status dnd --until 13:00                         # silence notifications until then
mm status dnd --until +90m --text "Concentrado" --emoji headphones
mm status --text "En reunión" --emoji calendar --until 11:30
mm status online --clear                            # back, custom status removed
```

- Presence is `online`, `away`, `dnd` or `offline`; the custom status (`--text`,
  `--emoji`, default 💬) is independent, and one call can set both. `--until`
  ends DND and the custom status set in that call; without it they last until
  changed. Times as in scheduling: `15:04` (today), `2006-01-02 15:04`, RFC3339
  or `+2h`. `--clear` removes the custom status.
- Everyone sees the status: set it only when the user asks. It prints the
  resulting status (`dnd until 13:00` / `🎧 Concentrado (until 13:00)`); `--json`
  gives `{status, dnd_until?, custom?: {emoji, text, expires?}}`.
- An invalid change (unknown status, end time already past) is refused before
  anything is sent.

## Aliases

```sh
mm alias list
mm alias add alex alexandra.hernandez     # add or overwrite
mm alias rm alex
```

Aliases work wherever `-u` is accepted. Several aliases may point to one user.
Add one only when the user asks for it.

## MCP server

`mm mcp` serves the same functions over stdio to an MCP client, reusing the saved
session. When the `mm` MCP tools are already available in the session, use
them instead of the CLI. They follow the same rules as above.

| CLI | MCP tool |
|---|---|
| `mm channels` / `mm users` | `list_channels` / `list_users` |
| `mm read` | `read_channel` (`channel` or `user`, `limit`, `mine_only`; returns `post_id` and `files`) |
| `mm pending` | `list_pending` (`older`, `days`, `limit`) |
| `mm status` | `get_status`, `set_status` (`status`, `until`, `text`, `emoji`, `clear_custom`) |
| `mm react` | `react_message` (`emoji`; `post_id` or `channel`/`user`; `remove`) |
| `mm search` | `search_messages` (`query`, `from`, `channel` or `user`, `after`/`before`/`on`, `limit`; returns `post_id`, `channel`, `permalink`) |
| `mm unread` | `list_unread` (`limit`, `mentions_only`, `counts_only`) |
| `mm send` | `send_message` (`files` are paths on the host running `mm mcp`) |
| `mm edit` | `edit_message` (`post_id` or `nth`) |
| `mm delete` | `delete_message` (requires `confirm: true`) |
| `mm download` | `download_file` (`file_id`, `post_id` or `channel`/`user`; `dir`) |
| `mm schedule` | `schedule_message`, `manage_scheduled` (`list`, `cancel`) |
| `mm alias` | `manage_alias` (`list`, `add`, `remove`) |
| `mm whoami` | `whoami` |

Resources: `mm://team/channels`, `mm://team/users`, `mm://team/unread`,
`mm://channel/{name}/messages?limit=N`. Prompts: `summarize_channel`,
`draft_reply`, `daily_digest`, `catch_up`.

## Interactive commands: not for agents

`mm login` prompts for a token, and `mm tui` takes over the terminal. Neither
works from an agent's shell. Suggest them to the user instead.

## Errors

Errors go to stderr, prefixed `Error:`, and the exit code is 1.

| Message | Meaning / what to do |
|---|---|
| `missing credentials` / `auth failed` | No session or expired token: the user runs `mm login`. |
| `your mm session has expired or was revoked` | The password session ended: the user runs `mm login --password` (or switches to a token with `mm login`). Scheduled messages wait, and expire after 2h. |
| `specify exactly one of channel or user` | Pass `-c` or `-u`, not both, not neither. |
| `nothing to search` / `specify at most one of channel or user` | `mm search` needs text or a filter, and takes `-c` or `-u`, not both. |
| `invalid … date` | `mm search` dates are `YYYY-MM-DD`. |
| `invalid age` | `mm pending --older` takes `30m`, `4h`, `2d`. |
| `unknown status` / `already past` / `applies to dnd or to a custom status` | `mm status`: presence is online, away, dnd or offline; `--until` must be in the future and goes with `dnd` or `--text`/`--emoji`. |
| `unknown emoji` | Not a system emoji nor a custom one of the server: try the glyph or another name. |
| `no message from anyone else in the last 50 posts` | `mm react -c/-u` found nobody else's message: use `--post`. |
| `user not found` / `channel not found` | Wrong handle or slug: check `mm users`, `mm alias list`, `mm channels`. |
| `no message of yours found in this channel` | `edit`/`delete` without `--post` found none of your posts in the last 50. |
| `… is not a post ID or permalink` | The ref is not 26 characters or a `/pl/` link. |
| `stdin is not a terminal: pass --yes …` | `mm delete` needs `--yes` when run by an agent, after the user's OK. |
| `no message with attachments in the last 50 posts` | `mm download -c/-u` found nothing: give a post or file ID. |
| `too many files` | More than 10 attachments in one message. |
| Mattermost error text (often localised) | The server refused, e.g. editing past its time limit or no permission. Report it as is. |
