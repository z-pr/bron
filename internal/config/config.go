// Package config
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/joho/godotenv"
)

const (
	configFileName = "~/.config/bron/bron.toml"
	minKeyLength   = 20
)

type Config struct {
	Addr string

	AccessSecret  string
	RefreshSecret string

	DBUser     string
	DBName     string
	DBPassword string

	LogLevel  string
	LogFormat string

	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type tomlConfig struct {
	Addr string `toml:"addr"`

	AccessEnvKey  string `toml:"access_env_key"`
	RefreshEnvKey string `toml:"refresh_env_key"`

	LogLevel  string `toml:"log_level"`
	LogFormat string `toml:"log_format"`

	AccessTTL  time.Duration `toml:"access_ttl"`
	RefreshTTL time.Duration `toml:"refresh_ttl"`
}

func configFile() string {
	if v := os.Getenv("BRON_CONFIG"); v != "" {
		return v
	}

	return configFileName
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil {
		return Config{}, err
	}

	data, err := os.ReadFile(configFile())
	if err != nil {
		return Config{}, err
	}

	var tc tomlConfig

	_, err = toml.Decode(string(data), &tc)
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

	var c Config

	if tc.Addr == "" {
		return Config{}, fmt.Errorf("addr property is empty")
	}
	c.Addr = tc.Addr

	if tc.AccessEnvKey == "" {
		return Config{}, fmt.Errorf("access_env_key property is empty")
	}

	accSec := os.Getenv(tc.AccessEnvKey)
	if len(accSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"access_key should be at least %d chars long",
			minKeyLength,
		)
	}
	c.AccessSecret = accSec

	if tc.RefreshEnvKey == "" {
		return Config{}, fmt.Errorf("refresh_env_key property is empty")
	}

	refSec := os.Getenv(tc.RefreshEnvKey)
	if len(refSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"refresh_key should be at least %d chars long",
			minKeyLength,
		)
	}
	c.RefreshSecret = refSec

	c.DBUser = os.Getenv("POSTGRES_USER")
	c.DBName = os.Getenv("POSTGRES_DB")
	c.DBPassword = os.Getenv("POSTGRES_PASSWORD")

	if tc.AccessTTL <= 0 {
		return Config{}, fmt.Errorf(
			"access_ttl property should be bigger than 0",
		)
	}
	c.AccessTTL = tc.AccessTTL

	if tc.RefreshTTL <= 0 {
		return Config{}, fmt.Errorf(
			"refresh_ttl property should be bigger than 0",
		)
	}
	c.RefreshTTL = tc.RefreshTTL

	c.LogLevel = level
	c.LogFormat = format

	return c, nil
}
