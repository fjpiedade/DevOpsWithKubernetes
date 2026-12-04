package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"time"

	"github.com/nats-io/nats.go"
)

var eventConnection *nats.Conn

type TodoEvent struct {
	EventID    string    `json:"event_id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
	Todo       Todo      `json:"todo"`
}

// Core NATS notifications are best-effort, after the database write succeeds.
// Never retry a database operation or an ambiguous publish just for a notification.
func publishTodoEvent(subject string, todo Todo) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		log.Print("event dropped: could not generate event ID")
		return
	}
	event := TodoEvent{hex.EncodeToString(id), subject, time.Now().UTC(), todo}
	data, err := json.Marshal(event)
	if err != nil || eventConnection == nil || !eventConnection.IsConnected() {
		log.Printf("event_id=%s subject=%s todo_id=%d status=dropped reason=nats_unavailable", event.EventID, subject, todo.ID)
		return
	}
	if err := eventConnection.Publish(subject, data); err != nil {
		log.Printf("event_id=%s subject=%s todo_id=%d status=dropped reason=publish_failed", event.EventID, subject, todo.ID)
		return
	}
	if err := eventConnection.FlushTimeout(2 * time.Second); err != nil {
		log.Printf("event_id=%s subject=%s todo_id=%d status=unknown reason=flush_failed", event.EventID, subject, todo.ID)
		return
	}
	log.Printf("event_id=%s subject=%s todo_id=%d status=published", event.EventID, subject, todo.ID)
}
