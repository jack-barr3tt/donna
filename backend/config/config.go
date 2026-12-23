// Package config loads and validates Donna configuration.
package config

import "time"

// Config is the typed form of config.yaml (spec §2.3). Secrets are not part of this struct.
type Config struct {
	Server    Server    `mapstructure:"server"`
	Storage   Storage   `mapstructure:"storage"`
	Sync      Sync      `mapstructure:"sync"`
	Inference Inference `mapstructure:"inference"`
	Agent     Agent     `mapstructure:"agent"`
	Memory    Memory    `mapstructure:"memory"`
	Followups Followups `mapstructure:"followups"`
	Retention Retention `mapstructure:"retention"`
	Tools     Tools     `mapstructure:"tools"`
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

// Agent holds agent loop limits.
type Agent struct {
	MaxRounds            int `mapstructure:"max_rounds"`
	MaxCallsPerPlan      int `mapstructure:"max_calls_per_plan"`
	MaxQuestionsPerRound int `mapstructure:"max_questions_per_round"`
	MaxPureTurns         int `mapstructure:"max_pure_turns"`
	MaxPureCallsPerTurn  int `mapstructure:"max_pure_calls_per_turn"`
	ToolResultMaxTokens  int `mapstructure:"tool_result_max_tokens"`
	ContextMaxTokens     int `mapstructure:"context_max_tokens"`
	ImageMaxEdgePx       int `mapstructure:"image_max_edge_px"`
}

// Memory holds retrieval settings.
type Memory struct {
	Search            string `mapstructure:"search"`
	RetrievalTopK     int    `mapstructure:"retrieval_top_k"`
	PinnedTokenBudget int    `mapstructure:"pinned_token_budget"`
}

// Followups holds follow-up limits.
type Followups struct {
	MaxChainDepth int           `mapstructure:"max_chain_depth"`
	MaxDelay      time.Duration `mapstructure:"max_delay"`
}

// Retention holds attachment retention periods. Zero keeps files.
type Retention struct {
	AudioAfterResolved  time.Duration `mapstructure:"audio_after_resolved"`
	ImagesAfterResolved time.Duration `mapstructure:"images_after_resolved"`
}

// Tools holds MCP server configuration.
type Tools struct {
	Servers map[string]ToolServer `mapstructure:"servers"`
	Notes   Notes                 `mapstructure:"notes"`
	Web     Web                   `mapstructure:"web"`
}

// ToolServer is one entry under tools.servers.
type ToolServer struct {
	Enabled   bool                 `mapstructure:"enabled"`
	Transport string               `mapstructure:"transport"`
	URL       string               `mapstructure:"url"`
	Command   string               `mapstructure:"command"`
	Auth      ToolAuth             `mapstructure:"auth"`
	Trust     string               `mapstructure:"trust"`
	Note      string               `mapstructure:"note"`
	Tools     map[string]ToolAllow `mapstructure:"tools"`
}

// ToolAuth is how Donna authenticates to an external MCP server.
type ToolAuth struct {
	Type     string `mapstructure:"type"`
	TokenEnv string `mapstructure:"token_env"`
}

// ToolAllow is one allow-listed tool on a server.
type ToolAllow struct {
	Access   string `mapstructure:"access"`
	Approval string `mapstructure:"approval"`
}

// Notes holds the notes server settings.
type Notes struct {
	Enabled           bool        `mapstructure:"enabled"`
	VaultPath         string      `mapstructure:"vault_path"`
	AttachmentsFolder string      `mapstructure:"attachments_folder"`
	Access            NotesAccess `mapstructure:"access"`
}

// NotesAccess is the vault path access policy.
type NotesAccess struct {
	Default string            `mapstructure:"default"`
	Rules   []NotesAccessRule `mapstructure:"rules"`
}

// NotesAccessRule is one glob rule in tools.notes.access.rules.
type NotesAccessRule struct {
	Path   string `mapstructure:"path"`
	Access string `mapstructure:"access"`
	Trust  string `mapstructure:"trust"`
}

// Web holds the web search and fetch server settings.
type Web struct {
	Enabled       bool   `mapstructure:"enabled"`
	SearxngURL    string `mapstructure:"searxng_url"`
	FetchMaxBytes int    `mapstructure:"fetch_max_bytes"`
}

// Secrets are loaded only from the environment, never from config.yaml.
type Secrets struct {
	DatabaseURL      string
	EncryptionKey    string
	JWTSecret        string
	StorageAccessKey string
	StorageSecretKey string
}
