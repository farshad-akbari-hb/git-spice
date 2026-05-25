package azuredevops

import (
	"context"
	"fmt"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// SubmitChange creates a new pull request in the repository.
func (r *Repository) SubmitChange(ctx context.Context, req forge.SubmitChangeRequest) (forge.SubmitChangeResult, error) {
	opts := &azuredevops.PullRequestCreateOptions{
		SourceRefName: toRef(req.Head),
		TargetRefName: toRef(req.Base),
		Title:         req.Subject,
		Description:   req.Body,
		IsDraft:       req.Draft,
	}

	if len(req.Labels) > 0 {
		opts.Labels = make([]*azuredevops.WebAPITagDefinition, len(req.Labels))
		for i, l := range req.Labels {
			opts.Labels[i] = &azuredevops.WebAPITagDefinition{Name: l}
		}
	}

	// Azure DevOps has no assignee concept distinct from reviewers,
	// so assignees are submitted as additional reviewers.
	if names := dedup(append(append([]string{}, req.Reviewers...), req.Assignees...)); len(names) > 0 {
		ids, err := r.resolveIdentityIDs(ctx, names)
		if err != nil {
			return forge.SubmitChangeResult{}, fmt.Errorf("resolve reviewers: %w", err)
		}
		for _, id := range ids {
			opts.Reviewers = append(opts.Reviewers, azuredevops.IdentityRef{ID: id})
		}
	}

	pr, _, err := r.client.PullRequestCreate(ctx, r.rid.project, r.repoID, opts)
	if err != nil {
		return forge.SubmitChangeResult{}, fmt.Errorf("create pull request: %w", err)
	}

	prID := &PR{Number: pr.PullRequestID}
	r.log.Debug("Created pull request", "pr", pr.PullRequestID)
	return forge.SubmitChangeResult{
		ID:  prID,
		URL: r.rid.ChangeURL(prID),
	}, nil
}

// dedup removes duplicate strings while preserving order.
func dedup(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := items[:0]
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
