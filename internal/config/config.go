package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agenthand/internal/fs/securepath"
)

const (
	ProtocolVersion = "2026-08-11"
	ServerName      = "agenthand"
	PathModel       = "host"

	defaultOAuthAccessTokenTTLSeconds = int64(time.Hour / time.Second)
	maxOAuthAccessTokenTTLSeconds     = int64(999999 * 24 * 60 * 60)
)

// TunnelMode 表示 AgentHand 公网隧道模式。
type TunnelMode string

const (
	TunnelModeNone  TunnelMode = "none"
	TunnelModeQuick TunnelMode = "quick"
	TunnelModeNamed TunnelMode = "named"
)

// ParseTunnelMode 校验并规范化隧道模式。
func ParseTunnelMode(value string) (TunnelMode, error) {
	mode := TunnelMode(strings.ToLower(strings.TrimSpace(value)))
	if mode == "" {
		return TunnelModeNone, nil
	}
	switch mode {
	case TunnelModeNone, TunnelModeQuick, TunnelModeNamed:
		return mode, nil
	default:
		return "", fmt.Errorf("unsupported tunnel mode %q; expected none, quick, or named", value)
	}
}

// ConnectionMode 表示用户确认记住的默认连接方式。
// 留空（""）表示首次安装尚未选择，此时启动应用不自动开启服务；用户确认后每次启动自动沿用。
type ConnectionMode string

const (
	ConnectionModeUnset ConnectionMode = ""
	ConnectionModeLocal ConnectionMode = "local"
	ConnectionModeQuick ConnectionMode = "quick"
	ConnectionModeNamed ConnectionMode = "named"
)

// ParseConnectionMode 校验并归一化连接方式。
func ParseConnectionMode(value string) (ConnectionMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return ConnectionModeUnset, nil
	case string(ConnectionModeLocal):
		return ConnectionModeLocal, nil
	case string(ConnectionModeQuick):
		return ConnectionModeQuick, nil
	case string(ConnectionModeNamed):
		return ConnectionModeNamed, nil
	default:
		return "", fmt.Errorf("unsupported connection mode %q; expected local, quick, or named", value)
	}
}

// Config 定义 AgentHand 核心服务与桌面端共享的运行配置。
type Config struct {
	AgentHandHome                string            `json:"agenthand_home,omitempty"`
	AgentHandDefaultDir          string            `json:"agenthand_default_dir,omitempty"`
	CommandEnvFromEnv            map[string]string `json:"command_env_from_env,omitempty"`
	Host                         string            `json:"host"`
	Port                         int               `json:"port"`
	AuthToken                    string            `json:"auth_token,omitempty"`
	OAuthEnabled                 bool              `json:"oauth_enabled"`
	OAuthServerURL               string            `json:"oauth_server_url,omitempty"`
	OAuthPassword                string            `json:"oauth_password,omitempty"`
	OAuthTokenSecret             string            `json:"oauth_token_secret,omitempty"`
	OAuthAccessTokenTTLSeconds   int64             `json:"oauth_access_token_ttl_seconds,omitempty"`
	OAuthAccessTokenNeverExpires bool              `json:"oauth_access_token_never_expires,omitempty"`
	LogLevel                     string            `json:"log_level"`
	BrowserEnabled               bool              `json:"browser_enabled"`
	BrowserExecutablePath        string            `json:"browser_executable_path,omitempty"`
	BrowserCDPURL                string            `json:"browser_cdp_url,omitempty"`
	BrowserReuseExistingCDP      bool              `json:"browser_reuse_existing_cdp"`
	TunnelMode                   TunnelMode        `json:"tunnel_mode,omitempty"`
	TunnelToken                  string            `json:"tunnel_token,omitempty"`
	TunnelPublicURL              string            `json:"tunnel_public_url,omitempty"`
	TunnelCloudflaredPath        string            `json:"tunnel_cloudflared_path,omitempty"`
	ConnectionMode               ConnectionMode    `json:"connection_mode,omitempty"`
	AutoStartInitialized         bool              `json:"autostart_initialized,omitempty"`
	Stdio                        bool              `json:"-"`
	TrustedProxyCIDRs            []string          `json:"trusted_proxy_cidrs,omitempty"`
}

