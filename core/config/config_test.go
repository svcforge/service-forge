package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMergesConfigByPriority(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "base.yaml"), `
app:
  name: base
gateway:
  port: 8080
modules:
  redis:
    addr: base:6379
`)
	mustWrite(t, filepath.Join(dir, "envs", "development.yaml"), `
gateway:
  port: 8081
modules:
  redis:
    db: 2
`)
	mustWrite(t, filepath.Join(dir, "services", "user-service.yaml"), `
gateway:
  port: 8082
`)
	mustWrite(t, filepath.Join(dir, "local.yaml"), `
modules:
  redis:
    addr: local:6379
`)

	bundle, err := Load[struct{}](LoadOptions{
		ConfigDir:   dir,
		ServiceName: "user-service",
		Environment: "development",
		EnableLocal: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Core.App.Name != "user-service" {
		t.Fatalf("service name = %q", bundle.Core.App.Name)
	}
	if bundle.Core.Gateway.Port != 8082 {
		t.Fatalf("gateway port = %d", bundle.Core.Gateway.Port)
	}
	redisCfg, err := ModuleConfig[struct {
		Addr string `yaml:"addr"`
		DB   int    `yaml:"db"`
	}](bundle.Core, "redis")
	if err != nil {
		t.Fatal(err)
	}
	if redisCfg.Addr != "local:6379" || redisCfg.DB != 2 {
		t.Fatalf("unexpected redis cfg: %+v", redisCfg)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayRouteNoLongerSerializesStream(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "base.yaml"), "gateway:\n  routes:\n    - path: /feed\n      rpc: /test.Feed/Stream\n      stream: sse\n")
	bundle, err := Load[struct{}](LoadOptions{ConfigDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	routes := bundle.Core.Gateway.Routes
	if len(routes) != 1 || routes[0].Path != "/feed" || routes[0].RPC != "/test.Feed/Stream" {
		t.Fatalf("routes=%+v, want the configured route", routes)
	}
	b, err := json.Marshal(routes[0])
	if err != nil {
		t.Fatal(err)
	}
	var encoded map[string]any
	if err := json.Unmarshal(b, &encoded); err != nil {
		t.Fatal(err)
	}
	if _, exists := encoded["stream"]; exists {
		t.Fatalf("removed stream setting still serialized: %s", b)
	}
}

func TestLoadEnvironment(t *testing.T) {
	for _, tt := range []struct {
		name, option, env, base, want string
	}{
		{"default", "", "", "", "development"},
		{"yaml only", "", "", "staging", "staging"},
		{"environment without yaml", "", "production", "", "production"},
		{"environment overrides template", "", "production", "development", "production"},
		{"option overrides environment", "staging", "production", "development", "staging"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.env)
			dir := t.TempDir()
			if tt.base != "" {
				mustWrite(t, filepath.Join(dir, "base.yaml"), "app:\n  env: "+tt.base+"\n")
			}
			if tt.env != "" {
				mustWrite(t, filepath.Join(dir, "envs", tt.want+".yaml"), "app:\n  name: selected\n")
			}
			bundle, err := Load[Config](LoadOptions{ConfigDir: dir, Environment: tt.option})
			if err != nil {
				t.Fatal(err)
			}
			if tt.env != "" && bundle.Core.App.Name != "selected" {
				t.Error("wrong environment file loaded")
			}
			if bundle.Core.App.Env != tt.want {
				t.Errorf("core environment = %q, want %q", bundle.Core.App.Env, tt.want)
			}
			if tt.env != "" && bundle.App.App.Env != tt.want {
				t.Errorf("application environment = %q, want %q", bundle.App.App.Env, tt.want)
			}
		})
	}
}
