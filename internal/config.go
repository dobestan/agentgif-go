// Package internal provides shared utilities for the AgentGIF CLI.
package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds stored credentials.
type Config struct {
	APIKey   string `json:"api_key,omitempty"`
	Username string `json:"username,omitempty"`
}

// ConfigDir returns ~/.config/agentgif/
func ConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "agentgif")
}

// ConfigPath returns the full path to config.json
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.json")
}

// LoadConfig reads the config file, returning empty config on error.
func LoadConfig() Config {
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return Config{}
	}
	var cfg Config
	json.Unmarshal(data, &cfg)
	return cfg
}

// SaveConfig writes the config file.
func SaveConfig(cfg Config) error {
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), append(data, '\n'), 0o600)
}

// GetAPIKey returns the stored API key, or empty string.
func GetAPIKey() string {
	return LoadConfig().APIKey
}

// SaveCredentials stores API key and username.
func SaveCredentials(apiKey, username string) error {
	cfg := LoadConfig()
	cfg.APIKey = apiKey
	cfg.Username = username
	return SaveConfig(cfg)
}

// ClearCredentials clears api_key and username from the config file,
// preserving any other settings (e.g. base_url).
func ClearCredentials() error {
	cfg := LoadConfig()
	cfg.APIKey = ""
	cfg.Username = ""
	return SaveConfig(cfg)
}
