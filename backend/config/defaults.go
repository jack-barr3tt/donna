package config

import (
	"time"

	"github.com/spf13/viper"
)

func setDefaults(v *viper.Viper) {
	v.SetDefault(key("server", "listen"), ":8080")
	v.SetDefault(key("storage", "endpoint"), "http://127.0.0.1:9000")
	v.SetDefault(key("storage", "bucket"), "donna")
	v.SetDefault(key("storage", "region"), "us-east-1")
	v.SetDefault(key("storage", "max_bytes"), 50<<20)
	v.SetDefault(key("sync", "push_batch_limit"), 100)
	v.SetDefault(key("sync", "pull_limit"), 500)

	v.SetDefault(key("inference", "llm", "base_url"), "http://inference:8080/v1")
	v.SetDefault(key("inference", "llm", "model"), "bonsai-27b")
	v.SetDefault(key("inference", "llm", "vision"), true)
	v.SetDefault(key("inference", "llm", "timeout"), 10*time.Minute)

	v.SetDefault(key("inference", "embedding", "base_url"), "http://inference:8081/v1")
	v.SetDefault(key("inference", "embedding", "model"), "embeddinggemma-300m")
	v.SetDefault(key("inference", "embedding", "dimensions"), 768)

	v.SetDefault(key("triage", "max_actions_per_plan"), 10)
	v.SetDefault(key("triage", "max_questions_per_round"), 4)
	v.SetDefault(key("triage", "max_rounds"), 5)
	v.SetDefault(key("triage", "max_lookup_passes"), 2)
	v.SetDefault(key("triage", "max_lookups_per_pass"), 5)
	v.SetDefault(key("triage", "image_max_edge_px"), 1024)

	v.SetDefault(key("memory", "search"), "hybrid")
	v.SetDefault(key("memory", "retrieval_top_k"), 15)
	v.SetDefault(key("memory", "pinned_token_budget"), 1500)

	v.SetDefault(key("scheduling", "max_chain_depth"), 3)
	v.SetDefault(key("scheduling", "max_delay"), 2160*time.Hour)

	v.SetDefault(key("retention", "audio_after_resolved"), 168*time.Hour)
	v.SetDefault(key("retention", "images_after_resolved"), time.Duration(0))

	v.SetDefault(key("approval_defaults"), map[string]string{
		"task.create":   "manual",
		"memory.create": "auto",
	})

	v.SetDefault(key("integrations", "vikunja", "enabled"), true)
	v.SetDefault(key("integrations", "vikunja", "base_url"), "https://tasks.example.com")
	v.SetDefault(key("integrations", "gcal", "enabled"), true)
	v.SetDefault(key("integrations", "gcal", "calendar_id"), "primary")
	v.SetDefault(key("integrations", "obsidian", "enabled"), true)
	v.SetDefault(key("integrations", "obsidian", "vault_path"), "/vault")
	v.SetDefault(key("integrations", "obsidian", "attachments_folder"), "Attachments")
	v.SetDefault(key("integrations", "obsidian", "access", "default"), "read")
	v.SetDefault(key("integrations", "web", "enabled"), true)
	v.SetDefault(key("integrations", "web", "searxng_url"), "http://searxng:8080")
	v.SetDefault(key("integrations", "web", "fetch_max_bytes"), 200000)
}
