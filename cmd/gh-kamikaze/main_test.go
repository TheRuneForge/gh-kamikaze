package main

import (
	"testing"

	"github.com/TheRuneForge/gh-kamikaze/internal/app"
)

func TestHelpReturnsSuccess(t *testing.T) {
	if err := run([]string{"--help"}); err != nil {
		t.Fatalf("help should succeed, got %v", err)
	}
}

func TestApplyProfileFlagsPreservesExplicitBooleans(t *testing.T) {
	tests := []struct {
		name              string
		actionLockSet     bool
		actionLockValue   bool
		noActionLockSet   bool
		noActionLockValue bool
		profileActionLock bool
		want              bool
	}{
		{name: "profile default", profileActionLock: true, want: true},
		{name: "disabled profile remains disabled", profileActionLock: false, want: false},
		{name: "explicit action lock false", actionLockSet: true, actionLockValue: false, profileActionLock: true, want: false},
		{name: "explicit action lock true", actionLockSet: true, actionLockValue: true, profileActionLock: false, want: true},
		{name: "explicit no action lock true", noActionLockSet: true, noActionLockValue: true, profileActionLock: true, want: false},
		{name: "explicit no action lock false", noActionLockSet: true, noActionLockValue: false, profileActionLock: true, want: true},
		{name: "false negative flag keeps disabled profile", noActionLockSet: true, noActionLockValue: false, profileActionLock: false, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := app.Options{}
			profile := app.ProfileSettings{ActionLock: tt.profileActionLock}
			applyProfileFlags(&opts, profile, tt.actionLockSet, tt.actionLockValue, tt.noActionLockSet, tt.noActionLockValue)
			if opts.ActionLock != tt.want {
				t.Fatalf("ActionLock = %v, want %v", opts.ActionLock, tt.want)
			}
		})
	}
}

func TestCustomFilesystemPathsAreNotAccepted(t *testing.T) {
	for _, args := range [][]string{
		{"--config", "/tmp/other.json"},
		{"--root", "/tmp/other-repositories"},
		{"config", "init", "--config", "/tmp/other.json"},
	} {
		if err := run(args); err == nil {
			t.Errorf("run(%v) unexpectedly accepted a custom filesystem path", args)
		}
	}
}

func TestConfigInitHelpReturnsSuccess(t *testing.T) {
	if err := run([]string{"config", "init", "--help"}); err != nil {
		t.Fatalf("config init help should succeed, got %v", err)
	}
}

func TestConfigInitRejectsUnexpectedArguments(t *testing.T) {
	if err := run([]string{"config", "init", "unexpected"}); err == nil {
		t.Fatal("config init should reject unexpected arguments")
	}
}
