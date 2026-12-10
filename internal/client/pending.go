package client

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	// DefaultPendingDays is how far back pending looks when no window is given.
	DefaultPendingDays = 7
	// DefaultPendingLimit is how many unanswered messages are kept per
	// conversation when no limit is given.
	DefaultPendingLimit = 5
	// pendingScanWindow is how many recent posts of a DM are scanned for your
	// last reply.
	pendingScanWindow = 30
	// mentionSearchWindow caps the search hits scanned for @mentions.
	mentionSearchWindow = 100
)

// PendingOptions tunes Pending.
type PendingOptions struct {
	Older time.Duration // only conversations waiting at least this long
	Days  int           // only activity in the last Days days
	Limit int           // unanswered messages kept per conversation
	Now   time.Time     // zero means time.Now(); set by tests
}

// PendingConversation is a conversation where someone is waiting for the user:
// a DM or group DM whose latest messages are not theirs, or a channel where
// they were @mentioned after their last message there.
type PendingConversation struct {
	ChannelID string
	// Channel names it the way the other commands target it: the slug, or
	// "@username" for a DM; group DMs carry their display name.
	Channel string
	Type    model.ChannelType
	Mention bool // a channel @mention (false: a DM or group DM)
	// WaitingSince is the oldest unanswered message (ms since epoch).
	WaitingSince int64
	// Count is how many unanswered messages there are; Messages keeps the
	// newest Limit of them, oldest first. Truncated means the scan window ran
	// out before finding the user's last reply, so there may be more.
	Count     int
	Truncated bool
	Messages  []Message
	Permalink string // of the latest unanswered message
}

// Pending lists the conversations waiting for the user's reply, the longest
// waiting first. Read-only: nothing is marked as read. Shared by the CLI and
// the MCP server (parity rule).
func (mm *MM) Pending(ctx context.Context, o PendingOptions) ([]PendingConversation, error) {
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	days := o.Days
	if days <= 0 {
		days = DefaultPendingDays
	}
	limit := o.Limit
	if limit <= 0 {
		limit = DefaultPendingLimit
	}
	since := now.AddDate(0, 0, -days)

	chans, _, err := mm.Client.GetChannelsForTeamForUser(ctx, mm.TeamID, mm.UserID, false, "")
	if err != nil {
		return nil, fmt.Errorf("could not fetch channels: %w", err)
	}
	dms, err := mm.pendingDMs(ctx, chans, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	mentions, err := mm.pendingMentions(ctx, chans, since)
	if err != nil {
		return nil, err
	}

	var out []PendingConversation
	var authors []string
	for _, c := range append(dms, mentions...) {
		if now.Sub(time.UnixMilli(c.WaitingSince)) < o.Older {
			continue
		}
		if len(c.Messages) > limit {
			c.Messages = c.Messages[len(c.Messages)-limit:]
		}
		for _, m := range c.Messages {
			authors = append(authors, m.UserID)
		}
		out = append(out, c)
	}
	names, err := mm.ResolveUsernames(ctx, authors)
	if err != nil {
		return nil, err
	}
	for i := range out {
		for j := range out[i].Messages {
			out[i].Messages[j].Author = names[out[i].Messages[j].UserID]
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].WaitingSince < out[j].WaitingSince })
	return out, nil
}

// pendingDMs checks every DM and group DM active since the cutoff. A DM with a
// bot, a deactivated user or yourself never waits for you.
func (mm *MM) pendingDMs(ctx context.Context, chans []*model.Channel, cutoff int64) ([]PendingConversation, error) {
	var candidates []*model.Channel
	peerOf := map[string]string{} // DM channel ID → peer user ID
	var peers []string
	for _, ch := range chans {
		if ch.LastPostAt < cutoff {
			continue
		}
		switch ch.Type {
		case model.ChannelTypeDirect:
			peer := ch.GetOtherUserIdForDM(mm.UserID)
			if peer == "" || peer == mm.UserID {
				continue
			}
			peerOf[ch.Id] = peer
			peers = append(peers, peer)
		case model.ChannelTypeGroup:
		default:
			continue
		}
		candidates = append(candidates, ch)
	}

	peerName := map[string]string{}
	if len(peers) > 0 {
		users, _, err := mm.Client.GetUsersByIds(ctx, peers)
		if err != nil {
			return nil, fmt.Errorf("could not resolve DM users: %w", err)
		}
		for _, u := range users {
			if !u.IsBot && u.DeleteAt == 0 {
				peerName[u.Id] = "@" + u.Username
			}
		}
	}

	var out []PendingConversation
	for _, ch := range candidates {
		name := ch.DisplayName
		if peer, ok := peerOf[ch.Id]; ok {
			if name, ok = peerName[peer]; !ok {
				continue // bot or deactivated
			}
		}
		list, _, err := mm.Client.GetPostsForChannel(ctx, ch.Id, 0, pendingScanWindow, "", false, false)
		if err != nil {
			return nil, fmt.Errorf("%s: could not fetch posts: %w", name, err)
		}
		waiting, foundOwn := unanswered(list, mm.UserID)
		if len(waiting) == 0 {
			continue
		}
		out = append(out, mm.pendingFrom(ch, name, false, waiting,
			!foundOwn && len(list.Order) >= pendingScanWindow))
	}
	return out, nil
}

