package config

import (
	"fmt"
	"net/url"
	"strings"
)

// Validate checks ranges, enumerations and required URLs.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.Listen) == "" {
		return fmt.Errorf("server.listen is required")
	}

	if err := RequireHTTPURL("server.public_url", c.Server.PublicURL); err != nil {
		return err
	}

	if err := RequireHTTPURL("storage.endpoint", c.Storage.Endpoint); err != nil {
		return err
	}

	if strings.TrimSpace(c.Storage.Bucket) == "" {
		return fmt.Errorf("storage.bucket is required")
	}

	if strings.TrimSpace(c.Storage.Region) == "" {
		return fmt.Errorf("storage.region is required")
	}

	if c.Storage.MaxBytes <= 0 {
		return fmt.Errorf("storage.max_bytes must be greater than 0")
	}

	if err := requirePositive("sync.push_batch_limit", c.Sync.PushBatchLimit); err != nil {
		return err
	}

	if err := requirePositive("sync.pull_limit", c.Sync.PullLimit); err != nil {
		return err
	}

	if c.Inference.LLM.Timeout <= 0 {
		return fmt.Errorf("inference.llm.timeout must be greater than 0")
	}

	if err := requirePositive("inference.embedding.dimensions", c.Inference.Embedding.Dimensions); err != nil {
		return err
	}

	if c.Jobs.FetchPollInterval <= 0 {
		return fmt.Errorf("jobs.fetch_poll_interval must be greater than 0")
	}

	if err := requirePositive("agent.max_rounds", c.Agent.MaxRounds); err != nil {
		return err
	}

	if err := requirePositive("agent.max_calls_per_plan", c.Agent.MaxCallsPerPlan); err != nil {
		return err
	}

	if err := requirePositive("agent.max_questions_per_round", c.Agent.MaxQuestionsPerRound); err != nil {
		return err
	}

	if err := requirePositive("agent.tool_result_max_tokens", c.Agent.ToolResultMaxTokens); err != nil {
		return err
	}

	if err := requirePositive("agent.context_max_tokens", c.Agent.ContextMaxTokens); err != nil {
		return err
	}

	if err := requirePositive("agent.image_max_edge_px", c.Agent.ImageMaxEdgePx); err != nil {
		return err
	}

	switch c.Memory.Search {
	case "hybrid", "fulltext":
	default:
		return fmt.Errorf("memory.search must be hybrid or fulltext")
	}

	if err := requirePositive("memory.retrieval_top_k", c.Memory.RetrievalTopK); err != nil {
		return err
	}

	if strings.TrimSpace(c.Memory.Listen) == "" {
		return fmt.Errorf("memory.listen is required")
	}

	if err := RequireHTTPURL("memory.url", c.Memory.URL); err != nil {
		return err
	}

	if err := RequireHTTPURL("js.url", c.JS.URL); err != nil {
		return err
	}

	if c.JS.Timeout <= 0 {
		return fmt.Errorf("js.timeout must be greater than 0")
	}

	if c.JS.MemoryBytes == 0 {
		return fmt.Errorf("js.memory_bytes must be greater than 0")
	}

	if err := requirePositive("js.max_output_bytes", c.JS.MaxOutputBytes); err != nil {
		return err
	}

	if err := requirePositive("followups.max_chain_depth", c.Followups.MaxChainDepth); err != nil {
		return err
	}

	if c.Followups.MaxDelay <= 0 {
		return fmt.Errorf("followups.max_delay must be greater than 0")
	}

	if strings.TrimSpace(c.Followups.Listen) == "" {
		return fmt.Errorf("followups.listen is required")
	}

	if err := RequireHTTPURL("followups.url", c.Followups.URL); err != nil {
		return err
	}

	if strings.TrimSpace(c.Catalogue.Listen) == "" {
		return fmt.Errorf("catalogue.listen is required")
	}

	if err := RequireHTTPURL("catalogue.url", c.Catalogue.URL); err != nil {
		return err
	}

	if strings.TrimSpace(c.MCPRunner.Listen) == "" {
		return fmt.Errorf("mcp-runner.listen is required")
	}

	if err := RequireHTTPURL("mcp-runner.url", c.MCPRunner.URL); err != nil {
		return err
	}

	if c.Retention.AudioAfterResolved < 0 {
		return fmt.Errorf("retention.audio_after_resolved must be 0 or greater")
	}

	if c.Retention.ImagesAfterResolved < 0 {
		return fmt.Errorf("retention.images_after_resolved must be 0 or greater")
	}

	if err := RequireHTTPURL("registry.url", c.Registry.URL); err != nil {
		return err
	}

	if c.Threads.SummaryIdle <= 0 {
		return fmt.Errorf("threads.summary_idle must be greater than 0")
	}

	return nil
}

func requirePositive(name string, n int) error {
	if n <= 0 {
		return fmt.Errorf("%s must be greater than 0", name)
	}

	return nil
}

// RequireHTTPURL checks that raw is an http or https URL with a host. name
// identifies the setting in the error.
func RequireHTTPURL(name, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s is required", name)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s is not a valid URL: %w", name, err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s must be an http or https URL", name)
	}

	if u.Host == "" {
		return fmt.Errorf("%s must include a host", name)
	}

	return nil
}
