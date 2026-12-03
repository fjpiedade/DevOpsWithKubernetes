package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "github.com/lib/pq"
	"github.com/nats-io/nats.go"
)

var isHealthy atomic.Bool

type Todo struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type CreateTodoRequest struct {
	Text string `json:"text"`
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}

	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}

	return r.ResponseWriter.Write(b)
}

func env(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s environment variable is required", key)
	}
	return value
}

func connectDB() (*sql.DB, error) {
	host := env("DB_HOST")
	port := env("DB_PORT")
	user := env("DB_USER")
	password := env("DB_PASSWORD")
	dbName := env("DB_NAME")

	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + dbName,
		RawQuery: "sslmode=disable",
	}

	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	for {
		if err := db.PingContext(ctx); err == nil {
			log.Println("Connected to PostgreSQL")
			break
		}

		if ctx.Err() != nil {
			db.Close()
			return nil, fmt.Errorf("could not connect to PostgreSQL: %w", ctx.Err())
		}

		log.Println("Waiting for PostgreSQL...")
		time.Sleep(2 * time.Second)
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS todos (
			id SERIAL PRIMARY KEY,
			text VARCHAR(140) NOT NULL
		)
	`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("could not create todos table: %w", err)
	}

	_, err = db.Exec(`ALTER TABLE todos ADD COLUMN IF NOT EXISTS done BOOLEAN NOT NULL DEFAULT FALSE`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("could not migrate todos table: %w", err)
	}

	return db, nil
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		recorder := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		next.ServeHTTP(recorder, r)

		log.Printf(
			"%s %s | status=%d | duration=%s",
			r.Method,
			r.URL.Path,
			recorder.status,
			time.Since(start),
		)
	})
}

func todosHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			getTodos(db, w, r)

		case http.MethodPost:
			createTodo(db, w, r)

		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func getTodos(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	rows, err := db.QueryContext(r.Context(), `
		SELECT id, text, done
		FROM todos
		ORDER BY id
	`)
	if err != nil {
		log.Printf("Could not retrieve todos: %v", err)
		http.Error(w, "Could not retrieve todos", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	todos := make([]Todo, 0)

	for rows.Next() {
		var todo Todo

		if err := rows.Scan(&todo.ID, &todo.Text, &todo.Done); err != nil {
			log.Printf("Could not scan todo: %v", err)
			http.Error(w, "Could not retrieve todos", http.StatusInternalServerError)
			return
		}

		todos = append(todos, todo)
	}

	if err := rows.Err(); err != nil {
		log.Printf("Error reading todos: %v", err)
		http.Error(w, "Could not retrieve todos", http.StatusInternalServerError)
		return
	}

	log.Printf("GET /todos | returned=%d", len(todos))

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(todos); err != nil {
		log.Printf("Failed to encode todos: %v", err)
	}
}

func createTodo(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	r.Body = http.MaxBytesReader(w, r.Body, 1024)

	var request CreateTodoRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		log.Printf("Todo rejected: invalid JSON body: %v", err)
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	text := strings.TrimSpace(request.Text)
	length := len([]rune(text))

	log.Printf("Todo received: text=%q | length=%d", text, length)

	if text == "" {
		log.Printf("Todo rejected: empty text")
		http.Error(w, "Todo text cannot be empty", http.StatusBadRequest)
		return
	}

	if length > 140 {
		log.Printf(
			"Todo rejected: text exceeds 140 characters | length=%d",
			length,
		)
		http.Error(w, "Todo text cannot exceed 140 characters", http.StatusBadRequest)
		return
	}

	var todo Todo

	err := db.QueryRowContext(r.Context(), `
		INSERT INTO todos (text)
		VALUES ($1)
		RETURNING id, text, done
	`, text).Scan(&todo.ID, &todo.Text, &todo.Done)

	if err != nil {
		log.Printf("Could not create todo: %v", err)
		http.Error(w, "Could not create todo", http.StatusInternalServerError)
		return
	}

	publishTodoEvent("todos.created", todo)

	log.Printf("Todo accepted: id=%d | text=%q", todo.ID, todo.Text)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(todo); err != nil {
		log.Printf("Failed to encode created todo: %v", err)
	}
}

// updateTodoHandler changes only completion state; text and identity are preserved.
func updateTodoHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.Header().Set("Allow", "PUT")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/todos/"))
		if err != nil || id <= 0 {
			http.Error(w, "Invalid todo ID", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		var request struct {
			Done *bool `json:"done"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil || request.Done == nil {
			http.Error(w, "A boolean done field is required", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			http.Error(w, "Expected a single JSON object", http.StatusBadRequest)
			return
		}
		var todo Todo
		err = db.QueryRowContext(r.Context(), `
			UPDATE todos SET done = $1 WHERE id = $2 RETURNING id, text, done
		`, *request.Done, id).Scan(&todo.ID, &todo.Text, &todo.Done)
		if err == sql.ErrNoRows {
			http.Error(w, "Todo not found", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("Could not update todo: %v", err)
			http.Error(w, "Could not update todo", http.StatusInternalServerError)
			return
		}
		publishTodoEvent("todos.updated", todo)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(todo); err != nil {
			log.Printf("Failed to encode updated todo: %v", err)
		}
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if !isHealthy.Load() {
		http.Error(w, `{"status":"unhealthy"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, `{"status":"ok"}`)
}

func readinessHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			http.Error(w, `{"status":"database unavailable"}`, http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, `{"status":"ok"}`)
	}
}

func breakHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	isHealthy.Store(false)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, `{"status":"unhealthy","message":"Application failure simulated"}`)
}

func main() {
	port := env("PORT")

	db, err := connectDB()
	if err != nil {
		log.Fatalf("Database initialization failed: %v", err)
	}
	defer db.Close()

	eventConnection, err = nats.Connect(env("NATS_URL"), nats.Name("todo-backend"),
		nats.Timeout(3*time.Second), nats.MaxReconnects(-1), nats.ReconnectWait(time.Second),
		nats.RetryOnFailedConnect(true), nats.ReconnectBufSize(0))
	if err != nil {
		log.Fatal("Could not initialize NATS connection")
	}
	defer eventConnection.Close()

	isHealthy.Store(true)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthHandler)
	mux.HandleFunc("/readyz", readinessHandler(db))
	mux.HandleFunc("/break", breakHandler)
	mux.HandleFunc("/todos", todosHandler(db))
	mux.HandleFunc("/todos/", updateTodoHandler(db))

	log.Printf("Todo backend listening on port %s", port)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
