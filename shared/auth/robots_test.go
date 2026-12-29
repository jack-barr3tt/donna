package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestRobotTokenAndRevoke(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	created, err := svc.CreateRobot(ctx, "  kitchen  ", []string{"CreateThread", "GetThread"}, auth.RobotExpiry30d)
	require.NoError(t, err)
	assert.Equal(t, "kitchen", created.Name)
	assert.Equal(t, []string{"CreateThread", "GetThread"}, created.Endpoints)
	assert.NotEmpty(t, created.Token)
	require.NotNil(t, created.ExpiresAt)
	assert.WithinDuration(t, time.Now().Add(30*24*time.Hour), *created.ExpiresAt, time.Minute)

	listed, err := svc.ListRobots(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID)
	assert.Equal(t, []string{"CreateThread", "GetThread"}, listed[0].Endpoints)
	require.NotNil(t, listed[0].ExpiresAt)

	id, endpoints, err := svc.AuthenticateRobot(ctx, created.Token)
	require.NoError(t, err)
	assert.Equal(t, created.ID, id)
	assert.Equal(t, []string{"CreateThread", "GetThread"}, endpoints)

	_, err = svc.Authenticate(ctx, created.Token)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	require.NoError(t, svc.RevokeRobot(ctx, created.ID))

	_, _, err = svc.AuthenticateRobot(ctx, created.Token)
	require.ErrorIs(t, err, auth.ErrInvalidToken)

	listed, err = svc.ListRobots(ctx)
	require.NoError(t, err)
	assert.Empty(t, listed)

	err = svc.RevokeRobot(ctx, created.ID)
	require.ErrorIs(t, err, auth.ErrRobotNotFound)
}

func TestRobotExpiryPresets(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	now := time.Now()

	cases := []struct {
		expiry string
		want   *time.Time
	}{
		{auth.RobotExpiry7d, ptrTime(now.Add(7 * 24 * time.Hour))},
		{auth.RobotExpiry30d, ptrTime(now.Add(30 * 24 * time.Hour))},
		{auth.RobotExpiry90d, ptrTime(now.Add(90 * 24 * time.Hour))},
		{auth.RobotExpiry6m, ptrTime(now.AddDate(0, 6, 0))},
		{auth.RobotExpiryNever, nil},
	}

	for _, tc := range cases {
		t.Run(tc.expiry, func(t *testing.T) {
			created, err := svc.CreateRobot(ctx, tc.expiry, []string{"CreateThread"}, tc.expiry)
			require.NoError(t, err)

			if tc.want == nil {
				assert.Nil(t, created.ExpiresAt)
			} else {
				require.NotNil(t, created.ExpiresAt)
				assert.WithinDuration(t, *tc.want, *created.ExpiresAt, time.Minute)
			}

			_, _, err = svc.AuthenticateRobot(ctx, created.Token)
			require.NoError(t, err)
		})
	}
}

func TestRobotTokenExpires(t *testing.T) {
	pool := testdb.Open(t)
	svc, err := auth.New(pool, testSecret)
	require.NoError(t, err)

	ctx := context.Background()

	created, err := svc.CreateRobot(ctx, "temp", []string{"CreateThread"}, auth.RobotExpiry7d)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `UPDATE robots SET expires_at = now() - interval '1 minute' WHERE id = $1`, created.ID)
	require.NoError(t, err)

	_, _, err = svc.AuthenticateRobot(ctx, created.Token)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestRobotRejectsAccountJWT(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	tokens, err := svc.Setup(ctx, testPassword)
	require.NoError(t, err)

	_, _, err = svc.AuthenticateRobot(ctx, tokens.AccessToken)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestCreateRobotRequiresName(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateRobot(context.Background(), "  ", []string{"CreateThread"}, auth.RobotExpiry30d)
	require.ErrorIs(t, err, auth.ErrRobotName)
}

func TestCreateRobotRequiresExpiry(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateRobot(context.Background(), "kitchen", []string{"CreateThread"}, "1y")
	require.ErrorIs(t, err, auth.ErrRobotExpiry)
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
