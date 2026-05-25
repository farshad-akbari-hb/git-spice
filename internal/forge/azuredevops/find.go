package azuredevops

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
	"go.abhg.dev/gs/internal/git"
)

// _refPrefix is the Git ref prefix Azure DevOps uses for branch names.
const _refPrefix = "refs/heads/"

func toRef(branch string) string { return _refPrefix + branch }

func fromRef(ref string) string { return strings.TrimPrefix(ref, _refPrefix) }

// forgeChangeState maps an Azure DevOps pull request status
// to a forge change state.
func forgeChangeState(status string) forge.ChangeState {
	switch status {
	case "active", "notSet":
		return forge.ChangeOpen
	case "completed":
		return forge.ChangeMerged
	case "abandoned":
		return forge.ChangeClosed
	default:
		return 0
	}
}

// azureChangeStatus maps a forge change state
// to an Azure DevOps search status. The zero value (all states)
// maps to "all" because Azure DevOps otherwise lists only active PRs.
func azureChangeStatus(s forge.ChangeState) string {
	switch s {
	case forge.ChangeOpen:
		return "active"
	case forge.ChangeMerged:
		return "completed"
	case forge.ChangeClosed:
		return "abandoned"
	default:
		return "all"
	}
}

func pullRequestHeadHash(pr *azuredevops.PullRequest) git.Hash {
	if pr.LastMergeSourceCommit != nil {
		return git.Hash(pr.LastMergeSourceCommit.CommitID)
	}
	return ""
}

func labelNames(labels []*azuredevops.WebAPITagDefinition) []string {
	if len(labels) == 0 {
		return nil
	}
	names := make([]string, 0, len(labels))
	for _, l := range labels {
		names = append(names, l.Name)
	}
	return names
}

func reviewerNames(reviewers []*azuredevops.IdentityRefWithVote) []string {
	if len(reviewers) == 0 {
		return nil
	}
	names := make([]string, 0, len(reviewers))
	for _, rev := range reviewers {
		names = append(names, cmp.Or(rev.UniqueName, rev.DisplayName))
	}
	return names
}

func (r *Repository) toFindChangeItem(pr *azuredevops.PullRequest) *forge.FindChangeItem {
	prID := &PR{Number: pr.PullRequestID}
	return &forge.FindChangeItem{
		ID:        prID,
		URL:       r.rid.ChangeURL(prID),
		State:     forgeChangeState(pr.Status),
		Subject:   pr.Title,
		BaseName:  fromRef(pr.TargetRefName),
		HeadHash:  pullRequestHeadHash(pr),
		Draft:     pr.IsDraft,
		Labels:    labelNames(pr.Labels),
		Reviewers: reviewerNames(pr.Reviewers),
	}
}

// FindChangesByBranch searches for pull requests with the given source branch.
// Only recent changes are returned, limited by the given limit.
func (r *Repository) FindChangesByBranch(ctx context.Context, branch string, opts forge.FindChangesOptions) ([]*forge.FindChangeItem, error) {
	if opts.Limit == 0 {
		opts.Limit = 10
	}

	prs, _, err := r.client.PullRequestList(ctx, r.rid.project, r.repoID, &azuredevops.PullRequestListOptions{
		SourceRefName: toRef(branch),
		Status:        azureChangeStatus(opts.State),
		Top:           opts.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("find changes by branch: %w", err)
	}

	changes := make([]*forge.FindChangeItem, 0, len(prs))
	for _, pr := range prs {
		changes = append(changes, r.toFindChangeItem(pr))
	}
	return changes, nil
}

// FindChangeByID searches for a pull request with the given ID.
func (r *Repository) FindChangeByID(ctx context.Context, id forge.ChangeID) (*forge.FindChangeItem, error) {
	pr, _, err := r.client.PullRequestGet(ctx, r.rid.project, r.repoID, mustPR(id).Number)
	if err != nil {
		return nil, fmt.Errorf("find change by ID: %w", err)
	}
	return r.toFindChangeItem(pr), nil
}
