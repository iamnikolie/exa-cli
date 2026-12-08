package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTermWriterDropsControlCharacters(t *testing.T) {
	var b bytes.Buffer
	w := newTermWriter(&b)
	in := "Title\x1b]0;owned\x07 and \x1b[2J\r\nline\ttab \u009b31m é ✓\x7f\xff\n"
	if n, err := w.Write([]byte(in)); err != nil || n != len(in) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got, want := b.String(), "Title]0;owned and [2J\nline\ttab 31m é ✓\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTermWriterKeepsRunesSplitAcrossWrites(t *testing.T) {
	var b bytes.Buffer
	w := newTermWriter(&b)
	s := []byte("a✓b\u009bc") // ✓ is 3 bytes, U+009B is 2
	for i := range s {
		w.Write(s[i : i+1])
	}
	if got := b.String(); got != "a✓bc" {
		t.Fatalf("got %q", got)
	}
}

func TestBaseURLGuards(t *testing.T) {
	home := t.TempDir()
	t.Setenv("EXA_CLI_HOME", home)
	t.Setenv("EXA_API_KEY", "test-key")

	t.Setenv("EXA_BASE_URL", "http://proxy.example.com")
	if _, _, err := execCLI(t, "api", "GET", "/x"); err == nil || !strings.Contains(err.Error(), "clear text") {
		t.Fatalf("plain http to a remote host: want refusal, got %v", err)
	}

	t.Setenv("EXA_BASE_URL", "https://proxy.invalid")
	_, errOut, _ := execCLI(t, "api", "GET", "/x", "--timeout", "2s")
	if !strings.Contains(errOut, "the API key is sent to proxy.invalid") {
		t.Fatalf("no notice for a foreign host: %q", errOut)
	}
}

func TestOpenConfigFileWarnsAndBadProfileFails(t *testing.T) {
	_, _, calls, err := run(t, "{}", "--config", "../outside", "api", "GET", "/x")
	if err == nil || !strings.Contains(err.Error(), "invalid profile name") || len(calls) != 0 {
		t.Fatalf("bad profile: err=%v calls=%d", err, len(calls))
	}

	home := t.TempDir()
	dir := filepath.Join(home, "default")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("api_key: k\n"), 0o644)
	os.Chmod(filepath.Join(dir, "config.yaml"), 0o644)
	t.Setenv("EXA_CLI_HOME", home)
	t.Setenv("EXA_API_KEY", "")
	t.Setenv("EXA_BASE_URL", "http://127.0.0.1:1")
	_, errOut, _ := execCLI(t, "api", "GET", "/x", "--timeout", "1s")
	if !strings.Contains(errOut, "readable by other users") {
		t.Fatalf("no warning for a 0644 config: %q", errOut)
	}
}

// execCLI runs the CLI with the environment the test set, no fake server.
func execCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	resetFlags(rootCmd)
	var out, errb bytes.Buffer
	stdout, stderr = &out, &errb
	defer func() { stdout, stderr = os.Stdout, os.Stderr }()
	rootCmd.SetArgs(args)
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&errb)
	err := rootCmd.Execute()
	return out.String(), errb.String(), err
}
