package mcp

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlosprados/mm/internal/alias"
	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/schedule"
)

// Input/output structs are exported so the MCP SDK can derive a JSON schema
// from the struct tags.

type listChannelsIn struct{}

type channelInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type listChannelsOut struct {
	Channels []channelInfo `json:"channels"`
}

type listUsersIn struct{}

type userInfo struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
}

type listUsersOut struct {
	Users []userInfo `json:"users"`
}

type readChannelIn struct {
	Channel  string `json:"channel,omitempty" jsonschema:"name of the channel (slug, e.g. town-square); mutually exclusive with user"`
	User     string `json:"user,omitempty" jsonschema:"username or alias to read the DM with; mutually exclusive with channel"`
	Limit    int    `json:"limit,omitempty" jsonschema:"max messages to fetch (default 20)"`
	MineOnly bool   `json:"mine_only,omitempty" jsonschema:"keep only messages sent by the authenticated user (the editable ones); filters the fetched window"`
}

// messageInfo carries post_id so a caller can feed it back to edit_message;
// without it only the caller's own last message is reachable.
type messageInfo struct {
	PostID  string     `json:"post_id"`
	Time    string     `json:"time"`
	From    string     `json:"from"`
	Text    string     `json:"text"`
	Own     bool       `json:"own"`
	FileIDs []string   `json:"file_ids,omitempty"`
	Files   []fileInfo `json:"files,omitempty"`
}

// fileInfo describes an attachment; file_id is what download_file accepts.
type fileInfo struct {
	FileID string `json:"file_id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Mime   string `json:"mime,omitempty"`
}

type readChannelOut struct {
	Channel  string        `json:"channel"`
	Messages []messageInfo `json:"messages"`
}

type sendMessageIn struct {
	Channel string   `json:"channel,omitempty" jsonschema:"target channel name (mutually exclusive with user)"`
	User    string   `json:"user,omitempty" jsonschema:"target username for a DM (mutually exclusive with channel)"`
	Message string   `json:"message" jsonschema:"message body (optional when files are attached)"`
	Files   []string `json:"files,omitempty" jsonschema:"paths of local files to attach; they are read from the filesystem of the host running this MCP server, max 10"`
}

type sendMessageOut struct {
	OK        bool   `json:"ok"`
	ChannelID string `json:"channel_id"`
	PostID    string `json:"post_id"`
}

type editMessageIn struct {
	Channel string `json:"channel,omitempty" jsonschema:"target channel (edits your last message there)"`
	User    string `json:"user,omitempty" jsonschema:"target username or alias for a DM (edits your last message there)"`
	PostID  string `json:"post_id,omitempty" jsonschema:"edit this specific post instead of your last message; accepts a post ID or a permalink (https://host/team/pl/<post_id>). Read post IDs with read_channel"`
	Nth     int    `json:"nth,omitempty" jsonschema:"edit your Nth most recent message in the target (1 = the last one, the default). Ignored when post_id is given"`
	Message string `json:"message" jsonschema:"new message body"`
}

type deleteMessageIn struct {
	Channel string `json:"channel,omitempty" jsonschema:"target channel (deletes your last message there)"`
	User    string `json:"user,omitempty" jsonschema:"target username or alias for a DM (deletes your last message there)"`
	PostID  string `json:"post_id,omitempty" jsonschema:"delete this specific post; accepts a post ID or a permalink. Read post IDs with read_channel"`
	Nth     int    `json:"nth,omitempty" jsonschema:"delete your Nth most recent message in the target (1 = the last one, the default). Ignored when post_id is given"`
	Confirm bool   `json:"confirm" jsonschema:"must be true: deleting is irreversible and removes the message for everyone. Read the message first so you delete the right one"`
}

type deleteMessageOut struct {
	OK      bool   `json:"ok"`
	PostID  string `json:"post_id"`
	Deleted string `json:"deleted"` // the text that was removed, so the caller can report it
}

type editMessageOut struct {
	OK     bool   `json:"ok"`
	PostID string `json:"post_id"`
}

type scheduleMessageIn struct {
	Channel string   `json:"channel,omitempty" jsonschema:"target channel (mutually exclusive with user)"`
	User    string   `json:"user,omitempty" jsonschema:"target username or alias for a DM (mutually exclusive with channel)"`
	Message string   `json:"message,omitempty" jsonschema:"message body (optional when files are attached)"`
	Files   []string `json:"files,omitempty" jsonschema:"paths of local files to attach, max 10; copied when scheduling (on the host running this MCP server), so later changes to them don't matter"`
	At      string   `json:"at" jsonschema:"delivery time: RFC3339, \"2006-01-02 15:04\" (local), or a relative \"+2h\""`
}

type scheduleMessageOut struct {
	OK          bool   `json:"ok"`
	ID          string `json:"id"`
	ScheduledAt string `json:"scheduled_at"`
}

type manageScheduledIn struct {
	Action  string `json:"action" jsonschema:"one of: list, cancel, run (send what is due now)"`
	MaxLate string `json:"max_late,omitempty" jsonschema:"for run: do not send messages more overdue than this Go duration (default 2h); \"0\" = no limit, which also sends expired ones"`
	ID      string `json:"id,omitempty" jsonschema:"scheduled post id (required for cancel)"`
}

type scheduledEntry struct {
	ID          string   `json:"id"`
	ScheduledAt string   `json:"scheduled_at"`
	ChannelID   string   `json:"channel_id"`
	Message     string   `json:"message"`
	Files       []string `json:"files,omitempty"`   // attachment names
	Expired     bool     `json:"expired,omitempty"` // too overdue when delivery ran: held, not sent
}

type deliveryEntry struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Message string   `json:"message"`
	Files   []string `json:"files,omitempty"`
	Sent    bool     `json:"sent"`
	Expired bool     `json:"expired,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type manageScheduledOut struct {
	OK        bool             `json:"ok"`
	Delivered []deliveryEntry  `json:"delivered,omitempty"` // only for action run
	Scheduled []scheduledEntry `json:"scheduled"`
}

