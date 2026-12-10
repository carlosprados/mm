package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func addWithFiles(t *testing.T, files ...string) Item {
	t.Helper()
	var it Item
	err := Update(func(s *Store) error {
		var err error
		it, err = s.Add("c", "@alex", "", files, time.Now().Add(time.Hour))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestAddCopiesAttachments(t *testing.T) {
	useTempStore(t)
	src := t.TempDir()
	a := writeFile(t, src, "report.pdf", "v1")
	b := writeFile(t, filepath.Join(src), "notes.txt", "n")

	it := addWithFiles(t, a, b)
	if len(it.Files) != 2 {
		t.Fatalf("files = %v", it.Files)
	}
	// The originals can change or vanish: the copies are what gets sent.
	_ = os.WriteFile(a, []byte("v2"), 0o644)
	_ = os.Remove(b)
	for i, want := range []string{"v1", "n"} {
		got, err := os.ReadFile(it.Files[i])
		if err != nil || string(got) != want {
			t.Errorf("copy %d = %q, %v; want %q", i, got, err, want)
		}
	}
	if filepath.Base(it.Files[0]) != "report.pdf" || filepath.Base(it.Files[1]) != "notes.txt" {
		t.Errorf("copies must keep name and order: %v", it.Files)
	}
	base, _ := FilesDir()
	if !strings.HasPrefix(it.Files[0], filepath.Join(base, it.ID)) {
		t.Errorf("copy %s outside %s", it.Files[0], filepath.Join(base, it.ID))
	}
}

func TestAddRejectsBadAttachments(t *testing.T) {
	useTempStore(t)
	src := t.TempDir()
	empty := writeFile(t, src, "empty.txt", "")
	ok := writeFile(t, src, "ok.txt", "x")
	many := make([]string, MaxFiles+1)
	for i := range many {
		many[i] = ok
	}
	cases := map[string][]string{
		"empty file": {empty},
		"directory":  {src},
		"missing":    {filepath.Join(src, "nope")},
		"too many":   many,
		"one bad":    {ok, empty},
	}
	for name, files := range cases {
		err := Update(func(s *Store) error {
			_, err := s.Add("c", "l", "hi", files, time.Now().Add(time.Hour))
			return err
		})
		if err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	base, _ := FilesDir()
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Errorf("rejected adds left copies behind: %v", entries)
	}
	s, _ := Load()
	if len(s.Items) != 0 {
		t.Errorf("rejected adds stored items: %+v", s.Items)
	}
}

func TestUpdateFailureDropsNewCopies(t *testing.T) {
	useTempStore(t)
	f := writeFile(t, t.TempDir(), "a.txt", "x")
	err := Update(func(s *Store) error {
		if _, err := s.Add("c", "l", "", []string{f}, time.Now().Add(time.Hour)); err != nil {
			return err
		}
		return errors.New("later step failed")
	})
	if err == nil {
		t.Fatal("want error")
	}
	base, _ := FilesDir()
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Errorf("copies of an unsaved item left behind: %v", entries)
	}
}

func TestDeliverAndCancelCleanUpCopies(t *testing.T) {
	useTempStore(t)
	src := t.TempDir()
	sent := addWithFiles(t, writeFile(t, src, "a.txt", "a"))
	failing := addWithFiles(t, writeFile(t, src, "b.txt", "b"))
	cancelled := addWithFiles(t, writeFile(t, src, "c.txt", "c"))
	_ = failing

	// Make sent and failing due; failing goes to another channel and errors.
	_ = Update(func(s *Store) error {
		for i := range s.Items {
			if s.Items[i].ID != cancelled.ID {
				s.Items[i].At = time.Now().Add(-time.Minute)
			}
			if s.Items[i].ID == failing.ID {
				s.Items[i].ChannelID = "other"
			}
		}
		return nil
	})
	var gotFiles []string
	_, err := Deliver(time.Now(), 0, func(it Item) error {
		if it.ID == failing.ID {
			return errors.New("boom")
		}
		gotFiles = it.Files
		for _, f := range it.Files {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("file to send missing: %v", err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotFiles) != 1 || filepath.Base(gotFiles[0]) != "a.txt" {
		t.Errorf("send got files %v", gotFiles)
	}
	if err := Cancel(cancelled.ID); err != nil {
		t.Fatal(err)
	}

	base, _ := FilesDir()
	exists := func(id string) bool { _, err := os.Stat(filepath.Join(base, id)); return err == nil }
	if exists(sent.ID) {
		t.Error("copies of a sent message were kept")
	}
	if !exists(failing.ID) {
		t.Error("copies of a failed message were removed; the retry needs them")
	}
	if exists(cancelled.ID) {
		t.Error("copies of a cancelled message were kept")
	}
}

func TestRemoveFilesNeverEmptiesTheBase(t *testing.T) {
	useTempStore(t)
	it := addWithFiles(t, writeFile(t, t.TempDir(), "a.txt", "a"))
	if err := removeFiles(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(it.Files[0]); err != nil {
		t.Errorf("removeFiles(\"\") deleted other copies: %v", err)
	}
}
