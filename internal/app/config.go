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

// LoadConfig reads the optional user configuration. A missing file means that
// only the built-in "default" profile is available.
func LoadConfig(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Config{}, fmt.Errorf("resolve config directory: %w", err)
		}
		path = filepath.Join(home, ".config", "gh-kamikaze", "config.json")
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
		if strings.TrimSpace(name) == "" || name == "default" {
			return Config{}, fmt.Errorf("invalid profile name %q in %s", name, path)
		}
	}
	return cfg, nil
}

// ResolveProfile returns the selected profile settings. Profile names are
// user-defined in config.json; "default" is the built-in no-extra-steps profile.
func ResolveProfile(name string, profiles map[string]ProfileSettings) (ProfileSettings, error) {
	if name == "" || name == "default" {
		return ProfileSettings{}, nil
	}
	settings, ok := profiles[name]
	if !ok {
		return ProfileSettings{}, fmt.Errorf("unknown profile %q; define it in ~/.config/gh-kamikaze/config.json or select --profile default", name)
	}
	return settings, nil
}
