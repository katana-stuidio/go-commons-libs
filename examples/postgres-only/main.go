// Command postgres-only demonstrates the standalone PostgreSQL connector.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/katana-studio/go-commons-libs/postgres"
)

func main() {
	ctx := context.Background()
	db, err := postgres.New(ctx, postgres.Config{
		DSN: "postgres://user:pass@localhost/db",
	}, observability.NoOp())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Shutdown(ctx) }()

	if err := db.HealthCheck(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Println("postgres connected")
}
