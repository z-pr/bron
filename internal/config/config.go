// Package config
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/joho/godotenv"
)

const (
	configFileName = "~/.config/bron/bron.toml"
	minKeyLength   = 20

	adminLoginMin    = 3
	adminLoginMax    = 50
	adminPasswordMin = 8

	adminLoginChars = "abcdefghijklmnopqrstuvwxyz0123456789._-"
)

type Config struct {
	DBHost     string
	DBPort     string
	DBUser     string
	DBName     string
	DBPassword string

	RedisPassword string
	RedisAddr     string

	RefreshSecret string
	AccessSecret  string
	LinkSecret    string

	Addr      string
	PprofAddr string

	AdminPassword string
	AdminLogin    string

	LogLevel  string
	LogFormat string

	RateLimit int

	RedisDB int

	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type tomlConfig struct {
	Addr      string `toml:"addr"`
	PprofAddr string `toml:"pprof_addr"`

	AccessEnvKey  string `toml:"access_env_key"`
	RefreshEnvKey string `toml:"refresh_env_key"`
	LinkSecretEnv string `toml:"link_secret_env"`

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

func requireEnv(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}

func Load() (Config, error) {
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

	pprofAddr, err := validatePprofAddr(tc.PprofAddr)
	if err != nil {
		return Config{}, err
	}
	c.PprofAddr = pprofAddr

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

	if tc.LinkSecretEnv == "" {
		return Config{}, fmt.Errorf("link_secret_env property is empty")
	}

	linkSec := os.Getenv(tc.LinkSecretEnv)
	if len(linkSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"link_secret should be at least %d chars long",
			minKeyLength,
		)
	}
	c.LinkSecret = linkSec

	if c.DBHost, err = requireEnv("POSTGRES_HOST"); err != nil {
		return Config{}, err
	}

	if c.DBPort, err = requireEnv("POSTGRES_PORT"); err != nil {
		return Config{}, err
	}

	if c.DBUser, err = requireEnv("POSTGRES_USER"); err != nil {
		return Config{}, err
	}

	if c.DBName, err = requireEnv("POSTGRES_DB"); err != nil {
		return Config{}, err
	}

	if c.DBPassword, err = requireEnv("POSTGRES_PASSWORD"); err != nil {
		return Config{}, err
	}

	if c.RedisAddr, err = requireEnv("REDIS_ADDR"); err != nil {
		return Config{}, err
	}

	c.RedisPassword = os.Getenv("REDIS_PASSWORD")
	if rawDB := os.Getenv("REDIS_DB"); rawDB != "" {
		db, err := strconv.Atoi(rawDB)
		if err != nil || db < 0 {
			return Config{}, fmt.Errorf(
				"REDIS_DB must be a non-negative integer",
			)
		}
		c.RedisDB = db
	}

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

func validatePprofAddr(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", nil
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", fmt.Errorf("pprof_addr must be host:port")
	}

	if host == "localhost" {
		return addr, nil
	}

	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return "", fmt.Errorf("pprof_addr must bind a loopback address")
	}

	return addr, nil
}
