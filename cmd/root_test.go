package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// A runtime error is printed once, prefixed, without the usage; a usage error
// keeps the usage, because there it helps.
func TestRunErrorOutput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MM_URL", "")
	t.Setenv("MM_TOKEN", "")

	var stderr bytes.Buffer
	if code := run([]string{"status", "busy"}, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	out := stderr.String()
	if strings.Count(out, "unknown status") != 1 || !strings.HasPrefix(out, "Error: ") {
		t.Errorf("runtime error should appear once, prefixed: %q", out)
	}
	if strings.Contains(out, "Usage:") {
		t.Errorf("runtime error printed the usage: %q", out)
	}

	// Cobra prints the usage with OutOrStderr: the process stderr unless an
	// output is set, so capture it here.
	stderr.Reset()
	rootCmd.SetOut(&stderr)
	t.Cleanup(func() { rootCmd.SetOut(nil) })
	if code := run([]string{"search", "--no-such-flag"}, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if out := stderr.String(); !strings.Contains(out, "unknown flag") || !strings.Contains(out, "Usage:") {
		t.Errorf("usage error should keep the usage: %q", out)
	}
}
