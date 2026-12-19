package labyrinth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := defaultConfig()
	if cfg.DBPath == "" {
		t.Error("default DBPath should not be empty")
	}
	if cfg.Baseline != "master" {
		t.Errorf("default Baseline: got %q, want %q", cfg.Baseline, "master")
	}
	if cfg.Integration != "develop" {
		t.Errorf("default Integration: got %q, want %q", cfg.Integration, "develop")
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".config", "labyrinth")

	cfg, err := LoadConfig(configDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.DBPath == "" {
		t.Error("DBPath should have default")
	}
	if cfg.Baseline != "master" {
		t.Errorf("Baseline: got %q, want %q", cfg.Baseline, "master")
	}
	if cfg.Integration != "develop" {
		t.Errorf("Integration: got %q, want %q", cfg.Integration, "develop")
	}
}

func TestLoadConfigExistingFile(t *testing.T) {
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".config", "labyrinth")
	err := os.MkdirAll(configDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	configPath := filepath.Join(configDir, "config.yaml")
	content := `db_path: /custom/path/db.sqlite
baseline: main
integration: staging
`
	err = os.WriteFile(configPath, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.DBPath != "/custom/path/db.sqlite" {
		t.Errorf("DBPath: got %q, want %q", cfg.DBPath, "/custom/path/db.sqlite")
	}
	if cfg.Baseline != "main" {
		t.Errorf("Baseline: got %q, want %q", cfg.Baseline, "main")
	}
	if cfg.Integration != "staging" {
		t.Errorf("Integration: got %q, want %q", cfg.Integration, "staging")
	}
}

func TestLoadConfigPartial(t *testing.T) {
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".config", "labyrinth")
	err := os.MkdirAll(configDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	configPath := filepath.Join(configDir, "config.yaml")
	content := `db_path: /custom/path/db.sqlite
`
	err = os.WriteFile(configPath, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.DBPath != "/custom/path/db.sqlite" {
		t.Errorf("DBPath: got %q, want %q", cfg.DBPath, "/custom/path/db.sqlite")
	}
	if cfg.Baseline != "master" {
		t.Errorf("Baseline should default: got %q, want %q", cfg.Baseline, "master")
	}
	if cfg.Integration != "develop" {
		t.Errorf("Integration should default: got %q, want %q", cfg.Integration, "develop")
	}
}

func TestLoadConfigEmptyValues(t *testing.T) {
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".config", "labyrinth")
	err := os.MkdirAll(configDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	configPath := filepath.Join(configDir, "config.yaml")
	content := `db_path: ""
baseline: ""
integration: ""
`
	err = os.WriteFile(configPath, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configDir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.DBPath != defaultConfig().DBPath {
		t.Errorf("empty DBPath should get default: %q", cfg.DBPath)
	}
	if cfg.Baseline != "master" {
		t.Errorf("empty Baseline should get default: %q", cfg.Baseline)
	}
	if cfg.Integration != "develop" {
		t.Errorf("empty Integration should get default: %q", cfg.Integration)
	}
}
