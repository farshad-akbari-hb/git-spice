package azuredevops

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.abhg.dev/gs/internal/forge"
	"go.abhg.dev/gs/internal/secret"
	"go.abhg.dev/gs/internal/text"
	"go.abhg.dev/gs/internal/ui"
	"go.abhg.dev/gs/internal/xec"
)

// _azureDevOpsResourceID is the well-known Microsoft Entra resource ID
// for Azure DevOps. It is used to request access tokens from the Azure CLI.
const _azureDevOpsResourceID = "499b84ac-1321-427f-aa17-267ca6975798"

// AuthenticationToken defines the token returned by the Azure DevOps forge.
type AuthenticationToken struct {
	forge.AuthenticationToken

	// AuthType specifies the kind of authentication method used.
	//
	// For AuthTypeAzureCLI, AccessToken is not used; a fresh token is
	// requested from the Azure CLI for each session.
	AuthType AuthType `json:"auth_type,omitempty"` // required

	// AccessToken is the Azure DevOps Personal Access Token.
	//
	// Used for AuthTypePAT and AuthTypeEnvironmentVariable.
	AccessToken string `json:"access_token,omitempty"`
}

var _ forge.AuthenticationToken = (*AuthenticationToken)(nil)

// AuthType specifies the kind of authentication method used.
type AuthType int

const (
	// AuthTypePAT states that Personal Access Token authentication was used.
	AuthTypePAT AuthType = iota

	// AuthTypeAzureCLI states that Azure CLI authentication was used.
	AuthTypeAzureCLI

	// AuthTypeEnvironmentVariable states
	// that the token was set via an environment variable.
	//
	// This is not a real authentication method.
	AuthTypeEnvironmentVariable AuthType = 100
)

