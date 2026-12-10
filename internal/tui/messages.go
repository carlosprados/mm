package tui

import (
	"github.com/charmbracelet/bubbles/list"
	"github.com/mattermost/mattermost/server/public/model"

	"github.com/carlosprados/mm/internal/client"
	"github.com/carlosprados/mm/internal/schedule"
)

// --- WebSocket (real-time) ---

// wsConnectedMsg carries a freshly connected WebSocket connection.
type wsConnectedMsg struct {
	ws *client.WSConn
}

// wsEventMsg is one server-pushed event.
type wsEventMsg struct {
	ev *model.WebSocketEvent
}

// wsClosedMsg signals the connection dropped (or failed to open).
type wsClosedMsg struct {
	err error
}

// wsReconnectMsg fires after the reconnect backoff.
type wsReconnectMsg struct{}

// tea.Msg types produced by async commands. The Update loop never blocks on
// the network; every Mattermost call runs inside a tea.Cmd and reports back
// through one of these.

type channelsLoadedMsg struct {
	items []list.Item
}

// channelsReloadMsg requests a sidebar refresh (e.g. after marking a channel read).
type channelsReloadMsg struct{}

// postsLoadedMsg replaces the loaded set (initial open, refresh, after sending).
type postsLoadedMsg struct {
	channelID string
	posts     []postLine // chronological
}

// olderLoadedMsg prepends history fetched by scrolling up.
type olderLoadedMsg struct {
	channelID string
	posts     []postLine
}

// newerLoadedMsg appends messages that arrived live (WebSocket).
type newerLoadedMsg struct {
	channelID string
	posts     []postLine
}

// copiedMsg reports the result of copying a message to the clipboard.
type copiedMsg struct {
	err error
}

// reactedMsg reports the result of adding a reaction.
type reactedMsg struct {
	channelID string
	err       error
}

// attachmentsLoadedMsg carries the channel's attachments for the picker.
type attachmentsLoadedMsg struct {
	files []fileAttachment
	err   error
}

// fileSavedMsg reports where an attachment was saved by the picker.
type fileSavedMsg struct {
	path string
	err  error
}

// imageReadyMsg signals a downloaded image is on disk and ready to render.
type imageReadyMsg struct {
	path string
	err  error
}

// imageClosedMsg fires after the external image viewer (chafa) returns.
type imageClosedMsg struct {
	path string
}

type errMsg struct {
	err error
}

// sentMsg reports that a message was posted to a channel.
type sentMsg struct {
	channelID string
}

// deletedMsg reports that a post was deleted, so the channel can be refreshed.
type deletedMsg struct {
	channelID string
}

// scheduledMsg reports a message was stored for later delivery.
type scheduledMsg struct {
	when string
	err  error
}

// scheduledDeliveredMsg reports one delivery run: what was sent and what failed.
type scheduledDeliveredMsg struct {
	outcomes []schedule.Outcome
	err      error // the run itself failed (store unreadable, lock)
}

// scheduleTickMsg drives the scheduled-message delivery loop.
type scheduleTickMsg struct{}
