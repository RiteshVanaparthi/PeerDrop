// Command server runs the PeerDrop signaling service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/config"
	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/healthprobe"
	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/httpserver"
	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/logging"
)

const (
	exitOK           = 0
	exitRuntimeError = 1
	exitConfigError  = 2

	healthcheckTimeout = 5 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("peerdrop-signaling", flag.ContinueOnError)
	flags.SetOutput(stderr)
	healthcheckURL := flags.String(
		"healthcheck",
		"",
		"probe a running service at this /healthz URL, exit 0 when healthy",
	)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitConfigError
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "configuration error: unexpected positional arguments")
		return exitConfigError
	}

	if *healthcheckURL != "" {
		return runHealthcheck(*healthcheckURL, stderr)
	}

	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return exitConfigError
	}

	logger := logging.New(cfg.LogLevel, cfg.IsProduction(), stderr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return serve(ctx, cfg, logger)
}

func runHealthcheck(rawURL string, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), healthcheckTimeout)
	defer cancel()

	client := &http.Client{
		Timeout: healthcheckTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if err := healthprobe.Check(ctx, client, rawURL); err != nil {
		fmt.Fprintf(stderr, "healthcheck failed: %v\n", err)
		return exitRuntimeError
	}
	return exitOK
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) int {
	server := httpserver.New(cfg, logger)

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("failed to bind signaling listener", "listen_addr", cfg.ListenAddr, "error", err)
		return exitRuntimeError
	}

	logger.Info(
		"signaling service starting",
		"environment", string(cfg.Environment),
		"listen_addr", listener.Addr().String(),
		"allowed_origins", len(cfg.AllowedOrigins),
	)

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return exitOK
		}
		logger.Error("signaling server stopped unexpectedly", "error", err)
		return exitRuntimeError

	case <-ctx.Done():
		logger.Info("shutdown requested", "shutdown_timeout", cfg.ShutdownTimeout.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			_ = server.Close()
			return exitRuntimeError
		}
		if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server returned an error during shutdown", "error", err)
			return exitRuntimeError
		}
		logger.Info("shutdown complete")
		return exitOK
	}
}
