// Package about says what's running, for operators to see in the admin
// console (ADR 0034).
package about

import (
	"context"
	"time"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
)

// Service is the copy of a service that's running, from what deployed it.
type Service struct {
	// Version: TOGGLENEST_VERSION, such as v1.2.0. "development" if not set.
	Version string
	// Commit: TOGGLENEST_COMMIT, what it was built from, or "".
	Commit string
	// Environment: TOGGLENEST_ENVIRONMENT, such as prod, or "".
	Environment string
	// Telemetry is whether it's sent anywhere (ADR 0010).
	Telemetry bool
}

// Read reads it using getenv (os.Getenv outside tests).
func Read(getenv func(string) string) Service {
	s := Service{
		Version:     getenv("TOGGLENEST_VERSION"),
		Commit:      getenv("TOGGLENEST_COMMIT"),
		Environment: getenv("TOGGLENEST_ENVIRONMENT"),
		Telemetry:   telemetry.Exporting(getenv),
	}
	if s.Version == "" {
		s.Version = "development"
	}
	return s
}

// pingTimeout is how long a database has to answer: an operator is waiting.
const pingTimeout = 2 * time.Second

// Reachable is whether ping, of a database, works in good time.
func Reachable(ctx context.Context, ping func(context.Context) error) bool {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	return ping(ctx) == nil
}
