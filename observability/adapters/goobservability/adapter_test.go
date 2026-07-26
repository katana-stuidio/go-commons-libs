package goobservability

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	goobslogger "github.com/katana-studio/go-observability/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// --- New constructor tests ---

func TestNew_ValidConfig(t *testing.T) {
	adapter, err := New(Config{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		LogLevel:       "info",
		LogFormat:      "json",
	})
	require.NoError(t, err)
	require.NotNil(t, adapter)
	require.NotNil(t, adapter.Logger)
	require.NotNil(t, adapter.Tracer)
	require.NotNil(t, adapter.Meter)
}

func TestNew_InvalidLogLevel(t *testing.T) {
	_, err := New(Config{
		ServiceName: "test",
		LogLevel:    "invalid",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "initialize go-observability")
}

func TestNew_Defaults(t *testing.T) {
	adapter, err := New(Config{
		ServiceName: "test",
	})
	require.NoError(t, err)
	require.NotNil(t, adapter.Logger)
	require.NotNil(t, adapter.Tracer)
	require.NotNil(t, adapter.Meter)
}

// --- Lifecycle tests ---

func TestAdapter_ShutdownDelegatesAndIsIdempotent(t *testing.T) {
	calls := 0
	adapter := &Adapter{
		Observability: observability.NoOp(),
		shutdown: func(context.Context) error {
			calls++
			return nil
		},
	}

	require.NoError(t, adapter.Shutdown(context.Background()))
	require.NoError(t, adapter.Shutdown(context.Background()))
	assert.Equal(t, 1, calls, "underlying shutdown must be invoked exactly once")
}

func TestAdapter_ShutdownRealPath(t *testing.T) {
	adapter, err := New(Config{
		ServiceName:    "shutdown-test",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		TracingEnabled: true,
		MetricsEnabled: true,
	})
	require.NoError(t, err)

	ctx := context.Background()
	_, span := adapter.Tracer.Start(ctx, "pending-span")
	span.End()
	adapter.Meter.IncrementCounter(ctx, "shutdown_counter")

	// First call flushes/closes the providers via go-observability.Shutdown.
	require.NoError(t, adapter.Shutdown(ctx))
	// Second call is a no-op and must not block or error.
	require.NoError(t, adapter.Shutdown(ctx))
}

// --- Logger integration tests ---

func TestAdapterLogger_Levels(t *testing.T) {
	log, err := goobslogger.New(goobslogger.Config{Level: "debug", Format: "console"})
	require.NoError(t, err)

	al := &adapterLogger{log: log}
	ctx := context.Background()

	// All calls must execute without panic.
	al.Debug(ctx, "debug msg", observability.String("k", "v"))
	al.Info(ctx, "info msg", observability.Int("n", 42))
	al.Warn(ctx, "warn msg", observability.Float64("f", 1.5))
	al.Error(ctx, "error msg", errors.New("boom"), observability.Bool("fatal", true))
}

func TestAdapterLogger_ErrorIncludesErr(t *testing.T) {
	log, err := goobslogger.New(goobslogger.Config{Level: "debug", Format: "console"})
	require.NoError(t, err)

	al := &adapterLogger{log: log}
	ctx := context.Background()

	// Must not panic when err is nil.
	al.Error(ctx, "no error", nil, observability.String("k", "v"))
	// Must not panic when attrs is empty.
	al.Error(ctx, "no attrs", errors.New("boom"))
}

func TestAdapterLogger_NilLogger(t *testing.T) {
	al := &adapterLogger{log: nil}
	ctx := context.Background()

	// Every method must be a safe no-op when the underlying logger is nil.
	assert.NotPanics(t, func() {
		al.Debug(ctx, "debug msg", observability.String("k", "v"))
		al.Info(ctx, "info msg", observability.Int("n", 42))
		al.Warn(ctx, "warn msg")
		al.Error(ctx, "error msg", errors.New("boom"), observability.Bool("fatal", true))
		al.Error(ctx, "nil error", nil)
	})
}

// --- Tracer / Span integration tests ---

func TestAdapterTracer_StartSpan(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	tracer := tp.Tracer("test")
	at := &adapterTracer{tracer: tracer}

	_, span := at.Start(context.Background(), "test-operation")
	require.NotNil(t, span)

	span.SetAttributes(
		observability.String("key1", "val1"),
		observability.Int("key2", 42),
		observability.Float64("key3", 3.14),
		observability.Bool("key4", true),
	)
	span.RecordError(errors.New("test error"))
	span.End()

	// Flush and inspect spans.
	require.NoError(t, tp.ForceFlush(context.Background()))
	spans := exp.GetSpans()
	require.Len(t, spans, 1)

	s := spans[0]
	assert.Equal(t, "test-operation", s.Name)
	assert.Len(t, s.Attributes, 4)

	attrs := attrMap(s.Attributes)
	assert.Equal(t, attribute.StringValue("val1"), attrs["key1"])
	assert.Equal(t, attribute.Int64Value(42), attrs["key2"])
	assert.Equal(t, attribute.Float64Value(3.14), attrs["key3"])
	assert.Equal(t, attribute.BoolValue(true), attrs["key4"])

	assert.Len(t, s.Events, 1)
	assert.Equal(t, "exception", s.Events[0].Name)
}

func TestAdapterSpan_RecordErrorSetsStatus(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	defer func() { _ = tp.Shutdown(context.Background()) }()

	at := &adapterTracer{tracer: tp.Tracer("test")}
	_, span := at.Start(context.Background(), "failing-operation")

	recordErr := errors.New("database unavailable")
	span.RecordError(recordErr)
	span.End()

	require.NoError(t, tp.ForceFlush(context.Background()))
	spans := exp.GetSpans()
	require.Len(t, spans, 1)

	s := spans[0]
	assert.Equal(t, codes.Error, s.Status.Code)
	assert.Contains(t, s.Status.Description, recordErr.Error())
	require.Len(t, s.Events, 1)
	assert.Equal(t, "exception", s.Events[0].Name)
}

func TestAdapterTracer_NilTracer(t *testing.T) {
	at := &adapterTracer{tracer: nil}
	ctx, span := at.Start(context.Background(), "noop")
	assert.Equal(t, context.Background(), ctx)
	assert.NotNil(t, span)
	// Must not panic.
	span.End()
	span.SetAttributes(observability.String("k", "v"))
	span.RecordError(errors.New("err"))
}

// --- Meter integration tests ---

func TestAdapterMeter_IncrementCounter(t *testing.T) {
	mp := metric.NewMeterProvider()
	defer func() { _ = mp.Shutdown(context.Background()) }()

	meter := mp.Meter("test")
	am := &adapterMeter{meter: meter}
	ctx := context.Background()

	// Must not panic and must create the instrument on first use.
	am.IncrementCounter(ctx, "test_counter", observability.String("label", "a"))
	am.IncrementCounter(ctx, "test_counter", observability.String("label", "b"))
}

func TestAdapterMeter_RecordDuration(t *testing.T) {
	mp := metric.NewMeterProvider()
	defer func() { _ = mp.Shutdown(context.Background()) }()

	meter := mp.Meter("test")
	am := &adapterMeter{meter: meter}
	ctx := context.Background()

	// Must not panic and must create the instrument on first use.
	am.RecordDuration(ctx, "test_duration", 150*time.Millisecond, observability.Int("code", 200))
	am.RecordDuration(ctx, "test_duration", 250*time.Millisecond, observability.Int("code", 500))
}

func TestAdapterMeter_NilMeter(t *testing.T) {
	am := &adapterMeter{meter: nil}
	ctx := context.Background()

	// Must not panic.
	am.IncrementCounter(ctx, "counter", observability.String("k", "v"))
	am.RecordDuration(ctx, "duration", time.Second, observability.String("k", "v"))
}

// --- Attribute conversion tests ---

func TestToLoggerFields(t *testing.T) {
	attrs := []observability.Attribute{
		observability.String("s", "hello"),
		observability.Int("i", 7),
		observability.Float64("f", 2.5),
		observability.Bool("b", false),
	}
	fields := toLoggerFields(attrs)
	require.Len(t, fields, 4)
	// Fields are opaque; we verify they are created without panic.
	// Deeper validation would require reflection on zap.Field internals,
	// which is intentionally avoided per architecture rules.
}

func TestToOTelAttributes(t *testing.T) {
	attrs := []observability.Attribute{
		observability.String("s", "hello"),
		observability.Int("i", 7),
		observability.Float64("f", 2.5),
		observability.Bool("b", false),
	}
	kvs := toOTelAttributes(attrs)
	require.Len(t, kvs, 4)

	assert.Equal(t, attribute.String("s", "hello"), kvs[0])
	assert.Equal(t, attribute.Int("i", 7), kvs[1])
	assert.Equal(t, attribute.Float64("f", 2.5), kvs[2])
	assert.Equal(t, attribute.Bool("b", false), kvs[3])
}

func TestToOTelAttributes_Fallback(t *testing.T) {
	// observability.Attribute has unexported fields set by typed constructors,
	// so the only externally reachable path to the default (fallback) branch is
	// a zero-value Attribute (nil value). Custom Go types cannot be injected.
	tests := []struct {
		name string
		attr observability.Attribute
		want attribute.KeyValue
	}{
		{"zero value falls back to string", observability.Attribute{}, attribute.String("", "<nil>")},
		{"string", observability.String("s", "v"), attribute.String("s", "v")},
		{"int", observability.Int("i", 42), attribute.Int("i", 42)},
		{"bool", observability.Bool("b", true), attribute.Bool("b", true)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kvs := toOTelAttributes([]observability.Attribute{tt.attr})
			assert.Equal(t, tt.want, kvs[0])
		})
	}
}

