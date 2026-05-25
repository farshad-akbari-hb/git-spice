package azuredevops

import (
	"context"
	"fmt"

	"go.abhg.dev/gs/internal/forge"
)

// _resolvedThreadStatuses are the Azure DevOps comment thread statuses
// that count as resolved.
var _resolvedThreadStatuses = map[string]bool{
	"fixed":    true,
	"wontFix":  true,
	"closed":   true,
	"byDesign": true,
	"resolved": true,
}

// isResolvableThreadStatus reports whether a thread status represents
// a resolvable review thread (as opposed to a plain discussion).
func isResolvableThreadStatus(status string) bool {
	switch status {
	case "", "unknown":
		return false
	default:
		return true
	}
}

// CommentCountsByChange retrieves comment resolution counts for multiple PRs.
func (r *Repository) CommentCountsByChange(
	ctx context.Context,
	ids []forge.ChangeID,
) ([]*forge.CommentCounts, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	results := make([]*forge.CommentCounts, len(ids))
	for i, id := range ids {
		threads, _, err := r.client.PullRequestThreadList(ctx, r.rid.project, r.repoID, mustPR(id).Number)
		if err != nil {
			return nil, fmt.Errorf("get counts for %v: %w", id, err)
		}

		var total, resolved int
		for _, thread := range threads {
			if thread.IsDeleted || !isResolvableThreadStatus(thread.Status) {
				continue
			}
			total++
			if _resolvedThreadStatuses[thread.Status] {
				resolved++
			}
		}

		results[i] = &forge.CommentCounts{
			Total:      total,
			Resolved:   resolved,
			Unresolved: total - resolved,
		}
	}
	return results, nil
}
