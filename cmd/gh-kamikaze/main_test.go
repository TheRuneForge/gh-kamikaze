package main

import "testing"

func TestHelpReturnsSuccess(t *testing.T) {
	if err := run([]string{"--help"}); err != nil {
		t.Fatalf("help should succeed, got %v", err)
	}
}
