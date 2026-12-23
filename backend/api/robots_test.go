package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/robotapi"
)

func TestRobotAPI(t *testing.T) {
	pool := testdb.Open(t)
	store, appJWT := testAccount(t, pool)

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.APIPath, api.RobotAPIPath))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetRobots(store)
	api.RegisterHandlers(app, srv)
	robotapi.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/robots", "", nil).StatusCode)

	created := request(t, app, http.MethodPost, "/robots", "Bearer "+appJWT, map[string]any{"name": "n8n"})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)

	var robot api.CreatedRobot
	require.NoError(t, json.Unmarshal([]byte(created.Body), &robot))
	assert.Equal(t, "n8n", robot.Name)
	assert.NotEmpty(t, robot.Credential)

	listed := request(t, app, http.MethodGet, "/robots", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var robots []api.Robot
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &robots))
	require.Len(t, robots, 1)
	assert.Equal(t, robot.Id, robots[0].Id)
	assert.NotContains(t, listed.Body, robot.Credential)

	tokenRes := request(t, app, http.MethodPost, "/robot/v1/token", "", map[string]any{"credential": robot.Credential})
	require.Equal(t, http.StatusOK, tokenRes.StatusCode, tokenRes.Body)

	var token robotapi.RobotTokenResponse
	require.NoError(t, json.Unmarshal([]byte(tokenRes.Body), &token))
	assert.NotEmpty(t, token.AccessToken)

	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/robot/v1/captures", "Bearer "+appJWT, map[string]any{"body": "from the app"}).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/plans", "Bearer "+token.AccessToken, nil).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/inference", "Bearer "+token.AccessToken, nil).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/robots", "Bearer "+token.AccessToken, nil).StatusCode)

	captureRes := request(t, app, http.MethodPost, "/robot/v1/captures", "Bearer "+token.AccessToken, map[string]any{
		"body":     "pick up oat milk",
		"metadata": map[string]any{"list": "groceries"},
	})
	require.Equal(t, http.StatusCreated, captureRes.StatusCode, captureRes.Body)

	var robotCap robotapi.RobotCapture
	require.NoError(t, json.Unmarshal([]byte(captureRes.Body), &robotCap))
	assert.Equal(t, "api", robotCap.Source)
	assert.Equal(t, "untrusted", robotCap.Trust)
	assert.Equal(t, "pick up oat milk", robotCap.Body)
	assert.Equal(t, "queued", robotCap.Status)

	status := request(t, app, http.MethodGet, "/robot/v1/captures/"+uuid.UUID(robotCap.Id).String(), "Bearer "+token.AccessToken, nil)
	require.Equal(t, http.StatusOK, status.StatusCode, status.Body)

	inbox := request(t, app, http.MethodGet, "/captures", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, inbox.StatusCode, inbox.Body)

	var capturesOut []api.Capture
	require.NoError(t, json.Unmarshal([]byte(inbox.Body), &capturesOut))
	require.Len(t, capturesOut, 1)
	assert.Equal(t, robotCap.Id, capturesOut[0].Id)
	assert.Equal(t, "api", capturesOut[0].Source)
	assert.Equal(t, "untrusted", capturesOut[0].Trust)

	userCap := request(t, app, http.MethodPost, "/captures", "Bearer "+appJWT, map[string]any{
		"source":      "text",
		"body":        "user note",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "UTC",
	})
	require.Equal(t, http.StatusCreated, userCap.StatusCode, userCap.Body)

	var user api.Capture
	require.NoError(t, json.Unmarshal([]byte(userCap.Body), &user))
	assert.Equal(t, http.StatusNotFound, request(t, app, http.MethodGet, "/robot/v1/captures/"+uuid.UUID(user.Id).String(), "Bearer "+token.AccessToken, nil).StatusCode)

	revoke := request(t, app, http.MethodDelete, "/robots/"+uuid.UUID(robot.Id).String(), "Bearer "+appJWT, nil)
	assert.Equal(t, http.StatusNoContent, revoke.StatusCode, revoke.Body)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/robot/v1/token", "", map[string]any{"credential": robot.Credential}).StatusCode)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodPost, "/robot/v1/captures", "Bearer "+token.AccessToken, map[string]any{"body": "after revoke"}).StatusCode)

	listed = request(t, app, http.MethodGet, "/robots", "Bearer "+appJWT, nil)
	require.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &robots))
	assert.Empty(t, robots)
}
