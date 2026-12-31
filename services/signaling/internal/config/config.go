// Package config loads and validates the signaling service configuration.
//
// Configuration comes exclusively from the process environment; no file is
// loaded implicitly. Production requires explicit values for the listener and
// origin allowlist and refuses insecure overrides.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// ServiceName is the stable identifier returned by health endpoints and
	// attached to structured log records.
	ServiceName = "peerdrop-signaling"

	// MaxAllowedOrigins bounds configuration parsing work and memory use.
	MaxAllowedOrigins = 16

	defaultMaxHeaderBytes = 16 << 10
	minMaxHeaderBytes     = 4 << 10
	maxMaxHeaderBytes     = 64 << 10
)

// Environment selects development or production policy.
type Environment string

const (
	Development Environment = "development"
	Production  Environment = "production"
)

// Config is a validated, immutable service configuration.
type Config struct {
	Environment       Environment
	ListenAddr        string
	AllowedOrigins    []string
	LogLevel          slog.Level
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	MaxHeaderBytes    int

	allowedOrigins map[string]struct{}
}

// IsProduction reports whether production policy is active.
func (c Config) IsProduction() bool {
	return c.Environment == Production
}

// IsOriginAllowed compares a browser-supplied Origin header against the
// canonical allowlist. It fails closed for missing, malformed or wildcard
// input.
func (c Config) IsOriginAllowed(origin string) bool {
	canonical, _, ok := canonicalizeOrigin(origin)
	if !ok {
		return false
	}
	_, allowed := c.allowedOrigins[canonical]
	return allowed
}

