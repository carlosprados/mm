package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/carlosprados/mm/internal/client"
)

func searchHit() client.SearchHit {
	return client.SearchHit{
		Message: client.Message{
			ID:       strings.Repeat("a", 26),
			CreateAt: time.Date(2026, 12, 3, 10, 21, 0, 0, time.Local).UnixMilli(),
			Author:   "@jane.doe",
			Text:     "deploy listo",
		},
		Channel:     "dev-backend",
		ChannelType: model.ChannelTypeOpen,
		Permalink:   "https://chat.example.com/acme/pl/" + strings.Repeat("a", 26),
	}
}

func TestFormatSearchLine(t *testing.T) {
	h := searchHit()
	if got, want := formatSearchLine(h, false), "[2026-12-03 10:21] #dev-backend @jane.doe: deploy listo"; got != want {
		t.Errorf("channel: got %q, want %q", got, want)
	}
	if got, want := formatSearchLine(h, true), "[2026-12-03 10:21] "+h.ID+" #dev-backend @jane.doe: deploy listo"; got != want {
		t.Errorf("with ID: got %q, want %q", got, want)
	}
	h.Channel, h.ChannelType = "@jane.doe", model.ChannelTypeDirect
	if got := formatSearchLine(h, false); !strings.Contains(got, "] @jane.doe @jane.doe:") {
		t.Errorf("DM: %q should name the DM as @user, without #", got)
	}
}

// The JSON shape is what agents parse: a `mm read --json` message, flat, plus
// channel, channel_type and permalink.
func TestWriteSearchJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := writeSearchJSON(&buf, []client.SearchHit{searchHit()}); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d results, want 1", len(got))
	}
	for _, key := range []string{"id", "time", "from", "text", "own", "channel", "channel_type", "permalink"} {
		if _, ok := got[0][key]; !ok {
			t.Errorf("JSON result lacks %q: %v", key, got[0])
		}
	}
	if got[0]["channel_type"] != "public" || got[0]["channel"] != "dev-backend" {
		t.Errorf("channel = %v (%v), want dev-backend (public)", got[0]["channel"], got[0]["channel_type"])
	}
}
