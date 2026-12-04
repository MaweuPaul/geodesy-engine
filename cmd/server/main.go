package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// shutdownTimeout is how long in-flight requests get to finish after a stop
// signal before the server gives up on them.
const shutdownTimeout = 10 * time.Second

func routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /v1/ecef", ecefHandler)
	mux.HandleFunc("POST /v1/geodetic", geodeticHandler)
	mux.HandleFunc("POST /v1/helmert", helmertHandler)
	mux.HandleFunc("POST /v1/transform/{name}", transformHandler)
	mux.HandleFunc("POST /v1/utm", utmHandler)
	mux.HandleFunc("POST /v1/utm/inverse", utmInverseHandler)
	return mux
}

// newServer sets timeouts so a slow or stalled client cannot hold a
// connection open forever; http.ListenAndServe has none.
func newServer() *http.Server {
	return &http.Server{
		Handler:           logRequests(routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// run serves on ln until ctx is cancelled, then shuts down gracefully: it
// stops accepting connections and waits for in-flight requests to finish.
func run(ctx context.Context, srv *http.Server, ln net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Ctrl+C sends os.Interrupt; docker stop and Kubernetes send SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		slog.Error("listen", "addr", addr, "err", err)
		os.Exit(1)
	}
	slog.Info("server started", "addr", ln.Addr().String())

	if err := run(ctx, newServer(), ln); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
	slog.Info("server stopped")
}
