package azuredevops

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Azure DevOps Git REST API reference:
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/

// pathEscape escapes a single path segment for use in a request path.
func pathEscape(s string) string {
	return url.PathEscape(s)
}

// repoBase builds the repository-rooted path prefix for git endpoints.
func repoBase(project, repoID string) string {
	return fmt.Sprintf(
		"%s/_apis/git/repositories/%s",
		pathEscape(project), pathEscape(repoID),
	)
}

// RepositoryGet fetches a repository by name or ID.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/repositories/get-repository
func (c *Client) RepositoryGet(ctx context.Context, project, repo string) (*Repository, *Response, error) {
	var response Repository
	resp, err := c.get(ctx, repoBase(project, repo), nil, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// ConnectionData fetches information about the authenticated user.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/core/
func (c *Client) ConnectionData(ctx context.Context) (*ConnectionData, *Response, error) {
	var response ConnectionData
	resp, err := c.get(ctx, "_apis/connectionData", nil, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestCreate creates a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-requests/create
func (c *Client) PullRequestCreate(
	ctx context.Context,
	project, repoID string,
	opt *PullRequestCreateOptions,
) (*PullRequest, *Response, error) {
	var response PullRequest
	resp, err := c.post(ctx, repoBase(project, repoID)+"/pullrequests", nil, opt, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestGet fetches a single pull request by ID.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-requests/get-pull-request
func (c *Client) PullRequestGet(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
) (*PullRequest, *Response, error) {
	var response PullRequest
	resp, err := c.get(ctx,
		fmt.Sprintf("%s/pullrequests/%d", repoBase(project, repoID), pullRequestID),
		nil, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestList lists pull requests in a repository.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-requests/get-pull-requests
func (c *Client) PullRequestList(
	ctx context.Context,
	project, repoID string,
	opt *PullRequestListOptions,
) ([]*PullRequest, *Response, error) {
	var response struct {
		Value []*PullRequest `json:"value"`
	}
	resp, err := c.get(ctx, repoBase(project, repoID)+"/pullrequests", opt.encodeQuery(), &response)
	if err != nil {
		return nil, resp, err
	}
	return response.Value, resp, nil
}

// PullRequestUpdate updates a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-requests/update
func (c *Client) PullRequestUpdate(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
	opt *PullRequestUpdateOptions,
) (*PullRequest, *Response, error) {
	var response PullRequest
	resp, err := c.patch(ctx,
		fmt.Sprintf("%s/pullrequests/%d", repoBase(project, repoID), pullRequestID),
		nil, opt, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestLabelCreate adds a label to a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-labels/create
func (c *Client) PullRequestLabelCreate(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
	name string,
) (*WebAPITagDefinition, *Response, error) {
	var response WebAPITagDefinition
	resp, err := c.post(ctx,
		fmt.Sprintf("%s/pullRequests/%d/labels", repoBase(project, repoID), pullRequestID),
		previewVersion("7.1-preview.1"),
		map[string]string{"name": name},
		&response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestReviewerPut adds or updates a reviewer on a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-reviewers/create-pull-request-reviewer
func (c *Client) PullRequestReviewerPut(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
	reviewerID string,
	opt *ReviewerOptions,
) (*Response, error) {
	return c.put(ctx,
		fmt.Sprintf("%s/pullRequests/%d/reviewers/%s",
			repoBase(project, repoID), pullRequestID, pathEscape(reviewerID)),
		nil, opt, nil)
}

// PullRequestThreadCreate creates a comment thread on a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-threads/create
func (c *Client) PullRequestThreadCreate(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
	opt *ThreadCreateOptions,
) (*CommentThread, *Response, error) {
	var response CommentThread
	resp, err := c.post(ctx,
		fmt.Sprintf("%s/pullRequests/%d/threads", repoBase(project, repoID), pullRequestID),
		nil, opt, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestThreadList lists comment threads on a pull request.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-threads/list
func (c *Client) PullRequestThreadList(
	ctx context.Context,
	project, repoID string,
	pullRequestID int,
) ([]*CommentThread, *Response, error) {
	var response struct {
		Value []*CommentThread `json:"value"`
	}
	resp, err := c.get(ctx,
		fmt.Sprintf("%s/pullRequests/%d/threads", repoBase(project, repoID), pullRequestID),
		nil, &response)
	if err != nil {
		return nil, resp, err
	}
	return response.Value, resp, nil
}

// PullRequestCommentUpdate updates a comment within a thread.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-thread-comments/update
func (c *Client) PullRequestCommentUpdate(
	ctx context.Context,
	project, repoID string,
	pullRequestID, threadID, commentID int,
	content string,
) (*Comment, *Response, error) {
	var response Comment
	resp, err := c.patch(ctx,
		fmt.Sprintf("%s/pullRequests/%d/threads/%d/comments/%d",
			repoBase(project, repoID), pullRequestID, threadID, commentID),
		nil, map[string]string{"content": content}, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// PullRequestCommentDelete deletes a comment within a thread.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-thread-comments/delete
func (c *Client) PullRequestCommentDelete(
	ctx context.Context,
	project, repoID string,
	pullRequestID, threadID, commentID int,
) (*Response, error) {
	return c.delete(ctx,
		fmt.Sprintf("%s/pullRequests/%d/threads/%d/comments/%d",
			repoBase(project, repoID), pullRequestID, threadID, commentID),
		nil)
}

// ItemGet fetches the content of a file at the given path
// on the repository's default branch.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/git/items/get
func (c *Client) ItemGet(ctx context.Context, project, repoID, path string) (*Item, *Response, error) {
	query := make(url.Values, 3)
	query.Set("path", path)
	query.Set("includeContent", "true")
	query.Set("$format", "json")

	var response Item
	resp, err := c.get(ctx, repoBase(project, repoID)+"/items", query, &response)
	if err != nil {
		return nil, resp, err
	}
	return &response, resp, nil
}

// IdentitySearch resolves an identity (user) by display name or email.
// It queries the identity service, which lives on a separate host.
//
// https://learn.microsoft.com/en-us/rest/api/azure/devops/ims/identities/read-identities
func (c *Client) IdentitySearch(ctx context.Context, filterValue string) ([]*Identity, *Response, error) {
	query := previewVersion("7.1-preview.1")
	query.Set("searchFilter", "General")
	query.Set("filterValue", filterValue)

	var response struct {
		Value []*Identity `json:"value"`
	}
	resp, err := c.do(ctx, request{
		Method: "GET",
		Path:   "_apis/identities",
		Query:  query,
		Dst:    &response,
		VSSPS:  true,
	})
	if err != nil {
		return nil, resp, err
	}
	return response.Value, resp, nil
}

// previewVersion returns a query that pins a specific preview api-version.
func previewVersion(v string) url.Values {
	query := make(url.Values, 1)
	query.Set("api-version", v)
	return query
}

// --- Response and request types ---

// Item matches the subset of a Git item (file) response the forge uses.
type Item struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Repository matches the subset of the Git repository response the forge uses.
type Repository struct {
	ID            string `json:"id"` // GUID
	Name          string `json:"name"`
	DefaultBranch string `json:"defaultBranch"` // e.g. refs/heads/main
	WebURL        string `json:"webUrl"`
}

// ConnectionData matches the subset of the connectionData response the forge uses.
type ConnectionData struct {
	AuthenticatedUser Identity `json:"authenticatedUser"`
}

// Identity matches the subset of identity fields the forge uses.
type Identity struct {
	ID                  string `json:"id"`
	ProviderDisplayName string `json:"providerDisplayName"`
}

// IdentityRef is a lightweight reference to an identity used in PR payloads.
type IdentityRef struct {
	ID          string `json:"id,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	UniqueName  string `json:"uniqueName,omitempty"`
}

// IdentityRefWithVote is an identity reference annotated with review state.
type IdentityRefWithVote struct {
	IdentityRef
	Vote       int  `json:"vote"`
	IsRequired bool `json:"isRequired"`
}

// GitCommitRef references a commit by ID.
type GitCommitRef struct {
	CommitID string `json:"commitId"`
}

// WebAPITagDefinition matches the subset of label fields the forge uses.
type WebAPITagDefinition struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// PullRequest matches the subset of the pull request response the forge uses.
type PullRequest struct {
	PullRequestID         int                    `json:"pullRequestId"`
	Title                 string                 `json:"title"`
	Description           string                 `json:"description"`
	SourceRefName         string                 `json:"sourceRefName"` // refs/heads/...
	TargetRefName         string                 `json:"targetRefName"`
	Status                string                 `json:"status"` // active, abandoned, completed, notSet
	IsDraft               bool                   `json:"isDraft"`
	MergeStatus           string                 `json:"mergeStatus"`
	LastMergeSourceCommit *GitCommitRef          `json:"lastMergeSourceCommit"`
	Labels                []*WebAPITagDefinition `json:"labels"`
	Reviewers             []*IdentityRefWithVote `json:"reviewers"`
	Repository            *Repository            `json:"repository"`
}

// Comment matches the subset of pull request comment fields the forge uses.
type Comment struct {
	ID              int         `json:"id"`
	ParentCommentID int         `json:"parentCommentId"`
	Content         string      `json:"content"`
	CommentType     string      `json:"commentType"` // text, system, ...
	Author          IdentityRef `json:"author"`
	IsDeleted       bool        `json:"isDeleted"`
}

// CommentThread matches the subset of pull request thread fields the forge uses.
type CommentThread struct {
	ID        int        `json:"id"`
	Status    string     `json:"status"` // active, fixed, wontFix, closed, byDesign, pending
	Comments  []*Comment `json:"comments"`
	IsDeleted bool       `json:"isDeleted"`
}

// PullRequestCreateOptions configures pull request creation.
type PullRequestCreateOptions struct {
	SourceRefName string                 `json:"sourceRefName"` // refs/heads/...
	TargetRefName string                 `json:"targetRefName"` // refs/heads/...
	Title         string                 `json:"title"`
	Description   string                 `json:"description,omitempty"`
	IsDraft       bool                   `json:"isDraft"`
	Reviewers     []IdentityRef          `json:"reviewers,omitempty"`
	Labels        []*WebAPITagDefinition `json:"labels,omitempty"`
}

// PullRequestUpdateOptions configures pull request updates.
//
// Pointer fields are omitted when nil, so only the provided fields change.
type PullRequestUpdateOptions struct {
	Title         *string `json:"title,omitempty"`
	Description   *string `json:"description,omitempty"`
	TargetRefName *string `json:"targetRefName,omitempty"`
	IsDraft       *bool   `json:"isDraft,omitempty"`
	Status        *string `json:"status,omitempty"` // "abandoned", "completed", "active"
}

// ReviewerOptions configures a reviewer on a pull request.
type ReviewerOptions struct {
	Vote       int  `json:"vote"`
	IsRequired bool `json:"isRequired"`
}

// ThreadCreateOptions configures creation of a pull request comment thread.
type ThreadCreateOptions struct {
	Comments []ThreadComment `json:"comments"`
	Status   string          `json:"status,omitempty"`
}

// ThreadComment is a single comment within a [ThreadCreateOptions].
type ThreadComment struct {
	ParentCommentID int    `json:"parentCommentId"`
	Content         string `json:"content"`
	CommentType     string `json:"commentType"`
}

// PullRequestListOptions configures pull request listing.
type PullRequestListOptions struct {
	SourceRefName string // refs/heads/...
	TargetRefName string // refs/heads/...
	Status        string // active, abandoned, completed, all
	Top           int    // maximum number of results
}

func (o *PullRequestListOptions) encodeQuery() url.Values {
	values := make(url.Values)
	if o == nil {
		return values
	}
	if o.SourceRefName != "" {
		values.Set("searchCriteria.sourceRefName", o.SourceRefName)
	}
	if o.TargetRefName != "" {
		values.Set("searchCriteria.targetRefName", o.TargetRefName)
	}
	if o.Status != "" {
		values.Set("searchCriteria.status", o.Status)
	}
	if o.Top > 0 {
		values.Set("$top", strconv.Itoa(o.Top))
	}
	return values
}
