// Command nats-pubsub demonstrates JetStream publish/subscribe with the NATS connector.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/katana-studio/go-commons-libs/nats"
	"github.com/katana-studio/go-commons-libs/observability"
)

func main() {
	ctx := context.Background()
	client, err := nats.New(ctx, nats.Config{
		URL: "nats://localhost:4222",
	}, observability.NoOp())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = client.Shutdown(ctx) }()

	if err := client.Publish(ctx, "orders.created", []byte(`{"id":1}`)); err != nil {
		log.Fatal(err)
	}
	fmt.Println("published")
}
