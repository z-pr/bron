package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigFileExpandsHome(t *testing.T) {
	t.Setenv("BRON_CONFIG", "")
	home := t.TempDir()
	t.Setenv("HOME", home)

	got := configFile()

	if strings.HasPrefix(got, "~") {
		t.Fatalf("config path %q still starts with '~'", got)
	}

	want := filepath.Join(home, ".config", "bron", "bron.toml")
	if got != want {
		t.Fatalf("config path = %q, want %q", got, want)
	}
}

func TestAdminCredentials(t *testing.T) {
	const key = "BRON_TEST_ADMIN_LOGIN"
	const secret = "BRON_TEST_ADMIN_PASSWORD"

	t.Setenv(key, "superadmin")
	t.Setenv(secret, "longenoughpassword")

	for _, tc := range []struct {
		name        string
		loginEnv    string
		passwordEnv string
		setLogin    *string
		setPassword *string
		wantErr     bool
		wantLogin   string
	}{
		{name: "nothing configured", wantLogin: ""},
		{
			name:        "both configured",
			loginEnv:    key,
			passwordEnv: secret,
			wantLogin:   "superadmin",
		},
		{
			name:        "login named, password not",
			loginEnv:    key,
			passwordEnv: secret,
			setPassword: str(""),
			wantErr:     true,
		},
		{
			name:        "password named, login not",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str(""),
			wantErr:     true,
		},
		{
			name:        "both named but both empty",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str(""),
			setPassword: str(""),
			wantLogin:   "",
		},
		{
			name:        "too short login",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str("ab"),
			wantErr:     true,
		},
		{
			name:        "uppercase login rejected",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str("SuperAdmin"),
			wantErr:     true,
		},
		{
			name:        "space in login rejected",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str("super admin"),
			wantErr:     true,
		},
		{
			name:        "login longer than the column",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str(strings.Repeat("a", adminLoginMax+1)),
			wantErr:     true,
		},
		{
			name:        "short password rejected",
			loginEnv:    key,
			passwordEnv: secret,
			setPassword: str("tiny"),
			wantErr:     true,
		},
		{
			name:        "allowed punctuation in login",
			loginEnv:    key,
			passwordEnv: secret,
			setLogin:    str("a.b_c-d9"),
			wantLogin:   "a.b_c-d9",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.loginEnv != "" {
				t.Setenv(tc.loginEnv, deref(tc.setLogin, "superadmin"))
			}
			if tc.passwordEnv != "" {
				t.Setenv(tc.passwordEnv, deref(tc.setPassword, "longenoughpassword"))
			}

			login, password, err := adminCredentials(adminToml{
				LoginEnv:    tc.loginEnv,
				PasswordEnv: tc.passwordEnv,
			})

			if tc.wantErr {
				if err == nil {
					t.Fatalf("accepted login=%q with password set=%v", login, password != "")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if login != tc.wantLogin {
				t.Errorf("login = %q, want %q", login, tc.wantLogin)
			}
			if login == "" && password != "" {
				t.Error("password returned without a login")
			}
		})
	}
}

func str(s string) *string { return &s }

func deref(p *string, fallback string) string {
	if p == nil {
		return fallback
	}
	return *p
}

func setRequiredEnv(t *testing.T) {
	t.Helper()

	t.Setenv("TEST_ACCESS_KEY", "access-secret-0123456789")
	t.Setenv("TEST_REFRESH_KEY", "refresh-secret-0123456789")
	t.Setenv("TEST_LINK_KEY", "link-secret-0123456789")
	t.Setenv("POSTGRES_HOST", "localhost")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_USER", "bron")
	t.Setenv("POSTGRES_DB", "brondb")
	t.Setenv("POSTGRES_PASSWORD", "bronpass")
	t.Setenv("REDIS_ADDR", "127.0.0.1:6379")
}

func TestLoadLinkSecret(t *testing.T) {
	setRequiredEnv(t)

	writeCfg := func(extra string) string {
		path := filepath.Join(t.TempDir(), "bron.toml")
		body := `[server]
addr = ":8080"

[auth]
access_secret_env = "TEST_ACCESS_KEY"
refresh_secret_env = "TEST_REFRESH_KEY"
access_ttl = "15m"
refresh_ttl = "360h"
` + extra
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Setenv("BRON_CONFIG", writeCfg(""))
	if _, err := Load(); err == nil {
		t.Error("missing auth.link_secret_env accepted")
	}

	t.Setenv("TEST_LINK_KEY", "short")
	t.Setenv("BRON_CONFIG", writeCfg(`link_secret_env = "TEST_LINK_KEY"`+"\n"))
	if _, err := Load(); err == nil {
		t.Error("short link secret accepted")
	}

	t.Setenv("TEST_LINK_KEY", "link-secret-0123456789")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("valid link secret: %v", err)
	}
	if cfg.Auth.LinkSecret != "link-secret-0123456789" {
		t.Errorf("Auth.LinkSecret = %q", cfg.Auth.LinkSecret)
	}
}

func TestLoadRedisConfig(t *testing.T) {
	setRequiredEnv(t)

	path := filepath.Join(t.TempDir(), "bron.toml")
	body := `[server]
addr = ":8080"

[auth]
access_secret_env = "TEST_ACCESS_KEY"
refresh_secret_env = "TEST_REFRESH_KEY"
link_secret_env = "TEST_LINK_KEY"
access_ttl = "15m"
refresh_ttl = "360h"
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BRON_CONFIG", path)

	t.Setenv("REDIS_ADDR", "")
	if _, err := Load(); err == nil {
		t.Error("empty REDIS_ADDR accepted")
	}

	t.Setenv("REDIS_ADDR", "127.0.0.1:6379")
	t.Setenv("REDIS_PASSWORD", "redispass")
	t.Setenv("REDIS_DB", "2")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("valid redis env: %v", err)
	}
	if cfg.Redis.Addr != "127.0.0.1:6379" || cfg.Redis.Password != "redispass" || cfg.Redis.DB != 2 {
		t.Fatalf("unexpected redis config: %+v", cfg.Redis)
	}

	for _, bad := range []string{"abc", "-1"} {
		t.Setenv("REDIS_DB", bad)
		if _, err := Load(); err == nil {
			t.Errorf("REDIS_DB=%q accepted", bad)
		}
	}
}

func TestLoadRequiresPostgresEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bron.toml")
	body := `[server]
addr = ":8080"

[auth]
access_secret_env = "TEST_ACCESS_KEY"
refresh_secret_env = "TEST_REFRESH_KEY"
link_secret_env = "TEST_LINK_KEY"
access_ttl = "15m"
refresh_ttl = "360h"
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{
		"POSTGRES_HOST",
		"POSTGRES_PORT",
		"POSTGRES_USER",
		"POSTGRES_DB",
		"POSTGRES_PASSWORD",
	} {
		t.Run(key, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("BRON_CONFIG", path)
			t.Setenv(key, "")

			if _, err := Load(); err == nil {
				t.Errorf("missing %s accepted", key)
			}
		})
	}
}

