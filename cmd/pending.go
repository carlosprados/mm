package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/spf13/cobra"

	"github.com/carlosprados/mm/internal/client"
)

var (
	pendingOlder string
	pendingDays  int
	pendingLimit int
	pendingIDs   bool
	pendingJSON  bool
)

var pendingCmd = &cobra.Command{
	Use:   "pending",
	Short: "Conversations waiting for your reply",
	Long: "List the conversations where someone is waiting for you, the longest\n" +
		"waiting first: DMs and group DMs whose latest messages are not yours, and\n" +
		"channels where you were @mentioned after your last message there. Read or\n" +
		"unread does not matter; what counts is that you have not answered.\n\n" +
		"DMs with bots and deactivated users are skipped. Read-only.",
	Example: `  mm pending
  mm pending --older 4h          # only what has waited at least 4 hours
  mm pending --days 14 -n 2      # look two weeks back, 2 messages each
  mm pending --json | jq -r '.[] | "\(.channel) \(.waiting_since)"'`,
	RunE: func(cmd *cobra.Command, args []string) error {
		older, err := client.ParseAge(pendingOlder)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		mm, err := client.New(ctx)
		if err != nil {
			return err
		}
		pending, err := mm.Pending(ctx, client.PendingOptions{
			Older: older,
			Days:  pendingDays,
			Limit: pendingLimit,
		})
		if err != nil {
			return err
		}
		if pendingJSON {
			return writePendingJSON(os.Stdout, pending)
		}
		writePendingText(os.Stdout, pending, pendingIDs, time.Now())
		return nil
	},
}

// jsonPending is the stable shape of `mm pending --json` output.
type jsonPending struct {
	Channel      string        `json:"channel"`
	Type         string        `json:"type"`
	Mention      bool          `json:"mention"`
	WaitingSince string        `json:"waiting_since"` // RFC3339, oldest unanswered message
	Count        int           `json:"count"`
	Truncated    bool          `json:"truncated,omitempty"`
	Permalink    string        `json:"permalink"`
	Messages     []jsonMessage `json:"messages"`
}

func writePendingJSON(w io.Writer, pending []client.PendingConversation) error {
	out := make([]jsonPending, 0, len(pending))
	for _, p := range pending {
		jp := jsonPending{
			Channel:      p.Channel,
			Type:         client.ChannelTypeLabel(p.Type),
			Mention:      p.Mention,
			WaitingSince: time.UnixMilli(p.WaitingSince).Format(time.RFC3339),
			Count:        p.Count,
			Truncated:    p.Truncated,
			Permalink:    p.Permalink,
			Messages:     make([]jsonMessage, 0, len(p.Messages)),
		}
		for _, m := range p.Messages {
			jp.Messages = append(jp.Messages, toJSONMessage(m))
		}
		out = append(out, jp)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("could not write JSON: %w", err)
	}
	return nil
}

func writePendingText(w io.Writer, pending []client.PendingConversation, withIDs bool, now time.Time) {
	if len(pending) == 0 {
		fmt.Fprintln(w, "Nobody is waiting for you.")
		return
	}
	for i, p := range pending {
		if i > 0 {
			fmt.Fprintln(w)
		}
		header := fmt.Sprintf("%s — waiting %s", pendingLabel(p), formatAge(now.Sub(time.UnixMilli(p.WaitingSince))))
		if p.Mention {
			header += ", @mention"
		}
		if p.Count > 1 {
			more := ""
			if p.Truncated {
				more = "+"
			}
			header += fmt.Sprintf(" (%d%s messages)", p.Count, more)
		}
		fmt.Fprintln(w, header)
		if hidden := p.Count - len(p.Messages); hidden > 0 {
			fmt.Fprintf(w, "  … %d earlier not shown (raise -n)\n", hidden)
		}
		for _, m := range p.Messages {
			// Continuation lines of a multi-line message stay inside the block.
			fmt.Fprintln(w, "  "+strings.ReplaceAll(formatDatedLine(m, withIDs), "\n", "\n    "))
		}
	}
}

// pendingLabel is unreadLabel for a pending conversation.
func pendingLabel(p client.PendingConversation) string {
	switch p.Type {
	case model.ChannelTypeDirect, model.ChannelTypeGroup:
		return p.Channel
	default:
		return "#" + p.Channel
	}
}

// formatDatedLine is formatMessageLine with the day, for lists spanning days.
func formatDatedLine(m client.Message, withID bool) string {
	ts := time.UnixMilli(m.CreateAt).Format("2006-01-02 15:04")
	line := fmt.Sprintf("[%s] %s: %s", ts, m.Author, m.Text)
	if withID {
		line = fmt.Sprintf("[%s] %s %s: %s", ts, m.ID, m.Author, m.Text)
	}
	if files := formatAttachments(m.Files); files != "" {
		line += " " + files
	}
	return line
}

// formatAge renders a wait as "45m", "5h" or "2d 3h".
func formatAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		days := int(d.Hours()) / 24
		if h := int(d.Hours()) % 24; h > 0 {
			return fmt.Sprintf("%dd %dh", days, h)
		}
		return fmt.Sprintf("%dd", days)
	}
}

func init() {
	pendingCmd.Flags().StringVar(&pendingOlder, "older", "", "Only conversations waiting at least this long (30m, 4h, 2d)")
	pendingCmd.Flags().IntVar(&pendingDays, "days", client.DefaultPendingDays, "Look this many days back")
	pendingCmd.Flags().IntVarP(&pendingLimit, "limit", "n", client.DefaultPendingLimit, "Max unanswered messages shown per conversation")
	pendingCmd.Flags().BoolVar(&pendingIDs, "ids", false, "Show each message's post ID")
	pendingCmd.Flags().BoolVar(&pendingJSON, "json", false, "Output JSON (with post IDs and permalinks)")
	rootCmd.AddCommand(pendingCmd)
}
