package main

import (
	"context"
	"log"

	"github.com/mailgoatai/mailgoat-go"
)

func main() {
	client := mailgoat.NewClient("https://postal.example.com", "your-api-key")
	messages := []*mailgoat.Message{
		{To: []string{"a@example.com"}, Subject: "Hello A", Body: "Body A"},
		{To: []string{"b@example.com"}, Subject: "Hello B", Body: "Body B"},
	}

	result, err := client.BatchSend(context.Background(), messages)
	if err != nil {
		log.Printf("batch finished with failures: %v", err)
	}

	log.Printf("total=%d successful=%d failed=%d", result.Total, result.Successful, result.Failed)
}
