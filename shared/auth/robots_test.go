package auth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/auth"
)

func TestRobotCredentialAndRevoke(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	created, err := svc.CreateRobot(ctx, "  kitchen  ", []string{"CreateCapture", "GetCapture"})
	require.NoError(t, err)
	assert.Equal(t, "kitchen", created.Name)
	assert.Equal(t, []string{"CreateCapture", "GetCapture"}, created.Endpoints)
	assert.NotEmpty(t, created.Credential)

	listed, err := svc.ListRobots(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID)
	assert.Equal(t, []string{"CreateCapture", "GetCapture"}, listed[0].Endpoints)

	token, err := svc.ExchangeRobotCredential(ctx, created.Credential)
	require.NoError(t, err)
	assert.NotEmpty(t, token.AccessToken)
	assert.Equal(t, 900, token.ExpiresIn)

	id, endpoints, err := svc.AuthenticateRobot(ctx, token.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, created.ID, id)
	assert.Equal(t, []string{"CreateCapture", "GetCapture"}, endpoints)

	_, err = svc.Authenticate(ctx, token.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	updated, err := svc.UpdateRobot(ctx, created.ID, []string{"CreateCapture"})
	require.NoError(t, err)
	assert.Equal(t, []string{"CreateCapture"}, updated.Endpoints)

	require.NoError(t, svc.RevokeRobot(ctx, created.ID))

	_, err = svc.ExchangeRobotCredential(ctx, created.Credential)
	require.ErrorIs(t, err, auth.ErrInvalidCredential)

	_, _, err = svc.AuthenticateRobot(ctx, token.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	listed, err = svc.ListRobots(ctx)
	require.NoError(t, err)
	assert.Empty(t, listed)

	err = svc.RevokeRobot(ctx, created.ID)
	require.ErrorIs(t, err, auth.ErrRobotNotFound)
}

func TestCreateRobotRequiresName(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateRobot(context.Background(), "  ", []string{"CreateCapture"})
	require.ErrorIs(t, err, auth.ErrRobotName)
}
