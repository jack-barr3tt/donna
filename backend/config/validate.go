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

	if err := requireHTTPURL("inference.llm.base_url", c.Inference.LLM.BaseURL); err != nil {
		return err
	}
	if strings.TrimSpace(c.Inference.LLM.Model) == "" {
		return fmt.Errorf("inference.llm.model is required")
	}
	if c.Inference.LLM.Timeout <= 0 {
		return fmt.Errorf("inference.llm.timeout must be greater than 0")
	}

	if err := requireHTTPURL("inference.embedding.base_url", c.Inference.Embedding.BaseURL); err != nil {
		return err
	}
	if strings.TrimSpace(c.Inference.Embedding.Model) == "" {
		return fmt.Errorf("inference.embedding.model is required")
	}
	if err := requirePositive("inference.embedding.dimensions", c.Inference.Embedding.Dimensions); err != nil {
		return err
	}

	if err := requirePositive("triage.max_actions_per_plan", c.Triage.MaxActionsPerPlan); err != nil {
		return err
	}
	if err := requirePositive("triage.max_questions_per_round", c.Triage.MaxQuestionsPerRound); err != nil {
		return err
	}
	if err := requirePositive("triage.max_rounds", c.Triage.MaxRounds); err != nil {
		return err
	}
	if c.Triage.MaxLookupPasses < 0 {
		return fmt.Errorf("triage.max_lookup_passes must be 0 or greater")
	}
	if err := requirePositive("triage.max_lookups_per_pass", c.Triage.MaxLookupsPerPass); err != nil {
		return err
	}
	if err := requirePositive("triage.image_max_edge_px", c.Triage.ImageMaxEdgePx); err != nil {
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

	if err := requirePositive("scheduling.max_chain_depth", c.Scheduling.MaxChainDepth); err != nil {
		return err
	}
	if c.Scheduling.MaxDelay <= 0 {
		return fmt.Errorf("scheduling.max_delay must be greater than 0")
	}

	if c.Retention.AudioAfterResolved < 0 {
		return fmt.Errorf("retention.audio_after_resolved must be 0 or greater")
	}
	if c.Retention.ImagesAfterResolved < 0 {
		return fmt.Errorf("retention.images_after_resolved must be 0 or greater")
	}

	for action, mode := range c.ApprovalDefaults {
		if err := requireApprovalMode("approval_defaults."+action, mode); err != nil {
			return err
		}
	}

	if c.Integrations.Vikunja.Enabled {
		if err := requireHTTPURL("integrations.vikunja.base_url", c.Integrations.Vikunja.BaseURL); err != nil {
			return err
		}
	}
	if c.Integrations.GCal.Enabled && strings.TrimSpace(c.Integrations.GCal.CalendarID) == "" {
		return fmt.Errorf("integrations.gcal.calendar_id is required when Google Calendar is enabled")
	}
	if c.Integrations.Obsidian.Enabled {
		if strings.TrimSpace(c.Integrations.Obsidian.VaultPath) == "" {
			return fmt.Errorf("integrations.obsidian.vault_path is required when Obsidian is enabled")
		}
		if strings.TrimSpace(c.Integrations.Obsidian.AttachmentsFolder) == "" {
			return fmt.Errorf("integrations.obsidian.attachments_folder is required when Obsidian is enabled")
		}
		if err := requireAccess("integrations.obsidian.access.default", c.Integrations.Obsidian.Access.Default); err != nil {
			return err
		}
		for i, rule := range c.Integrations.Obsidian.Access.Rules {
			prefix := fmt.Sprintf("integrations.obsidian.access.rules[%d]", i)
			if strings.TrimSpace(rule.Path) == "" {
				return fmt.Errorf("%s.path is required", prefix)
			}
			if err := requireAccess(prefix+".access", rule.Access); err != nil {
				return err
			}
			if rule.Trust != "" && rule.Trust != "trusted" && rule.Trust != "untrusted" {
				return fmt.Errorf("%s.trust must be trusted or untrusted", prefix)
			}
		}
	}
	if c.Integrations.Web.Enabled {
		if err := requireHTTPURL("integrations.web.searxng_url", c.Integrations.Web.SearxngURL); err != nil {
			return err
		}
		if err := requirePositive("integrations.web.fetch_max_bytes", c.Integrations.Web.FetchMaxBytes); err != nil {
			return err
		}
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

func requireApprovalMode(name, mode string) error {
	switch mode {
	case "auto", "manual", "blocking":
		return nil
	default:
		return fmt.Errorf("%s must be auto, manual or blocking", name)
	}
}

func requireAccess(name, access string) error {
	switch access {
	case "none", "read", "write":
		return nil
	default:
		return fmt.Errorf("%s must be none, read or write", name)
	}
}
