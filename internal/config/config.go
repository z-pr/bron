// Package config
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	configFileName = "bron.toml"
	minKeyLength   = 20
)

type Config struct {
	User  ServerConfig
	Staff ServerConfig

	LogLevel  string
	LogFormat string
}

type ServerConfig struct {
	Addr          string
	AccessSecret  string
	RefreshSecret string

	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type sConfig struct {
	Addr string `toml:"addr"`

	AccessEnvKey  string `toml:"access_env_key"`
	RefreshEnvKey string `toml:"refresh_env_key"`

	AccessTTL  time.Duration `toml:"access_ttl"`
	RefreshTTL time.Duration `toml:"refresh_ttl"`
}

type tomlConfig struct {
	User  *sConfig `toml:"user"`
	Staff *sConfig `toml:"staff"`

	LogLevel  string `toml:"log_level"`
	LogFormat string `toml:"log_format"`
}

func configFile() string {
	if v := os.Getenv("BRON_CONFIG"); v != "" {
		return v
	}

	return configFileName
}

func sectionErr(name, msg string) error {
	return fmt.Errorf("%s: %s", name, msg)
}

func Load() (Config, error) {
	data, err := os.ReadFile(configFile())
	if err != nil {
		return Config{}, err
	}

	var tc tomlConfig

	_, err = toml.Decode(string(data), &tc)
	if err != nil {
		return Config{}, err
	}

	u, err := loadSection(tc.User, "user")
	if err != nil {
		return Config{}, err
	}

	st, err := loadSection(tc.Staff, "staff")
	if err != nil {
		return Config{}, err
	}

	level := tc.LogLevel
	if level == "" {
		level = "info"
	}

	format := strings.ToLower(tc.LogFormat)
	switch format {
	case "":
		format = "json"
	case "json", "text", "console":
	default:
		return Config{}, fmt.Errorf("log_format: must be json, text or console")
	}

	return Config{User: u, Staff: st, LogLevel: level, LogFormat: format}, nil
}

func loadSection(s *sConfig, name string) (ServerConfig, error) {
	if s == nil {
		return ServerConfig{}, sectionErr(name, "config is empty")
	}

	var out ServerConfig

	if s.Addr == "" {
		return ServerConfig{}, sectionErr(name, "addr property is empty")
	}
	out.Addr = s.Addr

	if s.AccessEnvKey == "" {
		return ServerConfig{}, sectionErr(
			name,
			"access_env_key property is empty",
		)
	}

	accSec := os.Getenv(s.AccessEnvKey)
	if len(accSec) < minKeyLength {
		return ServerConfig{}, sectionErr(
			name,
			fmt.Sprintf(
				"access_key should be at least %d chars long",
				minKeyLength,
			),
		)
	}
	out.AccessSecret = accSec

	if s.RefreshEnvKey == "" {
		return ServerConfig{}, sectionErr(
			name,
			"refresh_env_key property is empty",
		)
	}

	refSec := os.Getenv(s.RefreshEnvKey)
	if len(refSec) < minKeyLength {
		return ServerConfig{}, sectionErr(
			name,
			fmt.Sprintf(
				"refresh_key should be at least %d chars long",
				minKeyLength,
			),
		)
	}
	out.RefreshSecret = refSec

	if s.AccessTTL <= 0 {
		return ServerConfig{}, sectionErr(
			name,
			"access_ttl property should be bigger than 0",
		)
	}
	out.AccessTTL = s.AccessTTL

	if s.RefreshTTL <= 0 {
		return ServerConfig{}, sectionErr(
			name,
			"refresh_ttl property should be bigger than 0",
		)
	}
	out.RefreshTTL = s.RefreshTTL

	return out, nil
}
