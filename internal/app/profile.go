package app

import "fmt"

// Profile describes the built-in workflow defaults.
type Profile string

const (
	ProfileStandard    Profile = "standard"
	ProfileMaintenance Profile = "maintenance"
)

// ResolveProfile applies built-in defaults while preserving explicit CLI
// overrides. The zero-value profile is standard for backwards compatibility.
func ResolveProfile(name string) (Profile, error) {
	if name == "" {
		return ProfileStandard, nil
	}
	switch Profile(name) {
	case ProfileStandard, ProfileMaintenance:
		return Profile(name), nil
	default:
		return "", fmt.Errorf("unknown profile %q (available: standard, maintenance)", name)
	}
}
