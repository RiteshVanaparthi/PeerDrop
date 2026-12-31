package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func envLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func validDevelopmentEnv() map[string]string {
	return map[string]string{
		"PEERDROP_ENV":    "development",
		"ALLOWED_ORIGINS": "http://localhost:5173",
	}
}

func validProductionEnv() map[string]string {
	return map[string]string{
		"PEERDROP_ENV":          "production",
		"ALLOWED_ORIGINS":       "https://peerdrop.example.test",
		"SIGNALING_LISTEN_ADDR": "0.0.0.0:8080",
	}
}

func withEnv(base map[string]string, overrides map[string]string) map[string]string {
	merged := make(map[string]string, len(base)+len(overrides))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range overrides {
		merged[key] = value
	}
	return merged
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(envLookup(map[string]string{
		"PEERDROP_ENV":    "development",
		"ALLOWED_ORIGINS": " HTTP://LOCALHOST:5173 , http://127.0.0.1:5173 , http://localhost:5173 ",
	}))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.Environment != Development || cfg.IsProduction() {
		t.Fatalf("Environment = %q, want development", cfg.Environment)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" {
		t.Errorf("ListenAddr = %q, want 127.0.0.1:8080", cfg.ListenAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if got, want := strings.Join(cfg.AllowedOrigins, ","), "http://localhost:5173,http://127.0.0.1:5173"; got != want {
		t.Errorf("AllowedOrigins = %q, want %q", got, want)
	}
	if cfg.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %s, want 5s", cfg.ReadHeaderTimeout)
	}
	if cfg.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %s, want 15s", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %s, want 30s", cfg.WriteTimeout)
	}
	if cfg.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %s, want 60s", cfg.IdleTimeout)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.MaxHeaderBytes != 16<<10 {
		t.Errorf("MaxHeaderBytes = %d, want %d", cfg.MaxHeaderBytes, 16<<10)
	}

	if !cfg.IsOriginAllowed("http://localhost:5173") {
		t.Error("expected configured origin to be allowed")
	}
	if !cfg.IsOriginAllowed("http://LOCALHOST:5173") {
		t.Error("expected uppercase configured origin to be allowed")
	}
	for _, origin := range []string{
		"http://localhost:5173/",
		"http://localhost:5173.evil.test",
		"http://localhost:5174",
		"https://localhost:5173",
		"null",
		"",
		"*",
	} {
		if cfg.IsOriginAllowed(origin) {
			t.Errorf("IsOriginAllowed(%q) = true, want false", origin)
		}
	}
}

func TestLoadProductionAcceptsExplicitHTTPSConfiguration(t *testing.T) {
	t.Parallel()

	env := withEnv(validProductionEnv(), map[string]string{
		"ALLOWED_ORIGINS":          "https://peerdrop.example.test:443",
		"LOG_LEVEL":                "warn",
		"HTTP_READ_HEADER_TIMEOUT": "3s",
		"HTTP_READ_TIMEOUT":        "20s",
		"HTTP_WRITE_TIMEOUT":       "45s",
		"HTTP_IDLE_TIMEOUT":        "2m",
		"SHUTDOWN_TIMEOUT":         "25s",
		"MAX_HEADER_BYTES":         "8192",
	})
	cfg, err := Load(envLookup(env))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if !cfg.IsProduction() {
		t.Fatal("IsProduction() = false, want true")
	}
	if got, want := cfg.AllowedOrigins[0], "https://peerdrop.example.test"; got != want {
		t.Errorf("AllowedOrigins[0] = %q, want %q", got, want)
	}
	if cfg.LogLevel != slog.LevelWarn {
		t.Errorf("LogLevel = %v, want warn", cfg.LogLevel)
	}
	if cfg.ReadHeaderTimeout != 3*time.Second || cfg.ReadTimeout != 20*time.Second ||
		cfg.WriteTimeout != 45*time.Second || cfg.IdleTimeout != 2*time.Minute ||
		cfg.ShutdownTimeout != 25*time.Second || cfg.MaxHeaderBytes != 8192 {
		t.Errorf("explicit overrides not applied: %+v", cfg)
	}
}

