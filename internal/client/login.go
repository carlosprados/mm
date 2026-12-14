package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
)

// Auth kinds recorded with saved credentials.
const (
	AuthToken   = "token"   // a token given to mm: normally a Personal Access Token
	AuthSession = "session" // a session from `mm login --password`: it expires
)

// ErrMFARequired means the account has multi-factor authentication and the
// code was missing or wrong.
var ErrMFARequired = errors.New("multi-factor authentication code required (or wrong)")

// mfaErrorID is the server error the official web app answers with an MFA prompt.
const mfaErrorID = "mfa.validate_token.authenticate.app_error"

// PasswordLogin signs in with a login id (username or email), a password and,
// for accounts with MFA, a code, and returns the session token the server
// issued. The session lasts as long as the server's session length allows;
// accounts that sign in through SSO (GitLab, SAML, OAuth) have no password and
// cannot use this.
func PasswordLogin(ctx context.Context, url, loginID, password, mfaCode string) (string, error) {
	if url == "" || loginID == "" || password == "" {
		return "", fmt.Errorf("server URL, user and password are required")
	}
	c := model.NewAPIv4Client(url)
	var err error
	if mfaCode == "" {
		_, _, err = c.Login(ctx, loginID, password)
	} else {
		_, _, err = c.LoginWithMFA(ctx, loginID, password, mfaCode)
	}
	if err != nil {
		var appErr *model.AppError
		if errors.As(err, &appErr) && appErr.Id == mfaErrorID {
			return "", ErrMFARequired
		}
		return "", fmt.Errorf("login failed: %w", err)
	}
	if c.AuthToken == "" {
		return "", fmt.Errorf("login failed: the server returned no session token")
	}
	return c.AuthToken, nil
}

// Logout revokes the session behind the client's token on the server. For a
// Personal Access Token it would revoke nothing useful, so callers only use it
// for AuthSession credentials.
func (mm *MM) Logout(ctx context.Context) error {
	if _, err := mm.Client.Logout(ctx); err != nil {
		return fmt.Errorf("could not revoke the session: %w", err)
	}
	return nil
}

// isUnauthorized reports whether err is the server rejecting the token.
func isUnauthorized(resp *model.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusUnauthorized
}
