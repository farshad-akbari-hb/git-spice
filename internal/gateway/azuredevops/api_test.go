package azuredevops

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_PullRequestCreate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/proj/_apis/git/repositories/repo-guid/pullrequests", r.URL.Path)
		assertJSONBody(t, r, `{
			"sourceRefName": "refs/heads/feature",
			"targetRefName": "refs/heads/main",
			"title": "Add feature",
			"description": "body",
			"isDraft": true
		}`)
		writeJSON(t, w, http.StatusCreated, PullRequest{
			PullRequestID: 123,
			Title:         "Add feature",
			Status:        "active",
			IsDraft:       true,
		})
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	pr, _, err := client.PullRequestCreate(t.Context(), "proj", "repo-guid", &PullRequestCreateOptions{
		SourceRefName: "refs/heads/feature",
		TargetRefName: "refs/heads/main",
		Title:         "Add feature",
		Description:   "body",
		IsDraft:       true,
	})
	require.NoError(t, err)
	assert.Equal(t, 123, pr.PullRequestID)
	assert.True(t, pr.IsDraft)
}

func TestClient_PullRequestList_searchCriteria(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		q := r.URL.Query()
		assert.Equal(t, "refs/heads/feature", q.Get("searchCriteria.sourceRefName"))
		assert.Equal(t, "active", q.Get("searchCriteria.status"))
		assert.Equal(t, "5", q.Get("$top"))
		writeJSON(t, w, http.StatusOK, map[string]any{
			"count": 1,
			"value": []PullRequest{
				{PullRequestID: 7, SourceRefName: "refs/heads/feature", TargetRefName: "refs/heads/main", Status: "active"},
			},
		})
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	prs, _, err := client.PullRequestList(t.Context(), "proj", "repo-guid", &PullRequestListOptions{
		SourceRefName: "refs/heads/feature",
		Status:        "active",
		Top:           5,
	})
	require.NoError(t, err)
	require.Len(t, prs, 1)
	assert.Equal(t, 7, prs[0].PullRequestID)
}

func TestClient_PullRequestUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPatch, r.Method)
		assert.Equal(t, "/proj/_apis/git/repositories/repo-guid/pullrequests/9", r.URL.Path)
		assertJSONBody(t, r, `{"targetRefName": "refs/heads/develop", "isDraft": false}`)
		writeJSON(t, w, http.StatusOK, PullRequest{PullRequestID: 9, TargetRefName: "refs/heads/develop"})
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	base := "refs/heads/develop"
	draft := false
	pr, _, err := client.PullRequestUpdate(t.Context(), "proj", "repo-guid", 9, &PullRequestUpdateOptions{
		TargetRefName: &base,
		IsDraft:       &draft,
	})
	require.NoError(t, err)
	assert.Equal(t, "refs/heads/develop", pr.TargetRefName)
}

func TestClient_PullRequestThreadCreate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/proj/_apis/git/repositories/repo-guid/pullRequests/3/threads", r.URL.Path)
		writeJSON(t, w, http.StatusCreated, CommentThread{
			ID:       11,
			Comments: []*Comment{{ID: 1, Content: "hello"}},
		})
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	thread, _, err := client.PullRequestThreadCreate(t.Context(), "proj", "repo-guid", 3, &ThreadCreateOptions{
		Comments: []ThreadComment{{Content: "hello", CommentType: "text"}},
	})
	require.NoError(t, err)
	assert.Equal(t, 11, thread.ID)
	require.Len(t, thread.Comments, 1)
	assert.Equal(t, 1, thread.Comments[0].ID)
}

func TestClient_IdentitySearch_usesVSSPSHost(t *testing.T) {
	var gotPath, gotFilter, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotFilter = r.URL.Query().Get("filterValue")
		gotVersion = r.URL.Query().Get("api-version")
		writeJSON(t, w, http.StatusOK, map[string]any{
			"value": []Identity{{ID: "id-1", ProviderDisplayName: "Alice"}},
		})
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	ids, _, err := client.IdentitySearch(t.Context(), "alice@example.com")
	require.NoError(t, err)
	require.Len(t, ids, 1)
	assert.Equal(t, "id-1", ids[0].ID)
	assert.Equal(t, "/_apis/identities", gotPath)
	assert.Equal(t, "alice@example.com", gotFilter)
	assert.Equal(t, "7.1-preview.1", gotVersion)
}
