package main

import (
	"context"
	"log"

	"github.com/mailgoatai/mailgoat-go"
)

func main() {
	client := mailgoat.NewClient("https://postal.example.com", "your-api-key")
	result, err := client.Send(context.Background(), &mailgoat.Message{
		To:      []string{"user@example.com"},
		Subject: "Hello from Go",
		Body:    "This message was sent with mailgoat-go.",
	})
	if err != nil {
		log.Fatalf("send failed: %v", err)
	}

	log.Printf("Message ID: %s", result.MessageID)
}
