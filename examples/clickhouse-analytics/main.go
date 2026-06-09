package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/katana-studio/go-commons-libs/clickhouse"
	"github.com/katana-studio/go-commons-libs/observability"
)

func main() {
	ctx := context.Background()
	store, err := clickhouse.New(ctx, clickhouse.Config{
		Addr: "localhost:9000",
	}, observability.NoOp())
	if err != nil {
		log.Fatal(err)
	}
	defer store.Shutdown(ctx)

	if err := store.RecordEvent(ctx, clickhouse.Event{
		Timestamp: time.Now(),
		Name:      "page_view",
		Payload:   map[string]any{"path": "/home"},
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Println("event recorded")
}
