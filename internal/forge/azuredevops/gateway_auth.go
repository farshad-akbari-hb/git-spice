package azuredevops

import (
	"context"
	"errors"
	"fmt"

	"go.abhg.dev/gs/internal/gateway/azuredevops"
)

// newGatewayTokenSource adapts a forge [AuthenticationToken] into a gateway
// token source, selecting the HTTP authentication scheme that matches how
// the token was obtained.
func newGatewayTokenSource(tok *AuthenticationToken) (azuredevops.TokenSource, error) {
	switch tok.AuthType {
	case AuthTypePAT, AuthTypeEnvironmentVariable:
		if tok.AccessToken == "" {
			return nil, errors.New("missing access token")
		}
		return azuredevops.StaticTokenSource(azuredevops.Token{
			Type:  azuredevops.TokenTypeBasic,
			Value: tok.AccessToken,
		}), nil

	case AuthTypeAzureCLI:
		return &azCLITokenSource{cli: newAzureCLI("")}, nil

	default:
		return nil, fmt.Errorf("unknown auth type: %d", tok.AuthType)
	}
}

// azCLITokenSource mints a fresh bearer token from the Azure CLI per request.
type azCLITokenSource struct {
	cli azureCLIClient
}

func (s *azCLITokenSource) Token(ctx context.Context) (azuredevops.Token, error) {
	tok, err := s.cli.Token(ctx)
	if err != nil {
		return azuredevops.Token{}, err
	}
	return azuredevops.Token{Type: azuredevops.TokenTypeBearer, Value: tok}, nil
}
