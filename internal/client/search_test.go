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

func TestBuildSearchTerms(t *testing.T) {
	resolve := func(s string) string {
		if s == "ana" {
			return "ana.lopez" // an alias
		}
		return s
	}
	tests := []struct {
		name    string
		in      SearchOptions
		want    string
		wantErr string
	}{
		{"text only", SearchOptions{Terms: "  despliegue  "}, "despliegue", ""},
		{"all filters, aliases resolved, @ and # dropped",
			SearchOptions{Terms: `"release notes"`, From: "@ana", Channel: "#dev", After: "2026-12-01", Before: "2026-12-31"},
			`"release notes" from:ana.lopez in:dev after:2026-12-01 before:2026-12-31`, ""},
		{"DM target", SearchOptions{User: "ana", On: "2026-12-03"}, "in:@ana.lopez on:2026-12-03", ""},
		{"filter without text", SearchOptions{From: "bob"}, "from:bob", ""},
		{"nothing", SearchOptions{Terms: "   "}, "", "nothing to search"},
		{"channel and user", SearchOptions{Terms: "x", Channel: "dev", User: "bob"}, "", "at most one"},
		{"bad date", SearchOptions{Terms: "x", After: "03/12/2026"}, "", `invalid after date "03/12/2026"`},
		{"impossible date", SearchOptions{Terms: "x", On: "2026-02-30"}, "", "invalid on date"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildSearchTerms(tt.in, resolve)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSearch checks what reaches the server and how results come back:
// newest first whatever the server order, cut to the limit, every channel
// named the way -c/-u accept it (a DM with yourself included) and a permalink.
func TestSearch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // no aliases on disk

	posts := []*model.Post{ // deliberately not in date order
		{Id: "p1", UserId: "ann", ChannelId: "dev", CreateAt: 100, Message: "old"},
		{Id: "p3", UserId: "me", ChannelId: "me__me", CreateAt: 300, Message: "note to self"},
		{Id: "p2", UserId: "ann", ChannelId: "ann__me", CreateAt: 200, Message: "dm"},
		{Id: "p4", UserId: "bob", ChannelId: "grp", CreateAt: 50, Message: "oldest, beyond the limit"},
	}
	chans := map[string]*model.Channel{
		"dev":     {Id: "dev", Name: "dev", Type: model.ChannelTypeOpen},
		"me__me":  {Id: "me__me", Name: "me__me", Type: model.ChannelTypeDirect},
		"ann__me": {Id: "ann__me", Name: "ann__me", Type: model.ChannelTypeDirect},
		"grp":     {Id: "grp", Name: "x", DisplayName: "ann, bob", Type: model.ChannelTypeGroup},
	}

	var sent model.SearchParameter
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/teams/team/posts/search", func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&sent)
		list := &model.PostList{Posts: map[string]*model.Post{}}
		for _, p := range posts {
			list.Order = append(list.Order, p.Id)
			list.Posts[p.Id] = p
		}
		json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/api/v4/channels/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(chans[strings.TrimPrefix(r.URL.Path, "/api/v4/channels/")])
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
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mm := &MM{Client: model.NewAPIv4Client(srv.URL), URL: srv.URL + "/", UserID: "me", TeamID: "team", TeamName: "acme"}

	hits, err := mm.Search(context.Background(), SearchOptions{Terms: "x", From: "ann", Limit: 3})
	if err != nil {
		t.Fatal(err)
	}

	if sent.Terms == nil || *sent.Terms != "x from:ann" {
		t.Errorf("terms sent = %v, want \"x from:ann\"", sent.Terms)
	}
	if sent.PerPage == nil || *sent.PerPage != 3 {
		t.Errorf("per_page sent = %v, want 3", sent.PerPage)
	}
	if _, off := time.Now().Zone(); sent.TimeZoneOffset == nil || *sent.TimeZoneOffset != off {
		t.Errorf("time_zone_offset sent = %v, want the local offset %d", sent.TimeZoneOffset, off)
	}

	var got []string
	for _, h := range hits {
		got = append(got, h.ID+"@"+h.Channel)
	}
	if want := "p3@@me|p2@@ann|p1@dev"; strings.Join(got, "|") != want {
		t.Errorf("hits = %q, want %q", strings.Join(got, "|"), want)
	}
	if h := hits[0]; !h.Own || h.Permalink != srv.URL+"/acme/pl/p3" {
		t.Errorf("first hit own=%v permalink=%q, want own and %s/acme/pl/p3", h.Own, h.Permalink, srv.URL)
	}
}

func TestPermalinkWithoutTeam(t *testing.T) {
	mm := &MM{URL: "https://chat.example.com"}
	if got, want := mm.Permalink("abc"), "https://chat.example.com/_redirect/pl/abc"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
