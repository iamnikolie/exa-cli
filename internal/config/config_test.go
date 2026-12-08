package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateBaseURL(t *testing.T) {
	cases := []struct {
		url string
		ok  bool
	}{
		{"https://api.exa.ai", true},
		{"https://proxy.example.com/exa", true},
		{"http://127.0.0.1:8080", true},
		{"http://localhost:8080", true},
		{"http://[::1]:8080", true},
		{"http://api.exa.ai", false},
		{"http://proxy.example.com", false},
		{"ftp://api.exa.ai", false},
		{"api.exa.ai", false},
		{"", false},
	}
	for _, c := range cases {
		err := (&Config{APIKey: "k", BaseURL: c.url}).Validate()
		if (err == nil) != c.ok {
			t.Errorf("%q: err = %v, want ok=%v", c.url, err, c.ok)
		}
	}
}

func TestForeignHost(t *testing.T) {
	for url, want := range map[string]string{
		"https://api.exa.ai":         "",
		"https://API.exa.ai/":        "",
		"http://127.0.0.1:9":         "",
		"https://proxy.example.com/": "proxy.example.com",
	} {
		if got := (&Config{BaseURL: url}).ForeignHost(); got != want {
			t.Errorf("%s: got %q, want %q", url, got, want)
		}
	}
}

func TestProfileNameStaysUnderHome(t *testing.T) {
	t.Setenv("EXA_CLI_HOME", t.TempDir())
	for _, bad := range []string{"..", "../x", "a/b", ".hidden", "/abs", `a\b`} {
		if _, err := Path(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
		if _, err := Save("k", bad); err == nil {
			t.Errorf("%q: Save wrote outside the config home", bad)
		}
	}
	for _, good := range []string{"default", "work", "team-2", "a.b_c"} {
		if _, err := Path(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}

func TestSaveTightensExistingModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	home := t.TempDir()
	t.Setenv("EXA_CLI_HOME", home)
	t.Setenv("EXA_API_KEY", "")
	dir := filepath.Join(home, "default")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("api_key: old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o755)
	os.Chmod(path, 0o644)

	c, err := Load("default")
	if err != nil || !c.OpenMode {
		t.Fatalf("want OpenMode on a 0644 file, got %+v %v", c, err)
	}
	if _, err := Save("new", "default"); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{dir: 0o700, path: 0o600} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", p, got, want)
		}
	}
	c, err = Load("default")
	if err != nil || c.OpenMode || !strings.EqualFold(c.APIKey, "new") {
		t.Fatalf("after Save: %+v %v", c, err)
	}
}
