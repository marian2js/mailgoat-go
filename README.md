# mailgoat-go

[![CI](https://github.com/mailgoatai/mailgoat-go/actions/workflows/ci.yml/badge.svg)](https://github.com/mailgoatai/mailgoat-go/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/mailgoatai/mailgoat-go/branch/main/graph/badge.svg)](https://codecov.io/gh/mailgoatai/mailgoat-go)

Official Go SDK for MailGoat.

## Install

```bash
go get github.com/mailgoatai/mailgoat-go
```

## Quick Start

```go
package main

import (
    "context"
    "log"

    "github.com/mailgoatai/mailgoat-go"
)

func main() {
    client := mailgoat.NewClient("https://postal.example.com", "your-api-key")

    res, err := client.Send(context.Background(), &mailgoat.Message{
        To:      []string{"user@example.com"},
        Subject: "Hello from Go",
        Body:    "This is a test message.",
    })
    if err != nil {
        log.Fatal(err)
    }

    log.Printf("Message ID: %s", res.MessageID)
}
```

## API

- `Send(ctx, msg) (*SendResult, error)`
- `Read(ctx, messageID) (*Message, error)`
- `BatchSend(ctx, messages) (*BatchResult, error)`

## Error Types

- `*mailgoat.NetworkError`
- `*mailgoat.AuthError`
- `*mailgoat.RateLimitError`
- `*mailgoat.APIError`

Use `errors.As` to branch on error type.

## Integration Test

```bash
export MAILGOAT_TEST_SERVER="https://postal.example.com"
export MAILGOAT_TEST_API_KEY="..."
export MAILGOAT_TEST_TO="recipient@example.com"
go test -v ./...
```

## Development

```bash
go test ./...
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```
