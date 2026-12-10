package cmd

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/schedule"
)

var (
	scheduleChannel string
	scheduleUser    string
	scheduleMessage string
	scheduleAt      string
	scheduleFiles   []string
	scheduleMaxLate time.Duration
)

var scheduleCmd = &cobra.Command{
	Use:   "schedule",
	Short: "Schedule messages to be delivered later",
	Long: "Scheduled messages are stored locally and delivered by mm itself (this server\n" +
		"has no scheduled-posts license). `mm schedule run` sends whatever is due and\n" +
		"exits: run it every minute from a systemd user timer or cron so messages go\n" +
		"out with nothing open. `mm tui` also delivers while it runs. Overdue messages\n" +
		"are sent on the next run.",
}

var scheduleAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Schedule a message for later delivery",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		at, err := schedule.ParseTime(scheduleAt)
		if err != nil {
			return err
		}
		mm, err := client.New(ctx)
		if err != nil {
			return err
		}
		channelID, err := mm.ResolveChannelID(ctx, client.Target{Channel: scheduleChannel, User: scheduleUser})
		if err != nil {
			return err
		}

		var it schedule.Item
		err = schedule.Update(func(s *schedule.Store) error {
			it, err = s.Add(channelID, scheduleTarget(), scheduleMessage, scheduleFiles, at)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Printf("Scheduled for %s (id %s)%s.\n", at.Format("2006-01-02 15:04"), it.ID, filesNote(it.Files))
		fmt.Println("Note: delivered by `mm schedule run` (timer) or a running `mm tui`.")
		return nil
	},
}

var scheduleListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List your pending scheduled messages",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := schedule.Load()
		if err != nil {
			return err
		}
		items := store.Sorted()
		if len(items) == 0 {
			fmt.Println("No scheduled messages.")
			return nil
		}
		for _, it := range items {
			state := ""
			if it.Expired {
				state = "  EXPIRED"
			}
			fmt.Printf("%s%s  [%s]  %s: %s%s\n",
				it.At.Format("2006-01-02 15:04"), state, it.ID, it.Label, firstLine(it.Message), filesNote(it.Files))
		}
		return nil
	},
}

var scheduleRmCmd = &cobra.Command{
	Use:     "rm <id>",
	Aliases: []string{"cancel", "del"},
	Short:   "Cancel a scheduled message",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := schedule.Cancel(args[0]); err != nil {
			return err
		}
		fmt.Println("Scheduled message cancelled.")
		return nil
	},
}

var scheduleRunCmd = &cobra.Command{
	Use:   "run",
	Short: "Send the scheduled messages that are due, then exit",
	Long: "Sends every due message in order and removes it from the store. A message\n" +
		"that fails stays for the next run, and later messages to the same\n" +
		"conversation wait with it. A message more than --max-late overdue (the\n" +
		"machine was off at its time) is not sent: it stays, marked expired, and holds\n" +
		"back the rest of its conversation; drop it with `mm schedule rm <id>` or send\n" +
		"it anyway with `mm schedule run --max-late 0`. Prints nothing when there is\n" +
		"nothing to do, so it can run every minute from a timer. Exits non-zero if any\n" +
		"message failed.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if scheduleMaxLate < 0 {
			return fmt.Errorf("--max-late must be 0 (no limit) or positive")
		}
		var mm *client.MM // connect only when something is actually sent
		out, err := schedule.Deliver(time.Now(), scheduleMaxLate, func(it schedule.Item) error {
			if mm == nil {
				c, err := client.New(ctx)
				if err != nil {
					return err
				}
				mm = c
			}
			_, err := mm.SendFilesToChannelID(ctx, it.ChannelID, it.Message, it.Files)
			return err
		})
		failed := 0
		for _, o := range out {
			what := fmt.Sprintf("[%s]  %s: %s%s", o.Item.ID, o.Item.Label, firstLine(o.Item.Message), filesNote(o.Item.Files))
			switch {
			case o.Expired:
				fmt.Printf("expired %s (due %s, more than %s ago; `mm schedule rm %s` drops it, `mm schedule run --max-late 0` sends it)\n",
					what, o.Item.At.Format("2006-01-02 15:04"), scheduleMaxLate, o.Item.ID)
			case o.Err != nil:
				failed++
				fmt.Printf("failed  %s (%v)\n", what, o.Err)
			default:
				fmt.Printf("sent    %s\n", what)
			}
		}
		if err != nil {
			return err
		}
		if failed > 0 {
			return fmt.Errorf("%d scheduled message(s) failed; they stay scheduled for the next run", failed)
		}
		return nil
	},
}

func scheduleTarget() string {
	if scheduleUser != "" {
		return "@" + scheduleUser
	}
	return scheduleChannel
}

// filesNote names the attachments of a scheduled message, e.g. " [+ a.pdf, b.png]".
func filesNote(files []string) string {
	if len(files) == 0 {
		return ""
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = filepath.Base(f)
	}
	return " [+ " + strings.Join(names, ", ") + "]"
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func init() {
	scheduleAddCmd.Flags().StringVarP(&scheduleChannel, "channel", "c", "", "Target channel name")
	scheduleAddCmd.Flags().StringVarP(&scheduleUser, "user", "u", "", "Target username or alias (DM)")
	scheduleAddCmd.Flags().StringVarP(&scheduleMessage, "message", "m", "", "Message to send (optional with -f)")
	scheduleAddCmd.Flags().StringArrayVarP(&scheduleFiles, "file", "f", nil, "Path to a file to attach (repeatable, max 10); copied now, so later changes to it don't matter")
	scheduleAddCmd.Flags().StringVar(&scheduleAt, "at", "", "When to deliver: \"2006-01-02 15:04\", RFC3339, or \"+2h\" (required)")
	scheduleAddCmd.MarkFlagRequired("at")

	scheduleRunCmd.Flags().DurationVar(&scheduleMaxLate, "max-late", schedule.DefaultMaxLate, "Do not send messages more overdue than this (e.g. 30m, 4h); 0 = no limit, also sends expired ones")

	scheduleCmd.AddCommand(scheduleAddCmd, scheduleListCmd, scheduleRmCmd, scheduleRunCmd)
	rootCmd.AddCommand(scheduleCmd)
}
