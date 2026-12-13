package app

import (
	"strings"
	"testing"
)

func TestNormalizeWorkflowUsesIgnoresRunScriptText(t *testing.T) {
	input := strings.Join([]string{
		"name: example",
		"jobs:",
		"  build:",
		"    steps:",
		"      - name: shell example",
		"        run: |",
		"          echo 'uses: fake/action@v1'",
		"          printf '%s\\n' 'uses: another/fake@v2'",
		"      - uses: actions/checkout@v7.0.1",
		"  reusable:",
		"    uses: org/project/.github/workflows/build.yml@v3.2.1",
	}, "\n")
	want := strings.Join([]string{
		"name: example",
		"jobs:",
		"  build:",
		"    steps:",
		"      - name: shell example",
		"        run: |",
		"          echo 'uses: fake/action@v1'",
		"          printf '%s\\n' 'uses: another/fake@v2'",
		"      - uses: actions/checkout@<ACTION_VERSION>",
		"  reusable:",
		"    uses: org/project/.github/workflows/build.yml@<ACTION_VERSION>",
	}, "\n")
	if got := normalizeWorkflowUses(input); got != want {
		t.Fatalf("normalizeWorkflowUses() mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestNormalizeWorkflowUsesHandlesMultipleFlowScalarsOnOneLine(t *testing.T) {
	input := "jobs: {one: {uses: owner/first@v1, id: first}, two: {uses: owner/second@v2, id: second}}\n"
	want := "jobs: {one: {uses: owner/first@<ACTION_VERSION>, id: first}, two: {uses: owner/second@<ACTION_VERSION>, id: second}}\n"
	if got := normalizeWorkflowUses(input); got != want {
		t.Fatalf("normalizeWorkflowUses() mismatch:\n got: %q\nwant: %q", got, want)
	}
}
