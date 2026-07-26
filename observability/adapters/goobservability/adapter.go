// Package goobservability provides an adapter that bridges the public
// observability interfaces to github.com/katana-studio/go-observability.
//
// This package is optional; consumers that do not use go-observability
// can implement the observability interfaces directly or use observability.NoOp().
//
// Breaking Changes
//
//	New(cfg Config) now returns (*Adapter, error). Adapter embeds
//	observability.Observability (so usage by connectors is unchanged) and
//	exposes Shutdown(ctx) for graceful flush of logs, traces and metrics.
//	The error return exists because the underlying go-observability library
//	may fail during initialization (e.g. invalid log level). Swallowing this
//	error would cause silent initialization failures.
//
// Known Limitations
//
//   - Metric instrument creation failures are silently dropped. The current
//     observability.Meter interface does not expose errors, so if
//     meter.Int64Counter(...) or meter.Float64Histogram(...) fails, the metric
//     is lost without notification.
//   - The instrument cache (sync.Map) grows without bound. Use bounded metric
//     names to avoid unbounded memory growth.
package goobservability

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	golog "github.com/katana-studio/go-observability/logger"
	goobs "github.com/katana-studio/go-observability/observability"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	otelmetric "go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Config holds adapter configuration.
// All fields map directly to github.com/katana-studio/go-observability Config.
type Config struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	LogLevel       string
	LogFormat      string // "json" or "console"
	OTLPEndpoint   string
	TracingEnabled bool
	MetricsEnabled bool
	RuntimeMetrics bool
}

// Adapter bridges the observability interfaces to go-observability and owns
// the lifecycle of the underlying telemetry providers.
//
// Adapter embeds observability.Observability, so it can be used anywhere an
// observability.Observability value is expected (pass adapter.Observability
// to the connectors). Callers must call Shutdown on process exit to flush
// pending spans and metrics.
type Adapter struct {
	observability.Observability
	shutdownOnce sync.Once
	shutdown     func(ctx context.Context) error
}

// Shutdown gracefully shuts down the underlying go-observability instance,
// flushing and closing the tracer and meter providers. It delegates to
// go-observability's Observability.Shutdown and is idempotent: repeated
// calls return immediately without additional effects.
func (a *Adapter) Shutdown(ctx context.Context) error {
	var err error
	a.shutdownOnce.Do(func() {
		err = a.shutdown(ctx)
	})
	return err
}

// New creates an Adapter backed by go-observability.
func New(cfg Config) (*Adapter, error) {
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}
	if cfg.LogFormat == "" {
		cfg.LogFormat = "json"
	}

	o, err := goobs.New(goobs.Config{
		ServiceName:    cfg.ServiceName,
		ServiceVersion: cfg.ServiceVersion,
		Environment:    cfg.Environment,
		LogLevel:       cfg.LogLevel,
		LogFormat:      cfg.LogFormat,
		OTLPEndpoint:   cfg.OTLPEndpoint,
		TracingEnabled: cfg.TracingEnabled,
		MetricsEnabled: cfg.MetricsEnabled,
		RuntimeMetrics: cfg.RuntimeMetrics,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize go-observability: %w", err)
	}

	var tracer trace.Tracer
	if tp := o.TracerProvider(); tp != nil {
		// Defensive check: the interface may hold a nil *sdktrace.TracerProvider
		// (Go interfaces with typed nil pointers are not nil themselves).
		if concrete, ok := tp.(*sdktrace.TracerProvider); ok && concrete != nil {
			tracer = concrete.Tracer("github.com/katana-studio/go-commons-libs/observability/adapters/goobservability")
		}
	}

	var meter otelmetric.Meter
	if mp := o.MeterProvider(); mp != nil {
		// Defensive check: same nil-interface guard for meter provider.
		if concrete, ok := mp.(*sdkmetric.MeterProvider); ok && concrete != nil {
			meter = concrete.Meter("github.com/katana-studio/go-commons-libs/observability/adapters/goobservability")
		}
	}

	return &Adapter{
		Observability: observability.New(
			&adapterLogger{log: o.Logger()},
			&adapterTracer{tracer: tracer},
			&adapterMeter{meter: meter},
		),
		shutdown: o.Shutdown,
	}, nil
}

// adapterLogger wraps go-observability logger to satisfy observability.Logger.
type adapterLogger struct {
	log *golog.Logger
}

func (l *adapterLogger) Debug(ctx context.Context, msg string, attrs ...observability.Attribute) {
	if l.log == nil {
		return
	}
	l.log.Debug(ctx, msg, toLoggerFields(attrs)...)
}

func (l *adapterLogger) Info(ctx context.Context, msg string, attrs ...observability.Attribute) {
	if l.log == nil {
		return
	}
	l.log.Info(ctx, msg, toLoggerFields(attrs)...)
}

func (l *adapterLogger) Warn(ctx context.Context, msg string, attrs ...observability.Attribute) {
	if l.log == nil {
		return
	}
	l.log.Warn(ctx, msg, toLoggerFields(attrs)...)
}

