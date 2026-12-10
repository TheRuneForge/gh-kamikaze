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
	profile := app.ProfileSettings{ActionLock: true}
	tests := []struct {
		name              string
		actionLockSet     bool
		actionLockValue   bool
		noActionLockSet   bool
		noActionLockValue bool
		want              bool
	}{
		{name: "profile default", want: true},
		{name: "explicit action lock false", actionLockSet: true, actionLockValue: false, want: false},
		{name: "explicit action lock true", actionLockSet: true, actionLockValue: true, want: true},
		{name: "explicit no action lock true", noActionLockSet: true, noActionLockValue: true, want: false},
		{name: "explicit no action lock false", noActionLockSet: true, noActionLockValue: false, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := app.Options{}
			applyProfileFlags(&opts, profile, tt.actionLockSet, tt.actionLockValue, tt.noActionLockSet, tt.noActionLockValue)
			if opts.ActionLock != tt.want {
				t.Fatalf("ActionLock = %v, want %v", opts.ActionLock, tt.want)
			}
		})
	}
}
