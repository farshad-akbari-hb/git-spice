package azuredevops

import (
	"context"
	"errors"
	"path"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// _templatePaths are the locations where Azure DevOps looks for
// pull request description templates.
//
// https://learn.microsoft.com/en-us/azure/devops/repos/git/pull-request-templates
var _templatePaths = []string{
	".azuredevops/pull_request_template.md",
	"docs/pull_request_template.md",
	"pull_request_template.md",
	".vsts/pull_request_template.md",
}

// ChangeTemplatePaths reports the allowed paths for pull request templates.
func (f *Forge) ChangeTemplatePaths() []string {
	return _templatePaths
}

// ListChangeTemplates returns pull request templates defined in the repository.
func (r *Repository) ListChangeTemplates(ctx context.Context) ([]*forge.ChangeTemplate, error) {
	var out []*forge.ChangeTemplate
	for _, p := range _templatePaths {
		item, _, err := r.client.ItemGet(ctx, r.rid.project, r.repoID, p)
		if err != nil {
			if errors.Is(err, azuredevops.ErrNotFound) {
				continue
			}
			return nil, err
		}
		if item.Content == "" {
			continue
		}
		out = append(out, &forge.ChangeTemplate{
			Filename: path.Base(p),
			Body:     item.Content,
		})
	}
	return out, nil
}
