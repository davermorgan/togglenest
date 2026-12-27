package about_test

import (
	"context"
	"errors"
	"testing"

	"github.com/davermorgan/togglenest/libs/go/about"
)

func TestRead(t *testing.T) {
	if got := about.Read(func(string) string { return "" }); got != (about.Service{Version: "development"}) {
		t.Errorf("nothing set = %+v", got)
	}
	env := map[string]string{
		"TOGGLENEST_VERSION": "v1.2.0", "TOGGLENEST_COMMIT": "abc", "TOGGLENEST_ENVIRONMENT": "prod",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318",
	}
	want := about.Service{Version: "v1.2.0", Commit: "abc", Environment: "prod", Telemetry: true}
	if got := about.Read(func(k string) string { return env[k] }); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestReachable(t *testing.T) {
	if !about.Reachable(context.Background(), func(context.Context) error { return nil }) {
		t.Error("a database that answers isn't reachable")
	}
	if about.Reachable(context.Background(), func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("no deadline")
		}
		return errors.New("no")
	}) {
		t.Error("a database that doesn't answer is reachable")
	}
}
