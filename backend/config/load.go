package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

const (
	defaultConfigPath = "config.yaml"
	keyDelimiter      = "::"
)

func key(parts ...string) string {
	return strings.Join(parts, keyDelimiter)
}

// ResolvePath returns the config file path from --config, DONNA_CONFIG, or config.yaml.
func ResolvePath(flagPath string) string {
	if flagPath != "" {
		return flagPath
	}
	if envPath := os.Getenv("DONNA_CONFIG"); envPath != "" {
		return envPath
	}
	return defaultConfigPath
}

// Load reads path with Viper, applies DONNA_ environment overrides, unmarshals
// with UnmarshalExact, and validates the result. Secrets are not read here.
func Load(path string) (*Config, error) {
	v := viper.NewWithOptions(viper.KeyDelimiter(keyDelimiter))
	setDefaults(v)
	v.SetConfigFile(path)
	v.SetEnvPrefix("DONNA")
	v.SetEnvKeyReplacer(strings.NewReplacer(keyDelimiter, "_", ".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	hook := mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
	)
	if err := v.UnmarshalExact(&cfg, viper.DecodeHook(hook)); err != nil {
		return nil, fmt.Errorf("decode config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config %s: %w", path, err)
	}
	return &cfg, nil
}

// LoadEnv reads backend/.env into the process environment with godotenv.
// A variable that is already set is left as it is. A missing file is not an error.
func LoadEnv() error {
	for _, path := range []string{".env", "backend/.env"} {
		err := godotenv.Load(path)
		if err == nil {
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("load %s: %w", path, err)
		}
	}
	return nil
}

// LoadSecrets reads secrets from the environment after loading backend/.env.
// Values in config.yaml are ignored.
func LoadSecrets() (Secrets, error) {
	if err := LoadEnv(); err != nil {
		return Secrets{}, err
	}
	return Secrets{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		EncryptionKey:    os.Getenv("ENCRYPTION_KEY"),
		StorageAccessKey: os.Getenv("STORAGE_ACCESS_KEY"),
		StorageSecretKey: os.Getenv("STORAGE_SECRET_KEY"),
		OpenAIAPIKey:     os.Getenv("OPENAI_API_KEY"),
		LLMAPIKey:        os.Getenv("LLM_API_KEY"),
		EmbeddingAPIKey:  os.Getenv("EMBEDDING_API_KEY"),
	}, nil
}
