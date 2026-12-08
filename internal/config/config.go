package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultBaseURL is the Exa API root. EXA_BASE_URL overrides it (proxies, tests).
const DefaultBaseURL = "https://api.exa.ai"

// DefaultProfile is used when neither --config nor EXA_CONFIG names one.
const DefaultProfile = "default"

// profileName keeps a profile a single directory under the config base.
var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Config struct {
	APIKey  string `yaml:"api_key"`
	BaseURL string `yaml:"base_url,omitempty"`

	// OpenMode is set when the config file is readable by group or others.
	OpenMode bool `yaml:"-"`
}

// Validate errors when no API key is configured or when the base URL would
// send the key in clear text to a host other than this machine.
func (c *Config) Validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("API key not set: run 'exa config init' or set EXA_API_KEY (get a key at https://dashboard.exa.ai/api-keys)")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("base URL %q is not an absolute URL (EXA_BASE_URL or base_url)", c.BaseURL)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return fmt.Errorf("base URL %s: plain http is allowed only for localhost; the API key would travel in clear text", c.BaseURL)
		}
	default:
		return fmt.Errorf("base URL %s: scheme must be https", c.BaseURL)
	}
	return nil
}

// ForeignHost returns the base URL's host when it is neither the Exa API nor
// this machine: the API key is sent there.
func (c *Config) ForeignHost() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return ""
	}
	def, _ := url.Parse(DefaultBaseURL)
	if strings.EqualFold(u.Host, def.Host) || loopback(u.Hostname()) {
		return ""
	}
	return u.Host
}

func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// home returns the config dir for a profile. EXA_CLI_HOME overrides the base
// (test escape hatch); the default base is ~/.exa-cli.
func home(profile string) (string, error) {
	base := os.Getenv("EXA_CLI_HOME")
	if base == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(h, ".exa-cli")
	}
	if profile == "" {
		profile = DefaultProfile
	}
	if !profileName.MatchString(profile) {
		return "", fmt.Errorf("invalid profile name %q: use letters, digits, '.', '_' or '-', not starting with '.'", profile)
	}
	return filepath.Join(base, profile), nil
}

// Path returns the config file path for a profile.
func Path(profile string) (string, error) {
	dir, err := home(profile)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads the profile's config file. EXA_API_KEY and EXA_BASE_URL override
// the file values; a missing file is not an error.
func Load(profile string) (*Config, error) {
	cfg := &Config{}
	path, err := Path(profile)
	if err != nil {
		return nil, fmt.Errorf("config.Load: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("config.Load: %w", err)
	}
	if err == nil {
		if e := yaml.Unmarshal(data, cfg); e != nil {
			return nil, fmt.Errorf("config.Load: parse %s: %w", path, e)
		}
		if fi, e := os.Stat(path); e == nil && runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
			cfg.OpenMode = true
		}
	}
	if env := os.Getenv("EXA_API_KEY"); env != "" {
		cfg.APIKey = env
	}
	if env := os.Getenv("EXA_BASE_URL"); env != "" {
		cfg.BaseURL = env
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	return cfg, nil
}

// Save writes the key to ~/.exa-cli/<profile>/config.yaml (dir 0700, file 0600).
func Save(apiKey, profile string) (string, error) {
	path, err := Path(profile)
	if err != nil {
		return "", fmt.Errorf("config.Save: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("config.Save: mkdir: %w", err)
	}
	data, err := yaml.Marshal(Config{APIKey: apiKey})
	if err != nil {
		return "", fmt.Errorf("config.Save: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("config.Save: %w", err)
	}
	// WriteFile and MkdirAll set modes only on create; tighten what was there.
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("config.Save: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("config.Save: %w", err)
	}
	return path, nil
}
