package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/config"
)

func examplePath(t *testing.T) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("..", "..", "config.example.yaml"))
	require.NoError(t, err)

	return path
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	return path
}

func TestLoadExample(t *testing.T) {
	cfg, err := config.Load(examplePath(t))
	require.NoError(t, err)
	assert.Equal(t, ":8080", cfg.Server.Listen)
	assert.Equal(t, "http://127.0.0.1:5173", cfg.Server.PublicURL)
	assert.Equal(t, 10*time.Minute, cfg.Inference.LLM.Timeout)
	assert.Equal(t, 768, cfg.Inference.Embedding.Dimensions)
	assert.Equal(t, 2160*time.Hour, cfg.Followups.MaxDelay)
	assert.Equal(t, "127.0.0.1:8093", cfg.Followups.Listen)
	assert.Equal(t, "http://127.0.0.1:8093/mcp", cfg.Followups.URL)
	assert.Equal(t, "127.0.0.1:8094", cfg.Catalogue.Listen)
	assert.Equal(t, "http://127.0.0.1:8094/mcp", cfg.Catalogue.URL)
	assert.Equal(t, "127.0.0.1:8095", cfg.MCPRunner.Listen)
	assert.Equal(t, "http://127.0.0.1:8095", cfg.MCPRunner.URL)
	assert.Equal(t, time.Second, cfg.Jobs.FetchPollInterval)
	assert.Equal(t, 10, cfg.Agent.MaxRounds)
	assert.Equal(t, "http://127.0.0.1:8091/mcp", cfg.JS.URL)
	assert.Equal(t, 2*time.Second, cfg.JS.Timeout)
	assert.Equal(t, uint64(128<<20), cfg.JS.MemoryBytes)
	assert.Equal(t, 64<<10, cfg.JS.MaxOutputBytes)
	assert.Equal(t, "https://mcp.tc", cfg.Registry.URL)
	assert.True(t, cfg.Threads.Summaries)
	assert.Equal(t, time.Hour, cfg.Threads.SummaryIdle)
}

func TestToolsServersKeyFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)

	contents := string(src) + `
tools:
  servers:
    tasks:
      enabled: true
      url: https://tasks.example.com/mcp
`
	_, err = config.Load(writeConfig(t, contents))
	require.Error(t, err)
	assert.ErrorContains(t, err, "tools")
}

func TestThreadSummariesEnvOff(t *testing.T) {
	t.Setenv("DONNA_THREADS_SUMMARIES", "false")
	cfg, err := config.Load(examplePath(t))
	require.NoError(t, err)
	assert.False(t, cfg.Threads.Summaries)
}

func TestUnknownKeyFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)
	path := writeConfig(t, string(src)+"\nnot_a_real_key: true\n")
	_, err = config.Load(path)
	require.Error(t, err)
	assert.ErrorContains(t, err, "not_a_real_key")
}

func TestEnvOverride(t *testing.T) {
	t.Setenv("DONNA_AGENT_MAX_ROUNDS", "7")
	cfg, err := config.Load(examplePath(t))
	require.NoError(t, err)
	assert.Equal(t, 7, cfg.Agent.MaxRounds)
}

func TestMCPRunnerEnvOverride(t *testing.T) {
	t.Setenv("DONNA_MCP_RUNNER_URL", "http://127.0.0.1:18095")
	cfg, err := config.Load(examplePath(t))
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:18095", cfg.MCPRunner.URL)
}

func TestOutOfRangeFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)

	contents := strings.Replace(string(src), "max_rounds: 10", "max_rounds: 0", 1)
	_, err = config.Load(writeConfig(t, contents))
	require.Error(t, err)
	assert.ErrorContains(t, err, "agent.max_rounds")
}

func TestSecretInYAMLIsNotRead(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("ENCRYPTION_KEY", "env-key")
	t.Setenv("DONNA_JWT_SECRET", "jwt-from-env")
	t.Setenv("STORAGE_ACCESS_KEY", "access-from-env")
	t.Setenv("STORAGE_SECRET_KEY", "secret-from-env")

	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)
	path := writeConfig(t, string(src)+"\ndatabase_url: postgres://from-yaml\nencryption_key: yaml-key\n")
	_, err = config.Load(path)
	require.Error(t, err)

	secrets, err := config.LoadSecrets()
	require.NoError(t, err)
	assert.Equal(t, "postgres://from-env", secrets.DatabaseURL)
	assert.Equal(t, "env-key", secrets.EncryptionKey)
	assert.Equal(t, "jwt-from-env", secrets.JWTSecret)
	assert.Equal(t, "access-from-env", secrets.StorageAccessKey)
	assert.Equal(t, "secret-from-env", secrets.StorageSecretKey)
}

func TestLoadSecretsFromDotEnv(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("DONNA_JWT_SECRET", "")
	t.Setenv("STORAGE_ACCESS_KEY", "")
	t.Setenv("STORAGE_SECRET_KEY", "")
	require.NoError(t, os.Unsetenv("DATABASE_URL"))
	require.NoError(t, os.Unsetenv("ENCRYPTION_KEY"))
	require.NoError(t, os.Unsetenv("DONNA_JWT_SECRET"))
	require.NoError(t, os.Unsetenv("STORAGE_ACCESS_KEY"))
	require.NoError(t, os.Unsetenv("STORAGE_SECRET_KEY"))

	contents := "DATABASE_URL=postgres://from-dotenv\nENCRYPTION_KEY=dotenv-key\nDONNA_JWT_SECRET=dotenv-jwt\nSTORAGE_ACCESS_KEY=dotenv-access\nSTORAGE_SECRET_KEY=dotenv-secret\n"
	require.NoError(t, os.WriteFile(".env", []byte(contents), 0o600))

	secrets, err := config.LoadSecrets()
	require.NoError(t, err)
	assert.Equal(t, "postgres://from-dotenv", secrets.DatabaseURL)
	assert.Equal(t, "dotenv-key", secrets.EncryptionKey)
	assert.Equal(t, "dotenv-jwt", secrets.JWTSecret)
	assert.Equal(t, "dotenv-access", secrets.StorageAccessKey)
	assert.Equal(t, "dotenv-secret", secrets.StorageSecretKey)
}

func TestLoadEnvDoesNotOverrideExisting(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("DATABASE_URL", "postgres://already-set")
	require.NoError(t, os.WriteFile(".env", []byte("DATABASE_URL=postgres://from-dotenv\n"), 0o600))
	require.NoError(t, config.LoadEnv())
	assert.Equal(t, "postgres://already-set", os.Getenv("DATABASE_URL"))
}

func TestLoadEnvMissingFileIsOK(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, config.LoadEnv())
}

func TestResolvePath(t *testing.T) {
	t.Setenv("DONNA_CONFIG", "")
	assert.Equal(t, "from-flag.yaml", config.ResolvePath("from-flag.yaml"))
	t.Setenv("DONNA_CONFIG", "from-env.yaml")
	assert.Equal(t, "from-env.yaml", config.ResolvePath(""))
	t.Setenv("DONNA_CONFIG", "")
	assert.Equal(t, "config.yaml", config.ResolvePath(""))
}
