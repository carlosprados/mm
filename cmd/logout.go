package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/config"
)

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Delete the saved session (and revoke it on the server if it came from --password)",
	RunE: func(cmd *cobra.Command, args []string) error {
		path, _ := config.Path()
		// A password session is revoked on the server too; a Personal Access
		// Token is left alone (revoke it in your profile if you want it gone).
		if cfg, _ := config.Load(); cfg != nil && cfg.Auth == client.AuthSession {
			if mm, err := client.NewWithCredentials(cmd.Context(), cfg.URL, cfg.Token, "", "config"); err == nil {
				if err := mm.Logout(cmd.Context()); err != nil {
					fmt.Println("Warning:", err)
				} else {
					fmt.Println("✓ Session revoked on the server")
				}
			}
		}
		if err := config.Delete(); err != nil {
			return err
		}
		fmt.Printf("✓ Session removed (%s)\n", path)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(logoutCmd)
}
