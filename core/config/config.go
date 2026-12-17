package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Name    string `yaml:"name" json:"name"`
	Version string `yaml:"version" json:"version"`
	Env     string `yaml:"env" json:"env"`
	Debug   bool   `yaml:"debug" json:"debug"`
}

type ServerConfig struct {
	ListenIP   string        `yaml:"listen_ip" json:"listen_ip"`
	RegisterIP string        `yaml:"register_ip" json:"register_ip"`
	Port       int           `yaml:"port" json:"port"`
	Timeout    time.Duration `yaml:"timeout" json:"timeout"`
}

type GRPCConfig struct {
	RoutePolicy   *PublishedRoutePolicy `yaml:"route_policy" json:"route_policy,omitempty"`
	PublishRoutes bool                  `yaml:"publish_routes" json:"publish_routes"`
	ListenIP      string                `yaml:"listen_ip" json:"listen_ip"`
	RegisterIP    string                `yaml:"register_ip" json:"register_ip"`
	Port          int                   `yaml:"port" json:"port"`
}

// PublishedRoutePolicy travels with a service's annotated routes. Secrets
// are named here and resolved locally by the gateway.
type PublishedRoutePolicy struct {
	Prefix        string               `yaml:"prefix" json:"prefix"`
	PublicRPCs    []string             `yaml:"public_rpcs" json:"public_rpcs,omitempty"`
	JWTSecretEnv  string               `yaml:"jwt_secret_env" json:"jwt_secret_env,omitempty"`
	ForwardClaims []ClaimForwardConfig `yaml:"forward_claims" json:"forward_claims,omitempty"`
}

type GatewayConfig struct {
	DynamicRoutes         DynamicRoutesConfig   `yaml:"dynamic_routes" json:"dynamic_routes"`
	ListenIP              string                `yaml:"listen_ip" json:"listen_ip"`
	Port                  int                   `yaml:"port" json:"port"`
	DisableStartupMessage bool                  `yaml:"disable_startup_message" json:"disable_startup_message"`
	Plugins               []GatewayPluginConfig `yaml:"plugins" json:"plugins"`
	Routes                []GatewayRouteConfig  `yaml:"routes" json:"routes"`
}

type DynamicRoutesConfig struct {
	Disabled      bool                  `yaml:"disabled" json:"disabled"`
	Services      map[string]string     `yaml:"services" json:"services"`
	PollInterval  time.Duration         `yaml:"poll_interval" json:"poll_interval"`
	Timeout       time.Duration         `yaml:"timeout" json:"timeout"`
	Plugins       []GatewayPluginConfig `yaml:"plugins" json:"plugins"`
	PublicRPCs    []string              `yaml:"public_rpcs" json:"public_rpcs"`
	ForwardClaims []ClaimForwardConfig  `yaml:"forward_claims" json:"forward_claims"`
}
type GatewayRouteConfig struct {
	Name           string                `yaml:"name" json:"name"`
	Method         string                `yaml:"method" json:"method"`
	Path           string                `yaml:"path" json:"path"`
	Service        string                `yaml:"service" json:"service"`
	Target         string                `yaml:"target" json:"target"`
	RPC            string                `yaml:"rpc" json:"rpc"`
	Timeout        time.Duration         `yaml:"timeout" json:"timeout"`
	PoolSize       int                   `yaml:"pool_size" json:"pool_size"`
	LoadBalance    string                `yaml:"load_balance" json:"load_balance"`
	Retry          *RetryConfig          `yaml:"retry" json:"retry"`
	CircuitBreaker *CircuitBreakerConfig `yaml:"circuit_breaker" json:"circuit_breaker"`
	ForwardClaims  []ClaimForwardConfig  `yaml:"forward_claims" json:"forward_claims"`
	// SkipGlobalPlugins lists gateway.plugins (by name) that this route opts out
	// of, so a public endpoint can bypass global auth or rate limiting while the
	// rest of the gateway stays protected. A single "*" entry skips every global
	// plugin. Route-level plugins are unaffected (just omit the ones you don't
	// want). Empty by default: the route runs the full global chain.
	SkipGlobalPlugins []string              `yaml:"skip_global_plugins" json:"skip_global_plugins"`
	Plugins           []GatewayPluginConfig `yaml:"plugins" json:"plugins"`
}

