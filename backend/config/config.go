// Package config loads and validates Donna configuration.
package config

import "time"

// Config is the typed form of config.yaml (spec §2.3). Secrets are not part of this struct.
type Config struct {
	Server           Server                    `mapstructure:"server"`
	Storage          Storage                   `mapstructure:"storage"`
	Sync             Sync                      `mapstructure:"sync"`
	Inference        Inference                 `mapstructure:"inference"`
	Triage           Triage                    `mapstructure:"triage"`
	Memory           Memory                    `mapstructure:"memory"`
	Scheduling       Scheduling                `mapstructure:"scheduling"`
	Retention        Retention                 `mapstructure:"retention"`
	ApprovalDefaults map[string]string         `mapstructure:"approval_defaults"`
	Integrations     map[string]map[string]any `mapstructure:"integrations"`
}

// IntegrationSection returns the raw config for name, or nil when it is absent.
func (c *Config) IntegrationSection(name string) map[string]any {
	if c == nil || c.Integrations == nil {
		return nil
	}
	return c.Integrations[name]
}

// Server holds HTTP listen settings.
type Server struct {
	Listen string `mapstructure:"listen"`
}

// Storage holds RustFS / S3-compatible attachment storage settings.
type Storage struct {
	Endpoint string `mapstructure:"endpoint"`
	Bucket   string `mapstructure:"bucket"`
	Region   string `mapstructure:"region"`
	MaxBytes int64  `mapstructure:"max_bytes"`
}

// Sync holds push and pull limits.
type Sync struct {
	PushBatchLimit int `mapstructure:"push_batch_limit"`
	PullLimit      int `mapstructure:"pull_limit"`
}

// Inference holds LLM and embedding server settings.
type Inference struct {
	LLM       LLM       `mapstructure:"llm"`
	Embedding Embedding `mapstructure:"embedding"`
}

// LLM holds static chat settings. Base URL, model and vision live in Settings.
type LLM struct {
	Timeout time.Duration `mapstructure:"timeout"`
}

// Embedding holds static embedding settings. Base URL and model live in Settings.
type Embedding struct {
	Dimensions int `mapstructure:"dimensions"`
}

// Triage holds agent loop limits.
type Triage struct {
	MaxActionsPerPlan    int `mapstructure:"max_actions_per_plan"`
	MaxQuestionsPerRound int `mapstructure:"max_questions_per_round"`
	MaxRounds            int `mapstructure:"max_rounds"`
	MaxLookupPasses      int `mapstructure:"max_lookup_passes"`
	MaxLookupsPerPass    int `mapstructure:"max_lookups_per_pass"`
	ImageMaxEdgePx       int `mapstructure:"image_max_edge_px"`
}

// Memory holds retrieval settings.
type Memory struct {
	Search            string `mapstructure:"search"`
	RetrievalTopK     int    `mapstructure:"retrieval_top_k"`
	PinnedTokenBudget int    `mapstructure:"pinned_token_budget"`
}

// Scheduling holds scheduled-capture limits.
type Scheduling struct {
	MaxChainDepth int           `mapstructure:"max_chain_depth"`
	MaxDelay      time.Duration `mapstructure:"max_delay"`
}

// Retention holds attachment retention periods. Zero keeps files.
type Retention struct {
	AudioAfterResolved  time.Duration `mapstructure:"audio_after_resolved"`
	ImagesAfterResolved time.Duration `mapstructure:"images_after_resolved"`
}

// Secrets are loaded only from the environment, never from config.yaml.
type Secrets struct {
	DatabaseURL      string
	EncryptionKey    string
	StorageAccessKey string
	StorageSecretKey string
}
