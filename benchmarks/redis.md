# Redis Connector Benchmarks

Baseline recorded at change creation.

## Environment
- Go 1.26.3
- Redis 7
- go-redis/v9

## Metrics

| Operation | Time/op | Alloc/op | Allocs/op |
|-----------|---------|----------|-----------|
| GetOrSet | TBD | TBD | TBD |
| Incr | TBD | TBD | TBD |
| Publish | TBD | TBD | TBD |

## Notes
- Benchmarks require a running Redis instance.
- Run with: `go test -bench=. ./redis/...`
