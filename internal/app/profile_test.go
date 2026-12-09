package app

import "testing"

func TestResolveProfile(t *testing.T) {
	tests := []struct {
		name string
		want Profile
		bad  bool
	}{
		{name: "", want: ProfileStandard},
		{name: "standard", want: ProfileStandard},
		{name: "maintenance", want: ProfileMaintenance},
		{name: "unknown", bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveProfile(tt.name)
			if tt.bad && err == nil {
				t.Fatalf("expected error, got %q", got)
			}
			if !tt.bad && err != nil {
				t.Fatal(err)
			}
			if !tt.bad && got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestShouldRunActionsLock(t *testing.T) {
	tests := []struct {
		name       string
		profile    string
		exists     bool
		initialize bool
		disabled   bool
		want       bool
	}{
		{name: "standard profile never runs", profile: "standard", exists: true, want: false},
		{name: "existing lock is refreshed", profile: "maintenance", exists: true, want: true},
		{name: "missing lock is skipped", profile: "maintenance", want: false},
		{name: "initial creation is explicit", profile: "maintenance", initialize: true, want: true},
		{name: "disable overrides initialization", profile: "maintenance", initialize: true, disabled: true, want: false},
		{name: "disable overrides existing lock", profile: "maintenance", exists: true, disabled: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldRunActionsLock(tt.profile, tt.exists, tt.initialize, tt.disabled)
			if got != tt.want {
				t.Fatalf("got %t, want %t", got, tt.want)
			}
		})
	}
}
