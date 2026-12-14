package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/carlosprados/mm/internal/config"
)

// fakeAuthServer accepts jane.doe/secret, with MFA code 123456 when mfa is on,
// issues "sess-token", and answers /users/me only for that token while valid.
func fakeAuthServer(t *testing.T, mfa bool) (*httptest.Server, *bool) {
	t.Helper()
	valid := true
	appErr := func(w http.ResponseWriter, id string) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(model.AppError{Id: id, Message: id, StatusCode: http.StatusUnauthorized})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/users/login", func(w http.ResponseWriter, r *http.Request) {
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		if m["login_id"] != "jane.doe" || m["password"] != "secret" {
			appErr(w, "api.user.login.invalid_credentials_email_username")
			return
		}
		if mfa && m["token"] != "123456" {
			appErr(w, mfaErrorID)
			return
		}
		w.Header().Set(model.HeaderToken, "sess-token")
		_ = json.NewEncoder(w).Encode(model.User{Id: "u1", Username: "jane.doe"})
	})
	mux.HandleFunc("/api/v4/users/me", func(w http.ResponseWriter, r *http.Request) {
		if !valid || !strings.EqualFold(r.Header.Get("Authorization"), "Bearer sess-token") {
			appErr(w, "api.context.session_expired.app_error")
			return
		}
		_ = json.NewEncoder(w).Encode(model.User{Id: "u1", Username: "jane.doe"})
	})
	mux.HandleFunc("/api/v4/users/logout", func(w http.ResponseWriter, r *http.Request) {
		valid = false
		_, _ = w.Write([]byte(`{"status":"OK"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &valid
}

func TestPasswordLogin(t *testing.T) {
	ctx := context.Background()
	srv, _ := fakeAuthServer(t, false)

	tok, err := PasswordLogin(ctx, srv.URL, "jane.doe", "secret", "")
	if err != nil || tok != "sess-token" {
		t.Fatalf("PasswordLogin = %q, %v; want sess-token", tok, err)
	}
	if _, err := PasswordLogin(ctx, srv.URL, "jane.doe", "wrong", ""); err == nil || errors.Is(err, ErrMFARequired) {
		t.Errorf("wrong password: err = %v, want a plain login error", err)
	}
}

func TestPasswordLoginMFA(t *testing.T) {
	ctx := context.Background()
	srv, _ := fakeAuthServer(t, true)

	if _, err := PasswordLogin(ctx, srv.URL, "jane.doe", "secret", ""); !errors.Is(err, ErrMFARequired) {
		t.Fatalf("no code: err = %v, want ErrMFARequired", err)
	}
	if _, err := PasswordLogin(ctx, srv.URL, "jane.doe", "secret", "000000"); !errors.Is(err, ErrMFARequired) {
		t.Errorf("wrong code: err = %v, want ErrMFARequired", err)
	}
	if tok, err := PasswordLogin(ctx, srv.URL, "jane.doe", "secret", "123456"); err != nil || tok != "sess-token" {
		t.Errorf("right code: %q, %v", tok, err)
	}
}

func TestNewExplainsExpiredSession(t *testing.T) {
	ctx := context.Background()
	srv, valid := fakeAuthServer(t, false)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MM_URL", "")
	t.Setenv("MM_TOKEN", "")
	t.Setenv("MM_TEAM", "")
	if err := config.Save(&config.Config{URL: srv.URL, Token: "sess-token", Auth: AuthSession}); err != nil {
		t.Fatal(err)
	}

	mm, err := New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if mm.Auth != AuthSession {
		t.Errorf("Auth = %q, want session", mm.Auth)
	}
	if err := mm.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if *valid {
		t.Error("Logout did not revoke the session on the server")
	}
	_, err = New(ctx)
	if err == nil || !strings.Contains(err.Error(), "mm login --password") {
		t.Errorf("expired session: err = %v, want a hint to log in again", err)
	}

	// A rejected token that is not a password session keeps the plain error.
	if err := config.Save(&config.Config{URL: srv.URL, Token: "other"}); err != nil {
		t.Fatal(err)
	}
	_, err = New(ctx)
	if err == nil || strings.Contains(err.Error(), "--password") {
		t.Errorf("token auth: err = %v, want the plain auth error", err)
	}
}
