package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func eventData(id string) []byte {
	return []byte(fmt.Sprintf(`{"event_id":%q,"type":"todos.created","todo":{"id":1,"text":"Test @everyone","done":false}}`, id))
}

func TestDiscordPayload(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("wrong request format")
		}
		var p discordPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		if !strings.Contains(p.Content, "todos.created | Todo #1") || !strings.Contains(p.Content, "Event: test-event") {
			t.Errorf("unexpected content %q", p.Content)
		}
		if p.AllowedMentions.Parse == nil || len(p.AllowedMentions.Parse) != 0 {
			t.Error("mentions must be explicitly disabled")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	b := broadcaster{webhook: server.URL, client: server.Client(), pod: "test"}
	if err := b.deliver(context.Background(), "todos.created", eventData("test-event")); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("got %d requests", calls)
	}
}

func TestNoRetryOnWebhookFailure(t *testing.T) {
	for _, code := range []int{429, 500, 502} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(code) }))
			defer server.Close()
			b := broadcaster{webhook: server.URL, client: server.Client()}
			if err := b.deliver(context.Background(), "todos.created", eventData("failed")); err == nil {
				t.Fatal("expected failure")
			}
			if calls != 1 {
				t.Fatalf("unexpected retry: %d attempts", calls)
			}
		})
	}
}

func TestInvalidEventDoesNotCallWebhook(t *testing.T) {
	b := broadcaster{}
	for _, data := range []string{`invalid`, `{}`, `{"event_id":"a","type":"todos.updated","todo":{"id":1}}`} {
		if err := b.deliver(context.Background(), "todos.created", []byte(data)); err == nil {
			t.Fatal("accepted invalid event")
		}
	}
}

func TestWebhookURL(t *testing.T) {
	u, err := parseWebhook("https://discord.com/api/webhooks/123/fake-token")
	if err != nil || !strings.HasSuffix(u, "?wait=true") {
		t.Fatal("expected confirmation mode")
	}
	for _, s := range []string{"", "http://discord.com/api/webhooks/123/token", "https://attacker.example/api/webhooks/123/token"} {
		if _, err := parseWebhook(s); err == nil {
			t.Fatal("accepted invalid webhook")
		}
	}
}

type failedTransport struct{}

func (failedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("transport failed")
}
func TestTransportErrorDoesNotExposeSecret(t *testing.T) {
	b := broadcaster{webhook: "https://discord.com/api/webhooks/123/SECRET", client: &http.Client{Transport: failedTransport{}}}
	err := b.deliver(context.Background(), "todos.created", eventData("transport"))
	if err == nil || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "https:") {
		t.Fatalf("unsafe error: %v", err)
	}
}

// Real Core NATS queue balancing against a local port-forward. Unique subjects
// ensure the test never reaches the production Discord subscribers.
func TestSixSubscribers(t *testing.T) {
	natsURL := os.Getenv("NATS_TEST_URL")
	if natsURL == "" {
		t.Skip("set NATS_TEST_URL to run real NATS integration")
	}
	var mu sync.Mutex
	seen := map[string]int{}
	workers := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var p discordPayload
		json.Unmarshal(body, &p)
		mu.Lock()
		seen[p.Content]++
		mu.Unlock()
		w.WriteHeader(200)
	}))
	defer server.Close()
	subject := fmt.Sprintf("test.%d.created", time.Now().UnixNano())
	for i := 0; i < 6; i++ {
		nc, err := nats.Connect(natsURL)
		if err != nil {
			t.Fatal(err)
		}
		defer nc.Close()
		worker := fmt.Sprint(i)
		b := &broadcaster{webhook: server.URL, client: server.Client(), pod: worker}
		_, err = nc.QueueSubscribe(subject, "todo-broadcasters", func(msg *nats.Msg) {
			if err := b.deliver(context.Background(), "todos.created", msg.Data); err != nil {
				t.Error(err)
			}
			mu.Lock()
			workers[worker] = true
			mu.Unlock()
		})
		if err != nil {
			t.Fatal(err)
		}
		if err = nc.FlushTimeout(time.Second); err != nil {
			t.Fatal(err)
		}
	}
	publisher, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	for i := 0; i < 60; i++ {
		if err = publisher.Publish(subject, eventData(fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	if err = publisher.FlushTimeout(time.Second); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		count := len(seen)
		mu.Unlock()
		if count == 60 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 60 {
		t.Fatalf("received %d of 60", len(seen))
	}
	for _, count := range seen {
		if count != 1 {
			t.Fatal("duplicate webhook request")
		}
	}
	t.Logf("60 events delivered once each across %d workers", len(workers))
}
