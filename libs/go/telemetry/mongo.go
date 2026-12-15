package telemetry

import (
	"context"
	"strconv"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// MongoMonitor traces each MongoDB command as a client span named like
// "find definitions", and records OpenTelemetry's db.client.operation.duration
// metric, following its database conventions. Commands themselves are never
// recorded: they hold users' data. Pass it to options.Client().SetMonitor.
//
// Ours, rather than OpenTelemetry's contrib package, because that has no
// release for version 2 of the driver yet.
func MongoMonitor() *event.CommandMonitor {
	m := &mongoMonitor{}
	return &event.CommandMonitor{Started: m.started, Succeeded: m.succeeded, Failed: m.failed}
}

type mongoMonitor struct {
	spans sync.Map // key → mongoCommand
}

type mongoCommand struct {
	span  trace.Span
	attrs []attribute.KeyValue
}

// ignored are the driver's own commands: handshakes and authentication.
var ignored = map[string]bool{
	"hello": true, "ismaster": true, "isMaster": true, "buildInfo": true,
	"saslStart": true, "saslContinue": true, "authenticate": true, "getnonce": true,
	"endSessions": true,
}

func key(connection string, request int64) string {
	return connection + "/" + strconv.FormatInt(request, 10)
}

func (m *mongoMonitor) started(ctx context.Context, e *event.CommandStartedEvent) {
	if ignored[e.CommandName] {
		return
	}
	attrs := []attribute.KeyValue{
		attribute.String("db.system.name", "mongodb"),
		attribute.String("db.namespace", e.DatabaseName),
		attribute.String("db.operation.name", e.CommandName),
	}
	name := e.CommandName
	if c := collection(e.CommandName, e.Command); c != "" {
		attrs = append(attrs, attribute.String("db.collection.name", c))
		name += " " + c
	}
	_, span := otel.Tracer(Scope).Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	m.spans.Store(key(e.ConnectionID, e.RequestID), mongoCommand{span: span, attrs: attrs})
}

// collection is the collection a command is on: the command's own value
// for most, and a field for getMore.
func collection(name string, cmd bson.Raw) string {
	field := name
	if name == "getMore" {
		field = "collection"
	}
	v, err := cmd.LookupErr(field)
	if err != nil {
		return ""
	}
	s, _ := v.StringValueOK()
	return s
}

func (m *mongoMonitor) succeeded(ctx context.Context, e *event.CommandSucceededEvent) {
	m.finish(ctx, e.CommandFinishedEvent, nil)
}

func (m *mongoMonitor) failed(ctx context.Context, e *event.CommandFailedEvent) {
	m.finish(ctx, e.CommandFinishedEvent, e.Failure)
}

func (m *mongoMonitor) finish(ctx context.Context, e event.CommandFinishedEvent, failure error) {
	v, ok := m.spans.LoadAndDelete(key(e.ConnectionID, e.RequestID))
	if !ok {
		return
	}
	c := v.(mongoCommand)
	attrs := c.attrs
	if failure != nil {
		c.span.RecordError(failure)
		c.span.SetStatus(codes.Error, failure.Error())
		attrs = append(attrs, attribute.String("error.type", "mongodb"))
	}
	c.span.End()
	if d, err := otel.Meter(Scope).Float64Histogram("db.client.operation.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of database client operations."),
		metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5, 10),
	); err == nil {
		d.Record(ctx, e.Duration.Seconds(), metric.WithAttributes(attrs...))
	}
}
