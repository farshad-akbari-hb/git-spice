package azuredevops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
	"go.abhg.dev/gs/internal/git"
	"go.abhg.dev/gs/internal/silog"
)

// openTestRepo builds a Repository backed by an httptest server.
//
// The server answers the repository and connectionData lookups performed
// during construction; fn handles all other requests.
func openTestRepo(t *testing.T, fn http.HandlerFunc) *Repository {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/myproject/_apis/git/repositories/myrepo":
			adWriteJSON(t, w, azuredevops.Repository{ID: "repo-guid", Name: "myrepo"})
		case r.Method == http.MethodGet && r.URL.Path == "/_apis/connectionData":
			adWriteJSON(t, w, azuredevops.ConnectionData{
				AuthenticatedUser: azuredevops.Identity{ID: "user-1"},
			})
		default:
			fn(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := azuredevops.NewClient(
		azuredevops.StaticTokenSource(azuredevops.Token{Type: azuredevops.TokenTypeBasic, Value: "t"}),
		&azuredevops.ClientOptions{BaseURL: srv.URL, VSSPSBaseURL: srv.URL},
	)
	require.NoError(t, err)

	rid := &RepositoryID{orgURL: srv.URL, org: "myorg", project: "myproject", repo: "myrepo"}
	repo, err := newRepository(t.Context(), &Forge{}, rid, silog.Nop(), client)
	require.NoError(t, err)
	return repo
}

func TestRepository_SubmitChange(t *testing.T) {
	repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/myproject/_apis/git/repositories/repo-guid/pullrequests", r.URL.Path)

		var body azuredevops.PullRequestCreateOptions
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "refs/heads/feature", body.SourceRefName)
		assert.Equal(t, "refs/heads/main", body.TargetRefName)
		assert.Equal(t, "Add feature", body.Title)
		assert.True(t, body.IsDraft)

		adWriteJSON(t, w, azuredevops.PullRequest{PullRequestID: 101})
	})

	res, err := repo.SubmitChange(t.Context(), forge.SubmitChangeRequest{
		Subject: "Add feature",
		Body:    "desc",
		Base:    "main",
		Head:    "feature",
		Draft:   true,
	})
	require.NoError(t, err)
	assert.Equal(t, &PR{Number: 101}, res.ID)
	assert.Contains(t, res.URL, "/myproject/_git/myrepo/pullrequest/101")
}

func TestRepository_FindChangesByBranch(t *testing.T) {
	repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/myproject/_apis/git/repositories/repo-guid/pullrequests", r.URL.Path)
		assert.Equal(t, "refs/heads/feature", r.URL.Query().Get("searchCriteria.sourceRefName"))
		assert.Equal(t, "all", r.URL.Query().Get("searchCriteria.status"))

		adWriteJSON(t, w, map[string]any{"value": []azuredevops.PullRequest{{
			PullRequestID:         5,
			Title:                 "feat",
			Status:                "active",
			SourceRefName:         "refs/heads/feature",
			TargetRefName:         "refs/heads/main",
			IsDraft:               true,
			LastMergeSourceCommit: &azuredevops.GitCommitRef{CommitID: "abc123"},
		}}})
	})

	changes, err := repo.FindChangesByBranch(t.Context(), "feature", forge.FindChangesOptions{})
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.Equal(t, &PR{Number: 5}, changes[0].ID)
	assert.Equal(t, forge.ChangeOpen, changes[0].State)
	assert.Equal(t, "main", changes[0].BaseName)
	assert.Equal(t, git.Hash("abc123"), changes[0].HeadHash)
	assert.True(t, changes[0].Draft)
}

func TestRepository_FindChangeByID_stateMapping(t *testing.T) {
	tests := []struct {
		status string
		want   forge.ChangeState
	}{
		{"active", forge.ChangeOpen},
		{"completed", forge.ChangeMerged},
		{"abandoned", forge.ChangeClosed},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/myproject/_apis/git/repositories/repo-guid/pullrequests/9", r.URL.Path)
				adWriteJSON(t, w, azuredevops.PullRequest{PullRequestID: 9, Status: tt.status})
			})

			item, err := repo.FindChangeByID(t.Context(), &PR{Number: 9})
			require.NoError(t, err)
			assert.Equal(t, tt.want, item.State)
		})
	}
}

func TestRepository_EditChange(t *testing.T) {
	var gotBody azuredevops.PullRequestUpdateOptions
	repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPatch, r.Method)
		assert.Equal(t, "/myproject/_apis/git/repositories/repo-guid/pullrequests/9", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		adWriteJSON(t, w, azuredevops.PullRequest{PullRequestID: 9})
	})

	require.NoError(t, repo.EditChange(t.Context(), &PR{Number: 9}, forge.EditChangeOptions{
		Base:  "develop",
		Draft: new(false),
	}))

	require.NotNil(t, gotBody.TargetRefName)
	assert.Equal(t, "refs/heads/develop", *gotBody.TargetRefName)
	require.NotNil(t, gotBody.IsDraft)
	assert.False(t, *gotBody.IsDraft)
}

func TestRepository_ChangeStatuses(t *testing.T) {
	repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/myproject/_apis/git/repositories/repo-guid/pullrequests/9", r.URL.Path)
		adWriteJSON(t, w, azuredevops.PullRequest{
			PullRequestID:         9,
			Status:                "completed",
			LastMergeSourceCommit: &azuredevops.GitCommitRef{CommitID: "deadbeef"},
		})
	})

	statuses, err := repo.ChangeStatuses(t.Context(), []forge.ChangeID{&PR{Number: 9}})
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.Equal(t, forge.ChangeMerged, statuses[0].State)
	assert.Equal(t, git.Hash("deadbeef"), statuses[0].HeadHash)
}

func TestRepository_Comments(t *testing.T) {
	const threadsPath = "/myproject/_apis/git/repositories/repo-guid/pullRequests/3/threads"
	repo := openTestRepo(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == threadsPath:
			adWriteJSON(t, w, azuredevops.CommentThread{
				ID:       50,
				Comments: []*azuredevops.Comment{{ID: 60, Content: "hi"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == threadsPath:
			adWriteJSON(t, w, map[string]any{"value": []azuredevops.CommentThread{{
				ID: 50,
				Comments: []*azuredevops.Comment{
					{ID: 60, Content: "hi", Author: azuredevops.IdentityRef{ID: "user-1"}},
					{ID: 61, Content: "system note", CommentType: "system"},
				},
			}}})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})

	id, err := repo.PostChangeComment(t.Context(), &PR{Number: 3}, "hi")
	require.NoError(t, err)
	assert.Equal(t, &PRComment{PRNumber: 3, ThreadID: 50, CommentID: 60}, id)

	var bodies []string
	for item, err := range repo.ListChangeComments(t.Context(), &PR{Number: 3}, nil) {
		require.NoError(t, err)
		bodies = append(bodies, item.Body)
	}
	assert.Equal(t, []string{"hi"}, bodies, "system comments should be filtered out")
}

func adWriteJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(w).Encode(v))
}
