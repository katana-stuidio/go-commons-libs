# NATS Connector Benchmarks

Baseline recorded at change creation.

## Environment
- Go 1.26.4
- NATS Server 2
- nats.go

## Metrics

| Operation | Time/op | Alloc/op | Allocs/op |
|-----------|---------|----------|-----------|
| Publish | TBD | TBD | TBD |

## Notes
- Benchmarks require a running NATS server.
- Run with: `go test -bench=. ./nats/...`
