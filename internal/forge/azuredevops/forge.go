// Package azuredevops provides a wrapper around Azure DevOps's APIs
// in a manner compliant with the [forge.Forge] interface.
package azuredevops

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/forge/forgeurl"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
	"go.abhg.dev/gs/internal/silog"
)

// DefaultURL is the default base URL for Azure DevOps Services.
const DefaultURL = "https://dev.azure.com"

// Options defines command line options for the Azure DevOps Forge.
// These are all hidden in the CLI,
// and are expected to be set only via environment variables.
type Options struct {
	// URL is the base URL for Azure DevOps.
	// Override this for on-premise Azure DevOps Server instances.
	URL string `name:"azure-devops-url" hidden:"" config:"forge.azureDevops.url" env:"AZURE_DEVOPS_URL" help:"Base URL for Azure DevOps"`

	// Token is a fixed token used to authenticate with Azure DevOps.
	// This may be used to skip the login flow.
	Token string `name:"azure-devops-token" hidden:"" env:"AZURE_DEVOPS_TOKEN" help:"Azure DevOps API token"`
}

// Forge builds an Azure DevOps Forge.
type Forge struct {
	Options Options

	// Log specifies the logger to use.
	Log *silog.Logger
}

var (
	_ forge.Forge           = (*Forge)(nil)
	_ forge.WithDisplayName = (*Forge)(nil)
)

func (f *Forge) logger() *silog.Logger {
	if f.Log == nil {
		return silog.Nop()
	}
	return f.Log.WithPrefix("azuredevops")
}

// URL returns the base URL configured for the Azure DevOps Forge
// or the default URL if none is set.
func (f *Forge) URL() string {
	return cmp.Or(f.Options.URL, DefaultURL)
}

// ID reports a unique key for this forge.
func (*Forge) ID() string { return "azuredevops" }

// DisplayName returns a human-friendly name for the forge.
func (*Forge) DisplayName() string { return "Azure DevOps" }

// CLIPlugin returns the CLI plugin for the Azure DevOps Forge.
func (f *Forge) CLIPlugin() any { return &f.Options }

// ParseRemoteURL parses the given remote URL and returns a [RepositoryID]
// for the Azure DevOps repository it points to.
//
// It returns [forge.ErrUnsupportedURL] if the remote URL
// is not a valid Azure DevOps URL.
func (f *Forge) ParseRemoteURL(remoteURL string) (forge.RepositoryID, error) {
	rid, err := extractRepoInfo(f.URL(), remoteURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", forge.ErrUnsupportedURL, err)
	}
	return rid, nil
}

// OpenRepository opens the Azure DevOps repository that the given ID points to.
func (f *Forge) OpenRepository(ctx context.Context, token forge.AuthenticationToken, id forge.RepositoryID) (forge.Repository, error) {
	rid := mustRepositoryID(id)

	tokenSource, err := newGatewayTokenSource(token.(*AuthenticationToken))
	if err != nil {
		return nil, fmt.Errorf("build Azure DevOps token source: %w", err)
	}

	client, err := azuredevops.NewClient(tokenSource, &azuredevops.ClientOptions{
		BaseURL: rid.orgURL,
	})
	if err != nil {
		return nil, fmt.Errorf("create Azure DevOps client: %w", err)
	}

	return newRepository(ctx, f, rid, f.logger(), client)
}

// RepositoryID is a unique identifier for an Azure DevOps repository.
type RepositoryID struct {
	// orgURL is the organization (or collection) root URL,
	// e.g. "https://dev.azure.com/myorg".
	// This is used as the gateway client's base URL.
	orgURL string // required

	org     string // required
	project string // required
	repo    string // required
}

var _ forge.RepositoryID = (*RepositoryID)(nil)

func mustRepositoryID(id forge.RepositoryID) *RepositoryID {
	rid, ok := id.(*RepositoryID)
	if !ok {
		panic(fmt.Sprintf("expected *RepositoryID, got %T", id))
	}
	return rid
}

// String returns a human-readable name for the repository ID.
func (rid *RepositoryID) String() string {
	return rid.org + "/" + rid.project + "/" + rid.repo
}

// ChangeURL returns the web URL for a pull request hosted on Azure DevOps.
func (rid *RepositoryID) ChangeURL(id forge.ChangeID) string {
	return fmt.Sprintf("%s/%s/_git/%s/pullrequest/%d",
		rid.orgURL,
		url.PathEscape(rid.project),
		url.PathEscape(rid.repo),
		mustPR(id).Number,
	)
}

