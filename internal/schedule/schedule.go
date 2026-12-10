// Package schedule persists messages to be delivered later. Because this
// Mattermost server has no scheduled-posts license, delivery is done by mm
// itself, not the server: Deliver sends what is due, and it is run by
// `mm schedule run` (from a systemd timer, cron or a loop), by the TUI's
// delivery loop and by the MCP server. The store is the shared source of truth
// for all of them; every change goes through Update, under a file lock, so
// concurrent mm processes neither lose an edit nor send a message twice.
package schedule

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Item is one pending message.
type Item struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
	Label     string `json:"label"` // human target, e.g. "dev-backend" or "@alex"
	Message   string `json:"message"`
	// Files are the attachments: copies taken at schedule time and kept under
	// FilesDir()/<id>, so moving or deleting the originals changes nothing.
	Files []string  `json:"files,omitempty"`
	At    time.Time `json:"at"`
	// Expired is set when delivery found it more than the allowed lateness
	// overdue: it is kept, unsent, until cancelled or sent with no limit.
	Expired bool `json:"expired,omitempty"`
}

// MaxFiles mirrors the Mattermost limit on attachments per post (the same
// value as client.MaxFilesPerPost; client imports this package).
const MaxFiles = 10

// Store is the on-disk set of pending scheduled messages.
type Store struct {
	Items []Item `json:"items"`
}

// Path honors $XDG_CONFIG_HOME, falling back to $HOME/.config/mm/scheduled.json.
func Path() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "mm", "scheduled.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "mm", "scheduled.json"), nil
}

// Load returns the store, or an empty (non-nil) store if no file exists.
func Load() (*Store, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Store{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read scheduled %s: %w", p, err)
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("could not parse scheduled %s: %w", p, err)
	}
	return &s, nil
}

// Save writes the store with mode 0600 (message bodies may be private). It
// writes a temporary file and renames it, so a crash never leaves a truncated
// store. Callers that load-modify-save should use Update instead.
func (s *Store) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("could not create config dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode scheduled: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("could not write scheduled %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("could not write scheduled %s: %w", p, err)
	}
	return nil
}

// Update loads the store under an exclusive file lock, applies fn and saves the
// result if fn succeeds. The lock is held across processes (CLI, TUI, MCP,
// `mm schedule run`), so no change is lost and no item is delivered twice.
func Update(fn func(*Store) error) error {
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	s, err := Load()
	if err != nil {
		return err
	}
	before := map[string]bool{}
	for _, it := range s.Items {
		before[it.ID] = true
	}
	err = fn(s)
	if err == nil {
		err = s.Save()
	}
	if err != nil {
		// Drop the attachment copies of items added by fn, which are not saved.
		for _, it := range s.Items {
			if !before[it.ID] {
				_ = removeFiles(it.ID)
			}
		}
	}
	return err
}

// lock takes the store's lock file (scheduled.json.lock), creating it if needed.
func lock() (func(), error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return nil, fmt.Errorf("could not create config dir: %w", err)
	}
	f, err := os.OpenFile(p+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("could not open schedule lock: %w", err)
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("could not lock the schedule: %w", err)
	}
	return func() { _ = unlockFile(f); f.Close() }, nil
}

// DefaultMaxLate is how overdue a message may be and still go out: past it,
// Deliver holds it as expired instead of sending it hours late (a "good
// morning" at 6 pm because the machine was off in the morning).
const DefaultMaxLate = 2 * time.Hour

// Outcome is the result of trying to deliver one due item.
type Outcome struct {
	Item    Item
	Err     error // nil when sent; the item then left the store
	Expired bool  // not sent: more than maxLate overdue; it stays, marked expired
}