// Default 返回带安全默认值的配置。
func Default() Config {
	return Config{
		Host:                       "127.0.0.1",
		Port:                       8765,
		LogLevel:                   "info",
		OAuthAccessTokenTTLSeconds: defaultOAuthAccessTokenTTLSeconds,
		TunnelMode:                 TunnelModeNone,
	}
}

// FromEnv 从环境变量加载配置；如已存在本地 config.json，环境变量优先级更高。
func FromEnv() (Config, error) {
	cfg := Default()
	cfg.AgentHandHome = strings.TrimSpace(os.Getenv("AGENTHAND_HOME"))

	// 先尝试加载本地持久化的配置文件，再以显式环境变量覆盖。
	if home, err := resolveHomeDir(cfg.AgentHandHome); err == nil {
		if persisted, loadErr := LoadPersisted(home); loadErr == nil {
			cfg = persisted
			if strings.TrimSpace(os.Getenv("AGENTHAND_HOME")) != "" {
				cfg.AgentHandHome = strings.TrimSpace(os.Getenv("AGENTHAND_HOME"))
			}
		} else if !errors.Is(loadErr, os.ErrNotExist) {
			return Config{}, loadErr
		}
	}

	if v := strings.TrimSpace(os.Getenv("AGENTHAND_DEFAULT_DIR")); v != "" {
		cfg.AgentHandDefaultDir = v
	}
	if v := strings.TrimSpace(os.Getenv("AGENTHAND_HOST")); v != "" {
		cfg.Host = v
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_PORT")) != "" {
		port, err := getenvInt("AGENTHAND_PORT", cfg.Port)
		if err != nil {
			return Config{}, err
		}
		cfg.Port = port
	}
	if v, ok := os.LookupEnv("AGENTHAND_AUTH_TOKEN"); ok {
		cfg.AuthToken = v
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_OAUTH_ENABLED")) != "" {
		oauthEnabled, err := getenvBool("AGENTHAND_OAUTH_ENABLED", cfg.OAuthEnabled)
		if err != nil {
			return Config{}, err
		}
		cfg.OAuthEnabled = oauthEnabled
	}
	if v, ok := os.LookupEnv("AGENTHAND_SERVER_URL"); ok {
		cfg.OAuthServerURL = v
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_OAUTH_ACCESS_TOKEN_TTL")) != "" {
		ttlSeconds, never, err := getenvOAuthAccessTokenTTL("AGENTHAND_OAUTH_ACCESS_TOKEN_TTL", defaultOAuthAccessTokenTTLSeconds)
		if err != nil {
			return Config{}, err
		}
		cfg.OAuthAccessTokenTTLSeconds = ttlSeconds
		cfg.OAuthAccessTokenNeverExpires = never
	}
	if v := strings.TrimSpace(os.Getenv("AGENTHAND_LOG_LEVEL")); v != "" {
		cfg.LogLevel = v
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_BROWSER_ENABLED")) != "" {
		browserEnabled, err := getenvBool("AGENTHAND_BROWSER_ENABLED", cfg.BrowserEnabled)
		if err != nil {
			return Config{}, err
		}
		cfg.BrowserEnabled = browserEnabled
	}
	if v, ok := os.LookupEnv("AGENTHAND_BROWSER_EXECUTABLE_PATH"); ok {
		cfg.BrowserExecutablePath = v
	}
	if v, ok := os.LookupEnv("AGENTHAND_BROWSER_CDP_URL"); ok {
		cfg.BrowserCDPURL = strings.TrimSpace(v)
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_BROWSER_REUSE_EXISTING_CDP")) != "" {
		reuse, err := getenvBool("AGENTHAND_BROWSER_REUSE_EXISTING_CDP", cfg.BrowserReuseExistingCDP)
		if err != nil {
			return Config{}, err
		}
		cfg.BrowserReuseExistingCDP = reuse
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_STDIO")) != "" {
		stdio, err := getenvBool("AGENTHAND_STDIO", false)
		if err != nil {
			return Config{}, err
		}
		cfg.Stdio = stdio
	}
	if strings.TrimSpace(os.Getenv("AGENTHAND_COMMAND_ENV_FROM_ENV_JSON")) != "" {
		commandEnvFromEnv, err := getenvStringMapJSON("AGENTHAND_COMMAND_ENV_FROM_ENV_JSON")
		if err != nil {
			return Config{}, err
		}
		cfg.CommandEnvFromEnv = commandEnvFromEnv
	}
	if v, ok := os.LookupEnv("AGENTHAND_TRUSTED_PROXY_CIDRS"); ok {
		cfg.TrustedProxyCIDRs = splitCommaSeparated(v)
	}
	if v := strings.TrimSpace(os.Getenv("AGENTHAND_TUNNEL_MODE")); v != "" {
		mode, err := ParseTunnelMode(v)
		if err != nil {
			return Config{}, fmt.Errorf("AGENTHAND_TUNNEL_MODE: %w", err)
		}
		cfg.TunnelMode = mode
	}
	if v, ok := os.LookupEnv("AGENTHAND_TUNNEL_TOKEN"); ok {
		cfg.TunnelToken = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("AGENTHAND_TUNNEL_PUBLIC_URL"); ok {
		cfg.TunnelPublicURL = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("AGENTHAND_CLOUDFLARED_PATH"); ok {
		cfg.TunnelCloudflaredPath = strings.TrimSpace(v)
	}

	return cfg, nil
}

func resolveHomeDir(configured string) (string, error) {
	if trimmed := strings.TrimSpace(configured); trimmed != "" {
		return filepath.Clean(trimmed), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home for AgentHand directories: %w", err)
	}
	if strings.TrimSpace(home) == "" {
		return "", errors.New("resolve user home for AgentHand directories: home directory is empty")
	}
	return filepath.Join(home, ".agenthand"), nil
}

// Normalize 补齐并校验目录、网络、浏览器、隧道与代理配置。
func (c *Config) Normalize() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home for AgentHand directories: %w", err)
	}
	if strings.TrimSpace(home) == "" {
		return errors.New("resolve user home for AgentHand directories: home directory is empty")
	}
	if strings.TrimSpace(c.AgentHandHome) == "" {
		c.AgentHandHome = filepath.Join(home, ".agenthand")
	}
	if strings.TrimSpace(c.AgentHandDefaultDir) == "" {
		c.AgentHandDefaultDir = filepath.Join(home, "AgentHand")
	}
	paths := []struct {
		label string
		value *string
	}{
		{label: "AgentHandHome", value: &c.AgentHandHome},
		{label: "AgentHandDefaultDir", value: &c.AgentHandDefaultDir},
	}
	for _, path := range paths {
		cleaned := filepath.Clean(strings.TrimSpace(*path.value))
		if !filepath.IsAbs(cleaned) {
			return fmt.Errorf("%s must resolve to an absolute path: %s", path.label, cleaned)
		}
		if err := os.MkdirAll(cleaned, 0o700); err != nil {
			return fmt.Errorf("create %s %s: %w", path.label, cleaned, err)
		}
		info, err := os.Stat(cleaned)
		if err != nil {
			return fmt.Errorf("stat %s %s: %w", path.label, cleaned, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory: %s", path.label, cleaned)
		}
		if err := securepath.EnsurePrivate(cleaned); err != nil {
			return fmt.Errorf("secure %s %s: %w", path.label, cleaned, err)
		}
		*path.value = cleaned
	}

	c.BrowserExecutablePath = strings.TrimSpace(c.BrowserExecutablePath)
	if c.BrowserExecutablePath != "" {
		c.BrowserExecutablePath = filepath.Clean(c.BrowserExecutablePath)
		if !filepath.IsAbs(c.BrowserExecutablePath) {
			return fmt.Errorf("BrowserExecutablePath must resolve to an absolute path: %s", c.BrowserExecutablePath)
		}
	}
	c.BrowserCDPURL = strings.TrimSpace(c.BrowserCDPURL)
	if c.BrowserCDPURL != "" {
		parsed, err := url.Parse(c.BrowserCDPURL)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("BrowserCDPURL must be an absolute CDP endpoint URL: %s", c.BrowserCDPURL)
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "ws", "wss":
		default:
			return fmt.Errorf("BrowserCDPURL must use http, https, ws, or wss: %s", c.BrowserCDPURL)
		}
	}
	if err := validateEnvironmentMapping(c.CommandEnvFromEnv); err != nil {
		return fmt.Errorf("AGENTHAND_COMMAND_ENV_FROM_ENV_JSON: %w", err)
	}

	tunnelMode, err := ParseTunnelMode(string(c.TunnelMode))
	if err != nil {
		return err
	}
	c.TunnelMode = tunnelMode
	c.TunnelToken = strings.TrimSpace(c.TunnelToken)
	c.TunnelPublicURL = strings.TrimRight(strings.TrimSpace(c.TunnelPublicURL), "/")
	c.TunnelCloudflaredPath = strings.TrimSpace(c.TunnelCloudflaredPath)

	connMode, err := ParseConnectionMode(string(c.ConnectionMode))
	if err != nil {
		return err
	}
	// 兼容旧配置文件：若已配置了隧道模式但未显式写入 connection_mode，则自动继承为对应隧道方式。
	if connMode == ConnectionModeUnset {
		switch c.TunnelMode {
		case TunnelModeNamed:
			connMode = ConnectionModeNamed
		case TunnelModeQuick:
			connMode = ConnectionModeQuick
		}
	}
	c.ConnectionMode = connMode

	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	c.OAuthServerURL = strings.TrimSpace(c.OAuthServerURL)
	if c.OAuthAccessTokenNeverExpires {
		c.OAuthAccessTokenTTLSeconds = 0
	} else if c.OAuthAccessTokenTTLSeconds == 0 {
		c.OAuthAccessTokenTTLSeconds = defaultOAuthAccessTokenTTLSeconds
	}
	if !c.OAuthAccessTokenNeverExpires && (c.OAuthAccessTokenTTLSeconds < int64(time.Minute/time.Second) || c.OAuthAccessTokenTTLSeconds > maxOAuthAccessTokenTTLSeconds) {
		return fmt.Errorf(
			"AGENTHAND_OAUTH_ACCESS_TOKEN_TTL must be between 1m and 999999d: %ds",
			c.OAuthAccessTokenTTLSeconds,
		)
	}
	if c.Port == 0 {
		c.Port = 8765
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535: %d", c.Port)
	}
	c.LogLevel = strings.ToLower(strings.TrimSpace(c.LogLevel))
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	if c.LogLevel == "warning" {
		c.LogLevel = "warn"
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported log level %q; expected debug, info, warn, or error", c.LogLevel)
	}
	networks := make([]string, 0, len(c.TrustedProxyCIDRs))
	seenNetworks := map[string]struct{}{}
	for _, raw := range c.TrustedProxyCIDRs {
		_, network, err := net.ParseCIDR(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("AGENTHAND_TRUSTED_PROXY_CIDRS contains invalid CIDR %q: %w", raw, err)
		}
		canonical := network.String()
		if _, exists := seenNetworks[canonical]; exists {
			continue
		}
		seenNetworks[canonical] = struct{}{}
		networks = append(networks, canonical)
	}
	c.TrustedProxyCIDRs = networks
	return nil
}

