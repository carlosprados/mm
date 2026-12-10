package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// UserStatus is the user's presence and custom status as others see them.
type UserStatus struct {
	Presence string    // online, away, dnd, offline
	DNDUntil time.Time // zero: no end (or not dnd)
	Custom   *CustomStatus
}

// CustomStatus is the emoji and text next to the user's name.
type CustomStatus struct {
	Emoji   string
	Text    string
	Expires time.Time // zero: never
}

// StatusChange is what `mm status` sets. Presence and the custom status are
// independent; Until ends DND and/or the custom status set in the same call.
type StatusChange struct {
	Presence    string // "" leaves it as is
	Until       time.Time
	Text        string
	Emoji       string
	ClearCustom bool
}

// Presences are the values Mattermost accepts for presence.
var Presences = []string{model.StatusOnline, model.StatusAway, model.StatusDnd, model.StatusOffline}

func (c StatusChange) setsCustom() bool { return c.Text != "" || c.Emoji != "" }

// Validate checks a change before anything is sent, so a bad flag never
// leaves it half applied.
func (c StatusChange) Validate(now time.Time) error {
	if c.Presence != "" && !isPresence(c.Presence) {
		return fmt.Errorf("unknown status %q: use one of %s", c.Presence, strings.Join(Presences, ", "))
	}
	if c.ClearCustom && c.setsCustom() {
		return fmt.Errorf("clearing the custom status and setting one are exclusive")
	}
	if !c.Until.IsZero() {
		if c.Presence != model.StatusDnd && !c.setsCustom() {
			return fmt.Errorf("an end time applies to dnd or to a custom status being set")
		}
		if !c.Until.After(now) {
			return fmt.Errorf("end time %s is already past", c.Until.Format("2006-01-02 15:04"))
		}
	}
	if n := len([]rune(c.Text)); n > model.CustomStatusTextMaxRunes {
		return fmt.Errorf("custom status text is %d characters, the maximum is %d", n, model.CustomStatusTextMaxRunes)
	}
	if c.Presence == "" && !c.setsCustom() && !c.ClearCustom {
		return fmt.Errorf("nothing to change")
	}
	return nil
}

func isPresence(s string) bool {
	for _, p := range Presences {
		if s == p {
			return true
		}
	}
	return false
}

// GetStatus reads the user's presence and custom status. An expired custom
// status still sits in the user's props: it is reported as none.
func (mm *MM) GetStatus(ctx context.Context) (UserStatus, error) {
	st, _, err := mm.Client.GetUserStatus(ctx, mm.UserID, "")
	if err != nil {
		return UserStatus{}, fmt.Errorf("could not read status: %w", err)
	}
	u, _, err := mm.Client.GetUser(ctx, mm.UserID, "")
	if err != nil {
		return UserStatus{}, fmt.Errorf("could not read custom status: %w", err)
	}
	out := UserStatus{Presence: st.Status}
	if st.Status == model.StatusDnd && st.DNDEndTime > 0 {
		out.DNDUntil = time.Unix(st.DNDEndTime, 0)
	}
	if cs := u.GetCustomStatus(); cs != nil && (cs.Emoji != "" || cs.Text != "") &&
		(cs.ExpiresAt.IsZero() || cs.ExpiresAt.After(time.Now())) {
		out.Custom = &CustomStatus{Emoji: cs.Emoji, Text: cs.Text, Expires: cs.ExpiresAt}
	}
	return out, nil
}

// SetStatus applies a change and returns the resulting status. Shared by the
// CLI and the MCP server (parity rule).
func (mm *MM) SetStatus(ctx context.Context, c StatusChange) (UserStatus, error) {
	if err := c.Validate(time.Now()); err != nil {
		return UserStatus{}, err
	}
	emoji := ""
	if c.setsCustom() {
		emoji = model.DefaultCustomStatusEmoji
		if c.Emoji != "" {
			var err error
			if emoji, err = mm.EmojiName(ctx, c.Emoji); err != nil {
				return UserStatus{}, err
			}
		}
	}

	if c.Presence != "" {
		st := &model.Status{UserId: mm.UserID, Status: c.Presence}
		if c.Presence == model.StatusDnd && !c.Until.IsZero() {
			st.DNDEndTime = c.Until.Unix()
		}
		if _, _, err := mm.Client.UpdateUserStatus(ctx, mm.UserID, st); err != nil {
			return UserStatus{}, fmt.Errorf("could not set status: %w", err)
		}
	}
	switch {
	case c.ClearCustom:
		if _, err := mm.Client.RemoveUserCustomStatus(ctx, mm.UserID); err != nil {
			return UserStatus{}, fmt.Errorf("could not clear custom status: %w", err)
		}
	case c.setsCustom():
		cs := &model.CustomStatus{Emoji: emoji, Text: c.Text}
		if !c.Until.IsZero() {
			cs.Duration, cs.ExpiresAt = "date_and_time", c.Until.UTC()
		}
		if _, _, err := mm.Client.UpdateUserCustomStatus(ctx, mm.UserID, cs); err != nil {
			return UserStatus{}, fmt.Errorf("could not set custom status: %w", err)
		}
	}
	return mm.GetStatus(ctx)
}
