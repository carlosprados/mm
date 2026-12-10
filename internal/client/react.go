package client

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
)

// Emoji names come from model.SystemEmojis, the exact set the server accepts:
// third-party name sets produce reactions the server rejects (404).

var glyphNames = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, len(model.SystemEmojis))
	for name, cp := range model.SystemEmojis {
		g := normalizeGlyph(codepointGlyph(cp))
		// Several names share a glyph (+1, thumbsup): keep the smallest, so the
		// choice is stable across runs.
		if prev, ok := m[g]; g != "" && (!ok || name < prev) {
			m[g] = name
		}
	}
	return m
})

// codepointGlyph turns "1f44d" or "1f468-200d-1f4bb" into the glyph string.
func codepointGlyph(cp string) string {
	var b strings.Builder
	for _, part := range strings.Split(cp, "-") {
		n, err := strconv.ParseInt(part, 16, 32)
		if err != nil {
			return ""
		}
		b.WriteRune(rune(n))
	}
	return b.String()
}

// normalizeGlyph drops variation selector 16, which keyboards add or omit
// at will ("👍" vs "👍️").
func normalizeGlyph(s string) string { return strings.ReplaceAll(s, "️", "") }

// SystemEmojiName maps a glyph ("👍"), a name ("thumbsup") or a name in colons
// (":+1:") to the system emoji name the server accepts. ok is false when the
// input is none of them: it may still be a custom emoji (see EmojiName).
func SystemEmojiName(input string) (name string, ok bool) {
	s := strings.TrimSpace(input)
	if n := strings.Trim(s, ":"); n != "" {
		if _, known := model.SystemEmojis[strings.ToLower(n)]; known {
			return strings.ToLower(n), true
		}
	}
	name, ok = glyphNames()[normalizeGlyph(s)]
	return name, ok
}

// EmojiName resolves input to an emoji name the server accepts: a system emoji
// (glyph or name), or the name of a custom emoji that exists on this server.
func (mm *MM) EmojiName(ctx context.Context, input string) (string, error) {
	if name, ok := SystemEmojiName(input); ok {
		return name, nil
	}
	name := strings.ToLower(strings.Trim(strings.TrimSpace(input), ":"))
	if name == "" {
		return "", fmt.Errorf("no emoji given")
	}
	if _, resp, err := mm.Client.GetEmojiByName(ctx, name); err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound || !model.IsValidAlphaNumHyphenUnderscorePlus(name) {
			return "", fmt.Errorf("unknown emoji %q: use a glyph (👍), a name (thumbsup, +1) or a custom emoji of the server", input)
		}
		return "", fmt.Errorf("could not check emoji %q: %w", input, err)
	}
	return name, nil
}

// Unreact removes the user's own reaction from a post.
func (mm *MM) Unreact(ctx context.Context, postID, emojiName string) error {
	_, err := mm.Client.DeleteReaction(ctx, &model.Reaction{
		UserId:    mm.UserID,
		PostId:    postID,
		EmojiName: emojiName,
	})
	if err != nil {
		return fmt.Errorf("could not remove reaction: %w", err)
	}
	return nil
}

// LastPostFromOthers returns the ID of the most recent post in the channel
// written by someone else (system posts skipped): what "react to Alex's
// message" means without a post ID.
func (mm *MM) LastPostFromOthers(ctx context.Context, channelID string) (string, error) {
	list, _, err := mm.Client.GetPostsForChannel(ctx, channelID, 0, ownPostScanWindow, "", false, false)
	if err != nil {
		return "", fmt.Errorf("could not fetch posts: %w", err)
	}
	for _, id := range list.Order { // newest first
		p := list.Posts[id]
		if p != nil && p.UserId != mm.UserID && !p.IsSystemMessage() {
			return p.Id, nil
		}
	}
	return "", fmt.Errorf("no message from anyone else in the last %d posts", ownPostScanWindow)
}

// ReactOptions says what to react with and to which post: PostRef (an ID or a
// permalink) wins; otherwise the latest message from someone else in Target.
type ReactOptions struct {
	Emoji   string
	PostRef string
	Target  Target
	Remove  bool
}

// ReactResult reports what was reacted to, so the caller can show it.
type ReactResult struct {
	Emoji   string // resolved name, no colons
	Message Message
}

// ReactTo adds (or with Remove, removes) the user's reaction. Shared by the
// CLI and the MCP server (parity rule).
func (mm *MM) ReactTo(ctx context.Context, o ReactOptions) (ReactResult, error) {
	emoji, err := mm.EmojiName(ctx, o.Emoji)
	if err != nil {
		return ReactResult{}, err
	}
	var postID string
	if o.PostRef != "" {
		postID, err = ParsePostRef(o.PostRef)
	} else {
		var channelID string
		if channelID, err = mm.ResolveChannelID(ctx, o.Target); err == nil {
			postID, err = mm.LastPostFromOthers(ctx, channelID)
		}
	}
	if err != nil {
		return ReactResult{}, err
	}
	msg, err := mm.GetMessage(ctx, postID)
	if err != nil {
		return ReactResult{}, err
	}
	if o.Remove {
		err = mm.Unreact(ctx, postID, emoji)
	} else {
		err = mm.React(ctx, postID, emoji)
	}
	if err != nil {
		return ReactResult{}, err
	}
	return ReactResult{Emoji: emoji, Message: msg}, nil
}

// EmojiGlyph renders an emoji name for a terminal: the glyph of a system
// emoji, ":name:" for anything else (a custom emoji has no glyph).
func EmojiGlyph(name string) string {
	if cp, ok := model.SystemEmojis[name]; ok {
		if g := codepointGlyph(cp); g != "" {
			return g
		}
	}
	return ":" + name + ":"
}
