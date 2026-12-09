package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ProfileSettings contains opt-in behavior bundled under a user-chosen name.
type ProfileSettings struct {
	ActionLock bool `json:"action_lock"`
}

// Config stores named profiles. Command-line options are applied after these
// settings and therefore always take precedence.
type Config struct {
	Profiles map[string]ProfileSettings `json:"profiles"`
}

// DefaultConfigPath returns the standard per-user configuration path.
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	return filepath.Join(home, ".config", "gh", "extensions", "gh-kamikaze", "config.json"), nil
}

// InitConfig creates a complete configuration populated with the current
// defaults. It never overwrites an existing file.
func InitConfig(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return "", err
		}
	}
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create config directory %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(Config{
		Profiles: map[string]ProfileSettings{
			"default": {ActionLock: false},
		},
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode default configuration: %w", err)
	}
	data = append(data, '\n')

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("configuration already exists at %s; it was not changed", path)
		}
		return "", fmt.Errorf("create config %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("write config %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close config %s: %w", path, err)
	}
	return path, nil
}

// LoadConfig reads the optional user configuration. A missing file means that
// only the built-in "default" profile is available.
func LoadConfig(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return Config{}, err
		}
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{Profiles: map[string]ProfileSettings{}}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]ProfileSettings{}
	}
	for name := range cfg.Profiles {
		if strings.TrimSpace(name) == "" {
			return Config{}, fmt.Errorf("invalid profile name %q in %s", name, path)
		}
	}
	return cfg, nil
}

// ResolveProfile returns the selected profile settings. The default profile
// exists implicitly and may be explicitly populated by config init or edited
// by the user.
func ResolveProfile(name string, profiles map[string]ProfileSettings) (ProfileSettings, error) {
	if name == "" {
		name = "default"
	}
	settings, ok := profiles[name]
	if ok {
		return settings, nil
	}
	if name == "default" {
		return ProfileSettings{}, nil
	}
	return ProfileSettings{}, fmt.Errorf("unknown profile %q; define it in ~/.config/gh/extensions/gh-kamikaze/config.json or select --profile default", name)
}
