package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	RepoOwner string `json:"repoOwner"`
	RepoName  string `json:"repoName"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "on-the-go", "config.json"), nil
}

func loadConfig() (Config, error) {
	path, err := configPath()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	cfg.RepoOwner = strings.TrimSpace(cfg.RepoOwner)
	cfg.RepoName = strings.TrimSpace(cfg.RepoName)
	return cfg, nil
}

func saveConfig(cfg Config) error {
	cfg.RepoOwner = strings.TrimSpace(cfg.RepoOwner)
	cfg.RepoName = strings.TrimSpace(cfg.RepoName)
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
