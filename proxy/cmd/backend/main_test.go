package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBackendHealthAndEcho(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("backend-ok"))
	})

	reqHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
	recHealth := httptest.NewRecorder()
	mux.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("expected 200 for /health, got %d", recHealth.Code)
	}

	reqRoot := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	recRoot := httptest.NewRecorder()
	mux.ServeHTTP(recRoot, reqRoot)
	if recRoot.Code != http.StatusOK || recRoot.Body.String() != "backend-ok" {
		t.Fatalf("unexpected root response: %d %q", recRoot.Code, recRoot.Body.String())
	}
}
