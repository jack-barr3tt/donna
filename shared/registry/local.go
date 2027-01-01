package registry

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"unicode"
)

type addJSON struct {
	Client string `json:"client"`
	Value  string `json:"value"`
}

type packageJSON struct {
	Registry   string `json:"registry"`
	Identifier string `json:"identifier"`
}

type clientConfig struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

func classifyLocal(raw listingJSON) Local {
	command, args, env := parseLocalCommand(raw)

	out := Local{
		Command: command,
		Args:    args,
		Env:     env,
	}
	if out.Args == nil {
		out.Args = []string{}
	}

	if out.Env == nil {
		out.Env = []LocalEnv{}
	}

	if command == "npx" || command == "uvx" {
		out.Installable = true
		return out
	}

	if command == "" {
		out.Reason = "This listing has no local command Donna can run."
		return out
	}

	out.Reason = "Donna starts local servers with npx or uvx."

	return out
}

func parseLocalCommand(raw listingJSON) (string, []string, []LocalEnv) {
	command, args := splitCommand(raw.InstallCommand)
	env := []LocalEnv{}

	for _, item := range raw.Add {
		cfg, ok := parseAddConfig(item)
		if !ok {
			continue
		}

		if command == "" && cfg.Command != "" {
			command = cfg.Command
			args = cfg.Args
		}

		env = mergeLocalEnv(env, envFromMap(cfg.Env))
		env = mergeLocalEnv(env, envFromClaude(item.Value))
	}

	if command == "" && raw.Package != nil {
		switch strings.ToLower(raw.Package.Registry) {
		case "npm":
			if raw.Package.Identifier != "" {
				command = "npx"
				args = []string{"-y", raw.Package.Identifier}
			}
		case "pypi":
			if raw.Package.Identifier != "" {
				command = "uvx"
				args = []string{raw.Package.Identifier}
			}
		}
	}

	return command, args, env
}

func parseAddConfig(item addJSON) (clientConfig, bool) {
	parsed, err := url.Parse(strings.TrimSpace(item.Value))
	if err != nil || parsed.Scheme == "" {
		return clientConfig{}, false
	}

	raw := parsed.Query().Get("config")
	if raw == "" {
		return clientConfig{}, false
	}

	body, err := decodeConfig(raw)
	if err != nil {
		return clientConfig{}, false
	}

	var cfg clientConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return clientConfig{}, false
	}

	return cfg, cfg.Command != "" || len(cfg.Env) > 0
}

func decodeConfig(raw string) ([]byte, error) {
	if decoded, err := url.QueryUnescape(raw); err == nil {
		raw = decoded
	}

	if body, err := base64.StdEncoding.DecodeString(raw); err == nil {
		return body, nil
	}

	if body, err := base64.RawStdEncoding.DecodeString(raw); err == nil {
		return body, nil
	}

	return base64.URLEncoding.DecodeString(raw)
}

func envFromMap(in map[string]string) []LocalEnv {
	out := make([]LocalEnv, 0, len(in))
	for name, value := range in {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		out = append(out, LocalEnv{
			Name:        name,
			Required:    true,
			Secret:      secretEnv(name),
			Placeholder: value,
		})
	}

	return out
}

func envFromClaude(value string) []LocalEnv {
	var out []LocalEnv

	fields := splitCommandFields(value)
	for i := 0; i < len(fields); i++ {
		if fields[i] != "--env" || i+1 >= len(fields) {
			continue
		}

		name, placeholder, ok := strings.Cut(fields[i+1], "=")
		if !ok {
			continue
		}

		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		out = append(out, LocalEnv{
			Name:        name,
			Required:    true,
			Secret:      secretEnv(name),
			Placeholder: strings.TrimSpace(placeholder),
		})
		i++
	}

	return out
}

func mergeLocalEnv(base, extra []LocalEnv) []LocalEnv {
	seen := map[string]int{}
	for i, item := range base {
		seen[item.Name] = i
	}

	for _, item := range extra {
		if i, ok := seen[item.Name]; ok {
			if base[i].Placeholder == "" {
				base[i].Placeholder = item.Placeholder
			}

			continue
		}

		seen[item.Name] = len(base)
		base = append(base, item)
	}

	return base
}

func secretEnv(name string) bool {
	upper := strings.ToUpper(name)

	return strings.Contains(upper, "KEY") ||
		strings.Contains(upper, "TOKEN") ||
		strings.Contains(upper, "SECRET") ||
		strings.Contains(upper, "PASSWORD")
}

func splitCommand(raw string) (string, []string) {
	fields := splitCommandFields(raw)
	if len(fields) == 0 {
		return "", []string{}
	}

	return fields[0], fields[1:]
}

func splitCommandFields(raw string) []string {
	var (
		fields  []string
		current strings.Builder
		quote   rune
	)

	flush := func() {
		if current.Len() == 0 {
			return
		}

		fields = append(fields, current.String())
		current.Reset()
	}

	for _, r := range raw {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				continue
			}

			current.WriteRune(r)
		case r == '\'' || r == '"':
			quote = r
		case unicode.IsSpace(r):
			flush()
		default:
			current.WriteRune(r)
		}
	}

	flush()

	return fields
}
