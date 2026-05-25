package azuredevops

import (
	"context"
	"fmt"
	"slices"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// EditChange edits an existing pull request in the repository.
func (r *Repository) EditChange(ctx context.Context, id forge.ChangeID, opts forge.EditChangeOptions) error {
	prNum := mustPR(id).Number

	// Base branch and draft status are changed via the update endpoint.
	var update azuredevops.PullRequestUpdateOptions
	var changed bool
	if opts.Base != "" {
		update.TargetRefName = new(toRef(opts.Base))
		changed = true
	}
	if opts.Draft != nil {
		update.IsDraft = opts.Draft
		changed = true
	}
	if changed {
		if _, _, err := r.client.PullRequestUpdate(ctx, r.rid.project, r.repoID, prNum, &update); err != nil {
			return fmt.Errorf("update pull request: %w", err)
		}
	}

	// Labels are added one at a time via a dedicated endpoint.
	for _, label := range opts.AddLabels {
		if _, _, err := r.client.PullRequestLabelCreate(ctx, r.rid.project, r.repoID, prNum, label); err != nil {
			return fmt.Errorf("add label %q: %w", label, err)
		}
	}

	// Assignees map to reviewers on Azure DevOps.
	if names := dedup(slices.Concat(opts.AddReviewers, opts.AddAssignees)); len(names) > 0 {
		ids, err := r.resolveIdentityIDs(ctx, names)
		if err != nil {
			return fmt.Errorf("resolve reviewers: %w", err)
		}
		for _, identityID := range ids {
			if _, err := r.client.PullRequestReviewerPut(
				ctx, r.rid.project, r.repoID, prNum, identityID, &azuredevops.ReviewerOptions{},
			); err != nil {
				return fmt.Errorf("add reviewer: %w", err)
			}
		}
	}

	return nil
}
