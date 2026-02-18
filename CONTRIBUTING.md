# Contributing

## Prerequisites

- Go 1.20+
- `golangci-lint` (optional, CI runs it)

## Setup

```bash
go mod tidy
go test ./...
```

## Quality Gates

```bash
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
golangci-lint run
```

## Pull Requests

- Keep changes scoped.
- Include tests for behavior changes.
- Update docs/examples for new public APIs.
