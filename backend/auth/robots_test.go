package auth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/auth"
)

func TestRobotCredentialAndRevoke(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	created, err := svc.CreateRobot(ctx, "  kitchen  ")
	require.NoError(t, err)
	assert.Equal(t, "kitchen", created.Name)
	assert.NotEmpty(t, created.Credential)

	listed, err := svc.ListRobots(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID)

	token, err := svc.ExchangeRobotCredential(ctx, created.Credential)
	require.NoError(t, err)
	assert.NotEmpty(t, token.AccessToken)
	assert.Equal(t, 900, token.ExpiresIn)

	id, err := svc.AuthenticateRobot(ctx, token.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, created.ID, id)

	_, err = svc.Authenticate(ctx, token.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	require.NoError(t, svc.RevokeRobot(ctx, created.ID))

	_, err = svc.ExchangeRobotCredential(ctx, created.Credential)
	require.ErrorIs(t, err, auth.ErrInvalidCredential)

	_, err = svc.AuthenticateRobot(ctx, token.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	listed, err = svc.ListRobots(ctx)
	require.NoError(t, err)
	assert.Empty(t, listed)

	err = svc.RevokeRobot(ctx, created.ID)
	require.ErrorIs(t, err, auth.ErrRobotNotFound)
}

func TestCreateRobotRequiresName(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateRobot(context.Background(), "  ")
	require.ErrorIs(t, err, auth.ErrRobotName)
}
