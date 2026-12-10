package mcp

import (
	"context"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlosprados/mm/internal/client"
)

// list_pending is the counterpart of `mm pending`; both go through
// client.Pending.

type listPendingIn struct {
	Older string `json:"older,omitempty" jsonschema:"only conversations waiting at least this long: 30m, 4h, 2d"`
	Days  int    `json:"days,omitempty" jsonschema:"look this many days back (default 7)"`
	Limit int    `json:"limit,omitempty" jsonschema:"max unanswered messages returned per conversation (default 5)"`
}

type pendingInfo struct {
	// Channel is the channel slug (pass it as read_channel.channel) or
	// "@username" for a DM (pass it without the @ as read_channel.user).
	Channel      string        `json:"channel"`
	Type         string        `json:"type"`
	Mention      bool          `json:"mention"`
	WaitingSince string        `json:"waiting_since"`
	Count        int           `json:"count"`
	Truncated    bool          `json:"truncated,omitempty"`
	Permalink    string        `json:"permalink"`
	Messages     []messageInfo `json:"messages"`
}

type listPendingOut struct {
	Conversations []pendingInfo `json:"conversations"`
}

func (s *Server) registerPendingTool() {
	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "list_pending",
			Description: "Conversations waiting for the user's reply, the longest waiting first: DMs and group DMs whose latest messages are not the user's, and channels where the user was @mentioned after their last message there (mention: true). Read or unread does not matter. Each has waiting_since (oldest unanswered message), count, the unanswered messages (oldest to newest, with post_id) and the permalink of the latest. Some are only closing remarks (\"ok\", \"thanks\"): judge before calling them pending. DMs with bots are skipped. Read-only.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in listPendingIn) (*mcpsdk.CallToolResult, listPendingOut, error) {
			older, err := client.ParseAge(in.Older)
			if err != nil {
				return nil, listPendingOut{}, err
			}
			pending, err := s.mm.Pending(ctx, client.PendingOptions{Older: older, Days: in.Days, Limit: in.Limit})
			if err != nil {
				return nil, listPendingOut{}, err
			}
			out := listPendingOut{Conversations: make([]pendingInfo, 0, len(pending))}
			for _, p := range pending {
				info := pendingInfo{
					Channel:      p.Channel,
					Type:         client.ChannelTypeLabel(p.Type),
					Mention:      p.Mention,
					WaitingSince: time.UnixMilli(p.WaitingSince).Format(time.RFC3339),
					Count:        p.Count,
					Truncated:    p.Truncated,
					Permalink:    p.Permalink,
					Messages:     make([]messageInfo, 0, len(p.Messages)),
				}
				for _, m := range p.Messages {
					info.Messages = append(info.Messages, toMessageInfo(m))
				}
				out.Conversations = append(out.Conversations, info)
			}
			return nil, out, nil
		},
	)
}