func TestLoadProductionRejectsMissingOrInsecureSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		env         map[string]string
		wantMessage string
	}{
		{
			name:        "missing listener",
			env:         withEnv(validProductionEnv(), map[string]string{"SIGNALING_LISTEN_ADDR": ""}),
			wantMessage: "SIGNALING_LISTEN_ADDR",
		},
		{
			name:        "http origin",
			env:         withEnv(validProductionEnv(), map[string]string{"ALLOWED_ORIGINS": "http://peerdrop.example.test"}),
			wantMessage: "https",
		},
		{
			name:        "mixed http origin",
			env:         withEnv(validProductionEnv(), map[string]string{"ALLOWED_ORIGINS": "https://peerdrop.example.test,http://localhost:5173"}),
			wantMessage: "entry 2",
		},
		{
			name:        "debug logging",
			env:         withEnv(validProductionEnv(), map[string]string{"LOG_LEVEL": "debug"}),
			wantMessage: "LOG_LEVEL=debug",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(envLookup(test.env))
			if err == nil {
				t.Fatal("Load() = nil error, want error")
			}
			if !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), test.wantMessage)
			}
		})
	}

	t.Run("listener absent entirely", func(t *testing.T) {
		t.Parallel()
		env := validProductionEnv()
		delete(env, "SIGNALING_LISTEN_ADDR")
		if _, err := Load(envLookup(env)); err == nil || !strings.Contains(err.Error(), "SIGNALING_LISTEN_ADDR is required") {
			t.Fatalf("Load() error = %v, want required listener error", err)
		}
	})
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		base        map[string]string
		overrides   map[string]string
		deleteKey   string
		wantMessage string
	}{
		{name: "missing environment", deleteKey: "PEERDROP_ENV", wantMessage: "PEERDROP_ENV is required"},
		{name: "empty environment", overrides: map[string]string{"PEERDROP_ENV": "  "}, wantMessage: "PEERDROP_ENV"},
		{name: "unknown environment", overrides: map[string]string{"PEERDROP_ENV": "staging"}, wantMessage: "PEERDROP_ENV"},
		{name: "missing origins", deleteKey: "ALLOWED_ORIGINS", wantMessage: "ALLOWED_ORIGINS is required"},
		{name: "empty origins", overrides: map[string]string{"ALLOWED_ORIGINS": "   "}, wantMessage: "ALLOWED_ORIGINS is required"},
		{name: "wildcard origin", overrides: map[string]string{"ALLOWED_ORIGINS": "*"}, wantMessage: "entry 1"},
		{name: "wildcard subdomain", overrides: map[string]string{"ALLOWED_ORIGINS": "https://*.example.test"}, wantMessage: "entry 1"},
		{name: "origin path", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test/app"}, wantMessage: "entry 1"},
		{name: "origin trailing slash", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test/"}, wantMessage: "entry 1"},
		{name: "origin query", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test?x=1"}, wantMessage: "entry 1"},
		{name: "origin trailing question mark", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test?"}, wantMessage: "entry 1"},
		{name: "origin fragment", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test#fragment"}, wantMessage: "entry 1"},
		{name: "origin trailing hash", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test#"}, wantMessage: "entry 1"},
		{name: "origin credentials", overrides: map[string]string{"ALLOWED_ORIGINS": "https://user:pass@example.test"}, wantMessage: "entry 1"},
		{name: "origin unsupported scheme", overrides: map[string]string{"ALLOWED_ORIGINS": "ftp://example.test"}, wantMessage: "entry 1"},
		{name: "origin invalid port", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test:99999"}, wantMessage: "entry 1"},
		{name: "origin empty port", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test:"}, wantMessage: "entry 1"},
		{name: "origin non-numeric port", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test:abc"}, wantMessage: "entry 1"},
		{name: "origin leading-zero port", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test:0443"}, wantMessage: "entry 1"},
		{name: "origin signed port", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test:+443"}, wantMessage: "entry 1"},
		{name: "origin backslash", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test\\evil.test"}, wantMessage: "entry 1"},
		{name: "origin control char", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test\x00"}, wantMessage: "entry 1"},
		{name: "origin empty entry", overrides: map[string]string{"ALLOWED_ORIGINS": "https://example.test,,https://two.example.test"}, wantMessage: "entry 2 is empty"},
		{name: "too many origins", overrides: map[string]string{"ALLOWED_ORIGINS": strings.Repeat("https://a.example.test,", MaxAllowedOrigins) + "https://b.example.test"}, wantMessage: "at most 16"},
		{name: "listener missing port", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1"}, wantMessage: "host:port"},
		{name: "listener empty host", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": ":8080"}, wantMessage: "host must not be empty"},
		{name: "listener port zero", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1:0"}, wantMessage: "between 1 and 65535"},
		{name: "listener leading-zero port", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1:08080"}, wantMessage: "between 1 and 65535"},
		{name: "listener signed port", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1:+8080"}, wantMessage: "between 1 and 65535"},
		{name: "listener port too large", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1:70000"}, wantMessage: "between 1 and 65535"},
		{name: "listener service port", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "127.0.0.1:http"}, wantMessage: "between 1 and 65535"},
		{name: "listener invalid host", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "bad_host:8080"}, wantMessage: "IP address or a valid hostname"},
		{name: "listener host with space", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "bad host:8080"}, wantMessage: "IP address or a valid hostname"},
		{name: "empty listener", overrides: map[string]string{"SIGNALING_LISTEN_ADDR": "  "}, wantMessage: "SIGNALING_LISTEN_ADDR must not be empty"},
		{name: "invalid log level", overrides: map[string]string{"LOG_LEVEL": "trace"}, wantMessage: "LOG_LEVEL must be one of"},
		{name: "empty log level", overrides: map[string]string{"LOG_LEVEL": ""}, wantMessage: "LOG_LEVEL must be one of"},
		{name: "invalid duration syntax", overrides: map[string]string{"HTTP_READ_TIMEOUT": "soon"}, wantMessage: "HTTP_READ_TIMEOUT"},
		{name: "empty duration", overrides: map[string]string{"HTTP_READ_TIMEOUT": ""}, wantMessage: "HTTP_READ_TIMEOUT must not be empty"},
		{name: "read header too short", overrides: map[string]string{"HTTP_READ_HEADER_TIMEOUT": "500ms"}, wantMessage: "between 1s and 30s"},
		{name: "read header too long", overrides: map[string]string{"HTTP_READ_HEADER_TIMEOUT": "45s"}, wantMessage: "between 1s and 30s"},
		{name: "read timeout too long", overrides: map[string]string{"HTTP_READ_TIMEOUT": "5m"}, wantMessage: "between 1s and 2m0s"},
		{name: "write timeout zero", overrides: map[string]string{"HTTP_WRITE_TIMEOUT": "0s"}, wantMessage: "HTTP_WRITE_TIMEOUT"},
		{name: "idle timeout too short", overrides: map[string]string{"HTTP_IDLE_TIMEOUT": "1s"}, wantMessage: "between 5s and 10m0s"},
		{name: "shutdown timeout too long", overrides: map[string]string{"SHUTDOWN_TIMEOUT": "10m"}, wantMessage: "between 1s and 2m0s"},
		{name: "read header exceeds read timeout", overrides: map[string]string{"HTTP_READ_HEADER_TIMEOUT": "20s", "HTTP_READ_TIMEOUT": "15s"}, wantMessage: "must not exceed"},
		{name: "max header non integer", overrides: map[string]string{"MAX_HEADER_BYTES": "large"}, wantMessage: "MAX_HEADER_BYTES"},
		{name: "max header too small", overrides: map[string]string{"MAX_HEADER_BYTES": "1024"}, wantMessage: "between 4096 and 65536"},
		{name: "max header too large", overrides: map[string]string{"MAX_HEADER_BYTES": "131072"}, wantMessage: "between 4096 and 65536"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			base := test.base
			if base == nil {
				base = validDevelopmentEnv()
			}
			env := withEnv(base, test.overrides)
			if test.deleteKey != "" {
				delete(env, test.deleteKey)
			}
			_, err := Load(envLookup(env))
			if err == nil {
				t.Fatal("Load() = nil error, want error")
			}
			if !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), test.wantMessage)
			}
		})
	}
}

func TestLoadRejectsNilLookup(t *testing.T) {
	t.Parallel()

	if _, err := Load(nil); err == nil {
		t.Fatal("Load(nil) = nil error, want error")
	}
}

func TestOriginCanonicalization(t *testing.T) {
	t.Parallel()

	cfg, err := Load(envLookup(map[string]string{
		"PEERDROP_ENV":    "development",
		"ALLOWED_ORIGINS": "http://localhost:80,https://Example.TEST:443,http://[::1]:5173",
	}))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	want := []string{"http://localhost", "https://example.test", "http://[::1]:5173"}
	if len(cfg.AllowedOrigins) != len(want) {
		t.Fatalf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, want)
	}
	for i := range want {
		if cfg.AllowedOrigins[i] != want[i] {
			t.Errorf("AllowedOrigins[%d] = %q, want %q", i, cfg.AllowedOrigins[i], want[i])
		}
	}

	allowed := []string{
		"http://localhost",
		"http://localhost:80",
		"https://example.test",
		"https://EXAMPLE.test:443",
		"http://[::1]:5173",
		"http://[0:0:0:0:0:0:0:1]:5173",
	}
	for _, origin := range allowed {
		if !cfg.IsOriginAllowed(origin) {
			t.Errorf("IsOriginAllowed(%q) = false, want true", origin)
		}
	}

	rejected := []string{
		"http://localhost:81",
		"https://example.test:444",
		"http://[::1]:5174",
		"http://[::1]",
		"http://localhost.evil.test",
	}
	for _, origin := range rejected {
		if cfg.IsOriginAllowed(origin) {
			t.Errorf("IsOriginAllowed(%q) = true, want false", origin)
		}
	}
}

func TestListenAddressValidation(t *testing.T) {
	t.Parallel()

	valid := []string{"127.0.0.1:8080", "0.0.0.0:8080", "localhost:8080", "signaling:8080", "[::1]:8080", "[::]:8080"}
	for _, address := range valid {
		t.Run("valid_"+address, func(t *testing.T) {
			t.Parallel()
			env := withEnv(validDevelopmentEnv(), map[string]string{"SIGNALING_LISTEN_ADDR": address})
			if _, err := Load(envLookup(env)); err != nil {
				t.Fatalf("Load() rejected %q: %v", address, err)
			}
		})
	}
}

func TestLogLevelsInDevelopment(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]slog.Level{
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"ERROR": slog.LevelError,
	} {
		raw, want := raw, want
		t.Run(raw, func(t *testing.T) {
			t.Parallel()
			env := withEnv(validDevelopmentEnv(), map[string]string{"LOG_LEVEL": raw})
			cfg, err := Load(envLookup(env))
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}
			if cfg.LogLevel != want {
				t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, want)
			}
		})
	}
}
