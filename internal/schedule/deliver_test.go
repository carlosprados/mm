package schedule

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// useTempStore points the store at a fresh directory for this test.
func useTempStore(t *testing.T, items ...Item) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := (&Store{Items: items}).Save(); err != nil {
		t.Fatal(err)
	}
}

func TestDeliverOrderAndRemoval(t *testing.T) {
	now := time.Now()
	at := now.Add(-time.Minute)
	useTempStore(t,
		Item{ID: "later", ChannelID: "c", Message: "4", At: now.Add(-30 * time.Second)},
		Item{ID: "a", ChannelID: "c", Message: "1", At: at},
		Item{ID: "b", ChannelID: "c", Message: "2", At: at},
		Item{ID: "c", ChannelID: "c", Message: "3", At: at},
		Item{ID: "future", ChannelID: "c", Message: "x", At: now.Add(time.Hour)},
	)

	var sent []string
	out, err := Deliver(now, 0, func(it Item) error { sent = append(sent, it.Message); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(sent); got != "[1 2 3 4]" {
		t.Errorf("sent %s, want [1 2 3 4]: same-time items keep their scheduling order", got)
	}
	if len(out) != 4 {
		t.Errorf("outcomes = %d, want 4", len(out))
	}
	s, _ := Load()
	if len(s.Items) != 1 || s.Items[0].ID != "future" {
		t.Errorf("store after delivery = %+v, want only the future item", s.Items)
	}
}

func TestDeliverFailureHoldsTheConversation(t *testing.T) {
	now := time.Now()
	at := now.Add(-time.Minute)
	useTempStore(t,
		Item{ID: "a1", ChannelID: "a", Message: "a1", At: at},
		Item{ID: "a2", ChannelID: "a", Message: "a2", At: at},
		Item{ID: "a3", ChannelID: "a", Message: "a3", At: at},
		Item{ID: "b1", ChannelID: "b", Message: "b1", At: at},
	)

	var sent []string
	out, err := Deliver(now, 0, func(it Item) error {
		if it.ID == "a2" {
			return errors.New("boom")
		}
		sent = append(sent, it.ID)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(sent); got != "[a1 b1]" {
		t.Errorf("sent %s, want [a1 b1]: a3 must wait behind the failed a2", got)
	}
	failed := 0
	for _, o := range out {
		if o.Err != nil {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("failed outcomes = %d, want 1", failed)
	}
	s, _ := Load()
	var left []string
	for _, it := range s.Sorted() {
		left = append(left, it.ID)
	}
	if got := fmt.Sprint(left); got != "[a2 a3]" {
		t.Errorf("left %s, want [a2 a3] for the next run", got)
	}
}

func TestDeliverConcurrentRunsSendOnce(t *testing.T) {
	now := time.Now()
	var items []Item
	for i := 0; i < 20; i++ {
		items = append(items, Item{ID: fmt.Sprint(i), ChannelID: "c", Message: "m", At: now.Add(-time.Minute)})
	}
	useTempStore(t, items...)

	var mu sync.Mutex
	count := map[string]int{}
	var wg sync.WaitGroup
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Deliver(now, 0, func(it Item) error {
				mu.Lock()
				count[it.ID]++
				mu.Unlock()
				time.Sleep(time.Millisecond)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(count) != 20 {
		t.Errorf("delivered %d distinct items, want 20", len(count))
	}
	for id, n := range count {
		if n != 1 {
			t.Errorf("item %s sent %d times", id, n)
		}
	}
}

func TestUpdateKeepsConcurrentAdds(t *testing.T) {
	useTempStore(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := Update(func(s *Store) error {
				_, err := s.Add("c", "lbl", "hi", nil, time.Now().Add(time.Hour))
				return err
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s, _ := Load()
	if len(s.Items) != 20 {
		t.Errorf("items = %d, want 20: an Update lost another's change", len(s.Items))
	}
}

func TestDeliverMaxLate(t *testing.T) {
	now := time.Now()
	useTempStore(t,
		Item{ID: "old1", ChannelID: "a", Message: "Buenos días", At: now.Add(-5 * time.Hour)},
		Item{ID: "new1", ChannelID: "a", Message: "and then", At: now.Add(-time.Minute)},
		Item{ID: "ok", ChannelID: "b", Message: "fresh", At: now.Add(-time.Hour)},
	)
	var sent []string
	send := func(it Item) error { sent = append(sent, it.ID); return nil }

	out, err := Deliver(now, 2*time.Hour, send)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(sent); got != "[ok]" {
		t.Errorf("sent %s, want [ok]: old1 expired and new1 must wait behind it", got)
	}
	expired := 0
	for _, o := range out {
		if o.Expired {
			expired++
			if o.Item.ID != "old1" {
				t.Errorf("expired %s, want old1", o.Item.ID)
			}
		}
	}
	if expired != 1 {
		t.Errorf("expired outcomes = %d, want 1", expired)
	}
	s, _ := Load()
	for _, it := range s.Items {
		if it.ID == "old1" && !it.Expired {
			t.Error("old1 not marked expired in the store")
		}
	}

	// The next run reports nothing new: expiry is reported once.
	sent = nil
	out, _ = Deliver(now.Add(time.Minute), 2*time.Hour, send)
	if len(out) != 0 || len(sent) != 0 {
		t.Errorf("second run: outcomes %+v, sent %v; want nothing", out, sent)
	}

	// No limit: everything goes, in order.
	out, _ = Deliver(now.Add(2*time.Minute), 0, send)
	if got := fmt.Sprint(sent); got != "[old1 new1]" {
		t.Errorf("with no limit sent %s, want [old1 new1]", got)
	}
	if s, _ := Load(); len(s.Items) != 0 {
		t.Errorf("store not empty: %+v", s.Items)
	}
}

func TestDeliverNothingDueLeavesStoreUntouched(t *testing.T) {
	useTempStore(t, Item{ID: "f", ChannelID: "c", Message: "later", At: time.Now().Add(time.Hour)})
	p, _ := Path()
	before, _ := os.Stat(p)
	time.Sleep(10 * time.Millisecond)
	if _, err := Deliver(time.Now(), DefaultMaxLate, func(Item) error { t.Error("sent"); return nil }); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(p)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("a run with nothing due rewrote the store")
	}
}
