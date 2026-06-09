package observability

import (
	"context"
	"testing"
	"time"
)

func TestNoOp_DoesNotPanic(t *testing.T) {
	ctx := context.Background()
	obs := NoOp()

	obs.Logger.Info(ctx, "info msg", String("k", "v"))
	obs.Logger.Debug(ctx, "debug msg", Int("n", 1))
	obs.Logger.Warn(ctx, "warn msg", Float64("f", 1.5))
	obs.Logger.Error(ctx, "error msg", nil, Bool("ok", true))

	_, span := obs.Tracer.Start(ctx, "span")
	span.SetAttributes(String("a", "b"))
	span.RecordError(nil)
	span.End()

	obs.Meter.RecordDuration(ctx, "dur", 10*time.Millisecond, String("k", "v"))
	obs.Meter.IncrementCounter(ctx, "cnt", Int("n", 2))
}

func TestNew(t *testing.T) {
	obs := New(&noopLogger{}, &noopTracer{}, &noopMeter{})
	if obs.Logger == nil || obs.Tracer == nil || obs.Meter == nil {
		t.Fatal("expected non-nil fields")
	}
}

func TestAttributeConstructors(t *testing.T) {
	tests := []struct {
		name    string
		attr    Attribute
		wantKey string
		wantVal any
	}{
		{"String", String("s", "v"), "s", "v"},
		{"Int", Int("i", 42), "i", 42},
		{"Float64", Float64("f", 3.14), "f", 3.14},
		{"Bool", Bool("b", true), "b", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.attr.Key() != tt.wantKey {
				t.Errorf("key = %q, want %q", tt.attr.Key(), tt.wantKey)
			}
			if tt.attr.Value() != tt.wantVal {
				t.Errorf("value = %v, want %v", tt.attr.Value(), tt.wantVal)
			}
		})
	}
}
