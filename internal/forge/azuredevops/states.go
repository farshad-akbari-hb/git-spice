package azuredevops

import (
	"context"
	"errors"
	"fmt"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// ChangeStatuses retrieves compact statuses for the given changes.
//
// Azure DevOps has no batch-by-ID endpoint for pull requests,
// so this fetches each pull request individually.
func (r *Repository) ChangeStatuses(ctx context.Context, ids []forge.ChangeID) ([]forge.ChangeStatus, error) {
	statuses := make([]forge.ChangeStatus, len(ids))
	for i, id := range ids {
		pr, _, err := r.client.PullRequestGet(ctx, r.rid.project, r.repoID, mustPR(id).Number)
		if err != nil {
			if errors.Is(err, azuredevops.ErrNotFound) {
				// Missing or inaccessible; treat as open
				// so downstream code skips it.
				statuses[i].State = forge.ChangeOpen
				continue
			}
			return nil, fmt.Errorf("get pull request %v: %w", id, err)
		}

		statuses[i] = forge.ChangeStatus{
			State:    forgeChangeState(pr.Status),
			HeadHash: pullRequestHeadHash(pr),
		}
	}
	return statuses, nil
}