// AuthRequired 表示当前配置是否启用了任意认证方式。
func (c Config) AuthRequired() bool {
	return c.AuthToken != "" || c.OAuthEnabled
}

// EffectivePublicURL 返回当前生效的公网 Origin 地址（优先 OAuthServerURL，其次 TunnelPublicURL）。
func (c Config) EffectivePublicURL() string {
	if u := strings.TrimRight(strings.TrimSpace(c.OAuthServerURL), "/"); u != "" {
		return u
	}
	return strings.TrimRight(strings.TrimSpace(c.TunnelPublicURL), "/")
}

// ValidateAuth 校验认证与非回环监听安全边界。
func (c Config) ValidateAuth() error {
	// stdio 不开放网络监听；HTTP 模式只允许回环地址在无认证下启动。
	if !c.Stdio && !c.AuthRequired() && !isLoopbackBindHost(c.Host) {
		return fmt.Errorf("non-loopback host %q requires AGENTHAND_AUTH_TOKEN or OAuth", c.Host)
	}
	if !c.OAuthEnabled {
		return nil
	}
	missing := []string{}
	if c.OAuthServerURL == "" {
		missing = append(missing, "AGENTHAND_SERVER_URL")
	}
	if os.Getenv("AGENTHAND_OAUTH_PASSWORD") == "" {
		missing = append(missing, "AGENTHAND_OAUTH_PASSWORD")
	}
	if os.Getenv("AGENTHAND_OAUTH_TOKEN_SECRET") == "" {
		missing = append(missing, "AGENTHAND_OAUTH_TOKEN_SECRET")
	}
	if len(missing) > 0 {
		return fmt.Errorf("OAuth enabled by AGENTHAND_OAUTH_ENABLED but missing required environment variable(s): %s", strings.Join(missing, ", "))
	}
	password := os.Getenv("AGENTHAND_OAUTH_PASSWORD")
	if len([]rune(password)) < 12 {
		return errors.New("AGENTHAND_OAUTH_PASSWORD must contain at least 12 characters")
	}
	tokenSecret := os.Getenv("AGENTHAND_OAUTH_TOKEN_SECRET")
	if len(tokenSecret) < 32 {
		return errors.New("AGENTHAND_OAUTH_TOKEN_SECRET must contain at least 32 bytes")
	}
	serverURL, err := url.Parse(strings.TrimSpace(c.OAuthServerURL))
	if err != nil || serverURL.Scheme == "" || serverURL.Host == "" {
		return fmt.Errorf("AGENTHAND_SERVER_URL must be an absolute HTTP(S) URL: %q", c.OAuthServerURL)
	}
	if serverURL.User != nil || serverURL.RawQuery != "" || serverURL.Fragment != "" {
		return fmt.Errorf("AGENTHAND_SERVER_URL must not contain user info, a query, or a fragment: %q", c.OAuthServerURL)
	}
	if serverURL.Path != "" && serverURL.Path != "/" {
		return fmt.Errorf("AGENTHAND_SERVER_URL must be an origin without a path: %q", c.OAuthServerURL)
	}
	if serverURL.Scheme == "https" {
		return nil
	}
	if serverURL.Scheme != "http" {
		return fmt.Errorf("AGENTHAND_SERVER_URL must use https, or http for a loopback host: %q", c.OAuthServerURL)
	}
	hostname := strings.ToLower(serverURL.Hostname())
	if hostname != "localhost" {
		ip := net.ParseIP(hostname)
		if ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("AGENTHAND_SERVER_URL must use https for non-loopback hosts: %q", c.OAuthServerURL)
		}
	}
	return nil
}

