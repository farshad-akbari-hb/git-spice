package azuredevops

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.abhg.dev/gs/internal/secret"
	"go.abhg.dev/gs/internal/xec/xectest"
	"go.uber.org/mock/gomock"
)

func TestAuthType_textRoundTrip(t *testing.T) {
	for _, at := range []AuthType{AuthTypePAT, AuthTypeAzureCLI} {
		b, err := at.MarshalText()
		require.NoError(t, err)

		var got AuthType
		require.NoError(t, got.UnmarshalText(b))
		assert.Equal(t, at, got)
	}
}

func TestAuthType_marshalEnvVarFails(t *testing.T) {
	_, err := AuthTypeEnvironmentVariable.MarshalText()
	require.Error(t, err)
}

func TestAuthType_String(t *testing.T) {
	assert.Equal(t, "Personal Access Token", AuthTypePAT.String())
	assert.Equal(t, "Azure CLI", AuthTypeAzureCLI.String())
	assert.Equal(t, "Environment Variable", AuthTypeEnvironmentVariable.String())
}

func TestForge_LoadAuthenticationToken_envVar(t *testing.T) {
	f := &Forge{Options: Options{Token: "env-pat"}}

	tok, err := f.LoadAuthenticationToken(new(secret.MemoryStash))
	require.NoError(t, err)

	ado := tok.(*AuthenticationToken)
	assert.Equal(t, "env-pat", ado.AccessToken)
	assert.Equal(t, AuthTypeEnvironmentVariable, ado.AuthType)
}

func TestForge_SaveAuthenticationToken_skipsEnvVar(t *testing.T) {
	f := &Forge{Options: Options{Token: "env-pat"}}

	var stash secret.MemoryStash
	require.NoError(t, f.SaveAuthenticationToken(&stash, &AuthenticationToken{
		AuthType:    AuthTypeEnvironmentVariable,
		AccessToken: "env-pat",
	}))

	_, err := stash.LoadSecret(f.URL(), "token")
	require.Error(t, err, "token from env var should not be saved")
}

func TestForge_SaveLoad_PAT(t *testing.T) {
	f := &Forge{}

	var stash secret.MemoryStash
	require.NoError(t, f.SaveAuthenticationToken(&stash, &AuthenticationToken{
		AuthType:    AuthTypePAT,
		AccessToken: "secret-pat",
	}))

	tok, err := f.LoadAuthenticationToken(&stash)
	require.NoError(t, err)

	ado := tok.(*AuthenticationToken)
	assert.Equal(t, AuthTypePAT, ado.AuthType)
	assert.Equal(t, "secret-pat", ado.AccessToken)
}

func TestForge_SaveAuthenticationToken_validation(t *testing.T) {
	f := &Forge{}

	t.Run("PATWithoutToken", func(t *testing.T) {
		err := f.SaveAuthenticationToken(new(secret.MemoryStash), &AuthenticationToken{
			AuthType: AuthTypePAT,
		})
		require.Error(t, err)
	})

	t.Run("AzureCLIWithToken", func(t *testing.T) {
		err := f.SaveAuthenticationToken(new(secret.MemoryStash), &AuthenticationToken{
			AuthType:    AuthTypeAzureCLI,
			AccessToken: "should-not-be-here",
		})
		require.Error(t, err)
	})
}

func TestForge_SaveLoad_AzureCLI(t *testing.T) {
	f := &Forge{}

	var stash secret.MemoryStash
	require.NoError(t, f.SaveAuthenticationToken(&stash, &AuthenticationToken{
		AuthType: AuthTypeAzureCLI,
	}))

	tok, err := f.LoadAuthenticationToken(&stash)
	require.NoError(t, err)
	assert.Equal(t, AuthTypeAzureCLI, tok.(*AuthenticationToken).AuthType)
}

func TestAzureCLI_Token(t *testing.T) {
	cli := newAzureCLI("az")
	execer := xectest.NewMockExecer(gomock.NewController(t))
	cli.execer = execer

	t.Run("Okay", func(t *testing.T) {
		execer.EXPECT().
			Output(gomock.Any()).
			Return([]byte(`{"accessToken":"abc.def.ghi","expiresOn":"2026-01-01"}`), nil)

		token, err := cli.Token(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "abc.def.ghi", token)
	})

	t.Run("CommandError", func(t *testing.T) {
		execer.EXPECT().
			Output(gomock.Any()).
			Return(nil, errors.New("not logged in"))

		_, err := cli.Token(t.Context())
		require.Error(t, err)
	})

	t.Run("EmptyToken", func(t *testing.T) {
		execer.EXPECT().
			Output(gomock.Any()).
			Return([]byte(`{"accessToken":""}`), nil)

		_, err := cli.Token(t.Context())
		require.Error(t, err)
	})
}

func TestGatewayTokenSource(t *testing.T) {
	t.Run("PAT", func(t *testing.T) {
		ts, err := newGatewayTokenSource(&AuthenticationToken{AuthType: AuthTypePAT, AccessToken: "pat"})
		require.NoError(t, err)
		tok, err := ts.Token(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "pat", tok.Value)
	})

	t.Run("MissingToken", func(t *testing.T) {
		_, err := newGatewayTokenSource(&AuthenticationToken{AuthType: AuthTypePAT})
		require.Error(t, err)
	})
}