// Deliver sends every item due at now with send, oldest first and, for equal
// times, in the order they were scheduled. Each sent item is removed and the
// store saved before the next send, so a crash never sends a message twice.
//
// An item more than maxLate overdue is not sent: it stays in the store marked
// Expired (reported once, the run that marks it) until it is cancelled, or
// sent anyway by a run with maxLate 0 (no limit).
//
// A failed or expired item holds back the later items for the same channel,
// so a conversation never arrives out of order or with a gap; they wait (and in
// time expire) behind it. Outcomes list what was sent, failed or expired.
func Deliver(now time.Time, maxLate time.Duration, send func(Item) error) ([]Outcome, error) {
	// Cheap check without the lock: a timer runs this every minute, and most
	// runs have nothing due, so they should neither lock nor rewrite the store.
	if s, err := Load(); err != nil || len(s.Due(now)) == 0 {
		return nil, err
	}
	var out []Outcome
	err := Update(func(s *Store) error {
		blocked := map[string]bool{}
		for _, it := range s.Due(now) {
			late := maxLate > 0 && now.Sub(it.At) > maxLate
			if late && !it.Expired {
				s.markExpired(it.ID)
				it.Expired = true
				out = append(out, Outcome{Item: it, Expired: true})
			}
			if late || blocked[it.ChannelID] {
				blocked[it.ChannelID] = true
				continue
			}
			if err := send(it); err != nil {
				blocked[it.ChannelID] = true
				out = append(out, Outcome{Item: it, Err: err})
				continue
			}
			out = append(out, Outcome{Item: it})
			if err := s.Remove(it.ID); err != nil {
				return err
			}
			if err := s.Save(); err != nil {
				return fmt.Errorf("sent %s but could not save the schedule: %w", it.ID, err)
			}
			_ = removeFiles(it.ID) // sent: the copies are no longer needed
		}
		return nil
	})
	return out, err
}

func (s *Store) markExpired(id string) {
	for i := range s.Items {
		if s.Items[i].ID == id {
			s.Items[i].Expired = true
		}
	}
}

// Add appends a pending message. channelID is the resolved delivery target;
// label is the human-friendly target shown in listings. files are local paths
// to attach: they are copied now into FilesDir()/<id>, so the message goes out
// with the files as they were when it was scheduled. A message body is
// optional when there is at least one file (same rule as `mm send -f`).
func (s *Store) Add(channelID, label, message string, files []string, at time.Time) (Item, error) {
	if channelID == "" {
		return Item{}, fmt.Errorf("channel is required")
	}
	if strings.TrimSpace(message) == "" && len(files) == 0 {
		return Item{}, fmt.Errorf("message is required")
	}
	if len(files) > MaxFiles {
		return Item{}, fmt.Errorf("too many files: %d (Mattermost allows %d per message)", len(files), MaxFiles)
	}
	if !at.After(time.Now()) {
		return Item{}, fmt.Errorf("scheduled time must be in the future")
	}
	it := Item{ID: newID(), ChannelID: channelID, Label: label, Message: message, At: at}
	if len(files) > 0 {
		copies, err := copyFiles(it.ID, files)
		if err != nil {
			return Item{}, err
		}
		it.Files = copies
	}
	s.Items = append(s.Items, it)
	return it, nil
}

// Cancel removes a scheduled message and its attachment copies.
func Cancel(id string) error {
	if err := Update(func(s *Store) error { return s.Remove(id) }); err != nil {
		return err
	}
	return removeFiles(id)
}

// Remove deletes an item by ID; errors if not found.
func (s *Store) Remove(id string) error {
	for i, it := range s.Items {
		if it.ID == id {
			s.Items = append(s.Items[:i], s.Items[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("scheduled message %q not found", id)
}

// Due returns items whose delivery time has arrived (At <= now), in delivery
// order (see Sorted).
func (s *Store) Due(now time.Time) []Item {
	var due []Item
	for _, it := range s.Sorted() {
		if !it.At.After(now) {
			due = append(due, it)
		}
	}
	return due
}

// Sorted returns the items ordered by delivery time; items due at the same time
// keep the order they were scheduled in.
func (s *Store) Sorted() []Item {
	out := make([]Item, len(s.Items))
	copy(out, s.Items)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
