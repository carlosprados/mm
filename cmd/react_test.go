package cmd

import (
	"strings"
	"testing"

	"github.com/carlosprados/mm/internal/client"
)

func TestReactSummary(t *testing.T) {
	res := client.ReactResult{Emoji: "+1", Message: client.Message{Author: "@alex", Text: "can you\nreview?"}}
	if got, want := reactSummary(res, false), `Reacted :+1: to @alex: "can you review?"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := reactSummary(res, true); !strings.HasPrefix(got, "Removed :+1: from @alex") {
		t.Errorf("remove: got %q", got)
	}
	res.Message.Text = strings.Repeat("á", 80) // cut by runes, not bytes
	if got := reactSummary(res, false); !strings.HasSuffix(got, strings.Repeat("á", 59)+`…"`) {
		t.Errorf("long text not cut to 59 runes + …: %q", got)
	}
}
