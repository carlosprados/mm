package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/config"
)

var (
	loginURL      string
	loginToken    string
	loginTeam     string
	loginPassword bool
	loginUser     string
	loginMFA      string
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate against a Mattermost server and persist the session",
	Long: `Login validates your credentials against the Mattermost server and stores them
in $XDG_CONFIG_HOME/mm/config.json (mode 0600). Subsequent commands reuse the
saved session — no need to export MM_URL / MM_TOKEN every shell.

Two ways to authenticate:

  mm login                 a Personal Access Token (recommended: it does not expire)
  mm login --password      username/email + password (+ MFA code if the account
                           has it); mm stores the session token the server issues

Use --password when you cannot create a Personal Access Token (the server must
allow them, and non-admins need the permission). A password session expires
with the server's session length: then every command, and the delivery of
scheduled messages, fails until you log in again. Accounts that sign in through
SSO (GitLab, SAML, OAuth) have no password; for them, --token also accepts the
MMAUTHTOKEN cookie of a browser session (it expires too).

Flags are optional; missing values are prompted on stdin. Secrets are read
without echo. The password can also come from $MM_PASSWORD (e.g. under
` + "`kpx run`" + `) or, when stdin is not a terminal, from its first line.
It is never accepted as a flag, so it stays out of the shell history.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		url := strings.TrimSpace(loginURL)
		team := strings.TrimSpace(loginTeam)
		token := loginToken

		reader := bufio.NewReader(os.Stdin)

		if url == "" {
			fmt.Print("Server URL (e.g. https://chat.example.com): ")
			line, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("could not read URL: %w", err)
			}
			url = strings.TrimSpace(line)
		}
		if url == "" {
			return fmt.Errorf("server URL is required")
		}

		auth := client.AuthToken
		if loginPassword {
			if token != "" {
				return fmt.Errorf("--password and --token are mutually exclusive")
			}
			var err error
			if token, err = passwordSession(cmd, reader, url); err != nil {
				return err
			}
			auth = client.AuthSession
		}

		if token == "" {
			fmt.Print("Personal Access Token: ")
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
			if err != nil {
				return fmt.Errorf("could not read token: %w", err)
			}
			token = strings.TrimSpace(string(b))
		}
		if token == "" {
			return fmt.Errorf("token is required")
		}

		if team == "" {
			fmt.Print("Team name (slug, optional, press enter to skip): ")
			line, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("could not read team: %w", err)
			}
			team = strings.TrimSpace(line)
		}

		mm, err := client.NewWithCredentials(ctx, url, token, team, "login")
		if err != nil {
			return err
		}

		if err := config.Save(&config.Config{URL: url, Token: token, Team: team, Auth: auth}); err != nil {
			return err
		}
		path, _ := config.Path()
		fmt.Printf("✓ Logged in as @%s at %s", mm.Username, mm.URL)
		if mm.TeamName != "" {
			fmt.Printf(" (team: %s)", mm.TeamName)
		}
		fmt.Printf("\nConfig saved to %s\n", path)
		if auth == client.AuthSession {
			fmt.Println("Note: this is a password session and it expires with the server's session")
			fmt.Println("length; then commands and scheduled deliveries fail until you log in again.")
		}
		return nil
	},
}

// passwordSession asks for the login id, the password and, if the account
// needs it, the MFA code, and returns the session token the server issues.
func passwordSession(cmd *cobra.Command, reader *bufio.Reader, url string) (string, error) {
	ctx := cmd.Context()
	user := strings.TrimSpace(loginUser)
	if user == "" {
		fmt.Print("Username or email: ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", fmt.Errorf("could not read user: %w", err)
		}
		user = strings.TrimSpace(line)
	}
	password, err := readSecret(reader, "Password: ", os.Getenv("MM_PASSWORD"))
	if err != nil {
		return "", fmt.Errorf("could not read password: %w", err)
	}
	token, err := client.PasswordLogin(ctx, url, user, password, loginMFA)
	if errors.Is(err, client.ErrMFARequired) && loginMFA == "" {
		code, rerr := readSecret(reader, "MFA code: ", "")
		if rerr != nil {
			return "", fmt.Errorf("could not read MFA code: %w", rerr)
		}
		token, err = client.PasswordLogin(ctx, url, user, password, code)
	}
	return token, err
}

// readSecret returns preset if set; otherwise it prompts without echo on a
// terminal, or reads one line from a pipe.
func readSecret(reader *bufio.Reader, prompt, preset string) (string, error) {
	if preset != "" {
		return preset, nil
	}
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Print(prompt)
		b, err := term.ReadPassword(fd)
		fmt.Println()
		return strings.TrimSpace(string(b)), err
	}
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func init() {
	loginCmd.Flags().StringVar(&loginURL, "url", "", "Server URL")
	loginCmd.Flags().StringVar(&loginToken, "token", "", "Personal Access Token (will be prompted if omitted)")
	loginCmd.Flags().StringVar(&loginTeam, "team", "", "Team name slug (optional)")
	loginCmd.Flags().BoolVar(&loginPassword, "password", false, "Log in with username/email and password instead of a token (the session expires)")
	loginCmd.Flags().StringVar(&loginUser, "user", "", "Username or email for --password (prompted if omitted)")
	loginCmd.Flags().StringVar(&loginMFA, "mfa", "", "MFA code for --password (prompted if the account needs it)")
	rootCmd.AddCommand(loginCmd)
}
