package bee

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newFakeCLI writes an executable POSIX shell script and returns its path plus
// the path of the argument log. Every invocation appends its arguments to the
// log file referenced by FAKE_LOG.
func newFakeCLI(t *testing.T, body string) (command string, logPath string) {
	t.Helper()
	directory := t.TempDir()
	logPath = filepath.Join(directory, "args.log")
	command = filepath.Join(directory, "bee-cli")
	script := "#!/bin/sh\n" +
		"if [ -n \"$FAKE_LOG\" ]; then printf '%s\\n' \"$*\" >> \"$FAKE_LOG\"; fi\n" +
		body + "\n"
	if err := os.WriteFile(command, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
	t.Setenv("FAKE_LOG", logPath)
	return command, logPath
}

// readArgs returns the logged argument lines.
func readArgs(t *testing.T, logPath string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read args log: %v", err)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// requireArgs fails unless the last logged invocation matches want exactly.
func requireArgs(t *testing.T, logPath string, want ...string) {
	t.Helper()
	lines := readArgs(t, logPath)
	if len(lines) == 0 {
		t.Fatalf("CLI was not invoked; want args %q", want)
	}
	got := lines[len(lines)-1]
	expected := strings.Join(want, " ")
	if got != expected {
		t.Fatalf("CLI args = %q, want %q", got, expected)
	}
}
