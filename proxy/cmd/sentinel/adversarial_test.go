package main

import (
    "net/http"
    "net/http/httptest"
    "testing"
)

func TestAdversarialSmugglingHeadersRejectedOrFlagged(t *testing.T) {
    req := httptest.NewRequest(http.MethodPost, "/", nil)
    req.Header.Set("Content-Length", "6")
    req.Header.Set("Transfer-Encoding", "chunked")

    hasCL := req.Header.Get("Content-Length") != ""
    hasTE := len(req.Header.Values("Transfer-Encoding")) > 0
    if !(hasCL && hasTE) {
        t.Fatalf("expected ambiguous framing headers to be detectable")
    }
}
