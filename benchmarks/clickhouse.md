# ClickHouse Connector Benchmarks

Baseline recorded at change creation.

## Environment
- Go 1.26.3
- ClickHouse 24
- clickhouse-go/v2

## Metrics

| Operation | Time/op | Alloc/op | Allocs/op |
|-----------|---------|----------|-----------|
| RecordEvent | TBD | TBD | TBD |
| Flush | TBD | TBD | TBD |

## Notes
- Benchmarks require a running ClickHouse instance.
- Run with: `go test -bench=. ./clickhouse/...`
