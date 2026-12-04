package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpdateTodoRejectsInvalidRequests(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"wrong method", "POST", "/todos/1", `{"done":true}`, 405},
		{"invalid id", "PUT", "/todos/nope", `{"done":true}`, 400},
		{"zero id", "PUT", "/todos/0", `{"done":true}`, 400},
		{"nested path", "PUT", "/todos/1/extra", `{"done":true}`, 400},
		{"missing done", "PUT", "/todos/1", `{}`, 400},
		{"null done", "PUT", "/todos/1", `{"done":null}`, 400},
		{"wrong type", "PUT", "/todos/1", `{"done":"true"}`, 400},
		{"unknown field", "PUT", "/todos/1", `{"done":true,"text":"changed"}`, 400},
		{"multiple objects", "PUT", "/todos/1", `{"done":true}{"done":false}`, 400},
		{"malformed json", "PUT", "/todos/1", `{"done":`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			updateTodoHandler(nil)(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}
