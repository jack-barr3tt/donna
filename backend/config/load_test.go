package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/config"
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
	assert.Equal(t, 10*time.Minute, cfg.Inference.LLM.Timeout)
	assert.Equal(t, "http://inference:8080/v1", cfg.Inference.LLM.BaseURL)
	assert.Equal(t, "http://inference:8081/v1", cfg.Inference.Embedding.BaseURL)
	assert.Equal(t, 2160*time.Hour, cfg.Scheduling.MaxDelay)
	assert.Equal(t, "manual", cfg.ApprovalDefaults["task.create"])
	require.NotEmpty(t, cfg.Integrations.Obsidian.Access.Rules)
	assert.Equal(t, "Diary/**", cfg.Integrations.Obsidian.Access.Rules[0].Path)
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
	t.Setenv("DONNA_TRIAGE_MAX_ROUNDS", "7")
	cfg, err := config.Load(examplePath(t))
	require.NoError(t, err)
	assert.Equal(t, 7, cfg.Triage.MaxRounds)
}

func TestOutOfRangeFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)
	contents := strings.Replace(string(src), "max_rounds: 5", "max_rounds: 0", 1)
	_, err = config.Load(writeConfig(t, contents))
	require.Error(t, err)
	assert.ErrorContains(t, err, "triage.max_rounds")
}

func TestSecretInYAMLIsNotRead(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://from-env")
	t.Setenv("ENCRYPTION_KEY", "env-key")
	t.Setenv("STORAGE_ACCESS_KEY", "access-from-env")
	t.Setenv("STORAGE_SECRET_KEY", "secret-from-env")
	t.Setenv("OPENAI_API_KEY", "openai-from-env")
	t.Setenv("LLM_API_KEY", "llm-from-env")
	t.Setenv("EMBEDDING_API_KEY", "embedding-from-env")

	src, err := os.ReadFile(examplePath(t))
	require.NoError(t, err)
	path := writeConfig(t, string(src)+"\ndatabase_url: postgres://from-yaml\nencryption_key: yaml-key\n")
	_, err = config.Load(path)
	require.Error(t, err)

	secrets, err := config.LoadSecrets()
	require.NoError(t, err)
	assert.Equal(t, "postgres://from-env", secrets.DatabaseURL)
	assert.Equal(t, "env-key", secrets.EncryptionKey)
	assert.Equal(t, "access-from-env", secrets.StorageAccessKey)
	assert.Equal(t, "secret-from-env", secrets.StorageSecretKey)
	assert.Equal(t, "openai-from-env", secrets.OpenAIAPIKey)
	assert.Equal(t, "llm-from-env", secrets.LLMAPIKey)
	assert.Equal(t, "embedding-from-env", secrets.EmbeddingAPIKey)
}

func TestLoadSecretsFromDotEnv(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("STORAGE_ACCESS_KEY", "")
	t.Setenv("STORAGE_SECRET_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("EMBEDDING_API_KEY", "")
	require.NoError(t, os.Unsetenv("DATABASE_URL"))
	require.NoError(t, os.Unsetenv("ENCRYPTION_KEY"))
	require.NoError(t, os.Unsetenv("STORAGE_ACCESS_KEY"))
	require.NoError(t, os.Unsetenv("STORAGE_SECRET_KEY"))
	require.NoError(t, os.Unsetenv("OPENAI_API_KEY"))
	require.NoError(t, os.Unsetenv("LLM_API_KEY"))
	require.NoError(t, os.Unsetenv("EMBEDDING_API_KEY"))

	contents := "DATABASE_URL=postgres://from-dotenv\nENCRYPTION_KEY=dotenv-key\nSTORAGE_ACCESS_KEY=dotenv-access\nSTORAGE_SECRET_KEY=dotenv-secret\nOPENAI_API_KEY=dotenv-openai\nLLM_API_KEY=dotenv-llm\nEMBEDDING_API_KEY=dotenv-embedding\n"
	require.NoError(t, os.WriteFile(".env", []byte(contents), 0o600))

	secrets, err := config.LoadSecrets()
	require.NoError(t, err)
	assert.Equal(t, "postgres://from-dotenv", secrets.DatabaseURL)
	assert.Equal(t, "dotenv-key", secrets.EncryptionKey)
	assert.Equal(t, "dotenv-access", secrets.StorageAccessKey)
	assert.Equal(t, "dotenv-secret", secrets.StorageSecretKey)
	assert.Equal(t, "dotenv-openai", secrets.OpenAIAPIKey)
	assert.Equal(t, "dotenv-llm", secrets.LLMAPIKey)
	assert.Equal(t, "dotenv-embedding", secrets.EmbeddingAPIKey)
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
