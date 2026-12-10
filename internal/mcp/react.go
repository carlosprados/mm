package mcp

import (
	"context"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlosprados/mm/internal/client"
)

// react_message is the counterpart of `mm react`; both go through
// client.ReactTo.

type reactMessageIn struct {
	Emoji   string `json:"emoji" jsonschema:"a glyph (👍), a name (thumbsup, +1), :name:, or a custom emoji of the server"`
	PostID  string `json:"post_id,omitempty" jsonschema:"react to this post: an ID or a permalink. Otherwise give channel or user"`
	Channel string `json:"channel,omitempty" jsonschema:"react to the latest message from someone else in this channel"`
	User    string `json:"user,omitempty" jsonschema:"react to this user's latest message in your DM (username or alias)"`
	Remove  bool   `json:"remove,omitempty" jsonschema:"remove your reaction instead of adding it"`
}

type reactMessageOut struct {
	OK     bool   `json:"ok"`
	Emoji  string `json:"emoji"`
	PostID string `json:"post_id"`
	From   string `json:"from"`
	Text   string `json:"text"` // the message reacted to, so the caller can report it
}

func (s *Server) registerReactTool() {
	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "react_message",
			Description: "Add an emoji reaction to a message, or remove yours with remove: true. Target post_id (ID or permalink), or channel/user for the latest message from someone else there. Side effect: everyone in the conversation sees the reaction. Returns the message reacted to.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in reactMessageIn) (*mcpsdk.CallToolResult, reactMessageOut, error) {
			res, err := s.mm.ReactTo(ctx, client.ReactOptions{
				Emoji:   in.Emoji,
				PostRef: in.PostID,
				Target:  client.Target{Channel: in.Channel, User: in.User},
				Remove:  in.Remove,
			})
			if err != nil {
				return nil, reactMessageOut{}, err
			}
			return nil, reactMessageOut{
				OK:     true,
				Emoji:  res.Emoji,
				PostID: res.Message.ID,
				From:   res.Message.Author,
				Text:   res.Message.Text,
			}, nil
		},
	)
}
