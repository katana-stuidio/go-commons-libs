// Command redis-cache demonstrates the cache-aside pattern with the Redis connector.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/katana-studio/go-commons-libs/redis"
)

func main() {
	ctx := context.Background()
	client, err := redis.New(ctx, redis.Config{
		Addr: "localhost:6379",
	}, observability.NoOp())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = client.Shutdown(ctx) }()

	val, err := client.GetOrSet(ctx, "key", time.Minute, func(ctx context.Context) (string, error) {
		return "computed", nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("value:", val)
}
