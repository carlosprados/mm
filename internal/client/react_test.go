package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSystemEmojiName(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"thumbsup", "thumbsup", true},
		{":+1:", "+1", true},
		{"EYES", "eyes", true},
		{"👍", "+1", true},     // several names: the smallest, stable
		{"❤️", "heart", true}, // with variation selector 16
		{"❤", "heart", true},  // without it
		{"👍🏻", "+1_light_skin_tone", true},
		{"party_parrot", "", false}, // maybe custom: not a system emoji
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := SystemEmojiName(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("SystemEmojiName(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

// reactFake serves a DM "dm" whose newest post is mine, then a system post,
// then peer's "can you review?"; a custom emoji "party_parrot"; and records
// the reactions saved and deleted.
func newReactFake(t *testing.T, saved, deleted *[]string) *MM {
	t.Helper()
	posts := []*model.Post{ // newest first
		{Id: "p3", UserId: "me", ChannelId: "dm", Message: "mine"},
		{Id: "p2", UserId: "peer", ChannelId: "dm", Type: model.PostTypeJoinChannel},
		{Id: "p1", UserId: "peer", ChannelId: "dm", Message: "can you review?"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/channels/dm/posts", func(w http.ResponseWriter, r *http.Request) {
		l := &model.PostList{Posts: map[string]*model.Post{}}
		for _, p := range posts {
			l.Order = append(l.Order, p.Id)
			l.Posts[p.Id] = p
		}
		json.NewEncoder(w).Encode(l)
	})
	mux.HandleFunc("/api/v4/teams/team/channels/name/dev", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(&model.Channel{Id: "dm", Name: "dev"})
	})
	mux.HandleFunc("/api/v4/posts/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v4/posts/")
		for _, p := range posts {
			if p.Id == id {
				json.NewEncoder(w).Encode(p)
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/v4/users/ids", func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		json.NewDecoder(r.Body).Decode(&ids)
		users := make([]*model.User, 0, len(ids))
		for _, id := range ids {
			users = append(users, &model.User{Id: id, Username: id})
		}
		json.NewEncoder(w).Encode(users)
	})
	mux.HandleFunc("/api/v4/emoji/name/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/party_parrot") {
			json.NewEncoder(w).Encode(&model.Emoji{Id: "e1", Name: "party_parrot"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(&model.AppError{Id: "not_found", StatusCode: http.StatusNotFound})
	})
	mux.HandleFunc("/api/v4/reactions", func(w http.ResponseWriter, r *http.Request) {
		var re model.Reaction
		json.NewDecoder(r.Body).Decode(&re)
		*saved = append(*saved, re.PostId+":"+re.EmojiName)
		json.NewEncoder(w).Encode(&re)
	})
	mux.HandleFunc("/api/v4/users/me/posts/", func(w http.ResponseWriter, r *http.Request) {
		// DELETE /users/{user}/posts/{post}/reactions/{emoji}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v4/users/me/posts/"), "/")
		*deleted = append(*deleted, parts[0]+":"+parts[2])
		w.Write([]byte(`{"status":"OK"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &MM{Client: model.NewAPIv4Client(srv.URL), UserID: "me", TeamID: "team"}
}

func TestReactTo(t *testing.T) {
	var saved, deleted []string
	mm := newReactFake(t, &saved, &deleted)
	ctx := context.Background()

	// A channel target reacts to the latest message from someone else,
	// skipping my own post and the system post.
	res, err := mm.ReactTo(ctx, ReactOptions{Emoji: "👍", Target: Target{Channel: "dev"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Emoji != "+1" || res.Message.ID != "p1" || res.Message.Author != "@peer" {
		t.Errorf("result = %+v, want +1 on p1 by @peer", res)
	}

	// A bad post ref fails before anything is sent.
	if _, err := mm.ReactTo(ctx, ReactOptions{Emoji: "eyes", PostRef: "p3"}); err == nil || !strings.Contains(err.Error(), "not a post ID") {
		t.Errorf("short post ref: err = %v, want a post ID error", err)
	}

	// An unknown emoji fails before anything is sent.
	before := len(saved)
	if _, err := mm.ReactTo(ctx, ReactOptions{Emoji: "nope_nope", Target: Target{Channel: "dev"}}); err == nil || !strings.Contains(err.Error(), "unknown emoji") {
		t.Errorf("unknown emoji: err = %v", err)
	}
	if len(saved) != before {
		t.Errorf("an unknown emoji still saved a reaction: %v", saved)
	}

	// A custom emoji the server knows is accepted.
	if _, err := mm.ReactTo(ctx, ReactOptions{Emoji: ":party_parrot:", Target: Target{Channel: "dev"}, Remove: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(saved, ",") != "p1:+1" || strings.Join(deleted, ",") != "p1:party_parrot" {
		t.Errorf("saved %v, deleted %v; want [p1:+1] and [p1:party_parrot]", saved, deleted)
	}
}
