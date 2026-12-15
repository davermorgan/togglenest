// Command gateway runs the local stand-in for API Gateway (Docker Compose only).
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/davermorgan/togglenest/gateway/internal/gateway"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateway:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := gateway.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Traces, metrics and logs (ADR 0010), set by the OTEL_* variables.
	tel, err := telemetry.Setup(ctx, telemetry.Options{Service: "gateway"})
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	defer func() { _ = tel.Shutdown(context.Background()) }()
	log := tel.Logger

	verifier := gateway.NewOIDCVerifier(context.Background(), cfg.Issuer, cfg.JWKSURL, cfg.Audience)
	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           gateway.New(cfg.Routes, cfg.Open, cfg.CORSOrigins, verifier, log),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	for _, r := range cfg.Routes {
		log.Info("route", "path", gateway.Prefix+"/"+r.Service+"/", "to", r.Target.String())
	}
	for _, p := range cfg.Open {
		log.Info("open", "path", p, "cors", cfg.CORSOrigins)
	}
	log.Info("listening", "port", cfg.Port, "issuer", cfg.Issuer)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
