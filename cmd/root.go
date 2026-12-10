package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "mm",
	Short: "Mattermost CLI for Amplia",
	// Execute prints errors itself, once.
	SilenceErrors: true,
	// Flags and arguments are valid by the time this runs, so from here on an
	// error is about the request (channel not found, server refused…), not about
	// usage: printing the whole usage under it only buries the message. Usage
	// errors (unknown flag, wrong arguments) fail earlier and keep their usage.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		cmd.SilenceUsage = true
	},
}

func Execute() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run executes the CLI with args and returns the exit code, writing any error
// to stderr as "Error: …".
func run(args []string, stderr io.Writer) int {
	rootCmd.SetArgs(args)
	rootCmd.SetErr(stderr)
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	return 0
}
