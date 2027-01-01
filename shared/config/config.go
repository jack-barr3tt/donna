// Package config loads and validates Donna configuration.
package config

import "time"

// Config is the typed form of config.yaml. Secrets are not part of this struct.
type Config struct {
	Server    Server    `mapstructure:"server"`
	Storage   Storage   `mapstructure:"storage"`
	Sync      Sync      `mapstructure:"sync"`
	Inference Inference `mapstructure:"inference"`
	Agent     Agent     `mapstructure:"agent"`
	Jobs      Jobs      `mapstructure:"jobs"`
	Memory    Memory    `mapstructure:"memory"`
	JS        JS        `mapstructure:"js"`
	Followups Followups `mapstructure:"followups"`
	Catalogue Catalogue `mapstructure:"catalogue"`
	MCPRunner MCPRunner `mapstructure:"mcp-runner"`
	Retention Retention `mapstructure:"retention"`
	Registry  Registry  `mapstructure:"registry"`
	Threads   Threads   `mapstructure:"threads"`
}

// Server holds HTTP listen settings.
type Server struct {
	Listen    string `mapstructure:"listen"`
	PublicURL string `mapstructure:"public_url"`
}

// Storage holds S3-compatible attachment storage settings.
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

// Jobs holds River worker settings.
type Jobs struct {
	FetchPollInterval time.Duration `mapstructure:"fetch_poll_interval"`
}

// Agent holds agent loop limits.
type Agent struct {
	MaxRounds            int `mapstructure:"max_rounds"`
	MaxCallsPerPlan      int `mapstructure:"max_calls_per_plan"`
	MaxQuestionsPerRound int `mapstructure:"max_questions_per_round"`
	ToolResultMaxTokens  int `mapstructure:"tool_result_max_tokens"`
	ContextMaxTokens     int `mapstructure:"context_max_tokens"`
	ImageMaxEdgePx       int `mapstructure:"image_max_edge_px"`
}

// Memory holds retrieval settings and the memory MCP listen address and URL.
type Memory struct {
	Search        string `mapstructure:"search"`
	RetrievalTopK int    `mapstructure:"retrieval_top_k"`
	Listen        string `mapstructure:"listen"`
	URL           string `mapstructure:"url"`
}

// JS holds the JavaScript MCP server URL and sandbox limits.
type JS struct {
	URL            string        `mapstructure:"url"`
	Timeout        time.Duration `mapstructure:"timeout"`
	MemoryBytes    uint64        `mapstructure:"memory_bytes"`
	MaxOutputBytes int           `mapstructure:"max_output_bytes"`
}

// Followups holds follow-up limits and the follow-ups MCP listen address and URL.
type Followups struct {
	MaxChainDepth int           `mapstructure:"max_chain_depth"`
	MaxDelay      time.Duration `mapstructure:"max_delay"`
	Listen        string        `mapstructure:"listen"`
	URL           string        `mapstructure:"url"`
}

// Catalogue holds the tool-lookup MCP listen address and URL.
type Catalogue struct {
	Listen string `mapstructure:"listen"`
	URL    string `mapstructure:"url"`
}

// MCPRunner holds the mcp-runner listen address and URL.
type MCPRunner struct {
	Listen string `mapstructure:"listen"`
	URL    string `mapstructure:"url"`
}

// Retention holds attachment retention periods. Zero keeps files.
type Retention struct {
	AudioAfterResolved  time.Duration `mapstructure:"audio_after_resolved"`
	ImagesAfterResolved time.Duration `mapstructure:"images_after_resolved"`
}

// Registry holds the mcp.tc catalogue base URL used when browsing servers in Settings.
type Registry struct {
	URL string `mapstructure:"url"`
}

// Threads holds thread summary settings.
type Threads struct {
	Summaries   bool          `mapstructure:"summaries"`
	SummaryIdle time.Duration `mapstructure:"summary_idle"`
}

// Secrets are loaded only from the environment, never from config.yaml.
type Secrets struct {
	DatabaseURL      string
	EncryptionKey    string
	JWTSecret        string
	StorageAccessKey string
	StorageSecretKey string
}