// unanswered walks a newest-first post list back to the user's last post and
// returns what others said after it, oldest first, system posts skipped.
func unanswered(list *model.PostList, me string) (waiting []*model.Post, foundOwn bool) {
	for _, id := range list.Order {
		p := list.Posts[id]
		if p == nil || p.IsSystemMessage() {
			continue
		}
		if p.UserId == me {
			foundOwn = true
			break
		}
		waiting = append(waiting, p)
	}
	for i, j := 0, len(waiting)-1; i < j; i, j = i+1, j-1 {
		waiting[i], waiting[j] = waiting[j], waiting[i]
	}
	return waiting, foundOwn
}

// pendingMentions finds channel posts that @mention the user since the cutoff
// and keeps those newer than the user's last post in that channel. DMs and
// group DMs are left to pendingDMs.
func (mm *MM) pendingMentions(ctx context.Context, chans []*model.Channel, since time.Time) ([]PendingConversation, error) {
	byID := make(map[string]*model.Channel, len(chans))
	for _, ch := range chans {
		byID[ch.Id] = ch
	}
	// after: excludes the day itself, so start the day before.
	terms := "@" + mm.Username + " after:" + since.AddDate(0, 0, -1).Format(time.DateOnly)
	hits, err := mm.searchPosts(ctx, terms, mentionSearchWindow)
	if err != nil {
		return nil, err
	}

	// The search matches the bare word too ("Hi Ana" for @ana): keep real mentions.
	perChannel := map[string][]*model.Post{}
	for _, p := range hits {
		ch := byID[p.ChannelId]
		if ch == nil || ch.Type == model.ChannelTypeDirect || ch.Type == model.ChannelTypeGroup {
			continue
		}
		if p.UserId == mm.UserID || p.CreateAt < since.UnixMilli() || !MentionsUser(p.Message, mm.Username) {
			continue
		}
		perChannel[p.ChannelId] = append(perChannel[p.ChannelId], p)
	}

	var out []PendingConversation
	for chID, posts := range perChannel {
		sort.Slice(posts, func(i, j int) bool { return posts[i].CreateAt < posts[j].CreateAt })
		after, _, err := mm.Client.GetPostsSince(ctx, chID, posts[0].CreateAt, false)
		if err != nil {
			return nil, fmt.Errorf("%s: could not fetch posts: %w", byID[chID].Name, err)
		}
		var lastOwn int64
		for _, p := range after.Posts {
			if p.UserId == mm.UserID && p.DeleteAt == 0 && p.CreateAt > lastOwn {
				lastOwn = p.CreateAt
			}
		}
		var waiting []*model.Post
		for _, p := range posts {
			if p.CreateAt > lastOwn {
				waiting = append(waiting, p)
			}
		}
		if len(waiting) > 0 {
			out = append(out, mm.pendingFrom(byID[chID], byID[chID].Name, true, waiting, false))
		}
	}
	return out, nil
}

func (mm *MM) pendingFrom(ch *model.Channel, name string, mention bool, waiting []*model.Post, truncated bool) PendingConversation {
	msgs := make([]Message, 0, len(waiting))
	for _, p := range waiting {
		msgs = append(msgs, Message{
			ID:       p.Id,
			CreateAt: p.CreateAt,
			UserID:   p.UserId,
			Text:     p.Message,
			FileIDs:  p.FileIds,
			Files:    AttachmentsOf(p),
		})
	}
	return PendingConversation{
		ChannelID:    ch.Id,
		Channel:      name,
		Type:         ch.Type,
		Mention:      mention,
		WaitingSince: waiting[0].CreateAt,
		Count:        len(waiting),
		Truncated:    truncated,
		Messages:     msgs,
		Permalink:    mm.Permalink(waiting[len(waiting)-1].Id),
	}
}

// MentionsUser reports whether text @mentions username the way Mattermost
// does: "@name" not glued to more username characters, so "@ana" is not in
// "@ana.lopez" or "@anas", while trailing dots ("…@ana.") still count.
func MentionsUser(text, username string) bool {
	lower, key := strings.ToLower(text), "@"+strings.ToLower(username)
	for from := 0; ; {
		i := strings.Index(lower[from:], key)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(key)
		from = end
		if start > 0 && isUsernameChar(lower[start-1]) {
			continue
		}
		j := end // trailing dots end a sentence, not the name: "@ana." "@ana..."
		for j < len(lower) && lower[j] == '.' {
			j++
		}
		if j == len(lower) || !isUsernameChar(lower[j]) {
			return true
		}
	}
}

func isUsernameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}

// ParseAge reads a minimum waiting time: Go durations ("90m", "4h") plus whole
// days ("2d"). Empty means no minimum.
func ParseAge(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if d, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(d)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid age %q: use e.g. 30m, 4h or 2d", s)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid age %q: use e.g. 30m, 4h or 2d", s)
	}
	return d, nil
}
