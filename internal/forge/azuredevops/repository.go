package azuredevops

import (
	"context"
	"fmt"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/gateway/azuredevops"
	"go.abhg.dev/gs/internal/silog"
)

// Repository is an Azure DevOps repository.
type Repository struct {
	client *azuredevops.Client

	rid    *RepositoryID
	repoID string // repository GUID
	userID string // authenticated user identity ID

	log   *silog.Logger
	forge *Forge
}

var (
	_ forge.Repository    = (*Repository)(nil)
	_ forge.WithChangeURL = (*Repository)(nil)
)

func newRepository(
	ctx context.Context,
	f *Forge,
	rid *RepositoryID,
	log *silog.Logger,
	client *azuredevops.Client,
) (*Repository, error) {
	repo, _, err := client.RepositoryGet(ctx, rid.project, rid.repo)
	if err != nil {
		return nil, fmt.Errorf("get repository: %w", err)
	}

	conn, _, err := client.ConnectionData(ctx)
	if err != nil {
		return nil, fmt.Errorf("get connection data: %w", err)
	}

	log.Debug("Opened Azure DevOps repository",
		"repository", rid.String(), "id", repo.ID)

	return &Repository{
		client: client,
		rid:    rid,
		repoID: repo.ID,
		userID: conn.AuthenticatedUser.ID,
		log:    log,
		forge:  f,
	}, nil
}

// Forge returns the forge this repository belongs to.
func (r *Repository) Forge() forge.Forge { return r.forge }

// ChangeURL returns the web URL for viewing the given pull request.
//
// Azure DevOps markdown does not reliably auto-expand pull request
// references, so stack navigation comments use full URLs.
func (r *Repository) ChangeURL(id forge.ChangeID) string {
	return r.rid.ChangeURL(id)
}

// resolveIdentityIDs converts user display names or emails
// to Azure DevOps identity IDs.
func (r *Repository) resolveIdentityIDs(ctx context.Context, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(names))
	for _, name := range names {
		identities, _, err := r.client.IdentitySearch(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("lookup identity %q: %w", name, err)
		}
		if len(identities) == 0 {
			return nil, fmt.Errorf("identity not found: %q", name)
		}
		ids = append(ids, identities[0].ID)
		r.log.Debug("Resolved identity", "name", name, "id", identities[0].ID)
	}
	return ids, nil
}
