package azuredevops

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"regexp"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// PostChangeComment posts a new comment on a pull request.
//
// The comment is created as a general (non-resolvable) discussion thread.
func (r *Repository) PostChangeComment(
	ctx context.Context,
	id forge.ChangeID,
	markdown string,
) (forge.ChangeCommentID, error) {
	prNum := mustPR(id).Number
	thread, _, err := r.client.PullRequestThreadCreate(ctx, r.rid.project, r.repoID, prNum,
		&azuredevops.ThreadCreateOptions{
			Comments: []azuredevops.ThreadComment{{Content: markdown, CommentType: "text"}},
		})
	if err != nil {
		return nil, fmt.Errorf("post comment: %w", err)
	}
	if len(thread.Comments) == 0 {
		return nil, errors.New("post comment: empty thread response")
	}

	comment := thread.Comments[0]
	r.log.Debug("Posted comment", "pr", prNum, "thread", thread.ID, "comment", comment.ID)
	return &PRComment{PRNumber: prNum, ThreadID: thread.ID, CommentID: comment.ID}, nil
}

// UpdateChangeComment updates the contents of an existing comment.
func (r *Repository) UpdateChangeComment(
	ctx context.Context,
	id forge.ChangeCommentID,
	markdown string,
) error {
	c := mustPRComment(id)
	_, _, err := r.client.PullRequestCommentUpdate(
		ctx, r.rid.project, r.repoID, c.PRNumber, c.ThreadID, c.CommentID, markdown,
	)
	if err != nil {
		if errors.Is(err, azuredevops.ErrNotFound) {
			return fmt.Errorf("update comment: %w", forge.ErrNotFound)
		}
		return fmt.Errorf("update comment: %w", err)
	}
	r.log.Debug("Updated comment", "pr", c.PRNumber, "comment", c.CommentID)
	return nil
}

// DeleteChangeComment deletes an existing comment.
func (r *Repository) DeleteChangeComment(ctx context.Context, id forge.ChangeCommentID) error {
	c := mustPRComment(id)
	_, err := r.client.PullRequestCommentDelete(
		ctx, r.rid.project, r.repoID, c.PRNumber, c.ThreadID, c.CommentID,
	)
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	r.log.Debug("Deleted comment", "pr", c.PRNumber, "comment", c.CommentID)
	return nil
}

// ListChangeComments lists comments on a pull request,
// optionally applying the given filtering options.
func (r *Repository) ListChangeComments(
	ctx context.Context,
	id forge.ChangeID,
	options *forge.ListChangeCommentsOptions,
) iter.Seq2[*forge.ListChangeCommentItem, error] {
	var (
		bodyMatches []*regexp.Regexp
		canUpdate   bool
	)
	if options != nil {
		bodyMatches = options.BodyMatchesAll
		canUpdate = options.CanUpdate
	}

	prNum := mustPR(id).Number
	return func(yield func(*forge.ListChangeCommentItem, error) bool) {
		threads, _, err := r.client.PullRequestThreadList(ctx, r.rid.project, r.repoID, prNum)
		if err != nil {
			yield(nil, fmt.Errorf("list comments: %w", err))
			return
		}

		for _, thread := range threads {
			if thread.IsDeleted {
				continue
			}
			for _, c := range thread.Comments {
				if c.IsDeleted || c.CommentType == "system" {
					continue
				}

				// Azure DevOps does not report editability directly;
				// a user can edit their own comments.
				if canUpdate && c.Author.ID != r.userID {
					continue
				}

				if !matchesAll(bodyMatches, c.Content) {
					continue
				}

				item := &forge.ListChangeCommentItem{
					ID:   &PRComment{PRNumber: prNum, ThreadID: thread.ID, CommentID: c.ID},
					Body: c.Content,
				}
				if !yield(item, nil) {
					return
				}
			}
		}
	}
}

func matchesAll(res []*regexp.Regexp, body string) bool {
	for _, re := range res {
		if !re.MatchString(body) {
			return false
		}
	}
	return true
}
