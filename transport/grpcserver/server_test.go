package grpcserver

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/svcforge/service-forge/core/app"
	"github.com/svcforge/service-forge/core/config"
	"github.com/svcforge/service-forge/ports/registry"
)

type failingRegistrar struct {
	address string
	err     error
}

func (r *failingRegistrar) Register(_ context.Context, service registry.ServiceInstance) error {
	r.address = config.Address(service.Address, service.Port)
	return r.err
}

func (r *failingRegistrar) Deregister(context.Context, string) error {
	return errors.New("unexpected deregistration")
}

func TestFailedRegistrationReleasesListener(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.GRPC.ListenIP = "127.0.0.1"
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.GRPC.Port = listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	runtime := app.New(cfg)
	registrar := &failingRegistrar{err: errors.New("registry unavailable")}
	runtime.Set("registrar", registrar)
	server := NewModule()
	if err := server.Init(ctx, runtime); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Stop(ctx); err != nil {
			t.Error(err)
		}
	})
	if err := server.Start(ctx); !errors.Is(err, registrar.err) {
		t.Fatalf("Start = %v, want registration error", err)
	}
	if err := server.Health(ctx); err == nil {
		t.Fatal("server reported healthy after failed registration")
	}
	rebound, err := net.Listen("tcp", registrar.address)
	if err != nil {
		t.Fatalf("listener still owns %s: %v", registrar.address, err)
	}
	rebound.Close()
}

type testServer struct {
	*Module
	listener net.Listener
	started  chan struct{}
}

func (s testServer) Start(ctx context.Context) error {
	err := s.start(ctx, s.listener)
	if err == nil {
		close(s.started)
	}
	return err
}

func TestRunStopsOnServeFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server := testServer{NewModule(), listener, make(chan struct{})}
	runtime := app.New(nil, app.WithModules(server))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runtime.Run(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("Run exited before serving: %v", err)
	case <-server.started:
	case <-ctx.Done():
		t.Fatal("server did not start")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Run = %v, want listener failure", err)
	}
	if server.Health(ctx) == nil {
		t.Fatal("failed server still healthy")
	}
}