// ClaimForwardConfig maps one verified JWT claim to an outgoing gRPC metadata
// header so the upstream service receives the caller's identity. Forwarding is
// off by default: a route only forwards the claims it lists here. Values are
// read from the request locals populated by the jwt plugin, so that plugin must
// run on the route (or globally) for the claims to be present.
type ClaimForwardConfig struct {
	// Claim is the JWT claim key to read (for example "sub" or "role").
	Claim string `yaml:"claim" json:"claim"`
	// Header is the outgoing gRPC metadata key. gRPC lowercases metadata keys,
	// so this is lowercased too. Defaults to Claim when empty.
	Header string `yaml:"header" json:"header"`
	// Required rejects the request with UNAUTHENTICATED when the claim is absent
	// (or not a scalar) and no Default is set. Off by default, so a missing
	// optional claim is silently skipped.
	Required bool `yaml:"required" json:"required"`
	// Default is the value forwarded when the claim is absent. A pointer so an
	// empty string can be distinguished from "no default". When set it takes
	// precedence over Required, so the request is never rejected for this claim.
	// Doubles as a way to inject a static header unrelated to any token claim.
	Default *string `yaml:"default" json:"default"`
}

// CircuitBreakerConfig controls the per-route circuit breaker. The breaker is
// off by default and only engages when this block is present. It trips when the
// failure ratio over a rolling window exceeds FailureRatio (after at least
// MinRequests calls), short-circuiting further calls with UNAVAILABLE until a
// probe succeeds. Only server-side/transport failures count toward tripping;
// client errors such as INVALID_ARGUMENT never trip the breaker.
type CircuitBreakerConfig struct {
	// MinRequests is the minimum number of calls observed in the window before
	// the breaker may trip. Defaults to 20.
	MinRequests int `yaml:"min_requests" json:"min_requests"`
	// FailureRatio in (0,1] is the failure fraction that trips the breaker once
	// MinRequests is reached. Defaults to 0.5.
	FailureRatio float64 `yaml:"failure_ratio" json:"failure_ratio"`
	// Window is the rolling interval over which calls are counted while closed.
	// Counts reset at the end of each window. Defaults to 10s.
	Window time.Duration `yaml:"window" json:"window"`
	// OpenTimeout is how long the breaker stays open before allowing a single
	// trial (half-open) call. Defaults to 5s.
	OpenTimeout time.Duration `yaml:"open_timeout" json:"open_timeout"`
	// HalfOpenMaxCalls is the number of concurrent trial calls permitted while
	// half-open. Defaults to 1.
	HalfOpenMaxCalls int `yaml:"half_open_max_calls" json:"half_open_max_calls"`
}

// RetryConfig controls automatic retries for a proxy route. Retries are off by
// default: a route only retries when this block is present and MaxAttempts > 1.
// Only failures whose framework code appears in RetryOn are retried, so callers
// stay in control of which RPCs are safe to repeat.
type RetryConfig struct {
	// MaxAttempts is the total number of tries including the first one. Values
	// <= 1 disable retries.
	MaxAttempts int `yaml:"max_attempts" json:"max_attempts"`
	// PerTryTimeout bounds each individual attempt. When 0 the route Timeout is
	// used for every attempt.
	PerTryTimeout time.Duration `yaml:"per_try_timeout" json:"per_try_timeout"`
	// Backoff is the fixed delay inserted before each retry. When 0 retries fire
	// immediately.
	Backoff time.Duration `yaml:"backoff" json:"backoff"`
	// RetryOn lists framework error codes (e.g. "UNAVAILABLE") that are safe to
	// retry. When empty it defaults to UNAVAILABLE and DEADLINE_EXCEEDED.
	RetryOn []string `yaml:"retry_on" json:"retry_on"`
}

// GatewayPluginConfig selects a gateway plugin by name. Plugins are off by
// default: only plugins listed in config (and not explicitly disabled) run.
type GatewayPluginConfig struct {
	Name    string         `yaml:"name" json:"name"`
	Enabled *bool          `yaml:"enabled" json:"enabled"`
	Config  map[string]any `yaml:"config" json:"config"`
}

