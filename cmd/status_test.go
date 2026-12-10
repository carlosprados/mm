package cmd

import (
	"bytes"
	"testing"
	"time"

	"github.com/carlosprados/mm/internal/client"
)

func TestWriteStatusText(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	st := client.UserStatus{
		Presence: "dnd",
		DNDUntil: now.Add(time.Hour),
		Custom:   &client.CustomStatus{Emoji: "headphones", Text: "Concentrado", Expires: now.Add(26 * time.Hour)},
	}
	var buf bytes.Buffer
	writeStatusText(&buf, st, now)
	want := "dnd until 13:00\n🎧 Concentrado (until 2026-12-11 14:00)\n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}

	buf.Reset()
	writeStatusText(&buf, client.UserStatus{Presence: "online", Custom: &client.CustomStatus{Emoji: "party_parrot"}}, now)
	if want := "online\n:party_parrot:\n"; buf.String() != want {
		t.Errorf("custom emoji: got %q, want %q", buf.String(), want)
	}
}
