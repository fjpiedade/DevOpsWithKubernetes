package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// Opt-in: requires DB_* variables and NATS_TEST_URL. Creates one synthetic task
// and leaves it completed. It never removes or changes existing tasks.
func TestDatabaseEvents(t *testing.T) {
	if os.Getenv("TEST_DATABASE") != "1" {
		t.Skip("set TEST_DATABASE=1 and DB_* for database integration")
	}
	db, err := connectDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	nc, err := nats.Connect(os.Getenv("NATS_TEST_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	previous := eventConnection
	eventConnection = nc
	defer func() { eventConnection = previous }()
	created, err := nc.SubscribeSync("todos.created")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := nc.SubscribeSync("todos.updated")
	if err != nil {
		t.Fatal(err)
	}
	if err = nc.FlushTimeout(time.Second); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	createTodo(db, response, httptest.NewRequest("POST", "/todos", strings.NewReader(`{"text":"Exercise 4.6 PostgreSQL and NATS integration"}`)))
	if response.Code != 201 {
		t.Fatalf("create: %d", response.Code)
	}
	var todo Todo
	if err = json.Unmarshal(response.Body.Bytes(), &todo); err != nil {
		t.Fatal(err)
	}
	msg, err := created.NextMsg(2 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var event TodoEvent
	if err = json.Unmarshal(msg.Data, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "todos.created" || event.Todo != todo {
		t.Fatal("wrong created event")
	}
	response = httptest.NewRecorder()
	path := "/todos/" + jsonNumber(todo.ID)
	updateTodoHandler(db)(response, httptest.NewRequest("PUT", path, strings.NewReader(`{"done":true}`)))
	if response.Code != 200 {
		t.Fatalf("update: %d", response.Code)
	}
	msg, err = updated.NextMsg(2 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(msg.Data, &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "todos.updated" || event.Todo.ID != todo.ID || !event.Todo.Done {
		t.Fatal("wrong updated event")
	}
	response = httptest.NewRecorder()
	updateTodoHandler(db)(response, httptest.NewRequest("PUT", path, strings.NewReader(`{"done":"invalid"}`)))
	if response.Code != 400 {
		t.Fatal("invalid body accepted")
	}
	if _, err = updated.NextMsg(200 * time.Millisecond); err != nats.ErrTimeout {
		t.Fatal("invalid update published an event")
	}
	var done bool
	if err = db.QueryRow("SELECT done FROM todos WHERE id=$1", todo.ID).Scan(&done); err != nil || !done {
		t.Fatal("completion not persisted")
	}
	t.Logf("Todo %d created and completed; exactly one event per operation; invalid update emitted none", todo.ID)
}

func jsonNumber(id int) string { b, _ := json.Marshal(id); return string(b) }
