package main

import (
	"context"
	"errors"
	"expvar"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rodanr/tictactoe-go/internal/server"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "server: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":8080", "TCP listen address")
	adminAddr := flag.String("admin-addr", "localhost:8081", "admin HTTP address (empty disables)")
	maxConnections := flag.Int("max-connections", 1000, "maximum concurrent connections")
	turnTimeout := flag.Duration("turn-timeout", 60*time.Second, "per-turn move timeout")
	logJSON := flag.Bool("log-json", false, "log in JSON format")
	logLevel := flag.String("log-level", "info", "log level (debug, info, warn, error)")
	flag.Parse()
	if *maxConnections <= 0 {
		return errors.New("max-connections must be positive")
	}
	if *turnTimeout <= 0 {
		return errors.New("turn-timeout must be positive")
	}

	log, err := newLogger(*logJSON, *logLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lc := net.ListenConfig{KeepAlive: 30 * time.Second}
	ln, err := lc.Listen(ctx, "tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", *addr, err)
	}
	defer func() { _ = ln.Close() }()

	srv := server.New(server.Config{
		MaxConnections: *maxConnections,
		TurnTimeout:    *turnTimeout,
		Logger:         log,
	})

	if *adminAddr != "" {
		expvar.Publish("tictactoe", expvar.Func(func() any { return srv.Stats() }))
		shutdown, err := startAdmin(*adminAddr, srv, log)
		if err != nil {
			return err
		}
		defer shutdown()
	}

	log.Info("server listening",
		"addr", ln.Addr().String(),
		"max_connections", *maxConnections,
		"turn_timeout", *turnTimeout,
	)
	return srv.Serve(ctx, ln)
}

func startAdmin(addr string, srv *server.Server, log *slog.Logger) (shutdown func(), err error) {
	mux := http.NewServeMux()
	mux.Handle("/healthz", srv.HealthHandler())
	mux.Handle("/debug/vars", expvar.Handler())

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen admin %s: %w", addr, err)
	}

	admin := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		if err := admin.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("admin server failed", "err", err)
		}
	}()
	log.Info("admin listening", "addr", ln.Addr().String())

	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = admin.Shutdown(ctx)
	}, nil
}

func newLogger(jsonOutput bool, levelText string) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(levelText)); err != nil {
		return nil, fmt.Errorf("invalid log level %q: %w", levelText, err)
	}
	opts := &slog.HandlerOptions{Level: level}
	if jsonOutput {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts)), nil
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts)), nil
}
