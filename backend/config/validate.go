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

	if err := requireHTTPURL("storage.endpoint", c.Storage.Endpoint); err != nil {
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

	if err := requirePositive("agent.max_rounds", c.Agent.MaxRounds); err != nil {
		return err
	}

	if err := requirePositive("agent.max_calls_per_plan", c.Agent.MaxCallsPerPlan); err != nil {
		return err
	}

	if err := requirePositive("agent.max_questions_per_round", c.Agent.MaxQuestionsPerRound); err != nil {
		return err
	}

	if err := requirePositive("agent.max_pure_turns", c.Agent.MaxPureTurns); err != nil {
		return err
	}

	if err := requirePositive("agent.max_pure_calls_per_turn", c.Agent.MaxPureCallsPerTurn); err != nil {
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

	if err := requirePositive("memory.pinned_token_budget", c.Memory.PinnedTokenBudget); err != nil {
		return err
	}

	if err := requirePositive("followups.max_chain_depth", c.Followups.MaxChainDepth); err != nil {
		return err
	}

	if c.Followups.MaxDelay <= 0 {
		return fmt.Errorf("followups.max_delay must be greater than 0")
	}

	if c.Retention.AudioAfterResolved < 0 {
		return fmt.Errorf("retention.audio_after_resolved must be 0 or greater")
	}

	if c.Retention.ImagesAfterResolved < 0 {
		return fmt.Errorf("retention.images_after_resolved must be 0 or greater")
	}

	return c.validateTools()
}

func (c *Config) validateTools() error {
	for name, server := range c.Tools.Servers {
		prefix := "tools.servers." + name

		if !server.Enabled {
			continue
		}

		switch server.Transport {
		case "http":
			if err := requireHTTPURL(prefix+".url", server.URL); err != nil {
				return err
			}
		case "stdio":
			if strings.TrimSpace(server.Command) == "" {
				return fmt.Errorf("%s.command is required for stdio", prefix)
			}
		default:
			return fmt.Errorf("%s.transport must be http or stdio", prefix)
		}

		switch server.Trust {
		case "", "trusted", "untrusted":
		default:
			return fmt.Errorf("%s.trust must be trusted or untrusted", prefix)
		}

		switch server.Auth.Type {
		case "", "bearer", "google":
		default:
			return fmt.Errorf("%s.auth.type must be bearer or google", prefix)
		}

		if server.Auth.Type == "bearer" && strings.TrimSpace(server.Auth.TokenEnv) == "" {
			return fmt.Errorf("%s.auth.token_env is required for bearer auth", prefix)
		}

		for tool, allow := range server.Tools {
			toolPrefix := prefix + ".tools." + tool

			switch allow.Access {
			case "", "pure", "impure":
			default:
				return fmt.Errorf("%s.access must be pure or impure", toolPrefix)
			}

			switch allow.Approval {
			case "", "auto", "manual":
			default:
				return fmt.Errorf("%s.approval must be auto or manual", toolPrefix)
			}
		}
	}

	if err := c.validateNotes(); err != nil {
		return err
	}

	return c.validateWeb()
}

func (c *Config) validateNotes() error {
	if !c.Tools.Notes.Enabled {
		return nil
	}

	if strings.TrimSpace(c.Tools.Notes.VaultPath) == "" {
		return fmt.Errorf("tools.notes.vault_path is required")
	}

	if strings.TrimSpace(c.Tools.Notes.AttachmentsFolder) == "" {
		return fmt.Errorf("tools.notes.attachments_folder is required")
	}

	switch c.Tools.Notes.Access.Default {
	case "none", "read", "write":
	default:
		return fmt.Errorf("tools.notes.access.default must be none, read or write")
	}

	for i, rule := range c.Tools.Notes.Access.Rules {
		if strings.TrimSpace(rule.Path) == "" {
			return fmt.Errorf("tools.notes.access.rules[%d].path is required", i)
		}

		switch rule.Access {
		case "none", "read", "write":
		default:
			return fmt.Errorf("tools.notes.access.rules[%d].access must be none, read or write", i)
		}

		switch rule.Trust {
		case "", "trusted", "untrusted":
		default:
			return fmt.Errorf("tools.notes.access.rules[%d].trust must be trusted or untrusted", i)
		}
	}

	return nil
}

func (c *Config) validateWeb() error {
	if !c.Tools.Web.Enabled {
		return nil
	}

	if err := requireHTTPURL("tools.web.searxng_url", c.Tools.Web.SearxngURL); err != nil {
		return err
	}

	if err := requirePositive("tools.web.fetch_max_bytes", c.Tools.Web.FetchMaxBytes); err != nil {
		return err
	}

	return nil
}

func requirePositive(name string, n int) error {
	if n <= 0 {
		return fmt.Errorf("%s must be greater than 0", name)
	}

	return nil
}

func requireHTTPURL(name, raw string) error {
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
