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

func TestFormatAge(t *testing.T) {
	for d, want := range map[time.Duration]string{
		45 * time.Minute:             "45m",
		5*time.Hour + 59*time.Minute: "5h",
		48 * time.Hour:               "2d",
		51 * time.Hour:               "2d 3h",
	} {
		if got := formatAge(d); got != want {
			t.Errorf("formatAge(%v) = %q, want %q", d, got, want)
		}
	}
}

func pendingSample(now time.Time) []client.PendingConversation {
	return []client.PendingConversation{
		{
			Channel: "dev", Type: model.ChannelTypeOpen, Mention: true,
			WaitingSince: now.Add(-5 * time.Hour).UnixMilli(), Count: 1,
			Permalink: "https://chat.example.com/acme/pl/d1",
			Messages:  []client.Message{{ID: "d1", CreateAt: now.Add(-5 * time.Hour).UnixMilli(), Author: "@ann", Text: "@me thoughts?"}},
		},
		{
			Channel: "@peer", Type: model.ChannelTypeDirect,
			WaitingSince: now.Add(-50 * time.Hour).UnixMilli(), Count: 3, Truncated: true,
			Permalink: "https://chat.example.com/acme/pl/p3",
			Messages:  []client.Message{{ID: "p3", CreateAt: now.Add(-time.Hour).UnixMilli(), Author: "@peer", Text: "line one\nline two"}},
		},
	}
}

func TestWritePendingText(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	var buf bytes.Buffer
	writePendingText(&buf, pendingSample(now), false, now)
	want := `#dev — waiting 5h, @mention
  [2026-12-10 07:00] @ann: @me thoughts?

@peer — waiting 2d 2h (3+ messages)
  … 2 earlier not shown (raise -n)
  [2026-12-10 11:00] @peer: line one
    line two
`
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	buf.Reset()
	writePendingText(&buf, nil, false, now)
	if !strings.Contains(buf.String(), "Nobody is waiting") {
		t.Errorf("empty list printed %q", buf.String())
	}
}

func TestWritePendingJSON(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	var buf bytes.Buffer
	if err := writePendingJSON(&buf, pendingSample(now)); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"channel", "type", "mention", "waiting_since", "count", "permalink", "messages"} {
		if _, ok := got[0][key]; !ok {
			t.Errorf("JSON lacks %q: %v", key, got[0])
		}
	}
	if got[1]["truncated"] != true || got[1]["type"] != "dm" {
		t.Errorf("second = %v, want truncated dm", got[1])
	}
}
