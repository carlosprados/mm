package client

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/carlosprados/mm/internal/alias"
)

// DefaultSearchLimit is how many results are returned when no limit is given.
const DefaultSearchLimit = 20

// SearchOptions describes a message search. Terms is free text and may already
// carry Mattermost's own modifiers ("from:", "in:", quotes, -excluded); the
// other fields are appended as modifiers. Dates are YYYY-MM-DD in local time
// and, as in Mattermost, After and Before exclude the day itself.
type SearchOptions struct {
	Terms   string
	From    string // username or alias of the author
	Channel string // channel slug (mutually exclusive with User)
	User    string // username or alias: search the DM with them
	After   string
	Before  string
	On      string
	Limit   int
}

// SearchHit is one matching post with where it was said.
type SearchHit struct {
	Message
	ChannelID string
	// Channel names the conversation the way the other commands target it:
	// the channel slug, or "@username" for a DM; group DMs carry their
	// display name.
	Channel     string
	ChannelType model.ChannelType
	Permalink   string
}

// BuildSearchTerms turns options into the query string the server parses.
// resolve maps aliases to usernames. Pure, so the query shape is testable.
func BuildSearchTerms(o SearchOptions, resolve func(string) string) (string, error) {
	if o.Channel != "" && o.User != "" {
		return "", fmt.Errorf("specify at most one of channel or user")
	}
	var parts []string
	if t := strings.TrimSpace(o.Terms); t != "" {
		parts = append(parts, t)
	}
	if o.From != "" {
		parts = append(parts, "from:"+resolve(strings.TrimPrefix(o.From, "@")))
	}
	if o.Channel != "" {
		parts = append(parts, "in:"+strings.TrimPrefix(o.Channel, "#"))
	}
	if o.User != "" {
		parts = append(parts, "in:@"+resolve(strings.TrimPrefix(o.User, "@")))
	}
	for _, d := range []struct{ name, value string }{
		{"after", o.After}, {"before", o.Before}, {"on", o.On},
	} {
		if d.value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d.value); err != nil {
			return "", fmt.Errorf("invalid %s date %q: expected YYYY-MM-DD", d.name, d.value)
		}
		parts = append(parts, d.name+":"+d.value)
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("nothing to search: give some text or a filter (from, channel, user, date)")
	}
	return strings.Join(parts, " "), nil
}

// Search runs a message search in the configured team (all teams when none is
// set), newest first. Read-only. Shared by the CLI and the MCP server (parity
// rule).
func (mm *MM) Search(ctx context.Context, o SearchOptions) ([]SearchHit, error) {
	store, err := alias.Load()
	if err != nil {
		return nil, err
	}
	terms, err := BuildSearchTerms(o, store.Resolve)
	if err != nil {
		return nil, err
	}
	limit := o.Limit
	if limit <= 0 {
		limit = DefaultSearchLimit
	}
	posts, err := mm.searchPosts(ctx, terms, limit)
	if err != nil {
		return nil, err
	}

	userIDs := make([]string, 0, len(posts))
	channelIDs := make([]string, 0, len(posts))
	for _, p := range posts {
		userIDs = append(userIDs, p.UserId)
		channelIDs = append(channelIDs, p.ChannelId)
	}
	authors, err := mm.ResolveUsernames(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	channels, err := mm.channelLabels(ctx, channelIDs)
	if err != nil {
		return nil, err
	}

	hits := make([]SearchHit, 0, len(posts))
	for _, p := range posts {
		ch := channels[p.ChannelId]
		hits = append(hits, SearchHit{
			Message: Message{
				ID:       p.Id,
				CreateAt: p.CreateAt,
				UserID:   p.UserId,
				Author:   authors[p.UserId],
				Text:     p.Message,
				FileIDs:  p.FileIds,
				Files:    AttachmentsOf(p),
				Own:      p.UserId == mm.UserID,
			},
			ChannelID:   p.ChannelId,
			Channel:     ch.name,
			ChannelType: ch.typ,
			Permalink:   mm.Permalink(p.Id),
		})
	}
	return hits, nil
}

// searchPosts runs a raw server search and returns up to limit posts, newest
// first.
func (mm *MM) searchPosts(ctx context.Context, terms string, limit int) ([]*model.Post, error) {
	_, offset := time.Now().Zone() // seconds east of UTC: dates mean local days
	isOr, page := false, 0
	list, _, err := mm.Client.SearchPostsWithParams(ctx, mm.TeamID, &model.SearchParameter{
		Terms:          &terms,
		IsOrSearch:     &isOr,
		TimeZoneOffset: &offset,
		Page:           &page,
		PerPage:        &limit,
	})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}
	posts := make([]*model.Post, 0, len(list.Order))
	for _, id := range list.Order {
		if p := list.Posts[id]; p != nil {
			posts = append(posts, p)
		}
	}
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].CreateAt > posts[j].CreateAt })
	if len(posts) > limit {
		posts = posts[:limit]
	}
	return posts, nil
}

// Permalink is the post's shareable link, the same one "Copy link" gives and
// ParsePostRef accepts. Without a configured team it uses the server's
// /_redirect/ route, which resolves the team itself.
func (mm *MM) Permalink(postID string) string {
	team := mm.TeamName
	if team == "" {
		team = "_redirect"
	}
	return strings.TrimRight(mm.URL, "/") + "/" + team + "/pl/" + postID
}

type channelLabel struct {
	name string
	typ  model.ChannelType
}

// channelLabels names each channel for output: slug, "@peer" for a DM, display
// name for a group DM.
func (mm *MM) channelLabels(ctx context.Context, ids []string) (map[string]channelLabel, error) {
	out := make(map[string]channelLabel)
	dmPeer := make(map[string]string) // channel ID → peer user ID
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		ch, _, err := mm.Client.GetChannel(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("could not fetch channel %s: %w", id, err)
		}
		label := channelLabel{name: ch.Name, typ: ch.Type}
		switch ch.Type {
		case model.ChannelTypeDirect:
			peer := ch.GetOtherUserIdForDM(mm.UserID)
			if peer == "" { // DM with yourself
				peer = mm.UserID
			}
			dmPeer[id] = peer
		case model.ChannelTypeGroup:
			label.name = ch.DisplayName
		}
		out[id] = label
	}
	if len(dmPeer) == 0 {
		return out, nil
	}
	peers := make([]string, 0, len(dmPeer))
	for _, p := range dmPeer {
		peers = append(peers, p)
	}
	names, err := mm.ResolveUsernames(ctx, peers)
	if err != nil {
		return nil, err
	}
	for id, p := range dmPeer {
		l := out[id]
		l.name = names[p]
		out[id] = l
	}
	return out, nil
}