// extractRepoInfo parses an Azure DevOps remote URL into a RepositoryID.
//
// It recognizes the modern dev.azure.com host, the legacy
// {org}.visualstudio.com host, their SSH variants, and on-prem
// Azure DevOps Server instances reachable at the configured base URL.
func extractRepoInfo(configuredBaseURL, remoteURL string) (*RepositoryID, error) {
	u, err := forgeurl.Parse(remoteURL)
	if err != nil {
		return nil, err
	}

	host := u.Hostname()
	segs := splitGitPath(u.Path)

	var orgURL, org, project, repo string
	switch {
	case host == "dev.azure.com" || host == "ssh.dev.azure.com":
		if len(segs) > 0 && segs[0] == "v3" {
			// SSH: v3/{org}/{project}/{repo}
			if len(segs) < 4 {
				return nil, fmt.Errorf("path %q is not an Azure DevOps repository", u.Path)
			}
			org, project, repo = segs[1], segs[2], segs[3]
		} else {
			// HTTPS: {org}/{project}/_git/{repo}
			if len(segs) < 1 {
				return nil, fmt.Errorf("path %q is missing organization", u.Path)
			}
			org = segs[0]
			project, repo, err = findGitRepo(segs[1:])
			if err != nil {
				return nil, err
			}
		}
		orgURL = "https://dev.azure.com/" + org

	case host == "vs-ssh.visualstudio.com":
		// SSH legacy: v3/{org}/{project}/{repo}
		if len(segs) < 4 || segs[0] != "v3" {
			return nil, fmt.Errorf("path %q is not an Azure DevOps repository", u.Path)
		}
		org, project, repo = segs[1], segs[2], segs[3]
		orgURL = "https://" + org + ".visualstudio.com"

	case strings.HasSuffix(host, ".visualstudio.com"):
		// HTTPS legacy: {org}.visualstudio.com/{project}/_git/{repo}
		org = strings.TrimSuffix(host, ".visualstudio.com")
		project, repo, err = findGitRepo(segs)
		if err != nil {
			return nil, err
		}
		orgURL = "https://" + org + ".visualstudio.com"

	default:
		// On-prem Azure DevOps Server reachable at the configured base URL.
		baseU, perr := url.Parse(configuredBaseURL)
		if perr != nil {
			return nil, fmt.Errorf("bad base URL: %w", perr)
		}
		forgeurl.StripDefaultPort(baseU, u)
		if !forgeurl.MatchesHost(baseU, u) {
			return nil, fmt.Errorf(
				"%v is not an Azure DevOps URL: expected host %q, got %q",
				u, baseU.Host, u.Host,
			)
		}

		baseSegs := splitGitPath(baseU.Path)
		if len(segs) < len(baseSegs) {
			return nil, fmt.Errorf("path %q is not under %q", u.Path, baseU.Path)
		}
		rest := segs[len(baseSegs):]
		project, repo, err = findGitRepo(rest)
		if err != nil {
			return nil, err
		}
		if len(baseSegs) > 0 {
			org = baseSegs[len(baseSegs)-1]
		} else {
			org = host
		}
		orgURL = strings.TrimRight(configuredBaseURL, "/")
	}

	if org == "" || project == "" || repo == "" {
		return nil, fmt.Errorf("path %q is not an Azure DevOps repository", u.Path)
	}

	return &RepositoryID{orgURL: orgURL, org: org, project: project, repo: repo}, nil
}

// splitGitPath splits a URL path into segments,
// trimming surrounding slashes and the ".git" suffix from the last segment.
func splitGitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	segs := strings.Split(p, "/")
	last := len(segs) - 1
	segs[last] = strings.TrimSuffix(segs[last], ".git")
	return segs
}

// findGitRepo locates the project and repository around a "_git" marker.
//
// It expects segments shaped like {project}/_git/{repo}, optionally with
// a collection prefix before the project.
func findGitRepo(segs []string) (project, repo string, err error) {
	for i, s := range segs {
		if s == "_git" {
			if i < 1 || i+1 >= len(segs) {
				return "", "", fmt.Errorf("malformed _git path: %v", segs)
			}
			return segs[i-1], segs[i+1], nil
		}
	}
	return "", "", fmt.Errorf("path %v does not contain a _git segment", segs)
}
