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

	"github.com/z-pr/bron/pkg/xtime"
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
	DB         DBConfig
	Server     ServerConfig
	Admin      AdminConfig
	Log        LogConfig
	Redis      RedisConfig
	Auth       AuthConfig
	RateLimits RateLimits
}

type ServerConfig struct {
	Addr      string
	PprofAddr string
}

type AuthConfig struct {
	AccessSecret  string
	RefreshSecret string
	LinkSecret    string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
}

type AdminConfig struct {
	Login    string
	Password string
}

type LogConfig struct {
	Level  string
	Format string
}

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Name     string
	Password string
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type RateLimits struct {
	Disabled      bool `toml:"disabled"`
	Default       int  `toml:"default"`
	Health        int  `toml:"health"`
	Docs          int  `toml:"docs"`
	Login         int  `toml:"login"`
	Register      int  `toml:"register"`
	AuthSensitive int  `toml:"auth_sensitive"`
	Refresh       int  `toml:"refresh"`
	Write         int  `toml:"write"`
}

type tomlConfig struct {
	Server     serverToml `toml:"server"`
	Admin      adminToml  `toml:"admin"`
	Log        logToml    `toml:"log"`
	Auth       authToml   `toml:"auth"`
	RateLimits RateLimits `toml:"rate_limits"`
}

type serverToml struct {
	Addr      string `toml:"addr"`
	PprofAddr string `toml:"pprof_addr"`
}

type authToml struct {
	AccessSecretEnv  string         `toml:"access_secret_env"`
	RefreshSecretEnv string         `toml:"refresh_secret_env"`
	LinkSecretEnv    string         `toml:"link_secret_env"`
	AccessTTL        xtime.Duration `toml:"access_ttl"`
	RefreshTTL       xtime.Duration `toml:"refresh_ttl"`
}

type adminToml struct {
	LoginEnv    string `toml:"login_env"`
	PasswordEnv string `toml:"password_env"`
}

type logToml struct {
	Level  string `toml:"level"`
	Format string `toml:"format"`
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

	level := tc.Log.Level
	if level == "" {
		level = "info"
	}

	format := strings.ToLower(tc.Log.Format)
	switch format {
	case "":
		format = "json"
	case "json", "text", "console":
	default:
		return Config{}, fmt.Errorf("log.format: must be json, text or console")
	}

	var c Config

	if tc.Server.Addr == "" {
		return Config{}, fmt.Errorf("server.addr property is empty")
	}
	c.Server.Addr = tc.Server.Addr

	pprofAddr, err := validatePprofAddr(tc.Server.PprofAddr)
	if err != nil {
		return Config{}, err
	}
	c.Server.PprofAddr = pprofAddr

	if tc.Auth.AccessSecretEnv == "" {
		return Config{}, fmt.Errorf("auth.access_secret_env property is empty")
	}

	accSec := os.Getenv(tc.Auth.AccessSecretEnv)
	if len(accSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"access_key should be at least %d chars long",
			minKeyLength,
		)
	}
	c.Auth.AccessSecret = accSec

	if tc.Auth.RefreshSecretEnv == "" {
		return Config{}, fmt.Errorf("auth.refresh_secret_env property is empty")
	}

	refSec := os.Getenv(tc.Auth.RefreshSecretEnv)
	if len(refSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"refresh_key should be at least %d chars long",
			minKeyLength,
		)
	}
	c.Auth.RefreshSecret = refSec

	if tc.Auth.LinkSecretEnv == "" {
		return Config{}, fmt.Errorf("auth.link_secret_env property is empty")
	}

	linkSec := os.Getenv(tc.Auth.LinkSecretEnv)
	if len(linkSec) < minKeyLength {
		return Config{}, fmt.Errorf(
			"link_secret should be at least %d chars long",
			minKeyLength,
		)
	}
	c.Auth.LinkSecret = linkSec

	if c.DB.Host, err = requireEnv("POSTGRES_HOST"); err != nil {
		return Config{}, err
	}

	if c.DB.Port, err = requireEnv("POSTGRES_PORT"); err != nil {
		return Config{}, err
	}

	if c.DB.User, err = requireEnv("POSTGRES_USER"); err != nil {
		return Config{}, err
	}

	if c.DB.Name, err = requireEnv("POSTGRES_DB"); err != nil {
		return Config{}, err
	}

	if c.DB.Password, err = requireEnv("POSTGRES_PASSWORD"); err != nil {
		return Config{}, err
	}

	if c.Redis.Addr, err = requireEnv("REDIS_ADDR"); err != nil {
		return Config{}, err
	}

	c.Redis.Password = os.Getenv("REDIS_PASSWORD")
	if rawDB := os.Getenv("REDIS_DB"); rawDB != "" {
		db, err := strconv.Atoi(rawDB)
		if err != nil || db < 0 {
			return Config{}, fmt.Errorf(
				"REDIS_DB must be a non-negative integer",
			)
		}
		c.Redis.DB = db
	}

	if tc.Auth.AccessTTL <= 0 {
		return Config{}, fmt.Errorf(
			"auth.access_ttl property should be bigger than 0",
		)
	}
	c.Auth.AccessTTL = tc.Auth.AccessTTL.Std()

	if tc.Auth.RefreshTTL <= 0 {
		return Config{}, fmt.Errorf(
			"auth.refresh_ttl property should be bigger than 0",
		)
	}
	c.Auth.RefreshTTL = tc.Auth.RefreshTTL.Std()

	if err := validateRateLimits(tc.RateLimits); err != nil {
		return Config{}, err
	}

	c.Log.Level = level
	c.Log.Format = format
	c.RateLimits = tc.RateLimits

	adminLogin, adminPassword, err := adminCredentials(tc.Admin)
	if err != nil {
		return Config{}, err
	}
	c.Admin.Login = adminLogin
	c.Admin.Password = adminPassword

	return c, nil
}

func adminCredentials(tc adminToml) (login, password string, err error) {
	if tc.LoginEnv == "" && tc.PasswordEnv == "" {
		return "", "", nil
	}

	if tc.LoginEnv == "" || tc.PasswordEnv == "" {
		return "", "", fmt.Errorf(
			"admin.login_env and admin.password_env must both be set",
		)
	}

	login = os.Getenv(tc.LoginEnv)
	password = os.Getenv(tc.PasswordEnv)

	if login == "" && password == "" {
		return "", "", nil
	}

	if login == "" || password == "" {
		return "", "", fmt.Errorf(
			"%s and %s must both hold a value",
			tc.LoginEnv, tc.PasswordEnv,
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
		return "", fmt.Errorf("server.pprof_addr must be host:port")
	}

	if host == "localhost" {
		return addr, nil
	}

	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return "", fmt.Errorf("server.pprof_addr must bind a loopback address")
	}

	return addr, nil
}

func validateRateLimits(rl RateLimits) error {
	for _, item := range []struct {
		name string
		val  int
	}{
		{"default", rl.Default},
		{"health", rl.Health},
		{"docs", rl.Docs},
		{"login", rl.Login},
		{"register", rl.Register},
		{"auth_sensitive", rl.AuthSensitive},
		{"refresh", rl.Refresh},
		{"write", rl.Write},
	} {
		if item.val < 0 {
			return fmt.Errorf("rate_limits.%s must be non-negative", item.name)
		}
	}
	return nil
}
