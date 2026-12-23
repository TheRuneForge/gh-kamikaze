package app

import (
	"context"
	"fmt"
	"net/url"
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

// baseRequiresChecksOrReview svarar på om GitHub håller tillbaka en merge till base,
// genom ett regelverk eller klassiskt grenskydd. Repot tas från PR:ens adress, inte
// från de lokala fjärrarna: i en fork riktas PR:en mot förälderrepot. Enbart krav på
// Code Owner-granskning räknas inte, eftersom det inte stoppar en PR utan ägda filer.
func baseRequiresChecksOrReview(ctx context.Context, root, prURL, base string) (bool, error) {
	address, err := url.Parse(prURL)
	if err != nil {
		return false, fmt.Errorf("read the pull request address: %w", err)
	}
	parts := strings.Split(strings.Trim(address.Path, "/"), "/")
	if len(parts) < 4 {
		return false, fmt.Errorf("unexpected pull request address %q", prURL)
	}
	owner, name := parts[0], parts[1]
	const rules = `[.[] | select((.type | IN("required_status_checks", "workflows", "required_deployments", "code_scanning")) or
		(.type == "pull_request" and .parameters.required_approving_review_count > 0))] | length`
	count, rulesErr := ghOutput(ctx, root, "api", "--hostname", address.Host, "--paginate",
		"repos/"+owner+"/"+name+"/rules/branches/"+url.PathEscape(base), "--jq", rules)
	if rulesErr == nil && anyPositive(count) {
		return true, nil
	}
	const query = `query($owner:String!,$name:String!,$ref:String!){repository(owner:$owner,name:$name){
		ref(qualifiedName:$ref){refUpdateRule{requiredApprovingReviewCount requiredStatusCheckContexts}}}}`
	const classic = `.data.repository.ref.refUpdateRule | if . == null then 0 else
		(.requiredApprovingReviewCount // 0) + (.requiredStatusCheckContexts | length) end`
	count, err = ghOutput(ctx, root, "api", "--hostname", address.Host, "graphql", "-f", "owner="+owner, "-f", "name="+name,
		"-f", "ref="+gitHeadsPrefix+base, "-f", "query="+query, "--jq", classic)
	if err != nil {
		return false, err
	}
	if anyPositive(count) {
		return true, nil
	}
	return false, rulesErr
}

// anyPositive: med --paginate skriver gh ett tal per sida.
func anyPositive(counts string) bool {
	for _, count := range strings.Fields(counts) {
		if parseCount(count) > 0 {
			return true
		}
	}
	return false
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
