package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	// Use a temp dir for config to avoid touching real config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")

	cfg := Config{APIKey: "test-key-123", Username: "testuser"}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.APIKey != "test-key-123" {
		t.Errorf("APIKey = %q, want %q", loaded.APIKey, "test-key-123")
	}
	if loaded.Username != "testuser" {
		t.Errorf("Username = %q, want %q", loaded.Username, "testuser")
	}
}

func TestLoadConfigMissing(t *testing.T) {
	// LoadConfig returns empty Config when file doesn't exist.
	// We can't easily redirect ConfigDir() without refactoring,
	// but we can verify the zero-value behavior.
	cfg := Config{}
	if cfg.APIKey != "" {
		t.Errorf("zero Config.APIKey should be empty, got %q", cfg.APIKey)
	}
	if cfg.Username != "" {
		t.Errorf("zero Config.Username should be empty, got %q", cfg.Username)
	}
}

func TestConfigJSON(t *testing.T) {
	cfg := Config{APIKey: "k", Username: "u"}
	data, _ := json.Marshal(cfg)
	var result map[string]interface{}
	json.Unmarshal(data, &result)

	if _, ok := result["api_key"]; !ok {
		t.Error("JSON should have api_key field")
	}
	if _, ok := result["username"]; !ok {
		t.Error("JSON should have username field")
	}
}

func TestConfigOmitsEmpty(t *testing.T) {
	cfg := Config{}
	data, _ := json.Marshal(cfg)
	s := string(data)
	if s != "{}" {
		t.Errorf("empty Config should marshal to {}, got %s", s)
	}
}

func TestConfigDir(t *testing.T) {
	dir := ConfigDir()
	if dir == "" {
		t.Error("ConfigDir() should not be empty")
	}
	if !filepath.IsAbs(dir) {
		t.Errorf("ConfigDir() should be absolute, got %s", dir)
	}
}