func (c GatewayPluginConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

type LogConfig struct {
	Format          string `yaml:"format" json:"format"`
	Level           string `yaml:"level" json:"level"`
	ModuleLifecycle bool   `yaml:"module_lifecycle" json:"module_lifecycle"`
}

type RuntimeConfig struct {
	Components []ComponentConfig `yaml:"components" json:"components"`
}

type ComponentConfig struct {
	Name     string `yaml:"name" json:"name"`
	Provider string `yaml:"provider" json:"provider"`
	Enabled  *bool  `yaml:"enabled" json:"enabled"`
}

func (c ComponentConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// Config contains framework-owned config only. Component-specific settings
// live under Modules and are decoded by adapters.
type Config struct {
	App     AppConfig                 `yaml:"app" json:"app"`
	Server  ServerConfig              `yaml:"server" json:"server"`
	GRPC    GRPCConfig                `yaml:"grpc" json:"grpc"`
	Gateway GatewayConfig             `yaml:"gateway" json:"gateway"`
	Log     LogConfig                 `yaml:"log" json:"log"`
	Runtime RuntimeConfig             `yaml:"runtime" json:"runtime"`
	Modules map[string]map[string]any `yaml:"modules" json:"modules"`
	Raw     map[string]any            `yaml:"-" json:"-"`
}

type LoadOptions struct {
	ConfigDir   string
	ServiceName string
	Environment string
	EnableLocal bool
}

type Bundle[T any] struct {
	Core *Config
	App  *T
}

func Default() *Config {
	return &Config{
		App: AppConfig{
			Version: "v0.1.0",
			Env:     "development",
		},
		Server: ServerConfig{
			ListenIP: "0.0.0.0",
			Port:     8080,
			Timeout:  30 * time.Second,
		},
		GRPC: GRPCConfig{
			ListenIP: "0.0.0.0",
			Port:     9000,
		},
		Gateway: GatewayConfig{
			ListenIP:              "0.0.0.0",
			Port:                  8080,
			DisableStartupMessage: true,
		},
		Log: LogConfig{
			Format:          "text",
			Level:           "info",
			ModuleLifecycle: false,
		},
		Modules: map[string]map[string]any{},
		Raw:     map[string]any{},
	}
}

func Load[T any](opts LoadOptions) (*Bundle[T], error) {
	if opts.ConfigDir == "" {
		opts.ConfigDir = "config"
	}
	if opts.Environment == "" {
		opts.Environment = os.Getenv("APP_ENV")
	}
	// Explicit selectors take precedence over app.env, including template defaults.
	selectedEnv := opts.Environment
	if opts.Environment == "" {
		opts.Environment = "development"
	}

	raw := map[string]any{}
	files := []string{
		"base.yaml",
		filepath.Join("envs", opts.Environment+".yaml"),
	}
	if opts.ServiceName != "" {
		files = append(files, filepath.Join("services", opts.ServiceName+".yaml"))
	}
	if opts.EnableLocal {
		files = append(files, "local.yaml")
	}

	for _, name := range files {
		path := filepath.Join(opts.ConfigDir, name)
		if err := mergeFile(raw, path); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}

	if selectedEnv != "" {
		if value := raw["app"]; value == nil {
			raw["app"] = map[string]any{"env": selectedEnv}
		} else if app, ok := value.(map[string]any); ok {
			app["env"] = selectedEnv
		}
	}

	core := Default()
	core.Raw = raw
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("marshal merged config: %w", err)
	}
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, core); err != nil {
			return nil, fmt.Errorf("decode core config: %w", err)
		}
	}
	if opts.ServiceName != "" {
		core.App.Name = opts.ServiceName
	}
	if core.App.Env == "" {
		core.App.Env = opts.Environment
	}

	var appConfig T
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &appConfig); err != nil {
			return nil, fmt.Errorf("decode app config: %w", err)
		}
	}
	return &Bundle[T]{Core: core, App: &appConfig}, nil
}

func ModuleConfig[T any](cfg *Config, name string) (*T, error) {
	var out T
	if cfg == nil || cfg.Modules == nil {
		return &out, nil
	}
	raw, ok := cfg.Modules[name]
	if !ok {
		return &out, nil
	}
	data, err := yaml.Marshal(raw)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func mergeFile(dst map[string]any, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content = []byte(os.ExpandEnv(string(content)))
	src := map[string]any{}
	if err := yaml.Unmarshal(content, &src); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	mergeMap(dst, normalizeMap(src))
	return nil
}

func normalizeMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch typed := v.(type) {
		case map[string]any:
			out[k] = normalizeMap(typed)
		case map[any]any:
			nested := make(map[string]any, len(typed))
			for nk, nv := range typed {
				nested[fmt.Sprint(nk)] = nv
			}
			out[k] = normalizeMap(nested)
		default:
			out[k] = v
		}
	}
	return out
}

func mergeMap(dst, src map[string]any) {
	for key, value := range src {
		if srcMap, ok := value.(map[string]any); ok {
			if dstMap, ok := dst[key].(map[string]any); ok {
				mergeMap(dstMap, srcMap)
				continue
			}
		}
		dst[key] = value
	}
}

func Address(ip string, port int) string {
	if strings.TrimSpace(ip) == "" {
		ip = "0.0.0.0"
	}
	return fmt.Sprintf("%s:%d", ip, port)
}
