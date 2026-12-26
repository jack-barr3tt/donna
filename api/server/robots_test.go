package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestRobotAPI(t *testing.T) {
	pool := testdb.Open(t)
	store, appJWT := testAccount(t, pool)

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetRobots(store)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/robots", "", nil).StatusCode)

	created := request(t, app, http.MethodPost, "/api/robots", "Bearer "+appJWT, map[string]any{
		"name":      "n8n",
		"endpoints": []string{"CreateCapture", "GetCapture"},
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)

	var robot apitypes.CreatedRobot
	require.NoError(t, json.Unmarshal([]byte(created.Body), &robot))
	assert.Equal(t, "n8n", robot.Name)
	assert.Equal(t, []string{"CreateCapture", "GetCapture"}, robot.Endpoints)
	assert.NotEmpty(t, robot.Credential)

	listed := request(t, app, http.MethodGet, "/api/robots", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var robots []apitypes.Robot
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &robots))
	require.Len(t, robots, 1)
	assert.Equal(t, robot.Id, robots[0].Id)
	assert.Equal(t, []string{"CreateCapture", "GetCapture"}, robots[0].Endpoints)
	assert.NotContains(t, listed.Body, robot.Credential)

	tokenRes := request(t, app, http.MethodPost, "/api/robots/token", "", map[string]any{"credential": robot.Credential})
	require.Equal(t, http.StatusOK, tokenRes.StatusCode, tokenRes.Body)

	var token apitypes.RobotTokenResponse
	require.NoError(t, json.Unmarshal([]byte(tokenRes.Body), &token))
	assert.NotEmpty(t, token.AccessToken)

	assert.Equal(t, http.StatusForbidden, request(t, app, http.MethodGet, "/api/plans", "Bearer "+token.AccessToken, nil).StatusCode)
	assert.Equal(t, http.StatusForbidden, request(t, app, http.MethodGet, "/api/inference", "Bearer "+token.AccessToken, nil).StatusCode)
	assert.Equal(t, http.StatusForbidden, request(t, app, http.MethodGet, "/api/robots", "Bearer "+token.AccessToken, nil).StatusCode)

	captureRes := request(t, app, http.MethodPost, "/api/captures", "Bearer "+token.AccessToken, map[string]any{
		"source":      "api",
		"body":        "pick up oat milk",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "UTC",
		"metadata":    map[string]any{"list": "groceries"},
	})
	require.Equal(t, http.StatusCreated, captureRes.StatusCode, captureRes.Body)

	var robotCap apitypes.CaptureID
	require.NoError(t, json.Unmarshal([]byte(captureRes.Body), &robotCap))

	status := request(t, app, http.MethodGet, "/api/captures/"+uuid.UUID(robotCap.Id).String(), "Bearer "+token.AccessToken, nil)
	require.Equal(t, http.StatusOK, status.StatusCode, status.Body)

	var robotDetail apitypes.Capture
	require.NoError(t, json.Unmarshal([]byte(status.Body), &robotDetail))
	assert.Equal(t, "api", robotDetail.Source)
	assert.Equal(t, "untrusted", robotDetail.Trust)
	assert.Equal(t, "pick up oat milk", robotDetail.Body)
	assert.Equal(t, "queued", robotDetail.Status)

	trusted := request(t, app, http.MethodPost, "/api/captures", "Bearer "+token.AccessToken, map[string]any{
		"source":      "api",
		"body":        "trusted robot note",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "UTC",
		"trust":       "trusted",
	})
	require.Equal(t, http.StatusCreated, trusted.StatusCode, trusted.Body)

	var trustedCap apitypes.CaptureID
	require.NoError(t, json.Unmarshal([]byte(trusted.Body), &trustedCap))
	trustedStatus := request(t, app, http.MethodGet, "/api/captures/"+uuid.UUID(trustedCap.Id).String(), "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, trustedStatus.StatusCode, trustedStatus.Body)

	var trustedDetail apitypes.Capture
	require.NoError(t, json.Unmarshal([]byte(trustedStatus.Body), &trustedDetail))
	assert.Equal(t, "trusted", trustedDetail.Trust)

	updated := request(t, app, http.MethodPut, "/api/robots/"+uuid.UUID(robot.Id).String(), "Bearer "+appJWT, map[string]any{
		"endpoints": []string{"CreateCapture"},
	})
	require.Equal(t, http.StatusOK, updated.StatusCode, updated.Body)
	assert.Equal(t, http.StatusForbidden, request(t, app, http.MethodGet, "/api/captures/"+uuid.UUID(robotCap.Id).String(), "Bearer "+token.AccessToken, nil).StatusCode)

	inbox := request(t, app, http.MethodGet, "/api/captures", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, inbox.StatusCode, inbox.Body)

	var capturesOut []apitypes.Capture
	require.NoError(t, json.Unmarshal([]byte(inbox.Body), &capturesOut))
	require.Len(t, capturesOut, 2)

	userCap := request(t, app, http.MethodPost, "/api/captures", "Bearer "+appJWT, map[string]any{
		"source":      "text",
		"body":        "user note",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "UTC",
		"trust":       "trusted",
	})
	require.Equal(t, http.StatusCreated, userCap.StatusCode, userCap.Body)

	var user apitypes.CaptureID
	require.NoError(t, json.Unmarshal([]byte(userCap.Body), &user))
	userStatus := request(t, app, http.MethodGet, "/api/captures/"+uuid.UUID(user.Id).String(), "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, userStatus.StatusCode, userStatus.Body)

	var userDetail apitypes.Capture
	require.NoError(t, json.Unmarshal([]byte(userStatus.Body), &userDetail))
	assert.Equal(t, "trusted", userDetail.Trust)

	revoke := request(t, app, http.MethodDelete, "/api/robots/"+uuid.UUID(robot.Id).String(), "Bearer "+appJWT, nil)
	assert.Equal(t, http.StatusNoContent, revoke.StatusCode, revoke.Body)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/api/robots/token", "", map[string]any{"credential": robot.Credential}).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/api/captures", "Bearer "+token.AccessToken, map[string]any{
		"source":      "api",
		"body":        "after revoke",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "UTC",
	}).StatusCode)

	listed = request(t, app, http.MethodGet, "/api/robots", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &robots))
	assert.Empty(t, robots)
}
