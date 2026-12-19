package labyrinth

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	DBPath      string `yaml:"db_path"`
	Baseline    string `yaml:"baseline"`
	Integration string `yaml:"integration"`
}

func defaultConfig() Config {
	home, _ := os.UserHomeDir()
	return Config{
		DBPath:      filepath.Join(home, ".local", "share", "labyrinth", "labyrinth.db"),
		Baseline:    "master",
		Integration: "develop",
	}
}

func LoadConfig(configDir string) (Config, error) {
	cfg := defaultConfig()
	if configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".config", "labyrinth")
	}
	path := filepath.Join(configDir, "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.DBPath == "" {
		cfg.DBPath = defaultConfig().DBPath
	}
	if cfg.Baseline == "" {
		cfg.Baseline = defaultConfig().Baseline
	}
	if cfg.Integration == "" {
		cfg.Integration = defaultConfig().Integration
	}
	return cfg, nil
}
