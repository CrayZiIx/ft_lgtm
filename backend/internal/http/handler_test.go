package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidation(t *testing.T) {
	mux := NewMux(nil)
	cases := []struct {
		name, body, contentType string
		status                  int
	}{
		{"bad JSON", "{bad", "application/json", 400},
		{"empty", "{\"code\":\"\"}", "application/json", 400},
		{"unknown field", "{\"code\":\"x\",\"extra\":1}", "application/json", 400},
		{"two objects", "{\"code\":\"x\"} {}", "application/json", 400},
		{"wrong media type", "{\"code\":\"x\"}", "application/jsonfoo", 415},
		{"large source", "{\"code\":\"" + strings.Repeat("x", 65537) + "\"}", "application/json", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/execute", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d, body %s", w.Code, w.Body.String())
			}
		})
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Code != 204 {
		t.Fatalf("health: %d", w.Code)
	}
}