// MarshalText implements encoding.TextMarshaler.
func (a AuthType) MarshalText() ([]byte, error) {
	switch a {
	case AuthTypePAT:
		return []byte("pat"), nil
	case AuthTypeAzureCLI:
		return []byte("azure-cli"), nil
	case AuthTypeEnvironmentVariable:
		return nil, errors.New("should never save AuthTypeEnvironmentVariable")
	default:
		return nil, fmt.Errorf("unknown auth type: %d", a)
	}
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (a *AuthType) UnmarshalText(b []byte) error {
	switch string(b) {
	case "pat":
		*a = AuthTypePAT
	case "azure-cli":
		*a = AuthTypeAzureCLI
	default:
		return fmt.Errorf("unknown auth type: %q", b)
	}
	return nil
}

// String returns the string representation of the AuthType.
func (a AuthType) String() string {
	switch a {
	case AuthTypePAT:
		return "Personal Access Token"
	case AuthTypeAzureCLI:
		return "Azure CLI"
	case AuthTypeEnvironmentVariable:
		return "Environment Variable"
	default:
		return fmt.Sprintf("AuthType(%d)", int(a))
	}
}

// AuthenticationFlow prompts the user to authenticate with Azure DevOps.
// This rejects the request if the user is already authenticated
// with an AZURE_DEVOPS_TOKEN environment variable.
func (f *Forge) AuthenticationFlow(ctx context.Context, view ui.View) (forge.AuthenticationToken, error) {
	log := f.logger()
	if f.Options.Token != "" {
		log.Error("Already authenticated with AZURE_DEVOPS_TOKEN.")
		log.Error("Unset AZURE_DEVOPS_TOKEN to login with a different method.")
		return nil, errors.New("already authenticated")
	}

	auth, err := selectAuthenticator(view)
	if err != nil {
		return nil, fmt.Errorf("select authenticator: %w", err)
	}

	return auth.Authenticate(ctx, view)
}

// SaveAuthenticationToken saves the given authentication token to the stash.
func (f *Forge) SaveAuthenticationToken(stash secret.Stash, t forge.AuthenticationToken) error {
	tok := t.(*AuthenticationToken)
	if f.Options.Token != "" && f.Options.Token == tok.AccessToken {
		// If the user has set AZURE_DEVOPS_TOKEN,
		// we should not save it to the stash.
		return nil
	}

	switch tok.AuthType {
	case AuthTypePAT:
		if tok.AccessToken == "" {
			return errors.New("access token is required")
		}
	case AuthTypeAzureCLI:
		if tok.AccessToken != "" {
			return errors.New("access token must not be set for Azure CLI")
		}
	case AuthTypeEnvironmentVariable:
		return errors.New("should never save AuthTypeEnvironmentVariable")
	default:
		return fmt.Errorf("unknown auth type: %d", tok.AuthType)
	}

	bs, err := json.Marshal(tok)
	if err != nil {
		return fmt.Errorf("marshal token: %w", err)
	}

	f.logger().Debug("Saving authentication token to local secret storage")
	return stash.SaveSecret(f.URL(), "token", string(bs))
}

// LoadAuthenticationToken loads the authentication token from the stash.
// If the user has set AZURE_DEVOPS_TOKEN, it will be used instead.
func (f *Forge) LoadAuthenticationToken(stash secret.Stash) (forge.AuthenticationToken, error) {
	if f.Options.Token != "" {
		return &AuthenticationToken{
			AccessToken: f.Options.Token,
			AuthType:    AuthTypeEnvironmentVariable,
		}, nil
	}

	tokstr, err := stash.LoadSecret(f.URL(), "token")
	if err != nil {
		return nil, fmt.Errorf("load token: %w", err)
	}

	var tok AuthenticationToken
	if err := json.Unmarshal([]byte(tokstr), &tok); err != nil {
		return nil, fmt.Errorf("unmarshal token: %w", err)
	}
	return &tok, nil
}

// ClearAuthenticationToken removes the authentication token from the stash.
func (f *Forge) ClearAuthenticationToken(stash secret.Stash) error {
	f.logger().Debug("Clearing authentication token from local secret storage")
	return stash.DeleteSecret(f.URL(), "token")
}

type authenticator interface {
	Authenticate(context.Context, ui.View) (*AuthenticationToken, error)
}

var _execLookPath = xec.LookPath

var _authenticationMethods = []struct {
	Title       string
	Description func(ui.Theme, bool) string
	Build       func() authenticator
}{
	{
		Title:       "Personal Access Token",
		Description: patDesc,
		Build:       func() authenticator { return &PATAuthenticator{} },
	},
	{
		Title:       "Azure CLI",
		Description: azDesc,
		Build: func() authenticator {
			// Offer this option only if the user has the Azure CLI installed.
			azExe, err := _execLookPath("az")
			if err != nil {
				return nil
			}
			return &CLIAuthenticator{CLI: newAzureCLI(azExe)}
		},
	},
}

func selectAuthenticator(view ui.View) (authenticator, error) {
	var methods []ui.ListItem[authenticator]
	for _, m := range _authenticationMethods {
		if auth := m.Build(); auth != nil {
			methods = append(methods, ui.ListItem[authenticator]{
				Title:       m.Title,
				Description: m.Description,
				Value:       auth,
			})
		}
	}

	var method authenticator
	field := ui.NewList[authenticator]().
		WithTitle("Select an authentication method").
		WithItems(methods...).
		WithValue(&method)
	err := ui.Run(view, field)
	return method, err
}

func patDesc(_ ui.Theme, _ bool) string {
	return text.Dedent(`
	Enter a Personal Access Token generated from Azure DevOps.
	The token needs the 'Code (Read & Write)' and 'Pull Request' scopes.
	`)
}

func azDesc(_ ui.Theme, _ bool) string {
	return text.Dedent(`
	Re-use an existing Azure CLI ('az') session.
	You must be logged in with 'az login' for this to work.
	`)
}

// PATAuthenticator implements PAT authentication for Azure DevOps.
type PATAuthenticator struct{}

// Authenticate prompts the user for a Personal Access Token.
func (a *PATAuthenticator) Authenticate(_ context.Context, view ui.View) (*AuthenticationToken, error) {
	var token string
	err := ui.Run(view, ui.NewInput().
		WithTitle("Enter Personal Access Token").
		WithValidate(func(input string) error {
			if strings.TrimSpace(input) == "" {
				return errors.New("token is required")
			}
			return nil
		}).WithValue(&token),
	)

	return &AuthenticationToken{
		AccessToken: token,
		AuthType:    AuthTypePAT,
	}, err
}

// CLIAuthenticator implements Azure CLI authentication.
// It verifies that the CLI can mint a token and stores only the auth type;
// a fresh token is requested for each session.
type CLIAuthenticator struct {
	CLI azureCLIClient // required
}

// Authenticate verifies that the Azure CLI is authenticated.
func (a *CLIAuthenticator) Authenticate(ctx context.Context, _ ui.View) (*AuthenticationToken, error) {
	if _, err := a.CLI.Token(ctx); err != nil {
		return nil, fmt.Errorf("az is not authenticated: %w", err)
	}
	return &AuthenticationToken{AuthType: AuthTypeAzureCLI}, nil
}

// azureCLIClient mints Azure DevOps access tokens from the Azure CLI.
type azureCLIClient interface {
	Token(context.Context) (string, error)
}

type azureCLI struct {
	AZ string // path to the az executable

	execer xec.Execer
}

func newAzureCLI(az string) *azureCLI {
	return &azureCLI{AZ: cmp.Or(az, "az")}
}

// Token returns an Azure DevOps access token from the Azure CLI.
func (a *azureCLI) Token(ctx context.Context) (string, error) {
	cmd := xec.Command(ctx, nil, a.AZ,
		"account", "get-access-token",
		"--resource", _azureDevOpsResourceID,
		"--output", "json").
		WithExecer(a.execer)

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("az account get-access-token: %w", err)
	}

	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return "", fmt.Errorf("parse az output: %w", err)
	}
	if resp.AccessToken == "" {
		return "", errors.New("az returned an empty access token")
	}
	return resp.AccessToken, nil
}
