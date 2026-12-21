// Package config loads and validates Donna configuration.
package config

import "time"

// Config is the typed form of config.yaml (spec §2.3). Secrets are not part of this struct.
type Config struct {
	Server           Server            `mapstructure:"server"`
	Storage          Storage           `mapstructure:"storage"`
	Sync             Sync              `mapstructure:"sync"`
	Inference        Inference         `mapstructure:"inference"`
	Triage           Triage            `mapstructure:"triage"`
	Memory           Memory            `mapstructure:"memory"`
	Scheduling       Scheduling        `mapstructure:"scheduling"`
	Retention        Retention         `mapstructure:"retention"`
	ApprovalDefaults map[string]string `mapstructure:"approval_defaults"`
	Integrations     Integrations      `mapstructure:"integrations"`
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

// LLM is the OpenAI-compatible chat model endpoint.
type LLM struct {
	BaseURL string        `mapstructure:"base_url"`
	Model   string        `mapstructure:"model"`
	Vision  bool          `mapstructure:"vision"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// Embedding is the OpenAI-compatible embedding endpoint.
type Embedding struct {
	BaseURL    string `mapstructure:"base_url"`
	Model      string `mapstructure:"model"`
	Dimensions int    `mapstructure:"dimensions"`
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

// Integrations holds per-integration settings from spec §2.3.
type Integrations struct {
	Vikunja  Vikunja  `mapstructure:"vikunja"`
	GCal     GCal     `mapstructure:"gcal"`
	Obsidian Obsidian `mapstructure:"obsidian"`
	Web      Web      `mapstructure:"web"`
}

// Vikunja is the tasks integration config.
type Vikunja struct {
	Enabled bool   `mapstructure:"enabled"`
	BaseURL string `mapstructure:"base_url"`
}

// GCal is the Google Calendar integration config.
type GCal struct {
	Enabled    bool   `mapstructure:"enabled"`
	CalendarID string `mapstructure:"calendar_id"`
}

// Obsidian is the vault integration config.
type Obsidian struct {
	Enabled           bool           `mapstructure:"enabled"`
	VaultPath         string         `mapstructure:"vault_path"`
	AttachmentsFolder string         `mapstructure:"attachments_folder"`
	Access            ObsidianAccess `mapstructure:"access"`
}

// ObsidianAccess is the ordered vault access policy.
type ObsidianAccess struct {
	Default string               `mapstructure:"default"`
	Rules   []ObsidianAccessRule `mapstructure:"rules"`
}

// ObsidianAccessRule is one glob rule in the vault access list.
type ObsidianAccessRule struct {
	Path   string `mapstructure:"path"`
	Access string `mapstructure:"access"`
	Trust  string `mapstructure:"trust"`
}

// Web is the SearXNG lookup integration config.
type Web struct {
	Enabled       bool   `mapstructure:"enabled"`
	SearxngURL    string `mapstructure:"searxng_url"`
	FetchMaxBytes int    `mapstructure:"fetch_max_bytes"`
}

// Secrets are loaded only from the environment, never from config.yaml.
type Secrets struct {
	DatabaseURL      string
	EncryptionKey    string
	StorageAccessKey string
	StorageSecretKey string
	OpenAIAPIKey     string
	LLMAPIKey        string
	EmbeddingAPIKey  string
}
