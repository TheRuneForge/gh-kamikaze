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