type manageAliasIn struct {
	Action   string `json:"action" jsonschema:"one of: list, add, remove"`
	Alias    string `json:"alias,omitempty" jsonschema:"the short handle (required for add/remove)"`
	Username string `json:"username,omitempty" jsonschema:"canonical username the alias maps to (required for add)"`
}

type aliasEntry struct {
	Alias    string `json:"alias"`
	Username string `json:"username"`
}

type manageAliasOut struct {
	OK      bool         `json:"ok"`
	Aliases []aliasEntry `json:"aliases"`
}

type whoamiIn struct{}

type whoamiOut struct {
	Username string `json:"username"`
	URL      string `json:"url"`
	Team     string `json:"team,omitempty"`
	Source   string `json:"source"`
	Auth     string `json:"auth"` // "token" or "session" (from a password login; it expires)
}

func (s *Server) registerTools() {
	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "list_channels",
			Description: "List the channels the authenticated user has joined in the configured team.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, _ listChannelsIn) (*mcpsdk.CallToolResult, listChannelsOut, error) {
			channels, _, err := s.mm.Client.GetChannelsForTeamForUser(ctx, s.mm.TeamID, s.mm.UserID, false, "")
			if err != nil {
				return nil, listChannelsOut{}, fmt.Errorf("could not fetch channels: %w", err)
			}
			out := listChannelsOut{Channels: make([]channelInfo, 0, len(channels))}
			for _, ch := range channels {
				out.Channels = append(out.Channels, channelInfo{Name: ch.Name, Type: client.ChannelTypeLabel(ch.Type)})
			}
			return nil, out, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "list_users",
			Description: "List members of the configured team with their @username handle.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, _ listUsersIn) (*mcpsdk.CallToolResult, listUsersOut, error) {
			users, _, err := s.mm.Client.GetUsersInTeam(ctx, s.mm.TeamID, 0, 200, "")
			if err != nil {
				return nil, listUsersOut{}, fmt.Errorf("could not fetch users: %w", err)
			}
			out := listUsersOut{Users: make([]userInfo, 0, len(users))}
			for _, u := range users {
				if u.DeleteAt != 0 {
					continue // skip deactivated users
				}
				out.Users = append(out.Users, userInfo{
					Username: u.Username,
					Name:     strings.TrimSpace(u.FirstName + " " + u.LastName),
				})
			}
			return nil, out, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "read_channel",
			Description: "Read the most recent messages from a channel or a DM, oldest to newest, with usernames resolved. Each message includes its post_id, which edit_message accepts, and its attachments (files, with the file_id download_file accepts). Provide either channel or user, never both.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in readChannelIn) (*mcpsdk.CallToolResult, readChannelOut, error) {
			target := client.Target{Channel: in.Channel, User: in.User}
			msgs, err := s.fetchMessagesFor(ctx, target, in.Limit, in.MineOnly)
			if err != nil {
				return nil, readChannelOut{}, err
			}
			label := in.Channel
			if label == "" {
				label = "@" + in.User
			}
			return nil, readChannelOut{Channel: label, Messages: msgs}, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "send_message",
			Description: "Send a message to a channel or as a direct message to a user, optionally attaching local files. The user field accepts either a canonical username or a configured alias. Side effect: creates a post (and uploads any attachments). Provide either channel or user, never both.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in sendMessageIn) (*mcpsdk.CallToolResult, sendMessageOut, error) {
			channelID, postID, err := s.mm.SendFiles(ctx, client.Target{Channel: in.Channel, User: in.User}, in.Message, in.Files)
			if err != nil {
				return nil, sendMessageOut{}, err
			}
			return nil, sendMessageOut{OK: true, ChannelID: channelID, PostID: postID}, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "edit_message",
			Description: "Edit one of your own messages. Provide channel or user to edit your last message there (nth reaches earlier ones), or post_id (ID or permalink) to target a specific post — read_channel returns those IDs. Side effect: updates the post. You can only edit your own messages, and an edit cannot change attachments.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in editMessageIn) (*mcpsdk.CallToolResult, editMessageOut, error) {
			if in.Message == "" {
				return nil, editMessageOut{}, fmt.Errorf("message is required")
			}
			postID, err := s.resolvePost(ctx, in.PostID, client.Target{Channel: in.Channel, User: in.User}, in.Nth)
			if err != nil {
				return nil, editMessageOut{}, err
			}
			if err := s.mm.EditPost(ctx, postID, in.Message); err != nil {
				return nil, editMessageOut{}, err
			}
			return nil, editMessageOut{OK: true, PostID: postID}, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "delete_message",
			Description: "Delete one of your own messages, including any attachments it carries. Provide channel or user to delete your last message there (nth reaches earlier ones), or post_id (ID or permalink). Side effect: IRREVERSIBLE — the message disappears for everyone. confirm must be true, and you should read the message first to be sure it is the right one.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in deleteMessageIn) (*mcpsdk.CallToolResult, deleteMessageOut, error) {
			if !in.Confirm {
				return nil, deleteMessageOut{}, fmt.Errorf("refusing to delete without confirm=true (deleting is irreversible)")
			}
			postID, err := s.resolvePost(ctx, in.PostID, client.Target{Channel: in.Channel, User: in.User}, in.Nth)
			if err != nil {
				return nil, deleteMessageOut{}, err
			}
			// Read it before deleting so the result can say what went.
			msg, err := s.mm.GetMessage(ctx, postID)
			if err != nil {
				return nil, deleteMessageOut{}, err
			}
			if err := s.mm.DeletePost(ctx, postID); err != nil {
				return nil, deleteMessageOut{}, err
			}
			return nil, deleteMessageOut{OK: true, PostID: postID, Deleted: msg.Text}, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "schedule_message",
			Description: "Schedule a message for later delivery, optionally with local files attached (copied now). Provide either channel or user, plus a delivery time. Stored locally and delivered by mm itself (this server has no scheduled-posts license): by `mm schedule run`, normally from a systemd timer every minute, or by a running `mm tui`.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in scheduleMessageIn) (*mcpsdk.CallToolResult, scheduleMessageOut, error) {
			at, err := schedule.ParseTime(in.At)
			if err != nil {
				return nil, scheduleMessageOut{}, err
			}
			channelID, err := s.mm.ResolveChannelID(ctx, client.Target{Channel: in.Channel, User: in.User})
			if err != nil {
				return nil, scheduleMessageOut{}, err
			}
			label := in.Channel
			if in.User != "" {
				label = "@" + in.User
			}
			var it schedule.Item
			err = schedule.Update(func(st *schedule.Store) error {
				it, err = st.Add(channelID, label, in.Message, in.Files, at)
				return err
			})
			if err != nil {
				return nil, scheduleMessageOut{}, err
			}
			return nil, scheduleMessageOut{OK: true, ID: it.ID, ScheduledAt: at.Format(time.RFC3339)}, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "manage_scheduled",
			Description: "List or cancel your pending scheduled messages, or run delivery now. Side effects: cancel removes a stored scheduled message; run sends every due message in order (what `mm schedule run` does) and reports each in delivered. Messages more than max_late (default 2h) overdue are not sent but kept as expired, holding back the rest of their conversation.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in manageScheduledIn) (*mcpsdk.CallToolResult, manageScheduledOut, error) {
			out := manageScheduledOut{OK: true}
			switch in.Action {
			case "cancel":
				if in.ID == "" {
					return nil, manageScheduledOut{}, fmt.Errorf("id is required to cancel")
				}
				if err := schedule.Cancel(in.ID); err != nil {
					return nil, manageScheduledOut{}, err
				}
			case "run":
				maxLate := schedule.DefaultMaxLate
				if in.MaxLate != "" {
					d, err := time.ParseDuration(in.MaxLate)
					if err != nil || d < 0 {
						return nil, manageScheduledOut{}, fmt.Errorf("max_late %q: use a duration like 30m or 4h, or 0 for no limit", in.MaxLate)
					}
					maxLate = d
				}
				res, err := schedule.Deliver(time.Now(), maxLate, func(it schedule.Item) error {
					_, err := s.mm.SendFilesToChannelID(ctx, it.ChannelID, it.Message, it.Files)
					return err
				})
				if err != nil {
					return nil, manageScheduledOut{}, err
				}
				out.Delivered = []deliveryEntry{}
				for _, o := range res {
					e := deliveryEntry{ID: o.Item.ID, Label: o.Item.Label, Message: o.Item.Message, Files: baseNames(o.Item.Files), Sent: o.Err == nil && !o.Expired, Expired: o.Expired}
					if o.Err != nil {
						e.Error = o.Err.Error()
						out.OK = false
					}
					if o.Expired {
						e.Error = fmt.Sprintf("expired: more than %s overdue, not sent; cancel it or run with max_late \"0\" to send it", maxLate)
					}
					out.Delivered = append(out.Delivered, e)
				}
			case "list", "":
				// fall through to return current state
			default:
				return nil, manageScheduledOut{}, fmt.Errorf("unknown action %q (use list, cancel or run)", in.Action)
			}
			store, err := schedule.Load()
			if err != nil {
				return nil, manageScheduledOut{}, err
			}

			items := store.Sorted()
			out.Scheduled = make([]scheduledEntry, 0, len(items))
			for _, it := range items {
				out.Scheduled = append(out.Scheduled, scheduledEntry{
					ID:          it.ID,
					ScheduledAt: it.At.Format(time.RFC3339),
					ChannelID:   it.ChannelID,
					Message:     it.Message,
					Files:       baseNames(it.Files),
					Expired:     it.Expired,
				})
			}
			return nil, out, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "manage_alias",
			Description: "List, add or remove username aliases. Side effect (add/remove): persists the aliases file. Aliases let send_message target a user by a short handle.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in manageAliasIn) (*mcpsdk.CallToolResult, manageAliasOut, error) {
			store, err := alias.Load()
			if err != nil {
				return nil, manageAliasOut{}, err
			}
			switch in.Action {
			case "add":
				if err := store.Add(in.Alias, in.Username); err != nil {
					return nil, manageAliasOut{}, err
				}
				if err := store.Save(); err != nil {
					return nil, manageAliasOut{}, err
				}
			case "remove":
				if err := store.Remove(in.Alias); err != nil {
					return nil, manageAliasOut{}, err
				}
				if err := store.Save(); err != nil {
					return nil, manageAliasOut{}, err
				}
			case "list", "":
				// no-op, fall through to return current state
			default:
				return nil, manageAliasOut{}, fmt.Errorf("unknown action %q (use list, add or remove)", in.Action)
			}

			out := manageAliasOut{OK: true, Aliases: make([]aliasEntry, 0, len(store.Aliases))}
			names := make([]string, 0, len(store.Aliases))
			for a := range store.Aliases {
				names = append(names, a)
			}
			sort.Strings(names)
			for _, a := range names {
				out.Aliases = append(out.Aliases, aliasEntry{Alias: a, Username: store.Aliases[a]})
			}
			return nil, out, nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "whoami",
			Description: "Return the active session: username, server URL, team and credential source.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, _ whoamiIn) (*mcpsdk.CallToolResult, whoamiOut, error) {
			return nil, whoamiOut{
				Username: s.mm.Username,
				URL:      s.mm.URL,
				Team:     s.mm.TeamName,
				Source:   s.mm.Source,
				Auth:     s.mm.Auth,
			}, nil
		},
	)

	s.registerUnreadTool()
	s.registerDownloadTool()
	s.registerSearchTool()
	s.registerPendingTool()
	s.registerReactTool()
	s.registerStatusTools()
}

