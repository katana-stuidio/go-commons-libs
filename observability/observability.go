// Package observability defines minimal, pluggable interfaces for telemetry.
// It has no external dependencies and is designed to be adopted independently.
package observability

import (
	"context"
	"time"
)

// Logger is a minimal logging interface.
type Logger interface {
	Debug(ctx context.Context, msg string, attrs ...Attribute)
	Info(ctx context.Context, msg string, attrs ...Attribute)
	Warn(ctx context.Context, msg string, attrs ...Attribute)
	Error(ctx context.Context, msg string, err error, attrs ...Attribute)
}

// Tracer is a minimal tracing interface.
type Tracer interface {
	Start(ctx context.Context, name string) (context.Context, Span)
}

// Meter is a minimal metrics interface.
type Meter interface {
	RecordDuration(ctx context.Context, name string, duration time.Duration, attrs ...Attribute)
	IncrementCounter(ctx context.Context, name string, attrs ...Attribute)
}

// Span represents an active span.
type Span interface {
	End()
	SetAttributes(attrs ...Attribute)
	RecordError(err error)
}

// Attribute is an opaque key-value pair for telemetry.
type Attribute struct {
	key   string
	value any
}

// Key returns the attribute key.
func (a Attribute) Key() string { return a.key }

// Value returns the attribute value.
func (a Attribute) Value() any { return a.value }

// String creates a string Attribute.
func String(key, value string) Attribute {
	return Attribute{key: key, value: value}
}

// Int creates an int Attribute.
func Int(key string, value int) Attribute {
	return Attribute{key: key, value: value}
}

// Float64 creates a float64 Attribute.
func Float64(key string, value float64) Attribute {
	return Attribute{key: key, value: value}
}

// Bool creates a bool Attribute.
func Bool(key string, value bool) Attribute {
	return Attribute{key: key, value: value}
}

// Observability aggregates Logger, Tracer and Meter.
// Use New to construct instances; direct struct literals are discouraged.
type Observability struct {
	Logger Logger
	Tracer Tracer
	Meter  Meter
}

// New creates an Observability instance. Prefer this over struct literals.
func New(logger Logger, tracer Tracer, meter Meter) Observability {
	return Observability{
		Logger: logger,
		Tracer: tracer,
		Meter:  meter,
	}
}

// NoOp returns an Observability that does nothing. Safe for tests.
func NoOp() Observability {
	return Observability{
		Logger: &noopLogger{},
		Tracer: &noopTracer{},
		Meter:  &noopMeter{},
	}
}

type noopLogger struct{}

func (n *noopLogger) Debug(_ context.Context, _ string, _ ...Attribute)          {}
func (n *noopLogger) Info(_ context.Context, _ string, _ ...Attribute)           {}
func (n *noopLogger) Warn(_ context.Context, _ string, _ ...Attribute)           {}
func (n *noopLogger) Error(_ context.Context, _ string, _ error, _ ...Attribute) {}

type noopTracer struct{}

func (n *noopTracer) Start(ctx context.Context, _ string) (context.Context, Span) {
	return ctx, NoopSpan{}
}

// NoopSpan is a Span that does nothing. Use it when no Tracer is configured.
type NoopSpan struct{}

// End implements Span.
func (NoopSpan) End() {}

// SetAttributes implements Span.
func (NoopSpan) SetAttributes(_ ...Attribute) {}

// RecordError implements Span.
func (NoopSpan) RecordError(_ error) {}

type noopMeter struct{}

func (n *noopMeter) RecordDuration(_ context.Context, _ string, _ time.Duration, _ ...Attribute) {}
func (n *noopMeter) IncrementCounter(_ context.Context, _ string, _ ...Attribute)                {}
