package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func examplePath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadExample(t *testing.T) {
	cfg, err := Load(examplePath(t))
	if err != nil {
		t.Fatalf("load example: %v", err)
	}
	if cfg.Server.Listen != ":8080" {
		t.Errorf("listen = %q", cfg.Server.Listen)
	}
	if cfg.Inference.LLM.Timeout != 10*time.Minute {
		t.Errorf("timeout = %s", cfg.Inference.LLM.Timeout)
	}
	if cfg.Inference.LLM.BaseURL != "http://inference:8080/v1" {
		t.Errorf("llm base_url = %q", cfg.Inference.LLM.BaseURL)
	}
	if cfg.Inference.Embedding.BaseURL != "http://inference:8081/v1" {
		t.Errorf("embedding base_url = %q", cfg.Inference.Embedding.BaseURL)
	}
	if cfg.Scheduling.MaxDelay != 2160*time.Hour {
		t.Errorf("max_delay = %s", cfg.Scheduling.MaxDelay)
	}
	if cfg.ApprovalDefaults["task.create"] != "manual" {
		t.Errorf("approval_defaults = %#v", cfg.ApprovalDefaults)
	}
	if cfg.Integrations.Obsidian.Access.Rules[0].Path != "Diary/**" {
		t.Errorf("obsidian rules = %#v", cfg.Integrations.Obsidian.Access.Rules)
	}
}

func TestUnknownKeyFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	if err != nil {
		t.Fatal(err)
	}
	path := writeConfig(t, string(src)+"\nnot_a_real_key: true\n")
	_, err = Load(path)
	if err == nil {
		t.Fatal("expected unknown key to fail")
	}
	if !strings.Contains(err.Error(), "not_a_real_key") {
		t.Fatalf("error should name the unknown key, got: %v", err)
	}
}

func TestEnvOverride(t *testing.T) {
	t.Setenv("DONNA_TRIAGE_MAX_ROUNDS", "7")
	cfg, err := Load(examplePath(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Triage.MaxRounds != 7 {
		t.Fatalf("max_rounds = %d, want 7", cfg.Triage.MaxRounds)
	}
}

func TestOutOfRangeFails(t *testing.T) {
	src, err := os.ReadFile(examplePath(t))
	if err != nil {
		t.Fatal(err)
	}
	contents := strings.Replace(string(src), "max_rounds: 5", "max_rounds: 0", 1)
	_, err = Load(writeConfig(t, contents))
	if err == nil {
		t.Fatal("expected out-of-range value to fail")
	}
	if !strings.Contains(err.Error(), "triage.max_rounds") {
		t.Fatalf("error should name the field, got: %v", err)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	path := writeConfig(t, string(src)+"\ndatabase_url: postgres://from-yaml\nencryption_key: yaml-key\n")
	_, err = Load(path)
	if err == nil {
		t.Fatal("expected secret keys in YAML to fail as unknown keys")
	}

	secrets, err := LoadSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if secrets.DatabaseURL != "postgres://from-env" {
		t.Errorf("DatabaseURL = %q", secrets.DatabaseURL)
	}
	if secrets.EncryptionKey != "env-key" {
		t.Errorf("EncryptionKey = %q", secrets.EncryptionKey)
	}
	if secrets.StorageAccessKey != "access-from-env" {
		t.Errorf("StorageAccessKey = %q", secrets.StorageAccessKey)
	}
	if secrets.StorageSecretKey != "secret-from-env" {
		t.Errorf("StorageSecretKey = %q", secrets.StorageSecretKey)
	}
	if secrets.OpenAIAPIKey != "openai-from-env" {
		t.Errorf("OpenAIAPIKey = %q", secrets.OpenAIAPIKey)
	}
	if secrets.LLMAPIKey != "llm-from-env" {
		t.Errorf("LLMAPIKey = %q", secrets.LLMAPIKey)
	}
	if secrets.EmbeddingAPIKey != "embedding-from-env" {
		t.Errorf("EmbeddingAPIKey = %q", secrets.EmbeddingAPIKey)
	}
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
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("ENCRYPTION_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("STORAGE_ACCESS_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("STORAGE_SECRET_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("OPENAI_API_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("LLM_API_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("EMBEDDING_API_KEY"); err != nil {
		t.Fatal(err)
	}

	contents := "DATABASE_URL=postgres://from-dotenv\nENCRYPTION_KEY=dotenv-key\nSTORAGE_ACCESS_KEY=dotenv-access\nSTORAGE_SECRET_KEY=dotenv-secret\nOPENAI_API_KEY=dotenv-openai\nLLM_API_KEY=dotenv-llm\nEMBEDDING_API_KEY=dotenv-embedding\n"
	if err := os.WriteFile(".env", []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	secrets, err := LoadSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if secrets.DatabaseURL != "postgres://from-dotenv" {
		t.Errorf("DatabaseURL = %q", secrets.DatabaseURL)
	}
	if secrets.EncryptionKey != "dotenv-key" {
		t.Errorf("EncryptionKey = %q", secrets.EncryptionKey)
	}
	if secrets.StorageAccessKey != "dotenv-access" {
		t.Errorf("StorageAccessKey = %q", secrets.StorageAccessKey)
	}
	if secrets.StorageSecretKey != "dotenv-secret" {
		t.Errorf("StorageSecretKey = %q", secrets.StorageSecretKey)
	}
	if secrets.OpenAIAPIKey != "dotenv-openai" {
		t.Errorf("OpenAIAPIKey = %q", secrets.OpenAIAPIKey)
	}
	if secrets.LLMAPIKey != "dotenv-llm" {
		t.Errorf("LLMAPIKey = %q", secrets.LLMAPIKey)
	}
	if secrets.EmbeddingAPIKey != "dotenv-embedding" {
		t.Errorf("EmbeddingAPIKey = %q", secrets.EmbeddingAPIKey)
	}
}

func TestLoadEnvDoesNotOverrideExisting(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("DATABASE_URL", "postgres://already-set")
	if err := os.WriteFile(".env", []byte("DATABASE_URL=postgres://from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DATABASE_URL"); got != "postgres://already-set" {
		t.Errorf("DATABASE_URL = %q", got)
	}
}

func TestLoadEnvMissingFileIsOK(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := LoadEnv(); err != nil {
		t.Fatal(err)
	}
}

func TestResolvePath(t *testing.T) {
	t.Setenv("DONNA_CONFIG", "")
	if got := ResolvePath("from-flag.yaml"); got != "from-flag.yaml" {
		t.Errorf("flag path = %q", got)
	}
	t.Setenv("DONNA_CONFIG", "from-env.yaml")
	if got := ResolvePath(""); got != "from-env.yaml" {
		t.Errorf("env path = %q", got)
	}
	t.Setenv("DONNA_CONFIG", "")
	if got := ResolvePath(""); got != "config.yaml" {
		t.Errorf("default path = %q", got)
	}
}
