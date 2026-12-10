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
	searchFrom    string
	searchChannel string
	searchUser    string
	searchAfter   string
	searchBefore  string
	searchOn      string
	searchLimit   int
	searchIDs     bool
	searchJSON    bool
)

var searchCmd = &cobra.Command{
	Use:   "search [text…]",
	Short: "Search messages across your channels and DMs",
	Long: "Search messages with the server's search, newest first. The text accepts\n" +
		"Mattermost's own syntax (\"exact phrase\", -excluded, prefix*, from:, in:);\n" +
		"the flags add the usual filters. Dates are YYYY-MM-DD; --after and --before\n" +
		"exclude the day itself, as in Mattermost.\n\n" +
		"The server matches whole words (or prefixes with *) and ignores English\n" +
		"stopwords. Read-only.",
	Example: `  mm search despliegue
  mm search '"release notes"' --from alex --after 2026-12-01
  mm search -u alex factura           # only in the DM with alex
  mm search --from alex -c dev-backend --on 2026-12-03
  mm search informe --json | jq -r '.[].permalink'`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		mm, err := client.New(ctx)
		if err != nil {
			return err
		}
		hits, err := mm.Search(ctx, client.SearchOptions{
			Terms:   strings.Join(args, " "),
			From:    searchFrom,
			Channel: searchChannel,
			User:    searchUser,
			After:   searchAfter,
			Before:  searchBefore,
			On:      searchOn,
			Limit:   searchLimit,
		})
		if err != nil {
			return err
		}
		if searchJSON {
			return writeSearchJSON(os.Stdout, hits)
		}
		writeSearchText(os.Stdout, hits, searchIDs)
		return nil
	},
}

// jsonSearchHit is the stable shape of `mm search --json` output: a
// `mm read --json` message plus where it was said and its permalink.
type jsonSearchHit struct {
	jsonMessage
	Channel     string `json:"channel"`
	ChannelType string `json:"channel_type"`
	Permalink   string `json:"permalink"`
}

func writeSearchJSON(w io.Writer, hits []client.SearchHit) error {
	out := make([]jsonSearchHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, jsonSearchHit{
			jsonMessage: toJSONMessage(h.Message),
			Channel:     h.Channel,
			ChannelType: client.ChannelTypeLabel(h.ChannelType),
			Permalink:   h.Permalink,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("could not write JSON: %w", err)
	}
	return nil
}

func writeSearchText(w io.Writer, hits []client.SearchHit, withIDs bool) {
	if len(hits) == 0 {
		fmt.Fprintln(w, "No messages found.")
		return
	}
	for _, h := range hits {
		fmt.Fprintln(w, formatSearchLine(h, withIDs))
	}
}

// formatSearchLine is formatMessageLine with the date and the conversation:
// "[2026-12-03 10:21] #dev-backend @alex: text".
func formatSearchLine(h client.SearchHit, withID bool) string {
	ts := time.UnixMilli(h.CreateAt).Format("2006-01-02 15:04")
	where := searchWhere(h)
	line := fmt.Sprintf("[%s] %s %s: %s", ts, where, h.Author, h.Text)
	if withID {
		line = fmt.Sprintf("[%s] %s %s %s: %s", ts, h.ID, where, h.Author, h.Text)
	}
	if files := formatAttachments(h.Files); files != "" {
		line += " " + files
	}
	return line
}

// searchWhere names the conversation like unreadLabel: "#slug" for channels,
// "@user" for a DM, the display name for a group DM.
func searchWhere(h client.SearchHit) string {
	switch h.ChannelType {
	case model.ChannelTypeDirect, model.ChannelTypeGroup:
		return h.Channel
	default:
		return "#" + h.Channel
	}
}

func init() {
	searchCmd.Flags().StringVar(&searchFrom, "from", "", "Only messages by this user (username or alias)")
	searchCmd.Flags().StringVarP(&searchChannel, "channel", "c", "", "Only in this channel (mutually exclusive with --user)")
	searchCmd.Flags().StringVarP(&searchUser, "user", "u", "", "Only in the DM with this user, username or alias (mutually exclusive with --channel)")
	searchCmd.Flags().StringVar(&searchAfter, "after", "", "Only messages after this day, YYYY-MM-DD (the day itself excluded)")
	searchCmd.Flags().StringVar(&searchBefore, "before", "", "Only messages before this day, YYYY-MM-DD (the day itself excluded)")
	searchCmd.Flags().StringVar(&searchOn, "on", "", "Only messages on this day, YYYY-MM-DD")
	searchCmd.Flags().IntVarP(&searchLimit, "limit", "n", client.DefaultSearchLimit, "Max results")
	searchCmd.Flags().BoolVar(&searchIDs, "ids", false, "Show each message's post ID")
	searchCmd.Flags().BoolVar(&searchJSON, "json", false, "Output JSON (with post IDs, channel and permalink)")
	rootCmd.AddCommand(searchCmd)
}
