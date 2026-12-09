package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveProfile(t *testing.T) {
	profiles := map[string]ProfileSettings{
		"default":   {ActionLock: true},
		"with-lock": {ActionLock: true},
		"plain":     {ActionLock: false},
	}
	tests := []struct {
		name string
		want ProfileSettings
		bad  bool
	}{
		{name: "", want: ProfileSettings{ActionLock: true}},
		{name: "default", want: ProfileSettings{ActionLock: true}},
		{name: "with-lock", want: ProfileSettings{ActionLock: true}},
		{name: "plain", want: ProfileSettings{}},
		{name: "missing", bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveProfile(tt.name, profiles)
			if tt.bad && err == nil {
				t.Fatalf("expected error, got %+v", got)
			}
			if !tt.bad && err != nil {
				t.Fatal(err)
			}
			if !tt.bad && got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := LoadConfig(path); err != nil {
		t.Fatalf("missing config should be optional: %v", err)
	}
	data := []byte(`{"profiles":{"default":{"action_lock":false},"release":{"action_lock":true}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("expected user-defined profile to enable Actions Lock")
	}
}

func TestInitConfigCreatesDefaultsAndDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	created, err := InitConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if created != path {
		t.Fatalf("created path = %q, want %q", created, path)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if settings, ok := cfg.Profiles["default"]; !ok || settings.ActionLock {
		t.Fatalf("default profile = %+v, present = %v; want present with Actions Lock disabled", settings, ok)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitConfig(path); err == nil {
		t.Fatal("expected existing config to be preserved")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("existing config was modified")
	}
}
