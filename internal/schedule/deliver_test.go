package schedule

import (
	"errors"
	"fmt"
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
	out, err := Deliver(now, func(it Item) error { sent = append(sent, it.Message); return nil })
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
	out, err := Deliver(now, func(it Item) error {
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
			_, err := Deliver(now, func(it Item) error {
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
