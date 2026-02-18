package mailgoat

import (
	"context"
	"os"
	"testing"
)

func requireEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Skipf("missing env var: %s", name)
	}
	return value
}

func TestIntegrationSendAndRead(t *testing.T) {
	server := requireEnv(t, "MAILGOAT_TEST_SERVER")
	apiKey := requireEnv(t, "MAILGOAT_TEST_API_KEY")
	to := requireEnv(t, "MAILGOAT_TEST_TO")

	client := NewClient(server, apiKey)
	ctx := context.Background()

	sendRes, err := client.Send(ctx, &Message{
		To:      []string{to},
		Subject: "MailGoat Go integration",
		Body:    "Integration test message",
	})
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}

	msg, err := client.Read(ctx, sendRes.MessageID)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if msg.ID == "" && msg.MessageID == "" {
		t.Fatal("expected message id in response")
	}
}
