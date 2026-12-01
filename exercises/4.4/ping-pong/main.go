package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	_ "github.com/lib/pq"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

type database struct {
	mu sync.RWMutex
	db *sql.DB
}

func (d *database) set(db *sql.DB) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.db = db
}

func (d *database) get() *sql.DB {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.db
}

func connectDB() (*sql.DB, error) {
	host := env("DB_HOST", "postgres")
	port := env("DB_PORT", "5432")
	user := env("DB_USER", "pingpong")
	password := env("DB_PASSWORD", "pingpong123")
	dbName := env("DB_NAME", "pingpong")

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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS pingpong_counter (
			id INTEGER PRIMARY KEY,
			count BIGINT NOT NULL
		)
	`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("could not create counter table: %w", err)
	}

	_, err = db.Exec(`
		INSERT INTO pingpong_counter (id, count)
		VALUES (1, 0)
		ON CONFLICT (id) DO NOTHING
	`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("could not initialize counter: %w", err)
	}

	return db, nil
}

func main() {
	port := env("PORT", "9901")
	database := &database{}

	// Retry PostgreSQL connection in the background.
	go func() {
		for {
			if database.get() == nil {
				db, err := connectDB()
				if err != nil {
					log.Printf("Waiting for PostgreSQL: %v", err)
				} else {
					database.set(db)
					log.Println("Connected to PostgreSQL")
				}
			} else {
				db := database.get()
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				err := db.PingContext(ctx)
				cancel()

				if err != nil {
					log.Printf("PostgreSQL connection lost: %v", err)
					database.set(nil)
					db.Close()
				}
			}

			time.Sleep(2 * time.Second)
		}
	}()

	http.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "OK")
	})

	http.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		db := database.get()
		if db == nil {
			http.Error(w, "PostgreSQL is not available", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "PostgreSQL is not available", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "Ready")
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		db := database.get()
		if db == nil {
			http.Error(w, "PostgreSQL is not available", http.StatusServiceUnavailable)
			return
		}

		var counter int64
		err := db.QueryRow(`
			UPDATE pingpong_counter
			SET count = count + 1
			WHERE id = 1
			RETURNING count
		`).Scan(&counter)

		if err != nil {
			log.Printf("Could not increment counter: %v", err)
			http.Error(w, "Could not increment counter", http.StatusServiceUnavailable)
			return
		}

		fmt.Fprintf(w, "pong %d\n", counter)
	})

	http.HandleFunc("/pings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		db := database.get()
		if db == nil {
			http.Error(w, "PostgreSQL is not available", http.StatusServiceUnavailable)
			return
		}

		var counter int64
		err := db.QueryRow(`
			SELECT count
			FROM pingpong_counter
			WHERE id = 1
		`).Scan(&counter)

		if err != nil {
			log.Printf("Could not read counter: %v", err)
			http.Error(w, "Could not read counter", http.StatusServiceUnavailable)
			return
		}

		fmt.Fprintln(w, counter)
	})

	log.Printf("Ping-pong server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
