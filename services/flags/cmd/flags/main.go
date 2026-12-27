// Command flags runs the flags service: as an HTTP server locally, in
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
	"github.com/davermorgan/togglenest/services/flags/internal/config"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
	"github.com/davermorgan/togglenest/services/flags/internal/httpapi"
	"github.com/davermorgan/togglenest/services/flags/internal/members"
	"github.com/davermorgan/togglenest/services/flags/internal/store"
)

// indexTimeout bounds creating indexes on start, well inside the 10 seconds
// Lambda gives a function to start.
const indexTimeout = 4 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "flags:", err)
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
	tel, err := telemetry.Setup(ctx, telemetry.Options{Service: "flags", Level: cfg.LogLevel})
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
	// a failure is logged and tried again on the next start.
	indexCtx, cancelIndexes := context.WithTimeout(ctx, indexTimeout)
	if err := st.EnsureIndexes(indexCtx); err != nil {
		log.ErrorContext(ctx, "couldn't create indexes; serving without waiting for them", "error", err)
	}
	cancelIndexes()

	// Who belongs to which organisation is the identity service's to say
	// (ADR 0005).
	who, err := members.New(cfg.IdentityURL)
	if err != nil {
		return fmt.Errorf("identity client: %w", err)
	}
	svc := flags.NewService(st, who).WithLimits(cfg.Limits).WithAbout(about.Read(os.Getenv))
	handler, err := httpapi.NewHandler(svc, log)
	if err != nil {
		return err
	}

	if lambdahttp.OnLambda() {
		log.Info("starting on Lambda", "database", cfg.MongoDatabase, "identity", cfg.IdentityURL)
		lambda.StartWithOptions(telemetry.FlushAfter(tel, lambdahttp.Handler(handler)), lambda.WithContext(ctx),
			// A last chance to save counts (ADR 0031): Lambda allows half a second.
			lambda.WithEnableSIGTERM(func() {
				saving, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
				defer cancel()
				if err := svc.SaveCounts(saving); err != nil {
					log.Warn("couldn't save the last evaluation counts", "error", err)
				}
			}))
		return nil
	}

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	// Requests save the counts when they're due, but there may not be another
	// for a while.
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(flags.SaveEvery):
				if err := svc.SaveCounts(ctx); err != nil {
					log.Warn("couldn't save evaluation counts; will try again", "error", err)
				}
			}
		}
	}()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "port", cfg.Port, "database", cfg.MongoDatabase, "identity", cfg.IdentityURL)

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
	if err := svc.SaveCounts(shutdown); err != nil {
		return fmt.Errorf("save evaluation counts: %w", err)
	}
	return nil
}
