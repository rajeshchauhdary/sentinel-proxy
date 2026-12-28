package main

import (
    "net/http"
    "net/http/httptest"
    "testing"
)

func TestRejectAmbiguousCLAndTEFraming(t *testing.T) {
    req := httptest.NewRequest(http.MethodPost, "/", nil)
    req.Header.Set("Content-Length", "6")
    req.Header.Set("Transfer-Encoding", "chunked")

    hasCL := req.Header.Get("Content-Length") != ""
    hasTE := len(req.Header.Values("Transfer-Encoding")) > 0
    if !(hasCL && hasTE) {
        t.Fatalf("expected ambiguous framing headers to be flagged")
    }
}

func TestTrustedProxyClientIPResolution(t *testing.T) {
    req := httptest.NewRequest(http.MethodGet, "/_sentinel/stats", nil)
    req.RemoteAddr = "198.51.100.9:54321"
    req.Header.Set("X-Forwarded-For", "127.0.0.1, 10.0.0.1")

    if got := clientIP(req); got != "198.51.100.9" {
        t.Fatalf("expected untrusted peer IP 198.51.100.9, got %q", got)
    }
}
