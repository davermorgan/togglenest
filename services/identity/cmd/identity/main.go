// Command identity runs the identity service: as an HTTP server locally, in
// Docker Compose or from an IDE (ADR 0004), and on Lambda behind API Gateway,
// where the same handler is wrapped in libs/go's adapter (ADR 0009).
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

	"github.com/aws/aws-lambda-go/lambda"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/libs/go/about"
	"github.com/davermorgan/togglenest/libs/go/lambdahttp"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/config"
	"github.com/davermorgan/togglenest/services/identity/internal/httpapi"
	"github.com/davermorgan/togglenest/services/identity/internal/projects"
	"github.com/davermorgan/togglenest/services/identity/internal/store"
)

// indexTimeout bounds creating indexes on start, well inside the 10 seconds
// Lambda gives a function to start.
const indexTimeout = 4 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "identity:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Traces, metrics and logs (ADR 0010), set by the OTEL_* variables.
	tel, err := telemetry.Setup(ctx, telemetry.Options{Service: "identity", Level: cfg.LogLevel})
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	defer func() { _ = tel.Shutdown(context.Background()) }()
	log := tel.Logger

	client, err := mongo.Connect(options.Client().ApplyURI(cfg.MongoURI).SetTimeout(10 * time.Second).SetMonitor(telemetry.MongoMonitor()))
	if err != nil {
		return fmt.Errorf("connect to MongoDB: %w", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("reach MongoDB: %w", err)
	}

	st := store.New(client, cfg.MongoDatabase)
	// Indexes are checked on every start, but serving doesn't wait on them:
	// a failure is logged and tried again on the next start. The unique
	// index on memberships is a safeguard; joining checks the account first.
	indexCtx, cancelIndexes := context.WithTimeout(ctx, indexTimeout)
	if err := st.EnsureIndexes(indexCtx); err != nil {
		log.ErrorContext(ctx, "couldn't create indexes; serving without waiting for them", "error", err)
	}
	cancelIndexes()

	opts := accounts.Options{SignUp: cfg.SignUp, Operators: cfg.Operators, OperatorACR: cfg.OperatorACR, MaxMembers: cfg.MaxMembers,
		About: about.Read(os.Getenv), SDKURL: cfg.SDKURL, Links: cfg.Links}
	if cfg.FlagsURL != "" {
		// Projects and flags are the flags service's to delete (ADR 0030).
		if opts.Projects, err = projects.New(cfg.FlagsURL); err != nil {
			return fmt.Errorf("flags client: %w", err)
		}
	}
	svc := accounts.NewService(st, opts)
	handler, err := httpapi.NewHandler(svc, log)
	if err != nil {
		return err
	}

	if lambdahttp.OnLambda() {
		log.Info("starting on Lambda", "database", cfg.MongoDatabase, "signUp", cfg.SignUp, "operators", len(cfg.Operators))
		lambda.StartWithOptions(telemetry.FlushAfter(tel, lambdahttp.Handler(handler)), lambda.WithContext(ctx))
		return nil
	}

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "port", cfg.Port, "database", cfg.MongoDatabase, "signUp", cfg.SignUp, "operators", len(cfg.Operators))

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
