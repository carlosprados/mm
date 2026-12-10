package schedule

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// FilesDir is where attachment copies of scheduled messages are kept:
// $XDG_DATA_HOME/mm/scheduled, falling back to ~/.local/share/mm/scheduled.
// Each message has its own <id> directory, removed once it is sent or cancelled.
func FilesDir() (string, error) {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "mm", "scheduled"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not resolve home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "mm", "scheduled"), nil
}

// copyFiles copies the attachments of item id into FilesDir()/<id>/<n>/<name>,
// keeping each file's base name (it is the name the upload shows) and its
// order. On any error nothing is left behind.
func copyFiles(id string, paths []string) ([]string, error) {
	base, err := FilesDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, id)
	out := make([]string, 0, len(paths))
	for i, p := range paths {
		dst := filepath.Join(dir, strconv.Itoa(i), filepath.Base(p))
		if err := copyFile(p, dst); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		out = append(out, dst)
	}
	return out, nil
}

func copyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("could not read %s: %w", src, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, not a file", src)
	}
	if info.Size() == 0 {
		return fmt.Errorf("%s is empty (Mattermost rejects empty files)", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("could not read %s: %w", src, err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(dst), err)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("could not copy %s: %w", src, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("could not copy %s: %w", src, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("could not copy %s: %w", src, err)
	}
	return nil
}

// removeFiles deletes the attachment copies of item id, if any.
func removeFiles(id string) error {
	if id == "" {
		return nil // never the whole directory
	}
	base, err := FilesDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(base, id))
}
