package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"agenthand/internal/fs/atomicfile"
)

const persistedConfigFilename = "config.json"

// ConfigFilePath 返回 AgentHand 持久化配置文件路径（~/.agenthand/config.json）。
func ConfigFilePath(home string) string {
	return filepath.Join(home, persistedConfigFilename)
}

// LoadPersisted 从指定 home 目录读取 config.json；若文件不存在返回 os.ErrNotExist。
func LoadPersisted(home string) (Config, error) {
	path := ConfigFilePath(home)
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.AgentHandHome == "" {
		cfg.AgentHandHome = home
	}
	return cfg, nil
}

// SavePersisted 以原子写入和 0600 私有权限将配置落盘到 ~/.agenthand/config.json。
func SavePersisted(cfg Config) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	encoded = append(encoded, '\n')
	path := ConfigFilePath(cfg.AgentHandHome)
	if err := atomicfile.Write(path, encoded, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
