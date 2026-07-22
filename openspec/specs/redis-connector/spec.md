# redis-connector Specification

## Purpose
TBD - created by archiving change fix-adoption-blockers. Update Purpose after archive.
## Requirements
### Requirement: TLS Support
`Config` SHALL expose `TLSConfig *tls.Config`, forwarded to the underlying go-redis client.

#### Scenario: TLS configuration forwarded
- **WHEN** `New` is called with a non-nil `TLSConfig`
- **THEN** the underlying client SHALL use TLS for its connections

### Requirement: Fail-Fast Construction
`New` SHALL verify connectivity with `Ping(ctx)` and return an error when the server is
unreachable, honoring context cancellation.

#### Scenario: Unreachable server
- **WHEN** `New` is called with an address where no server listens
- **THEN** `New` SHALL return a non-nil error and no usable client

#### Scenario: Reachable server
- **WHEN** `New` is called against a running server
- **THEN** `New` SHALL return a ready client

