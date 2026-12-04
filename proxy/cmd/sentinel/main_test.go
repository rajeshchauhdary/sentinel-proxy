package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiterBurstAndRefill(t *testing.T) {
	limiter := newRateLimiter(60, 2) // 1 token/sec, burst 2

	if !limiter.allow("127.0.0.1") {
		t.Fatal("expected first burst request to be allowed")
	}
	if !limiter.allow("127.0.0.1") {
		t.Fatal("expected second burst request to be allowed")
	}
	if limiter.allow("127.0.0.1") {
		t.Fatal("expected third immediate request to be rate-limited")
	}

	time.Sleep(1100 * time.Millisecond)

	if !limiter.allow("127.0.0.1") {
		t.Fatal("expected token refill after ~1.1s")
	}
}

func TestMethodAllowlist(t *testing.T) {
	allowed := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions}
	for _, m := range allowed {
		if !isAllowedMethod(m) {
			t.Errorf("expected method %s to be allowed", m)
		}
	}

	disallowed := []string{http.MethodTrace, "PROPFIND"}
	for _, m := range disallowed {
		if isAllowedMethod(m) {
			t.Errorf("expected method %s to be rejected", m)
		}
	}
}

func TestBlockedPathsAndThreatPatterns(t *testing.T) {
	blockedPaths := []string{"/admin", "/admin/users", "/.env", "/.git/config", "/wp-admin"}
	for _, p := range blockedPaths {
		if !isBlockedPath(p) {
			t.Errorf("expected path %s to be blocked", p)
		}
	}

	threatURLs := []string{
		"http://localhost:8080/health?q=<script>alert(1)</script>",
		"http://localhost:8080/etc/passwd",
		"http://localhost:8080/search?q=1+union+select+1,2",
	}
	for _, raw := range threatURLs {
		req := httptest.NewRequest(http.MethodGet, raw, nil)
		req.RequestURI = raw
		if !hasThreatPattern(req) {
			t.Errorf("expected threat pattern in %s to be detected", raw)
		}
	}

	safeReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/health?page=1", nil)
	safeReq.RequestURI = "/health?page=1"
	if hasThreatPattern(safeReq) {
		t.Error("did not expect clean /health?page=1 request to trigger threat pattern")
	}
}

func TestBlockedUserAgentAndIPBlocklist(t *testing.T) {
	scannerReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/health", nil)
	scannerReq.Header.Set("User-Agent", "sqlmap/1.7.8#stable")
	if !hasBlockedUserAgent(scannerReq) {
		t.Error("expected sqlmap User-Agent to be blocked")
	}

	normalReq := httptest.NewRequest(http.MethodGet, "http://localhost:8080/health", nil)
	normalReq.Header.Set("User-Agent", "curl/8.5.0")
	if hasBlockedUserAgent(normalReq) {
		t.Error("did not expect normal curl User-Agent to be blocked")
	}

	bl := newIPBlocklist("::1, 192.168.1.10")
	if !bl.isBlocked("::1") || !bl.isBlocked("192.168.1.10") {
		t.Error("expected configured IPs to be in blocklist")
	}
	if bl.isBlocked("127.0.0.1") {
		t.Error("did not expect unlisted IP to be blocked")
	}
}

func TestBackendPoolFailover(t *testing.T) {
	stats := &statsTracker{}
	pool, err := newBackendPool("http://localhost:8081,http://localhost:8082", stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}

	pool.backends[0].healthy.Store(false)
	pool.backends[1].healthy.Store(true)

	next := pool.nextHealthy()
	if next == nil || next.rawURL != "http://localhost:8082" {
		t.Fatalf("expected failover to http://localhost:8082, got %v", next)
	}

	pool.backends[1].healthy.Store(false)
	if pool.nextHealthy() != nil {
		t.Fatal("expected nil when all backends are unhealthy")
	}
}