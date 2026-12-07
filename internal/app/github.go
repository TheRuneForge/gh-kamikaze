package app

import (
	"context"
	"fmt"
	"strings"
)

func detectBase(ctx context.Context, root, remote string) (string, error) {
	ref, err := gitOutput(ctx, root, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD")
	if err == nil {
		ref = strings.TrimSpace(ref)
		return strings.TrimPrefix(ref, remote+"/"), nil
	}
	out, ghErr := ghOutput(ctx, root, "repo", "view", "--json", "defaultBranchRef", "--jq", ".defaultBranchRef.name")
	if ghErr == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out), nil
	}
	return "", fmt.Errorf("could not detect default branch from %s/HEAD or gh repo view; pass --base (GitHub lookup: %v)", remote, ghErr)
}

func ghOutput(ctx context.Context, dir string, args ...string) (string, error) {
	return runOutput(ctx, dir, nil, "gh", args...)
}
func findURL(s string) string {
	for _, field := range strings.Fields(s) {
		field = strings.Trim(field, "()[]<>,")
		if strings.HasPrefix(field, "https://") {
			return field
		}
	}
	return ""
}
