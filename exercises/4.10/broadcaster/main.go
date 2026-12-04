package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
)

type TodoEvent struct {
	EventID    string    `json:"event_id"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
	Todo       struct {
		ID   int    `json:"id"`
		Text string `json:"text"`
		Done bool   `json:"done"`
	} `json:"todo"`
}

type discordPayload struct {
	Content         string `json:"content"`
	AllowedMentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

type broadcaster struct {
	logOnly bool
	webhook string
	client  *http.Client
	pod     string
}

func parseWebhook(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "discord.com" || u.User != nil ||
		!strings.HasPrefix(u.Path, "/api/webhooks/") || len(strings.Split(strings.TrimPrefix(u.Path, "/api/webhooks/"), "/")) != 2 || u.Fragment != "" {
		return "", fmt.Errorf("invalid Discord webhook configuration")
	}
	q := u.Query()
	q.Set("wait", "true")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// One HTTP attempt per Core NATS delivery. Do not retry 429, 5xx or timeouts:
// Discord may already have accepted a timed-out request and has no deduplication key.
func (b *broadcaster) deliver(ctx context.Context, subject string, data []byte) error {
	var event TodoEvent
	if err := json.Unmarshal(data, &event); err != nil || event.EventID == "" || event.Todo.ID <= 0 || event.Type != subject ||
		(subject != "todos.created" && subject != "todos.updated") || len([]rune(event.Todo.Text)) > 140 {
		return fmt.Errorf("invalid event")
	}
	if b.logOnly {
		log.Printf("subject=%s pod=%s event=%q", subject, b.pod, data)
		return nil
	}
	payload := discordPayload{Content: fmt.Sprintf("%s | Todo #%d: %s | done=%t\nEvent: %s", subject, event.Todo.ID, event.Todo.Text, event.Todo.Done, event.EventID)}
	payload.AllowedMentions.Parse = []string{} // User task text must never trigger mentions.
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("could not encode payload")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.webhook, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("could not prepare webhook request")
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := b.client.Do(req)
	if err != nil {
		// Do not log err: url.Error contains the secret webhook URL.
		log.Printf("event_id=%s subject=%s pod=%s status=unknown reason=transport_error", event.EventID, subject, b.pod)
		return fmt.Errorf("webhook transport failed")
	}
	defer response.Body.Close()
	io.Copy(io.Discard, io.LimitReader(response.Body, 65536))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		log.Printf("event_id=%s subject=%s pod=%s status=failed http_status=%d", event.EventID, subject, b.pod, response.StatusCode)
		return fmt.Errorf("webhook HTTP status %d", response.StatusCode)
	}
	log.Printf("event_id=%s subject=%s pod=%s status=delivered http_status=%d", event.EventID, subject, b.pod, response.StatusCode)
	return nil
}

func main() {
	mode := os.Getenv("BROADCAST_MODE")
	var webhook string
	switch mode {
	case "log":
	case "discord", "":
		var err error
		webhook, err = parseWebhook(os.Getenv("DISCORD_WEBHOOK_URL"))
		if err != nil {
			log.Fatal("DISCORD_WEBHOOK_URL must be a valid Discord incoming webhook URL")
		}
	default:
		log.Fatal("BROADCAST_MODE must be log or discord")
	}
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		log.Fatal("NATS_URL is required")
	}
	queue := os.Getenv("NATS_QUEUE_GROUP")
	if queue == "" {
		queue = "todo-broadcasters"
	}
	pod := os.Getenv("HOSTNAME")
	b := &broadcaster{logOnly: mode == "log", webhook: webhook, pod: pod, client: &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	nc, err := nats.Connect(natsURL, nats.Name("broadcaster-"+pod), nats.Timeout(3*time.Second),
		nats.MaxReconnects(-1), nats.ReconnectWait(time.Second), nats.DrainTimeout(20*time.Second))
	if err != nil {
		log.Fatal("Could not connect to NATS")
	}
	defer nc.Close()
	for _, subject := range []string{"todos.created", "todos.updated"} {
		sub, err := nc.QueueSubscribe(subject, queue, func(msg *nats.Msg) {
			if err := b.deliver(context.Background(), msg.Subject, msg.Data); err != nil {
				log.Printf("delivery failed: %s", err)
			}
		})
		if err != nil {
			log.Fatal("Could not subscribe to NATS")
		}
		if err := sub.SetPendingLimits(256, 1024*1024); err != nil {
			log.Fatal("Could not set subscription limits")
		}
	}
	if err := nc.FlushTimeout(3 * time.Second); err != nil {
		log.Fatal("Could not confirm NATS subscriptions")
	}
	log.Printf("pod=%s queue=%s status=subscribed", pod, queue)
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !nc.IsConnected() {
			http.Error(w, "NATS unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Health server failed")
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	<-ctx.Done()
	if err := nc.Drain(); err != nil {
		log.Print("NATS drain failed")
	}
	deadline := time.Now().Add(25 * time.Second)
	for !nc.IsClosed() && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	server.Shutdown(shutdown)
}
