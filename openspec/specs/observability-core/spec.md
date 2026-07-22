# observability-core Specification

## Purpose
TBD - created by archiving change fix-adoption-blockers. Update Purpose after archive.
## Requirements
### Requirement: Exported Noop Span
The `observability` package SHALL export a `NoopSpan` type implementing `Span`, so connector
packages do not duplicate private noop span implementations.

#### Scenario: Shared noop
- **WHEN** a package needs a span that does nothing
- **THEN** it SHALL use `observability.NoopSpan` instead of a private duplicate

