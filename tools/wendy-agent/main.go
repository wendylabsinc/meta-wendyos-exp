package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wendylabsinc/wendyos/tools/api/agentpb"
	"github.com/wendylabsinc/wendyos/tools/wendy-agent/internal/server"
	"google.golang.org/grpc"
)

const (
	defaultListenAddr = ":7443"
)

func main() {
	addr := envOr("WENDY_AGENT_LISTEN_ADDR", defaultListenAddr)

	l, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", addr, err)
	}

	opts := agentpb.ServerOptions()
	opts = append(opts, grpc.UnaryInterceptor(server.LoggingInterceptor))

	grpcServer := grpc.NewServer(opts...)

	srv := server.New(server.Options{
		NerdctlPath: envOr("WENDY_AGENT_NERDCTL", "nerdctl"),
		Namespace:   envOr("WENDY_AGENT_NAMESPACE", ""),
	})

	agentpb.RegisterWendyAgentServer(grpcServer, srv)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		log.Printf("wendy-agent listening on %s", addr)
		if err := grpcServer.Serve(l); err != nil {
			log.Printf("grpc server exited: %v", err)
		}
		cancel()
	}()

	// graceful shutdown
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-sigs:
		log.Println("shutdown signal received")
	case <-ctx.Done():
		log.Println("context done")
	}

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		log.Println("forcing server stop")
		grpcServer.Stop()
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
