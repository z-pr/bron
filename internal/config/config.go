// Package config
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/joho/godotenv"
)

const (
	configFileName = "~/.config/bron/bron.toml"
	minKeyLength   = 20

	// Defaults keep the old hard-coded "localhost:5432" behaviour for anyone
	// who does not set the variables, while letting the test harness point the
	// app at an ephemeral database.
	DefaultDBHost = "localhost"
	DefaultDBPort = "5432"

	// The admin account is a single row seeded from the environment, so its
	// password is never in a file under version control. adminLoginMin mirrors
	// ck_staff_login in 00002_staff.sql and adminPasswordMin mirrors
	// handler.passwordMin; all three must change together.
	adminLoginMin    = 3
	adminLoginMax    = 50
	adminPasswordMin = 8

	// adminLoginChars is the same alphabet ck_staff_login allows. Checked here so
	// a typo in the environment fails at startup instead of leaving a row that
	// no login path can ever match.
	adminLoginChars = "abcdefghijklmnopqrstuvwxyz0123456789._-"
)

type Config struct {
	Addr string

	AccessSecret  string
	RefreshSecret string
	LinkSecret    string

	DBHost     string
	DBPort     string
	DBUser     string
	DBName     string
	DBPassword string

	LogLevel  string
	LogFormat string

	// RateLimit is the per-IP request budget per minute. Zero means "let the
	// router apply its default", so the number lives in one place.
	RateLimit int

	// AdminLogin and AdminPassword describe the single admin account. Both are
	// empty when the environment does not name them, and the app then starts
	// without seeding any staff — which is what development and the test harness
	// rely on.
	AdminLogin    string
	AdminPassword string

	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type tomlConfig struct {
	Addr string `toml:"addr"`

	AccessEnvKey  string `toml:"access_env_key"`
	RefreshEnvKey string `toml:"refresh_env_key"`
	LinkSecretEnv string `toml:"link_secret_env"`

	// Names of the environment variables holding the single admin's login and
	// password. The values themselves stay out of the file.
	AdminEnvLogin    string `toml:"admin_env_login"`
	AdminEnvPassword string `toml:"admin_env_password"`

	LogLevel  string `toml:"log_level"`
	LogFormat string `toml:"log_format"`

	RateLimit int `toml:"rate_limit"`

	AccessTTL  time.Duration `toml:"access_ttl"`
	RefreshTTL time.Duration `toml:"refresh_ttl"`
}

func configFile() string {
	if v := os.Getenv("BRON_CONFIG"); v != "" {
		return v
	}

	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "bron", "bron.toml")
	}

	return configFileName
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func Load() (Config, error) {
	// A missing .env is not fatal: the variables may come from the real
	// environment, which is how containers and the API test harness supply
	// them. godotenv never overrides a variable that is already set.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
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

	if tc.LinkSecretEnv != "" {
		linkSec := os.Getenv(tc.LinkSecretEnv)
		if len(linkSec) < minKeyLength {
			return Config{}, fmt.Errorf(
				"link_secret should be at least %d chars long",
				minKeyLength,
			)
		}
		c.LinkSecret = linkSec
	}

	c.DBUser = os.Getenv("POSTGRES_USER")
	c.DBName = os.Getenv("POSTGRES_DB")
	c.DBPassword = os.Getenv("POSTGRES_PASSWORD")
	c.DBHost = envOr("POSTGRES_HOST", DefaultDBHost)
	c.DBPort = envOr("POSTGRES_PORT", DefaultDBPort)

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
	c.RateLimit = tc.RateLimit

	adminLogin, adminPassword, err := adminCredentials(tc)
	if err != nil {
		return Config{}, err
	}
	c.AdminLogin = adminLogin
	c.AdminPassword = adminPassword

	return c, nil
}

// adminCredentials reads the single admin account from the environment, named by
// the config the same way the signing keys are.
//
// Both variables or neither: a login without a password would seed a row nobody
// can authenticate with, and a password without a login has nothing to name.
// Empty is a valid state — the app then starts without seeding staff.
func adminCredentials(tc tomlConfig) (login, password string, err error) {
	if tc.AdminEnvLogin == "" && tc.AdminEnvPassword == "" {
		return "", "", nil
	}
	if tc.AdminEnvLogin == "" || tc.AdminEnvPassword == "" {
		return "", "", fmt.Errorf(
			"admin_env_login and admin_env_password must both be set",
		)
	}

	login = os.Getenv(tc.AdminEnvLogin)
	password = os.Getenv(tc.AdminEnvPassword)

	if login == "" && password == "" {
		return "", "", nil
	}
	if login == "" || password == "" {
		return "", "", fmt.Errorf(
			"%s and %s must both hold a value",
			tc.AdminEnvLogin, tc.AdminEnvPassword,
		)
	}

	if len(login) < adminLoginMin || len(login) > adminLoginMax {
		return "", "", fmt.Errorf(
			"admin login must be %d to %d characters",
			adminLoginMin, adminLoginMax,
		)
	}

	if strings.ContainsFunc(login, func(r rune) bool {
		return !strings.ContainsRune(adminLoginChars, r)
	}) {
		return "", "", fmt.Errorf(
			"admin login may contain only %q",
			adminLoginChars,
		)
	}

	if len(password) < adminPasswordMin {
		return "", "", fmt.Errorf(
			"admin password must be at least %d characters",
			adminPasswordMin,
		)
	}

	return login, password, nil
}
