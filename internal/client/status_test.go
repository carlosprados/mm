package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestStatusChangeValidate(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	later, earlier := now.Add(time.Hour), now.Add(-time.Minute)
	tests := []struct {
		name    string
		c       StatusChange
		wantErr string
	}{
		{"dnd until later", StatusChange{Presence: "dnd", Until: later}, ""},
		{"custom with end", StatusChange{Text: "Lunch", Until: later}, ""},
		{"presence and clear", StatusChange{Presence: "online", ClearCustom: true}, ""},
		{"unknown presence", StatusChange{Presence: "busy"}, "unknown status"},
		{"until without dnd or custom", StatusChange{Presence: "online", Until: later}, "applies to dnd"},
		{"until in the past", StatusChange{Presence: "dnd", Until: earlier}, "already past"},
		{"clear and set", StatusChange{Text: "x", ClearCustom: true}, "exclusive"},
		{"text too long", StatusChange{Text: strings.Repeat("ñ", 101)}, "maximum is 100"},
		{"nothing", StatusChange{}, "nothing to change"},
	}
	for _, tt := range tests {
		err := tt.c.Validate(now)
		if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.wantErr)
		}
	}
}

// statusFake records what SetStatus sends and serves a status whose stored
// custom status may be expired.
type statusFake struct {
	status model.Status
	custom *model.CustomStatus
	calls  []string
	srv    *httptest.Server
}

func newStatusFake(t *testing.T) (*MM, *statusFake) {
	t.Helper()
	f := &statusFake{status: model.Status{UserId: "me", Status: "online"}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/users/me/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			json.NewDecoder(r.Body).Decode(&f.status)
			f.calls = append(f.calls, "status")
		}
		json.NewEncoder(w).Encode(&f.status)
	})
	mux.HandleFunc("/api/v4/users/me/status/custom", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			f.custom = &model.CustomStatus{}
			json.NewDecoder(r.Body).Decode(f.custom)
			f.calls = append(f.calls, "custom")
		case http.MethodDelete:
			f.custom = nil
			f.calls = append(f.calls, "clear")
		}
		w.Write([]byte(`{"status":"OK"}`))
	})
	mux.HandleFunc("/api/v4/users/me", func(w http.ResponseWriter, r *http.Request) {
		u := &model.User{Id: "me", Props: model.StringMap{}}
		if f.custom != nil {
			b, _ := json.Marshal(f.custom)
			u.Props[model.UserPropsKeyCustomStatus] = string(b)
		}
		json.NewEncoder(w).Encode(u)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return &MM{Client: model.NewAPIv4Client(f.srv.URL), UserID: "me"}, f
}

func TestSetStatus(t *testing.T) {
	mm, f := newStatusFake(t)
	until := time.Now().Add(90 * time.Minute).Truncate(time.Second)

	st, err := mm.SetStatus(context.Background(), StatusChange{Presence: "dnd", Until: until, Text: "Focus", Emoji: "🎧"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.calls, ",") != "status,custom" {
		t.Errorf("calls = %v, want status then custom", f.calls)
	}
	if f.status.DNDEndTime != until.Unix() { // seconds, unlike other timestamps
		t.Errorf("dnd_end_time = %d, want %d", f.status.DNDEndTime, until.Unix())
	}
	if f.custom.Emoji != "headphones" || f.custom.Duration != "date_and_time" || !f.custom.ExpiresAt.Equal(until) {
		t.Errorf("custom sent = %+v, want headphones until %v", f.custom, until)
	}
	if st.Presence != "dnd" || !st.DNDUntil.Equal(until) || st.Custom == nil || st.Custom.Text != "Focus" {
		t.Errorf("result = %+v", st)
	}

	// Text alone gets the default emoji and no expiry.
	if _, err := mm.SetStatus(context.Background(), StatusChange{Text: "Lunch"}); err != nil {
		t.Fatal(err)
	}
	if f.custom.Emoji != model.DefaultCustomStatusEmoji || !f.custom.ExpiresAt.IsZero() {
		t.Errorf("custom sent = %+v, want the default emoji and no expiry", f.custom)
	}

	// An invalid change sends nothing.
	f.calls = nil
	if _, err := mm.SetStatus(context.Background(), StatusChange{Presence: "busy", Text: "x"}); err == nil || len(f.calls) != 0 {
		t.Errorf("invalid change: err = %v, calls = %v", err, f.calls)
	}
}

func TestGetStatusIgnoresExpiredCustom(t *testing.T) {
	mm, f := newStatusFake(t)
	f.custom = &model.CustomStatus{Emoji: "calendar", Text: "Meeting", ExpiresAt: time.Now().Add(-time.Hour)}
	st, err := mm.GetStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Custom != nil {
		t.Errorf("expired custom status reported: %+v", st.Custom)
	}
}