// Load reads configuration through lookup and validates every field. Errors
// name the offending variable but never echo unrelated environment values.
func Load(lookup func(string) (string, bool)) (Config, error) {
	if lookup == nil {
		return Config{}, errors.New("environment lookup function is required")
	}

	var cfg Config

	envRaw, ok := lookup("PEERDROP_ENV")
	if !ok || strings.TrimSpace(envRaw) == "" {
		return Config{}, errors.New("PEERDROP_ENV is required and must be development or production")
	}
	switch Environment(strings.TrimSpace(envRaw)) {
	case Development:
		cfg.Environment = Development
	case Production:
		cfg.Environment = Production
	default:
		return Config{}, errors.New("PEERDROP_ENV must be development or production")
	}

	listenRaw, ok := lookup("SIGNALING_LISTEN_ADDR")
	if !ok {
		if cfg.IsProduction() {
			return Config{}, errors.New("SIGNALING_LISTEN_ADDR is required when PEERDROP_ENV=production")
		}
		listenRaw = "127.0.0.1:8080"
	}
	listenRaw = strings.TrimSpace(listenRaw)
	if listenRaw == "" {
		return Config{}, errors.New("SIGNALING_LISTEN_ADDR must not be empty")
	}
	if err := validateListenAddr(listenRaw); err != nil {
		return Config{}, fmt.Errorf("SIGNALING_LISTEN_ADDR: %w", err)
	}
	cfg.ListenAddr = listenRaw

	originsRaw, ok := lookup("ALLOWED_ORIGINS")
	if !ok || strings.TrimSpace(originsRaw) == "" {
		return Config{}, errors.New("ALLOWED_ORIGINS is required and must list at least one explicit origin")
	}
	parts := strings.Split(originsRaw, ",")
	if len(parts) > MaxAllowedOrigins {
		return Config{}, fmt.Errorf("ALLOWED_ORIGINS may list at most %d origins", MaxAllowedOrigins)
	}
	cfg.allowedOrigins = make(map[string]struct{}, len(parts))
	cfg.AllowedOrigins = make([]string, 0, len(parts))
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return Config{}, fmt.Errorf("ALLOWED_ORIGINS entry %d is empty", i+1)
		}
		canonical, scheme, ok := canonicalizeOrigin(trimmed)
		if !ok {
			return Config{}, fmt.Errorf(
				"ALLOWED_ORIGINS entry %d must be an absolute http(s) origin with no path, query, fragment, wildcard or credentials",
				i+1,
			)
		}
		if cfg.IsProduction() && scheme != "https" {
			return Config{}, fmt.Errorf("ALLOWED_ORIGINS entry %d must use https when PEERDROP_ENV=production", i+1)
		}
		if _, duplicate := cfg.allowedOrigins[canonical]; duplicate {
			continue
		}
		cfg.allowedOrigins[canonical] = struct{}{}
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, canonical)
	}
	if len(cfg.AllowedOrigins) == 0 {
		return Config{}, errors.New("ALLOWED_ORIGINS must contain at least one origin")
	}

	level, err := loadLogLevel(lookup, cfg.IsProduction())
	if err != nil {
		return Config{}, err
	}
	cfg.LogLevel = level

	if cfg.ReadHeaderTimeout, err = durationSetting(lookup, "HTTP_READ_HEADER_TIMEOUT", 5*time.Second, time.Second, 30*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ReadTimeout, err = durationSetting(lookup, "HTTP_READ_TIMEOUT", 15*time.Second, time.Second, 2*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.WriteTimeout, err = durationSetting(lookup, "HTTP_WRITE_TIMEOUT", 30*time.Second, time.Second, 2*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.IdleTimeout, err = durationSetting(lookup, "HTTP_IDLE_TIMEOUT", 60*time.Second, 5*time.Second, 10*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = durationSetting(lookup, "SHUTDOWN_TIMEOUT", 10*time.Second, time.Second, 2*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.MaxHeaderBytes, err = intSetting(lookup, "MAX_HEADER_BYTES", defaultMaxHeaderBytes, minMaxHeaderBytes, maxMaxHeaderBytes); err != nil {
		return Config{}, err
	}
	if cfg.ReadHeaderTimeout > cfg.ReadTimeout {
		return Config{}, errors.New("HTTP_READ_HEADER_TIMEOUT must not exceed HTTP_READ_TIMEOUT")
	}

	return cfg, nil
}

func loadLogLevel(lookup func(string) (string, bool), production bool) (slog.Level, error) {
	raw, ok := lookup("LOG_LEVEL")
	if !ok {
		return slog.LevelInfo, nil
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		if production {
			return 0, errors.New("LOG_LEVEL=debug is not permitted when PEERDROP_ENV=production")
		}
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("LOG_LEVEL must be one of debug, info, warn or error")
	}
}

func durationSetting(
	lookup func(string) (string, bool),
	key string,
	defaultValue, minValue, maxValue time.Duration,
) (time.Duration, error) {
	raw, ok := lookup(key)
	if !ok {
		return defaultValue, nil
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%s must not be empty", key)
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a Go duration such as 5s", key)
	}
	if value < minValue || value > maxValue {
		return 0, fmt.Errorf("%s must be between %s and %s", key, minValue, maxValue)
	}
	return value, nil
}

func intSetting(
	lookup func(string) (string, bool),
	key string,
	defaultValue, minValue, maxValue int,
) (int, error) {
	raw, ok := lookup(key)
	if !ok {
		return defaultValue, nil
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%s must not be empty", key)
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < minValue || value > maxValue {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minValue, maxValue)
	}
	return value, nil
}

func validateListenAddr(raw string) error {
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return errors.New("must be a host:port pair")
	}
	if err := validateListenHost(host); err != nil {
		return err
	}
	if _, ok := parsePort(port); !ok {
		return errors.New("port must be an integer between 1 and 65535")
	}
	return nil
}

func parsePort(raw string) (int, bool) {
	if len(raw) == 0 || len(raw) > 5 || raw[0] == '0' {
		return 0, false
	}
	value := 0
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch < '0' || ch > '9' {
			return 0, false
		}
		value = value*10 + int(ch-'0')
	}
	if value < 1 || value > 65535 {
		return 0, false
	}
	return value, true
}

func containsControlOrBackslash(raw string) bool {
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b < 0x20 || b == 0x7f || b == '\\' {
			return true
		}
	}
	return false
}

func validateListenHost(host string) error {
	if host == "" {
		return errors.New("host must not be empty")
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	if len(host) > 253 {
		return errors.New("host must be an IP address or a valid hostname")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return errors.New("host must be an IP address or a valid hostname")
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return errors.New("host must be an IP address or a valid hostname")
		}
		for _, r := range label {
			isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			isDigit := r >= '0' && r <= '9'
			if !isLetter && !isDigit && r != '-' {
				return errors.New("host must be an IP address or a valid hostname")
			}
		}
	}
	return nil
}

// canonicalizeOrigin accepts only scheme://host[:port] with an http or https
// scheme. It returns the normalized serialization used for exact allowlist
// comparison.
func canonicalizeOrigin(raw string) (canonical string, scheme string, ok bool) {
	if raw == "" || strings.ContainsAny(raw, "* ?#") || containsControlOrBackslash(raw) {
		return "", "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || !parsed.IsAbs() || parsed.Opaque != "" {
		return "", "", false
	}
	scheme = strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", false
	}
	if parsed.User != nil || parsed.Host == "" || parsed.Path != "" || parsed.RawPath != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", "", false
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return "", "", false
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname == "" || strings.ContainsAny(hostname, "%") {
		return "", "", false
	}
	if ip := net.ParseIP(hostname); ip != nil {
		hostname = ip.String()
	}
	port := parsed.Port()
	if port != "" {
		portNumber, validPort := parsePort(port)
		if !validPort {
			return "", "", false
		}
		if (scheme == "https" && portNumber == 443) || (scheme == "http" && portNumber == 80) {
			port = ""
		}
	}
	host := hostname
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, scheme, true
}