func TestValidatePprofAddr(t *testing.T) {
	for _, valid := range []string{
		"",
		"127.0.0.1:6060",
		"[::1]:6060",
		"localhost:6060",
	} {
		got, err := validatePprofAddr(valid)
		if err != nil {
			t.Errorf("validatePprofAddr(%q) unexpected error: %v", valid, err)
		}
		if got != valid {
			t.Errorf("validatePprofAddr(%q) = %q, want %q", valid, got, valid)
		}
	}

	for _, invalid := range []string{
		":6060",
		"0.0.0.0:6060",
		"192.168.1.10:6060",
		"example.com:6060",
		"127.0.0.1",
		"not-an-addr",
	} {
		if _, err := validatePprofAddr(invalid); err == nil {
			t.Errorf("validatePprofAddr(%q) accepted, want error", invalid)
		}
	}
}

func TestLoadRateLimits(t *testing.T) {
	setRequiredEnv(t)

	writeCfg := func(extra string) string {
		path := filepath.Join(t.TempDir(), "bron.toml")
		body := `[server]
addr = ":8080"

[auth]
access_secret_env = "TEST_ACCESS_KEY"
refresh_secret_env = "TEST_REFRESH_KEY"
link_secret_env = "TEST_LINK_KEY"
access_ttl = "15m"
refresh_ttl = "360h"
` + extra
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Setenv("BRON_CONFIG", writeCfg(""))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("omitted rate_limits: %v", err)
	}
	if cfg.RateLimits != (RateLimits{}) {
		t.Fatalf("omitted rate_limits = %+v, want zero", cfg.RateLimits)
	}

	t.Setenv("BRON_CONFIG", writeCfg(`
[rate_limits]
disabled = true
health = 120
login = 5
`))
	cfg, err = Load()
	if err != nil {
		t.Fatalf("partial rate_limits: %v", err)
	}
	if !cfg.RateLimits.Disabled || cfg.RateLimits.Health != 120 || cfg.RateLimits.Login != 5 {
		t.Fatalf("unexpected rate_limits: %+v", cfg.RateLimits)
	}

	t.Setenv("BRON_CONFIG", writeCfg(`
[rate_limits]
login = -1
`))
	if _, err := Load(); err == nil {
		t.Error("negative rate_limits.login accepted")
	}
}
