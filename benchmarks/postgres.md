# PostgreSQL Connector Benchmarks

Baseline recorded at change creation.

## Environment
- Go 1.26.4
- PostgreSQL 16
- pgx/v5 + sqlx

## Metrics

| Operation | Time/op | Alloc/op | Allocs/op |
|-----------|---------|----------|-----------|
| ExecContext | TBD | TBD | TBD |
| QueryContext | TBD | TBD | TBD |

## Notes
- Benchmarks require a running PostgreSQL instance.
- Run with: `go test -bench=. ./postgres/...`
