package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/schedule"
)

var (
	statusUntil string
	statusText  string
	statusEmoji string
	statusClear bool
	statusJSON  bool
)

var statusCmd = &cobra.Command{
	Use:   "status [online|away|dnd|offline]",
	Short: "Show or set your status (presence, do not disturb, custom status)",
	Long: "Without arguments, shows your status. With one, sets your presence; dnd\n" +
		"silences notifications, until --until if given.\n\n" +
		"--text and --emoji set the custom status shown next to your name (the emoji\n" +
		"defaults to 💬); --until also ends it. --clear removes it. Presence and\n" +
		"custom status are independent and can be set in one call.\n\n" +
		"Times: \"15:04\" (today), \"2006-01-02 15:04\", RFC3339 or \"+2h\".",
	Example: `  mm status
  mm status dnd --until 13:00
  mm status dnd --until +90m --text "Concentrado" --emoji headphones
  mm status --text "En reunión" --emoji calendar --until 11:30
  mm status online --clear`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		change := client.StatusChange{Text: statusText, Emoji: statusEmoji, ClearCustom: statusClear}
		if len(args) == 1 {
			change.Presence = strings.ToLower(args[0])
		}
		if statusUntil != "" {
			t, err := schedule.ParseTime(statusUntil)
			if err != nil {
				return err
			}
			change.Until = t
		}
		reading := change == (client.StatusChange{})
		if !reading {
			if err := change.Validate(time.Now()); err != nil {
				return err
			}
		}

		ctx := cmd.Context()
		mm, err := client.New(ctx)
		if err != nil {
			return err
		}
		var st client.UserStatus
		if reading {
			st, err = mm.GetStatus(ctx)
		} else {
			st, err = mm.SetStatus(ctx, change)
		}
		if err != nil {
			return err
		}
		if statusJSON {
			return writeStatusJSON(os.Stdout, st)
		}
		writeStatusText(os.Stdout, st, time.Now())
		return nil
	},
}

// jsonStatus is the stable shape of `mm status --json` output.
type jsonStatus struct {
	Status   string            `json:"status"`
	DNDUntil string            `json:"dnd_until,omitempty"` // RFC3339
	Custom   *jsonCustomStatus `json:"custom,omitempty"`
}

type jsonCustomStatus struct {
	Emoji   string `json:"emoji"`
	Text    string `json:"text"`
	Expires string `json:"expires,omitempty"` // RFC3339
}

func writeStatusJSON(w io.Writer, st client.UserStatus) error {
	out := jsonStatus{Status: st.Presence}
	if !st.DNDUntil.IsZero() {
		out.DNDUntil = st.DNDUntil.Format(time.RFC3339)
	}
	if c := st.Custom; c != nil {
		out.Custom = &jsonCustomStatus{Emoji: c.Emoji, Text: c.Text}
		if !c.Expires.IsZero() {
			out.Custom.Expires = c.Expires.Local().Format(time.RFC3339)
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("could not write JSON: %w", err)
	}
	return nil
}

// writeStatusText prints "dnd until 13:00" and, if set, "🎧 Concentrado (until 13:00)".
func writeStatusText(w io.Writer, st client.UserStatus, now time.Time) {
	line := st.Presence
	if !st.DNDUntil.IsZero() {
		line += " until " + formatUntil(st.DNDUntil, now)
	}
	fmt.Fprintln(w, line)
	if c := st.Custom; c != nil {
		custom := strings.TrimSpace(client.EmojiGlyph(c.Emoji) + " " + c.Text)
		if !c.Expires.IsZero() {
			custom += " (until " + formatUntil(c.Expires, now) + ")"
		}
		fmt.Fprintln(w, custom)
	}
}

// formatUntil shows the time alone when it is today, the date too otherwise.
func formatUntil(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func init() {
	statusCmd.Flags().StringVar(&statusUntil, "until", "", "End time for dnd and/or the custom status being set")
	statusCmd.Flags().StringVar(&statusText, "text", "", "Custom status text (max 100 characters)")
	statusCmd.Flags().StringVar(&statusEmoji, "emoji", "", "Custom status emoji: glyph, name or custom emoji (default 💬)")
	statusCmd.Flags().BoolVar(&statusClear, "clear", false, "Remove the custom status")
	statusCmd.Flags().BoolVar(&statusJSON, "json", false, "Output JSON")
	rootCmd.AddCommand(statusCmd)
}
