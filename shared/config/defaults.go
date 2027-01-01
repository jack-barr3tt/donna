package config

import (
	"time"

	"github.com/spf13/viper"
)

func setDefaults(v *viper.Viper) {
	v.SetDefault(key("server", "listen"), ":8080")
	v.SetDefault(key("server", "public_url"), "http://127.0.0.1:5173")
	v.SetDefault(key("storage", "endpoint"), "http://127.0.0.1:9000")
	v.SetDefault(key("storage", "bucket"), "donna")
	v.SetDefault(key("storage", "region"), "us-east-1")
	v.SetDefault(key("storage", "max_bytes"), 50<<20)
	v.SetDefault(key("sync", "push_batch_limit"), 100)
	v.SetDefault(key("sync", "pull_limit"), 500)

	v.SetDefault(key("inference", "llm", "timeout"), 10*time.Minute)
	v.SetDefault(key("inference", "embedding", "dimensions"), 768)

	v.SetDefault(key("jobs", "fetch_poll_interval"), time.Second)

	v.SetDefault(key("agent", "max_rounds"), 10)
	v.SetDefault(key("agent", "max_calls_per_plan"), 10)
	v.SetDefault(key("agent", "max_questions_per_round"), 4)
	v.SetDefault(key("agent", "tool_result_max_tokens"), 2000)
	v.SetDefault(key("agent", "context_max_tokens"), 24000)
	v.SetDefault(key("agent", "image_max_edge_px"), 1024)

	v.SetDefault(key("memory", "search"), "hybrid")
	v.SetDefault(key("memory", "retrieval_top_k"), 15)
	v.SetDefault(key("memory", "listen"), "127.0.0.1:8092")
	v.SetDefault(key("memory", "url"), "http://127.0.0.1:8092/mcp")

	v.SetDefault(key("js", "url"), "http://127.0.0.1:8091/mcp")
	v.SetDefault(key("js", "timeout"), 2*time.Second)
	v.SetDefault(key("js", "memory_bytes"), 128<<20)
	v.SetDefault(key("js", "max_output_bytes"), 64<<10)

	v.SetDefault(key("followups", "max_chain_depth"), 3)
	v.SetDefault(key("followups", "max_delay"), 2160*time.Hour)
	v.SetDefault(key("followups", "listen"), "127.0.0.1:8093")
	v.SetDefault(key("followups", "url"), "http://127.0.0.1:8093/mcp")

	v.SetDefault(key("catalogue", "listen"), "127.0.0.1:8094")
	v.SetDefault(key("catalogue", "url"), "http://127.0.0.1:8094/mcp")

	v.SetDefault(key("mcp-runner", "listen"), "127.0.0.1:8095")
	v.SetDefault(key("mcp-runner", "url"), "http://127.0.0.1:8095")

	v.SetDefault(key("retention", "audio_after_resolved"), 168*time.Hour)
	v.SetDefault(key("retention", "images_after_resolved"), time.Duration(0))

	v.SetDefault(key("registry", "url"), "https://mcp.tc")

	v.SetDefault(key("threads", "summaries"), true)
	v.SetDefault(key("threads", "summary_idle"), time.Hour)
}
