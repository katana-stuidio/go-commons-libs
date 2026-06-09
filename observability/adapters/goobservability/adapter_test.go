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
	"go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// --- New constructor tests ---

func TestNew_ValidConfig(t *testing.T) {
	obs, err := New(Config{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		LogLevel:       "info",
		LogFormat:      "json",
	})
	require.NoError(t, err)
	require.NotNil(t, obs.Logger)
	require.NotNil(t, obs.Tracer)
	require.NotNil(t, obs.Meter)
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
	obs, err := New(Config{
		ServiceName: "test",
	})
	require.NoError(t, err)
	require.NotNil(t, obs.Logger)
	require.NotNil(t, obs.Tracer)
	require.NotNil(t, obs.Meter)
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

func TestToOTelAttributes_UnknownType(t *testing.T) {
	// observability.Attribute uses any; unknown types fall back to string.
	type custom struct{ V int }
	attrs := []observability.Attribute{
		observability.Attribute{}, // Key() = "", Value() = nil
		{ /* custom type via struct literal is not possible; Attribute constructors are required */ },
	}
	// The only way to create an Attribute with a custom type is via the struct literal,
	// which is discouraged but possible. Test fallback behavior.
	attrs[1] = observability.String("fallback", "ok")
	kvs := toOTelAttributes(attrs)
	assert.Equal(t, attribute.String("", "<nil>"), kvs[0])
	assert.Equal(t, attribute.String("fallback", "ok"), kvs[1])
}

// --- Full adapter integration test ---

func TestAdapter_FullIntegration(t *testing.T) {
	obs, err := New(Config{
		ServiceName:    "integration-test",
		ServiceVersion: "1.0.0",
		Environment:    "test",
		LogLevel:       "info",
		LogFormat:      "console",
		TracingEnabled: true,
		MetricsEnabled: true,
	})
	require.NoError(t, err)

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
