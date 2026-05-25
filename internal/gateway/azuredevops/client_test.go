package azuredevops

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient_authMethods(t *testing.T) {
	tests := []struct {
		name      string
		token     Token
		wantValue string
	}{
		{
			name:      "PAT",
			token:     Token{Type: TokenTypeBasic, Value: "personal-access-token"},
			wantValue: "Basic " + base64.StdEncoding.EncodeToString([]byte(":personal-access-token")),
		},
		{
			name:      "Bearer",
			token:     Token{Type: TokenTypeBearer, Value: "oauth-token"},
			wantValue: "Bearer oauth-token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tt.wantValue, r.Header.Get("Authorization"))
				assert.Equal(t, "git-spice", r.Header.Get("User-Agent"))
				assert.Equal(t, DefaultAPIVersion, r.URL.Query().Get("api-version"))
				writeJSON(t, w, http.StatusOK, Repository{ID: "repo-guid", Name: "example"})
			}))
			defer srv.Close()

			client := newTestClient(t, srv)
			client.authHeader = mustAuthHeader(t, tt.token)

			repo, _, err := client.RepositoryGet(t.Context(), "proj", "example")
			require.NoError(t, err)
			assert.Equal(t, "repo-guid", repo.ID)
		})
	}
}

func TestBuildAuthHeader(t *testing.T) {
	t.Run("PAT", func(t *testing.T) {
		got, err := mustAuthHeader(t, Token{Type: TokenTypeBasic, Value: "pat"})(t.Context())
		require.NoError(t, err)
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte(":pat"))
		assert.Equal(t, want, got.Get("Authorization"))
	})

	t.Run("Bearer", func(t *testing.T) {
		got, err := mustAuthHeader(t, Token{Type: TokenTypeBearer, Value: "tok"})(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "Bearer tok", got.Get("Authorization"))
	})
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    string
		wantErr string
	}{
		{
			name:    "CloudOrgRoot",
			baseURL: "https://dev.azure.com/myorg",
			want:    "https://dev.azure.com/myorg/",
		},
		{
			name:    "TrailingSlashPreserved",
			baseURL: "https://dev.azure.com/myorg/",
			want:    "https://dev.azure.com/myorg/",
		},
		{
			name:    "LegacyVisualStudioHost",
			baseURL: "https://myorg.visualstudio.com",
			want:    "https://myorg.visualstudio.com/",
		},
		{
			name:    "OnPremCollection",
			baseURL: "https://azuredevops.example.com/DefaultCollection",
			want:    "https://azuredevops.example.com/DefaultCollection/",
		},
		{
			name:    "QueryAndFragmentDropped",
			baseURL: "https://dev.azure.com/myorg?debug=1#frag",
			want:    "https://dev.azure.com/myorg/",
		},
		{
			name:    "EmptyFails",
			baseURL: "",
			wantErr: "empty base URL",
		},
		{
			name:    "MissingSchemeFails",
			baseURL: "dev.azure.com/myorg",
			wantErr: `invalid base URL "dev.azure.com/myorg"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeBaseURL(tt.baseURL)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDeriveVSSPSURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    string
	}{
		{
			name:    "DevAzureCom",
			baseURL: "https://dev.azure.com/myorg/",
			want:    "https://vssps.dev.azure.com/myorg/",
		},
		{
			name:    "LegacyVisualStudio",
			baseURL: "https://myorg.visualstudio.com/",
			want:    "https://myorg.vssps.visualstudio.com/",
		},
		{
			name:    "OnPremUnchanged",
			baseURL: "https://azuredevops.example.com/DefaultCollection/",
			want:    "https://azuredevops.example.com/DefaultCollection/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, deriveVSSPSURL(tt.baseURL))
		})
	}
}

func TestClient_errors(t *testing.T) {
	t.Run("NotFound", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		defer srv.Close()

		client := newTestClient(t, srv)
		_, _, err := client.PullRequestGet(t.Context(), "proj", "repo", 42)
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("ErrorMessage", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusBadRequest, map[string]any{
				"message": "TF401398: The pull request cannot be activated.",
			})
		}))
		defer srv.Close()

		client := newTestClient(t, srv)
		_, _, err := client.PullRequestGet(t.Context(), "proj", "repo", 42)
		require.Error(t, err)

		var apiErr *APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, "TF401398: The pull request cannot be activated.", apiErr.Message)
		assert.Contains(t, apiErr.Error(), "400")
	})
}

func newTestClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()

	client, err := NewClient(
		StaticTokenSource(Token{Type: TokenTypeBasic, Value: "test-token"}),
		&ClientOptions{BaseURL: srv.URL, VSSPSBaseURL: srv.URL},
	)
	require.NoError(t, err)
	return client
}

func mustAuthHeader(t *testing.T, token Token) authHeaderFunc {
	t.Helper()
	fn, err := buildAuthHeader(StaticTokenSource(token))
	require.NoError(t, err)
	return fn
}

func writeJSON(t *testing.T, w http.ResponseWriter, code int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	require.NoError(t, json.NewEncoder(w).Encode(v))
}

func assertJSONBody(t *testing.T, r *http.Request, want string) {
	t.Helper()
	var body any
	require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
	got, err := json.Marshal(body)
	require.NoError(t, err)
	assert.JSONEq(t, want, string(got))
}
