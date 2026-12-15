package telemetry_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/libs/go/telemetry/telemetrytest"
)

func command(t *testing.T, doc bson.D) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMongoMonitor(t *testing.T) {
	rec := telemetrytest.Start(t)
	m := telemetry.MongoMonitor()
	ctx := context.Background()
	start := func(id int64, name string, cmd bson.D) {
		m.Started(ctx, &event.CommandStartedEvent{Command: command(t, cmd), DatabaseName: "definitions", CommandName: name, RequestID: id, ConnectionID: "mongo:27017[-1]"})
	}
	finished := func(id int64, name string) event.CommandFinishedEvent {
		return event.CommandFinishedEvent{Duration: 3 * time.Millisecond, CommandName: name, DatabaseName: "definitions", RequestID: id, ConnectionID: "mongo:27017[-1]"}
	}

	start(1, "find", bson.D{{Key: "find", Value: "definitions"}, {Key: "filter", Value: bson.D{{Key: "title", Value: "secret soup"}}}})
	m.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: finished(1, "find")})

	start(2, "getMore", bson.D{{Key: "getMore", Value: int64(9)}, {Key: "collection", Value: "versions"}})
	m.Failed(ctx, &event.CommandFailedEvent{CommandFinishedEvent: finished(2, "getMore"), Failure: errors.New("cursor gone")})

	start(3, "hello", bson.D{{Key: "hello", Value: 1}})
	m.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: finished(3, "hello")})

	start(4, "listCollections", bson.D{{Key: "listCollections", Value: 1}})
	m.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: finished(4, "listCollections")})

	// A finish with no start (e.g. an ignored command's) is ignored.
	m.Succeeded(ctx, &event.CommandSucceededEvent{CommandFinishedEvent: finished(99, "find")})

	if got, want := rec.SpanNames(), []string{"find definitions", "getMore versions", "listCollections"}; !equal(got, want) {
		t.Fatalf("spans = %v, want %v", got, want)
	}
	find, _ := rec.Span("find definitions")
	for k, want := range map[attribute.Key]string{"db.system.name": "mongodb", "db.namespace": "definitions", "db.collection.name": "definitions", "db.operation.name": "find"} {
		if v, _ := telemetrytest.Attr(find, k); v.AsString() != want {
			t.Errorf("%s = %q, want %q", k, v.AsString(), want)
		}
	}
	for _, kv := range find.Attributes {
		if kv.Value.Emit() == "secret soup" {
			t.Errorf("recorded the command: %v", kv)
		}
	}
	more, _ := rec.Span("getMore versions")
	if more.Status.Code != codes.Error {
		t.Errorf("failed command status = %v", more.Status)
	}
	if n := rec.Count(t, "db.client.operation.duration", attribute.String("db.operation.name", "find")); n != 1 {
		t.Errorf("finds recorded = %d", n)
	}
	if n := rec.Count(t, "db.client.operation.duration", attribute.String("error.type", "mongodb")); n != 1 {
		t.Errorf("failures recorded = %d", n)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
