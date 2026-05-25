package azuredevops

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.abhg.dev/gs/internal/forge"
)

func TestForge_ID(t *testing.T) {
	f := &Forge{}
	assert.Equal(t, "azuredevops", f.ID())
	assert.Equal(t, "Azure DevOps", f.DisplayName())
}

func TestForge_ParseRemoteURL(t *testing.T) {
	tests := []struct {
		name      string
		baseURL   string // forge Options.URL; empty uses default
		remoteURL string

		wantOrgURL  string
		wantOrg     string
		wantProject string
		wantRepo    string
	}{
		{
			name:        "CloudHTTPS",
			remoteURL:   "https://dev.azure.com/myorg/myproject/_git/myrepo",
			wantOrgURL:  "https://dev.azure.com/myorg",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "CloudHTTPSGitSuffix",
			remoteURL:   "https://dev.azure.com/myorg/myproject/_git/myrepo.git",
			wantOrgURL:  "https://dev.azure.com/myorg",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "CloudHTTPSWithUserInfo",
			remoteURL:   "https://myorg@dev.azure.com/myorg/myproject/_git/myrepo",
			wantOrgURL:  "https://dev.azure.com/myorg",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "CloudSSH",
			remoteURL:   "git@ssh.dev.azure.com:v3/myorg/myproject/myrepo",
			wantOrgURL:  "https://dev.azure.com/myorg",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "LegacyVisualStudioHTTPS",
			remoteURL:   "https://myorg.visualstudio.com/myproject/_git/myrepo",
			wantOrgURL:  "https://myorg.visualstudio.com",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "LegacyVisualStudioSSH",
			remoteURL:   "myorg@vs-ssh.visualstudio.com:v3/myorg/myproject/myrepo",
			wantOrgURL:  "https://myorg.visualstudio.com",
			wantOrg:     "myorg",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
		{
			name:        "OnPremCollection",
			baseURL:     "https://devops.example.com/tfs/DefaultCollection",
			remoteURL:   "https://devops.example.com/tfs/DefaultCollection/myproject/_git/myrepo",
			wantOrgURL:  "https://devops.example.com/tfs/DefaultCollection",
			wantOrg:     "DefaultCollection",
			wantProject: "myproject",
			wantRepo:    "myrepo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &Forge{Options: Options{URL: tt.baseURL}}
			id, err := f.ParseRemoteURL(tt.remoteURL)
			require.NoError(t, err)

			rid, ok := id.(*RepositoryID)
			require.True(t, ok)
			assert.Equal(t, tt.wantOrgURL, rid.orgURL, "orgURL")
			assert.Equal(t, tt.wantOrg, rid.org, "org")
			assert.Equal(t, tt.wantProject, rid.project, "project")
			assert.Equal(t, tt.wantRepo, rid.repo, "repo")
		})
	}
}

func TestForge_ParseRemoteURL_unsupported(t *testing.T) {
	tests := []struct {
		name      string
		remoteURL string
	}{
		{name: "GitHub", remoteURL: "https://github.com/foo/bar.git"},
		{name: "GitLab", remoteURL: "https://gitlab.com/foo/bar.git"},
		{name: "MissingGitSegment", remoteURL: "https://dev.azure.com/myorg/myproject/myrepo"},
		{name: "TooFewSegments", remoteURL: "https://dev.azure.com/myorg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Forge{}).ParseRemoteURL(tt.remoteURL)
			require.Error(t, err)
			assert.ErrorIs(t, err, forge.ErrUnsupportedURL)
		})
	}
}

func TestRepositoryID(t *testing.T) {
	rid := &RepositoryID{
		orgURL:  "https://dev.azure.com/myorg",
		org:     "myorg",
		project: "myproject",
		repo:    "myrepo",
	}
	assert.Equal(t, "myorg/myproject/myrepo", rid.String())
	assert.Equal(t,
		"https://dev.azure.com/myorg/myproject/_git/myrepo/pullrequest/42",
		rid.ChangeURL(&PR{Number: 42}),
	)
}
