package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func TestPublishTodoEvent(t *testing.T) {
	address := os.Getenv("NATS_TEST_URL")
	if address == "" {
		t.Skip("set NATS_TEST_URL for publisher integration")
	}
	nc, err := nats.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	previous := eventConnection
	eventConnection = nc
	defer func() { eventConnection = previous }()
	subject := fmt.Sprintf("test.publisher.%d", time.Now().UnixNano())
	subscription, err := nc.SubscribeSync(subject)
	if err != nil {
		t.Fatal(err)
	}
	if err = nc.FlushTimeout(time.Second); err != nil {
		t.Fatal(err)
	}
	todo := Todo{ID: 99, Text: "Keep completion state", Done: true}
	ids := map[string]bool{}
	for i := 0; i < 2; i++ {
		publishTodoEvent(subject, todo)
		msg, err := subscription.NextMsg(2 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var event TodoEvent
		if err = json.Unmarshal(msg.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Type != subject || event.Todo != todo || len(event.EventID) != 32 || event.OccurredAt.IsZero() {
			t.Fatalf("invalid event %+v", event)
		}
		if ids[event.EventID] {
			t.Fatal("event IDs reused")
		}
		ids[event.EventID] = true
	}
}
