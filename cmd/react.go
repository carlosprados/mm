package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlosprados/mm/internal/client"
)

var (
	reactChannel string
	reactUser    string
	reactPost    string
	reactRemove  bool
)

var reactCmd = &cobra.Command{
	Use:   "react <emoji>",
	Short: "React to a message with an emoji",
	Long: "Adds your reaction to the latest message from someone else in a channel (-c)\n" +
		"or DM (-u), or to a specific post with --post (an ID or a permalink).\n" +
		"--remove takes your reaction away.\n\n" +
		"The emoji is a glyph (👍), a name (thumbsup, +1) or :name:, or a custom\n" +
		"emoji of the server. Everyone in the conversation sees the reaction.",
	Example: `  mm react 👍 -u alex                # alex's latest message in your DM
  mm react white_check_mark -c dev-backend
  mm react :eyes: --post https://chat.acme.com/acme/pl/4rmsfuwfafyuiq9qkbcgzjg73y
  mm react 👍 -u alex --remove`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		mm, err := client.New(ctx)
		if err != nil {
			return err
		}
		res, err := mm.ReactTo(ctx, client.ReactOptions{
			Emoji:   args[0],
			PostRef: reactPost,
			Target:  client.Target{Channel: reactChannel, User: reactUser},
			Remove:  reactRemove,
		})
		if err != nil {
			return err
		}
		fmt.Println(reactSummary(res, reactRemove))
		return nil
	},
}

// reactSummary says what was done to which message, so it can be checked:
// `Reacted :+1: to @alex: "can you review?"`.
func reactSummary(res client.ReactResult, removed bool) string {
	verb := "Reacted"
	prep := "to"
	if removed {
		verb, prep = "Removed", "from"
	}
	text := strings.Join(strings.Fields(res.Message.Text), " ")
	if r := []rune(text); len(r) > 60 {
		text = string(r[:59]) + "…"
	}
	return fmt.Sprintf("%s :%s: %s %s: %q", verb, res.Emoji, prep, res.Message.Author, text)
}

func init() {
	reactCmd.Flags().StringVarP(&reactChannel, "channel", "c", "", "Channel whose latest message from someone else gets the reaction")
	reactCmd.Flags().StringVarP(&reactUser, "user", "u", "", "Username or alias: their latest message in your DM gets the reaction")
	reactCmd.Flags().StringVar(&reactPost, "post", "", "React to this post (ID or permalink) instead")
	reactCmd.Flags().BoolVar(&reactRemove, "remove", false, "Remove your reaction instead of adding it")
	reactCmd.MarkFlagsMutuallyExclusive("post", "channel")
	reactCmd.MarkFlagsMutuallyExclusive("post", "user")
	rootCmd.AddCommand(reactCmd)
}