func (l *adapterLogger) Error(ctx context.Context, msg string, err error, attrs ...observability.Attribute) {
	if l.log == nil {
		return
	}
	fields := make([]golog.Field, 0, len(attrs)+1)
	if err != nil {
		fields = append(fields, golog.Error(err))
	}
	fields = append(fields, toLoggerFields(attrs)...)
	l.log.Error(ctx, msg, fields...)
}

// adapterTracer wraps an OpenTelemetry tracer to satisfy observability.Tracer.
type adapterTracer struct {
	tracer trace.Tracer
}

func (t *adapterTracer) Start(ctx context.Context, name string) (context.Context, observability.Span) {
	if t.tracer == nil {
		return ctx, observability.NoopSpan{}
	}
	ctx, span := t.tracer.Start(ctx, name)
	return ctx, &adapterSpan{span: span}
}

// adapterSpan wraps an OpenTelemetry span to satisfy observability.Span.
type adapterSpan struct {
	span trace.Span
}

func (s *adapterSpan) End() {
	if s.span != nil {
		s.span.End()
	}
}

func (s *adapterSpan) SetAttributes(attrs ...observability.Attribute) {
	if s.span != nil {
		s.span.SetAttributes(toOTelAttributes(attrs)...)
	}
}

func (s *adapterSpan) RecordError(err error) {
	if s.span != nil && err != nil {
		s.span.RecordError(err)
		s.span.SetStatus(codes.Error, err.Error())
	}
}

// adapterMeter wraps an OpenTelemetry meter to satisfy observability.Meter.
type adapterMeter struct {
	meter    otelmetric.Meter
	counters sync.Map // map[string]otelmetric.Int64Counter
	histos   sync.Map // map[string]otelmetric.Float64Histogram
}

func (m *adapterMeter) RecordDuration(ctx context.Context, name string, duration time.Duration, attrs ...observability.Attribute) {
	if m.meter == nil {
		return
	}
	histo, err := m.getHistogram(name)
	if err != nil {
		return
	}
	histo.Record(ctx, float64(duration.Milliseconds()), otelmetric.WithAttributes(toOTelAttributes(attrs)...))
}

func (m *adapterMeter) IncrementCounter(ctx context.Context, name string, attrs ...observability.Attribute) {
	if m.meter == nil {
		return
	}
	counter, err := m.getCounter(name)
	if err != nil {
		return
	}
	counter.Add(ctx, 1, otelmetric.WithAttributes(toOTelAttributes(attrs)...))
}

func (m *adapterMeter) getCounter(name string) (otelmetric.Int64Counter, error) {
	if v, ok := m.counters.Load(name); ok {
		return v.(otelmetric.Int64Counter), nil
	}
	counter, err := m.meter.Int64Counter(name)
	if err != nil {
		return nil, err
	}
	actual, loaded := m.counters.LoadOrStore(name, counter)
	if loaded {
		return actual.(otelmetric.Int64Counter), nil
	}
	return counter, nil
}

func (m *adapterMeter) getHistogram(name string) (otelmetric.Float64Histogram, error) {
	if v, ok := m.histos.Load(name); ok {
		return v.(otelmetric.Float64Histogram), nil
	}
	histo, err := m.meter.Float64Histogram(name)
	if err != nil {
		return nil, err
	}
	actual, loaded := m.histos.LoadOrStore(name, histo)
	if loaded {
		return actual.(otelmetric.Float64Histogram), nil
	}
	return histo, nil
}

// toLoggerFields converts observability.Attribute values to logger.Field values.
func toLoggerFields(attrs []observability.Attribute) []golog.Field {
	fields := make([]golog.Field, len(attrs))
	for i, a := range attrs {
		switch v := a.Value().(type) {
		case string:
			fields[i] = golog.String(a.Key(), v)
		case int:
			fields[i] = golog.Int(a.Key(), v)
		case float64:
			fields[i] = golog.Float64(a.Key(), v)
		case bool:
			fields[i] = golog.Bool(a.Key(), v)
		default:
			fields[i] = golog.String(a.Key(), fmt.Sprint(v))
		}
	}
	return fields
}

// toOTelAttributes converts observability.Attribute values to OpenTelemetry attributes.
func toOTelAttributes(attrs []observability.Attribute) []attribute.KeyValue {
	kvs := make([]attribute.KeyValue, len(attrs))
	for i, a := range attrs {
		switch v := a.Value().(type) {
		case string:
			kvs[i] = attribute.String(a.Key(), v)
		case int:
			kvs[i] = attribute.Int(a.Key(), v)
		case float64:
			kvs[i] = attribute.Float64(a.Key(), v)
		case bool:
			kvs[i] = attribute.Bool(a.Key(), v)
		default:
			kvs[i] = attribute.String(a.Key(), fmt.Sprint(v))
		}
	}
	return kvs
}
