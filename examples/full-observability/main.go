// Command full-observability demonstrates wiring all telemetry signals through the goobservability adapter.
package main

import (
	"context"
	"fmt"

	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/katana-studio/go-commons-libs/observability/adapters/goobservability"
)

func main() {
	ctx := context.Background()

	// Use the go-observability adapter for production telemetry
	adapter, err := goobservability.New(goobservability.Config{
		ServiceName: "example-service",
		Environment: "production",
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = adapter.Shutdown(ctx) }()

	adapter.Logger.Info(ctx, "service starting", observability.String("version", "0.1.0"))
	fmt.Println("observability configured")
}
