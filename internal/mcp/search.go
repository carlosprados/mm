package mcp

import (
	"context"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlosprados/mm/internal/client"
)

// search_messages is the counterpart of `mm search`; both go through
// client.Search. Tool only: a search is a parameterised read whose results
// make no sense as a stable resource URI.

type searchMessagesIn struct {
	Query   string `json:"query,omitempty" jsonschema:"text to search; accepts Mattermost syntax: \"exact phrase\", -excluded, prefix*. Whole words only. Optional when a filter is given"`
	From    string `json:"from,omitempty" jsonschema:"only messages by this user (username or alias)"`
	Channel string `json:"channel,omitempty" jsonschema:"only in this channel (slug); mutually exclusive with user"`
	User    string `json:"user,omitempty" jsonschema:"only in the DM with this user (username or alias); mutually exclusive with channel"`
	After   string `json:"after,omitempty" jsonschema:"only messages after this day, YYYY-MM-DD, the day itself excluded"`
	Before  string `json:"before,omitempty" jsonschema:"only messages before this day, YYYY-MM-DD, the day itself excluded"`
	On      string `json:"on,omitempty" jsonschema:"only messages on this day, YYYY-MM-DD"`
	Limit   int    `json:"limit,omitempty" jsonschema:"max results (default 20)"`
}

// searchHitInfo is messageInfo plus where the message was said.
type searchHitInfo struct {
	PostID string `json:"post_id"`
	Time   string `json:"time"`
	From   string `json:"from"`
	Text   string `json:"text"`
	Own    bool   `json:"own"`
	// Channel is the channel slug (pass it as read_channel.channel) or
	// "@username" for a DM (pass it without the @ as read_channel.user).
	Channel     string     `json:"channel"`
	ChannelType string     `json:"channel_type"`
	Permalink   string     `json:"permalink"`
	FileIDs     []string   `json:"file_ids,omitempty"`
	Files       []fileInfo `json:"files,omitempty"`
}

type searchMessagesOut struct {
	Results []searchHitInfo `json:"results"`
}

func (s *Server) registerSearchTool() {
	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "search_messages",
			Description: "Search messages across the user's channels and DMs with the server's search, newest first. Combine free text with filters (from, channel or user, after/before/on dates). Each result has post_id, the conversation (channel), its permalink and attachments. Read-only.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in searchMessagesIn) (*mcpsdk.CallToolResult, searchMessagesOut, error) {
			hits, err := s.mm.Search(ctx, client.SearchOptions{
				Terms:   in.Query,
				From:    in.From,
				Channel: in.Channel,
				User:    in.User,
				After:   in.After,
				Before:  in.Before,
				On:      in.On,
				Limit:   in.Limit,
			})
			if err != nil {
				return nil, searchMessagesOut{}, err
			}
			out := searchMessagesOut{Results: make([]searchHitInfo, 0, len(hits))}
			for _, h := range hits {
				out.Results = append(out.Results, searchHitInfo{
					PostID:      h.ID,
					Time:        time.UnixMilli(h.CreateAt).Format(time.RFC3339),
					From:        h.Author,
					Text:        h.Text,
					Own:         h.Own,
					Channel:     h.Channel,
					ChannelType: client.ChannelTypeLabel(h.ChannelType),
					Permalink:   h.Permalink,
					FileIDs:     h.FileIDs,
					Files:       toFileInfos(h.Files),
				})
			}
			return nil, out, nil
		},
	)
}
