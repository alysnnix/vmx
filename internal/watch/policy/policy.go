package policy

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// RunMeta carries the minimal workflow run metadata needed for policy checks.
type RunMeta struct {
	ID              int64
	Event           string
	HeadBranch      string
	HeadSHA         string
	HeadRepo        string
	Actor           string
	TriggeringActor string
}

// Rules configures which workflow runs a local watcher will accept.
type Rules struct {
	RequireSigned    bool
	AllowPRTarget    bool
	AllowWorkflowRun bool
	AllowForks       bool
	DenyBranches     []string
}

// MatchActor checks that both actor and triggering actor match login.
func MatchActor(actor, triggering, login string) bool {
	a := strings.ToLower(strings.TrimSpace(actor))
	t := strings.ToLower(strings.TrimSpace(triggering))
	if t != "" && t != login {
		return false
	}
	return a == login
}

// IsBranchDenied reports whether branch appears in denied (case-insensitive).
func IsBranchDenied(branch string, denied []string) bool {
	b := strings.ToLower(strings.TrimSpace(branch))
	if b == "" {
		return false
	}
	for _, d := range denied {
		if strings.ToLower(strings.TrimSpace(d)) == b {
			return true
		}
	}
	return false
}

// isFork reports whether the run comes from another repository. A pull request
// with no head repository (a deleted fork) counts as one.
func isFork(r RunMeta, fullRepo string) bool {
	if r.HeadRepo == "" {
		return strings.HasPrefix(strings.ToLower(r.Event), "pull_request")
	}
	return !strings.EqualFold(r.HeadRepo, fullRepo)
}

// Allowed evaluates actor, event, fork, branch, and commit-signature rules.
func Allowed(ctx context.Context, apiBase, token, fullRepo string, r RunMeta, login string, rules Rules, log io.Writer) bool {
	if !MatchActor(r.Actor, r.TriggeringActor, login) {
		return false
	}
	if strings.EqualFold(r.Event, "pull_request_target") && !rules.AllowPRTarget {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: pull_request_target disabled\n", r.ID)
		return false
	}
	if strings.EqualFold(r.Event, "workflow_run") && !rules.AllowWorkflowRun {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: workflow_run disabled\n", r.ID)
		return false
	}
	if !rules.AllowForks && isFork(r, fullRepo) {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: fork repository %q denied\n", r.ID, r.HeadRepo)
		return false
	}
	if IsBranchDenied(r.HeadBranch, rules.DenyBranches) {
		fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: branch %q denied\n", r.ID, r.HeadBranch)
		return false
	}
	if rules.RequireSigned {
		ok, err := IsCommitSignedBy(ctx, apiBase, token, fullRepo, r.HeadSHA, login)
		if err != nil || !ok {
			fmt.Fprintf(log, "[vmx-watch] BLOCKED run=%d: commit %s not verified-signed by %s\n", r.ID, r.HeadSHA, login)
			return false
		}
	}
	return true
}
