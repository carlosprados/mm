package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestMentionsUser(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"@ana can you look?", true},
		{"ping @Ana", true},              // case-insensitive
		{"thanks @ana.", true},           // sentence dot
		{"thanks @ana...", true},         // ellipsis
		{"(@ana)", true},                 // punctuation around
		{"cc @ana, @bob", true},          // list
		{"@ana.lopez please", false},     // another user
		{"@anas please", false},          // another user
		{"mail ana@ana.com", false},      // glued to a word before
		{"Hola ana, qué tal", false},     // the bare word, what search also matches
		{"@bob then @ana", true},         // second occurrence
		{"@ana.lopez and @ana ok", true}, // a real one after a false one
	}
	for _, tt := range tests {
		if got := MentionsUser(tt.text, "ana"); got != tt.want {
			t.Errorf("MentionsUser(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestParseAge(t *testing.T) {
	ok := map[string]time.Duration{"": 0, "30m": 30 * time.Minute, "4h": 4 * time.Hour, "2d": 48 * time.Hour, " 1h30m ": 90 * time.Minute}
	for in, want := range ok {
		got, err := ParseAge(in)
		if err != nil || got != want {
			t.Errorf("ParseAge(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"2 days", "d", "-1d", "-4h", "4"} {
		if _, err := ParseAge(in); err == nil {
			t.Errorf("ParseAge(%q) accepted, want an error", in)
		}
	}
}

// pendingFake serves, for user "me" at now:
//   - DM with peer: me at -3h, then peer at -2h and -1h → pending since -2h;
//   - DM with ann: ann at -2h, me at -1h → answered;
//   - DM with a bot (bot) and with a deactivated user (gone) → skipped;
//   - DM with myself → skipped;
//   - DM with old: last post 10 days ago → outside the window;
//   - group DM: bob at -30m → pending since -30m;
//   - #dev: @me mention at -5h, no reply → pending since -5h, mention;
//   - #ops: @me mention at -4h, me at -3h → answered;
//   - #misc: "Hola me" without @ (a search false positive) → ignored.
func newPendingFake(t *testing.T, now time.Time) *MM {
	t.Helper()
	at := func(d time.Duration) int64 { return now.Add(d).UnixMilli() }
	chans := []*model.Channel{
		{Id: "me__peer", Name: "me__peer", Type: model.ChannelTypeDirect, LastPostAt: at(-time.Hour)},
		{Id: "ann__me", Name: "ann__me", Type: model.ChannelTypeDirect, LastPostAt: at(-time.Hour)},
		{Id: "bot__me", Name: "bot__me", Type: model.ChannelTypeDirect, LastPostAt: at(-time.Hour)},
		{Id: "gone__me", Name: "gone__me", Type: model.ChannelTypeDirect, LastPostAt: at(-time.Hour)},
		{Id: "me__me", Name: "me__me", Type: model.ChannelTypeDirect, LastPostAt: at(-time.Hour)},
		{Id: "me__old", Name: "me__old", Type: model.ChannelTypeDirect, LastPostAt: at(-240 * time.Hour)},
		{Id: "grp", Name: "x", DisplayName: "bob, me, zoe", Type: model.ChannelTypeGroup, LastPostAt: at(-30 * time.Minute)},
		{Id: "dev", Name: "dev", Type: model.ChannelTypeOpen},
		{Id: "ops", Name: "ops", Type: model.ChannelTypeOpen},
		{Id: "misc", Name: "misc", Type: model.ChannelTypeOpen},
	}
	posts := map[string][]*model.Post{ // newest first, like the API
		"me__peer": {
			{Id: "p3", UserId: "peer", CreateAt: at(-time.Hour), Message: "hello?"},
			{Id: "p2", UserId: "peer", CreateAt: at(-2 * time.Hour), Message: "can you review?"},
			{Id: "p1", UserId: "me", CreateAt: at(-3 * time.Hour), Message: "sent"},
		},
		"ann__me": {
			{Id: "a2", UserId: "me", CreateAt: at(-time.Hour), Message: "done"},
			{Id: "a1", UserId: "ann", CreateAt: at(-2 * time.Hour), Message: "ok?"},
		},
		"bot__me":  {{Id: "b1", UserId: "bot", CreateAt: at(-time.Hour), Message: "build failed"}},
		"gone__me": {{Id: "g1", UserId: "gone", CreateAt: at(-time.Hour), Message: "bye"}},
		"grp": {
			{Id: "j1", UserId: "bob", CreateAt: at(-30 * time.Minute), Message: "lunch?"},
			{Id: "j0", UserId: "zoe", CreateAt: at(-40 * time.Minute), Type: model.PostTypeAddToChannel},
		},
		"dev":  {{Id: "d1", UserId: "ann", CreateAt: at(-5 * time.Hour), Message: "@me thoughts?"}},
		"ops":  {{Id: "o2", UserId: "me", CreateAt: at(-3 * time.Hour), Message: "on it"}, {Id: "o1", UserId: "bob", CreateAt: at(-4 * time.Hour), Message: "@me disk full"}},
		"misc": {{Id: "m1", UserId: "bob", CreateAt: at(-time.Hour), Message: "Hola me"}},
	}
	for id, ps := range posts { // the server always fills it
		for _, p := range ps {
			p.ChannelId = id
		}
	}
	list := func(ps []*model.Post) *model.PostList {
		l := &model.PostList{Posts: map[string]*model.Post{}}
		for _, p := range ps {
			l.Order = append(l.Order, p.Id)
			l.Posts[p.Id] = p
		}
		return l
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/users/me/teams/team/channels", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(chans)
	})
	mux.HandleFunc("/api/v4/teams/team/posts/search", func(w http.ResponseWriter, r *http.Request) {
		var all []*model.Post
		for _, id := range []string{"dev", "ops", "misc"} {
			for _, p := range posts[id] {
				if p.UserId != "me" {
					all = append(all, p)
				}
			}
		}
		json.NewEncoder(w).Encode(list(all))
	})
	mux.HandleFunc("/api/v4/channels/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v4/channels/"), "/posts")
		ps := posts[id]
		if s := r.URL.Query().Get("since"); s != "" { // GetPostsSince
			since, _ := strconv.ParseInt(s, 10, 64)
			var after []*model.Post
			for _, p := range ps {
				if p.CreateAt >= since {
					after = append(after, p)
				}
			}
			ps = after
		}
		json.NewEncoder(w).Encode(list(ps))
	})
	mux.HandleFunc("/api/v4/users/ids", func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		json.NewDecoder(r.Body).Decode(&ids)
		users := make([]*model.User, 0, len(ids))
		for _, id := range ids {
			users = append(users, &model.User{Id: id, Username: id, IsBot: id == "bot", DeleteAt: map[bool]int64{true: 1}[id == "gone"]})
		}
		json.NewEncoder(w).Encode(users)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &MM{Client: model.NewAPIv4Client(srv.URL), URL: srv.URL, UserID: "me", Username: "me", TeamID: "team", TeamName: "acme"}
}

func TestPending(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	mm := newPendingFake(t, now)

	got, err := mm.Pending(context.Background(), PendingOptions{Now: now, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got {
		names = append(names, p.Channel)
	}
	// Longest waiting first: #dev (-5h), @peer (-2h), the group (-30m).
	if want := "dev|@peer|bob, me, zoe"; strings.Join(names, "|") != want {
		t.Fatalf("pending = %q, want %q", strings.Join(names, "|"), want)
	}

	dev, peer := got[0], got[1]
	if !dev.Mention || dev.Count != 1 || dev.Messages[0].Author != "@ann" {
		t.Errorf("#dev = %+v, want a mention by @ann", dev)
	}
	if peer.Mention || peer.Count != 2 || peer.WaitingSince != now.Add(-2*time.Hour).UnixMilli() {
		t.Errorf("@peer = %+v, want a DM with 2 unanswered since -2h", peer)
	}
	// Limit keeps the newest unanswered message; the permalink points at it.
	if len(peer.Messages) != 1 || peer.Messages[0].Text != "hello?" || !strings.HasSuffix(peer.Permalink, "/acme/pl/p3") {
		t.Errorf("@peer messages = %+v, permalink %q; want only \"hello?\" and its permalink", peer.Messages, peer.Permalink)
	}
	if got[2].Count != 1 {
		t.Errorf("group = %+v, want 1 unanswered (the system post is not a message)", got[2])
	}

	older, err := mm.Pending(context.Background(), PendingOptions{Now: now, Older: 3 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 1 || older[0].Channel != "dev" {
		t.Errorf("--older 3h = %+v, want only #dev", older)
	}
}