func TestToLoggerFields_Fallback(t *testing.T) {
	// Same fallback contract as toOTelAttributes: zero-value Attribute (nil
	// value) must hit the default branch and become a string field.
	fields := toLoggerFields([]observability.Attribute{{}})
	assert.Len(t, fields, 1)
}

// --- Full adapter integration test ---

func TestAdapter_FullIntegration(t *testing.T) {
	adapter, err := New(Config{
		ServiceName:    "integration-test",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		LogLevel:       "info",
		LogFormat:      "console",
		TracingEnabled: true,
		MetricsEnabled: true,
	})
	require.NoError(t, err)
	defer func() { _ = adapter.Shutdown(context.Background()) }()

	obs := adapter.Observability
	ctx := context.Background()

	// Logger
	obs.Logger.Info(ctx, "integration log", observability.String("test", "true"))

	// Tracer + Span
	ctx, span := obs.Tracer.Start(ctx, "integration-span")
	span.SetAttributes(observability.Int("items", 3))
	span.End()

	// Meter
	obs.Meter.IncrementCounter(ctx, "integration_counter")
	obs.Meter.RecordDuration(ctx, "integration_duration", 100*time.Millisecond)
}

// --- Helper ---

func attrMap(attrs []attribute.KeyValue) map[string]attribute.Value {
	m := make(map[string]attribute.Value, len(attrs))
	for _, a := range attrs {
		m[string(a.Key)] = a.Value
	}
	return m
}