// resolvePost turns a tool's post targeting arguments into a post ID: an
// explicit post_id (ID or permalink) wins, otherwise it is the caller's Nth most
// recent message in the target. Shared by edit_message and delete_message.
func (s *Server) resolvePost(ctx context.Context, postRef string, t client.Target, nth int) (string, error) {
	if postRef != "" {
		return client.ParsePostRef(postRef)
	}
	channelID, err := s.mm.ResolveChannelID(ctx, t)
	if err != nil {
		return "", err
	}
	if nth <= 0 {
		nth = 1
	}
	return s.mm.NthOwnPostID(ctx, channelID, nth)
}

// fetchMessages is shared by tools, resources and prompts. It reads a channel
// by name; see fetchMessagesFor when a DM target is needed.
func (s *Server) fetchMessages(ctx context.Context, channelName string, limit int) ([]messageInfo, error) {
	return s.fetchMessagesFor(ctx, client.Target{Channel: channelName}, limit, false)
}

// fetchMessagesFor reads any target (channel or DM) through the shared client
// reader, so the MCP surface sees exactly the fields `mm read` does.
func (s *Server) fetchMessagesFor(ctx context.Context, t client.Target, limit int, mineOnly bool) ([]messageInfo, error) {
	msgs, err := s.mm.ReadMessages(ctx, t, client.ReadOptions{Limit: limit, OnlyMine: mineOnly})
	if err != nil {
		return nil, err
	}
	out := make([]messageInfo, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageInfo(m))
	}
	return out, nil
}

func toMessageInfo(m client.Message) messageInfo {
	return messageInfo{
		PostID:  m.ID,
		Time:    time.UnixMilli(m.CreateAt).Format(time.RFC3339),
		From:    m.Author,
		Text:    m.Text,
		Own:     m.Own,
		FileIDs: m.FileIDs,
		Files:   toFileInfos(m.Files),
	}
}

func toFileInfos(files []client.Attachment) []fileInfo {
	if len(files) == 0 {
		return nil
	}
	out := make([]fileInfo, 0, len(files))
	for _, f := range files {
		out = append(out, fileInfo{FileID: f.ID, Name: f.Name, Size: f.Size, Mime: f.MimeType})
	}
	return out
}

// baseNames returns the file names of attachment paths, for listings.
func baseNames(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = filepath.Base(p)
	}
	return out
}