func isLoopbackBindHost(host string) bool {
	host = strings.TrimSpace(strings.Trim(strings.TrimSpace(host), "[]"))
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func splitCommaSeparated(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if cleaned := strings.TrimSpace(part); cleaned != "" {
			result = append(result, cleaned)
		}
	}
	return result
}

func getenvInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s as integer: %w", key, err)
	}
	return parsed, nil
}

func getenvBool(key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("parse %s as boolean: %w", key, err)
	}
	return parsed, nil
}

func getenvOAuthAccessTokenTTL(key string, fallback int64) (seconds int64, never bool, err error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, false, nil
	}
	seconds, never, err = parseOAuthAccessTokenTTL(value)
	if err != nil {
		return 0, false, fmt.Errorf("parse %s as duration: %w", key, err)
	}
	return seconds, never, nil
}

// ValidateOAuthAccessTokenTTL 校验显式配置的 OAuth Access Token 有效期。
func ValidateOAuthAccessTokenTTL(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("value is empty")
	}
	seconds, never, err := parseOAuthAccessTokenTTL(value)
	if err != nil {
		return err
	}
	if !never && (seconds < int64(time.Minute/time.Second) || seconds > maxOAuthAccessTokenTTLSeconds) {
		return fmt.Errorf("value must be between 1m and 999999d: %ds", seconds)
	}
	return nil
}

func parseOAuthAccessTokenTTL(value string) (seconds int64, never bool, err error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "never") {
		return 0, true, nil
	}
	if strings.HasSuffix(strings.ToLower(value), "d") {
		days, err := strconv.ParseInt(strings.TrimSpace(value[:len(value)-1]), 10, 64)
		if err != nil || days <= 0 || days > maxOAuthAccessTokenTTLSeconds/(24*60*60) {
			return 0, false, fmt.Errorf("invalid day count %q", value)
		}
		return days * 24 * 60 * 60, false, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, false, err
	}
	if parsed%time.Second != 0 {
		return 0, false, errors.New("value must use whole seconds")
	}
	return int64(parsed / time.Second), false, nil
}
