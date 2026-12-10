package mcp

import (
	"context"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/schedule"
)

// get_status and set_status are the counterparts of `mm status` (reading
// without arguments, setting with them); both go through the client.

type getStatusIn struct{}

type setStatusIn struct {
	Status string `json:"status,omitempty" jsonschema:"presence to set: online, away, dnd (silences notifications) or offline. Empty leaves it as is"`
	Until  string `json:"until,omitempty" jsonschema:"end time for dnd and/or the custom status being set: \"15:04\" (today), \"2006-01-02 15:04\", RFC3339 or \"+2h\""`
	Text   string `json:"text,omitempty" jsonschema:"custom status text shown next to the user's name (max 100 characters)"`
	Emoji  string `json:"emoji,omitempty" jsonschema:"custom status emoji: glyph, name or custom emoji of the server (default speech_balloon)"`
	Clear  bool   `json:"clear_custom,omitempty" jsonschema:"remove the custom status"`
}

type customStatusInfo struct {
	Emoji   string `json:"emoji"`
	Text    string `json:"text"`
	Expires string `json:"expires,omitempty"`
}

type statusOut struct {
	Status   string            `json:"status"`
	DNDUntil string            `json:"dnd_until,omitempty"`
	Custom   *customStatusInfo `json:"custom,omitempty"`
}

func (s *Server) registerStatusTools() {
	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "get_status",
			Description: "The user's presence (online, away, dnd, offline), when dnd ends, and their custom status (emoji, text, expiry). Read-only.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, _ getStatusIn) (*mcpsdk.CallToolResult, statusOut, error) {
			st, err := s.mm.GetStatus(ctx)
			if err != nil {
				return nil, statusOut{}, err
			}
			return nil, toStatusOut(st), nil
		},
	)

	mcpsdk.AddTool(s.srv,
		&mcpsdk.Tool{
			Name:        "set_status",
			Description: "Set the user's presence and/or custom status, independently, in one call: status dnd with until silences notifications until then; text/emoji set the custom status (until also ends it); clear_custom removes it. Side effect: everyone sees the new status. Returns the resulting status.",
		},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in setStatusIn) (*mcpsdk.CallToolResult, statusOut, error) {
			change := client.StatusChange{Presence: in.Status, Text: in.Text, Emoji: in.Emoji, ClearCustom: in.Clear}
			if in.Until != "" {
				t, err := schedule.ParseTime(in.Until)
				if err != nil {
					return nil, statusOut{}, err
				}
				change.Until = t
			}
			st, err := s.mm.SetStatus(ctx, change)
			if err != nil {
				return nil, statusOut{}, err
			}
			return nil, toStatusOut(st), nil
		},
	)
}

func toStatusOut(st client.UserStatus) statusOut {
	out := statusOut{Status: st.Presence}
	if !st.DNDUntil.IsZero() {
		out.DNDUntil = st.DNDUntil.Format(time.RFC3339)
	}
	if c := st.Custom; c != nil {
		out.Custom = &customStatusInfo{Emoji: c.Emoji, Text: c.Text}
		if !c.Expires.IsZero() {
			out.Custom.Expires = c.Expires.Local().Format(time.RFC3339)
		}
	}
	return out
}
