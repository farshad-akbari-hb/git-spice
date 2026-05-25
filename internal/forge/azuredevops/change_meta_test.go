package azuredevops

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.abhg.dev/gs/internal/forge"
)

func TestPR_String(t *testing.T) {
	assert.Equal(t, "!42", (&PR{Number: 42}).String())
}

func TestForge_ChangeID_roundTrip(t *testing.T) {
	f := &Forge{}
	data, err := f.MarshalChangeID(&PR{Number: 7})
	require.NoError(t, err)
	assert.JSONEq(t, `{"number": 7}`, string(data))

	got, err := f.UnmarshalChangeID(data)
	require.NoError(t, err)
	assert.Equal(t, &PR{Number: 7}, got)
}

func TestForge_ChangeMetadata_roundTrip(t *testing.T) {
	f := &Forge{}
	original := &PRMetadata{
		PR:                &PR{Number: 12},
		NavigationComment: &PRComment{PRNumber: 12, ThreadID: 3, CommentID: 5},
	}

	data, err := f.MarshalChangeMetadata(original)
	require.NoError(t, err)

	got, err := f.UnmarshalChangeMetadata(data)
	require.NoError(t, err)
	assert.Equal(t, original, got)

	md := got.(*PRMetadata)
	assert.Equal(t, "azuredevops", md.ForgeID())
	assert.Equal(t, &PR{Number: 12}, md.ChangeID())
	assert.Equal(t, &PRComment{PRNumber: 12, ThreadID: 3, CommentID: 5}, md.NavigationCommentID())
}

func TestPRMetadata_SetNavigationCommentID(t *testing.T) {
	md := &PRMetadata{PR: &PR{Number: 1}}

	md.SetNavigationCommentID(&PRComment{PRNumber: 1, ThreadID: 2, CommentID: 3})
	require.NotNil(t, md.NavigationComment)
	assert.Equal(t, 3, md.NavigationComment.CommentID)

	md.SetNavigationCommentID(nil)
	assert.Nil(t, md.NavigationComment)
	assert.Nil(t, md.NavigationCommentID())
}

func TestForge_UnmarshalChangeMetadata_invalid(t *testing.T) {
	_, err := (&Forge{}).UnmarshalChangeMetadata(json.RawMessage(`not json`))
	require.Error(t, err)
}

var _ forge.ChangeMetadata = (*PRMetadata)(nil)
