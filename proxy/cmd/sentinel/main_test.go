package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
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

func TestHandlerEndToEndRoutingAndStats(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Real-IP") == "" {
			t.Error("expected X-Real-IP header to be forwarded to backend")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	handler := buildProxyHandler(pool, newRateLimiter(60, 10), stats, newIPBlocklist(""), nil, nil, 60, 1024)

	// 1. Allowed request -> 200 + security headers
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.RemoteAddr = "127.0.0.1:50001"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Sentinel-Proxy") != "active" {
		t.Error("expected X-Sentinel-Proxy: active response header")
	}

	// 2. Disallowed method -> 405 JSON
	traceReq := httptest.NewRequest(http.MethodTrace, "/health", nil)
	traceReq.RemoteAddr = "127.0.0.1:50001"
	traceRec := httptest.NewRecorder()
	handler.ServeHTTP(traceRec, traceReq)
	if traceRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", traceRec.Code)
	}

	// 3. Stats endpoint -> JSON snapshot
	statsReq := httptest.NewRequest(http.MethodGet, "/_sentinel/stats", nil)
	statsRec := httptest.NewRecorder()
	handler.ServeHTTP(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /_sentinel/stats, got %d", statsRec.Code)
	}

	var snap trafficStats
	if err := json.Unmarshal(statsRec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("failed to decode stats JSON: %v", err)
	}
	if snap.TotalRequests != 2 || snap.Allowed != 1 || snap.Method405 != 1 {
		t.Fatalf("unexpected stats snapshot: %+v", snap)
	}
}

func TestHandlerRateLimitBodyLimitAndAllBackendsDown(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	handler := buildProxyHandler(pool, newRateLimiter(60, 1), stats, newIPBlocklist(""), nil, nil, 60, 8)

	// First request allowed (consumes burst token 1)
	r1 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r1.RemoteAddr = "10.0.0.5:1234"
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, r1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 on first request, got %d", w1.Code)
	}

	// Second immediate request rate-limited -> 429
	r2 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r2.RemoteAddr = "10.0.0.5:1234"
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, r2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on second request, got %d", w2.Code)
	}

	// Oversized body -> 413
	r3 := httptest.NewRequest(http.MethodPost, "/health", bytes.NewBufferString(strings.Repeat("a", 32)))
	r3.RemoteAddr = "10.0.0.6:1234"
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, r3)
	if w3.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on oversized payload, got %d", w3.Code)
	}

	// Mark backend unhealthy -> 503
	pool.backends[0].healthy.Store(false)
	r4 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r4.RemoteAddr = "10.0.0.7:1234"
	w4 := httptest.NewRecorder()
	handler.ServeHTTP(w4, r4)
	if w4.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when all backends unhealthy, got %d", w4.Code)
	}
}

func TestHandler403BlockedCases(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("backend should not receive 403 blocked requests")
	}))
	defer backend.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	handler := buildProxyHandler(pool, newRateLimiter(600, 100), stats, newIPBlocklist("203.0.113.50"), nil, nil, 600, 1024)

	cases := []struct {
		name       string
		target     string
		remoteAddr string
		userAgent  string
	}{
		{
			name:       "blocked sensitive path",
			target:     "/.env",
			remoteAddr: "127.0.0.1:50010",
			userAgent:  "curl/8.5.0",
		},
		{
			name:       "query threat pattern",
			target:     "/search?q=<script>alert(1)</script>",
			remoteAddr: "127.0.0.1:50011",
			userAgent:  "curl/8.5.0",
		},
		{
			name:       "blocked scanner user-agent",
			target:     "/health",
			remoteAddr: "127.0.0.1:50012",
			userAgent:  "sqlmap/1.7",
		},
		{
			name:       "blocklisted IP",
			target:     "/health",
			remoteAddr: "203.0.113.50:50013",
			userAgent:  "curl/8.5.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://localhost:8080"+tc.target, nil)
			req.RequestURI = tc.target
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set("User-Agent", tc.userAgent)

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for %s, got %d", tc.name, rec.Code)
			}

			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("expected JSON error body, got error: %v", err)
			}
			if body["status"] != float64(http.StatusForbidden) {
				t.Fatalf("expected status 403 in JSON payload, got %v", body["status"])
			}
		})
	}

	if got := stats.b403.Load(); got != uint64(len(cases)) {
		t.Fatalf("expected blocked_403 counter to be %d, got %d", len(cases), got)
	}
}

func TestHandlerRedisUnreachableFailsOpen(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	rc := newRedisClient("redis://127.0.0.1:59999/0", 50*time.Millisecond)
	handler := buildProxyHandler(pool, newRateLimiter(60, 5), stats, newIPBlocklist(""), rc, nil, 60, 1024)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.RemoteAddr = "127.0.0.1:50050"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 when Redis is unreachable (fail-open), got %d", rec.Code)
	}
}

func TestHandlerMLAnomalyScoringMonitorAndEnforce(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	mlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"anomaly_score":0.95,"is_anomaly":true}`))
	}))
	defer mlSrv.Close()

	statsMon := &statsTracker{}
	poolMon, err := newBackendPool(backend.URL, statsMon)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlMon := newMLScorer(mlSrv.URL, 200*time.Millisecond, "monitor", 0.8)
	hMon := buildProxyHandler(poolMon, newRateLimiter(600, 100), statsMon, newIPBlocklist(""), nil, mlMon, 600, 1024)

	req1 := httptest.NewRequest(http.MethodGet, "/health", nil)
	req1.RemoteAddr = "127.0.0.1:50060"
	rec1 := httptest.NewRecorder()
	hMon.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 in monitor mode, got %d", rec1.Code)
	}

	statsEnf := &statsTracker{}
	poolEnf, err := newBackendPool(backend.URL, statsEnf)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlEnf := newMLScorer(mlSrv.URL, 200*time.Millisecond, "enforce", 0.8)
	hEnf := buildProxyHandler(poolEnf, newRateLimiter(600, 100), statsEnf, newIPBlocklist(""), nil, mlEnf, 600, 1024)

	req2 := httptest.NewRequest(http.MethodGet, "/health", nil)
	req2.RemoteAddr = "127.0.0.1:50061"
	rec2 := httptest.NewRecorder()
	hEnf.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 in enforce mode, got %d", rec2.Code)
	}
}

func TestHandlerMLUnreachableOrTimeoutFailsOpen(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	// 1. Unreachable ML service -> fail-open (200)
	statsDown := &statsTracker{}
	poolDown, err := newBackendPool(backend.URL, statsDown)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlDown := newMLScorer("http://127.0.0.1:59998", 50*time.Millisecond, "enforce", 0.8)
	hDown := buildProxyHandler(poolDown, newRateLimiter(600, 100), statsDown, newIPBlocklist(""), nil, mlDown, 600, 1024)

	reqDown := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqDown.RemoteAddr = "127.0.0.1:50070"
	recDown := httptest.NewRecorder()
	hDown.ServeHTTP(recDown, reqDown)
	if recDown.Code != http.StatusOK {
		t.Fatalf("expected 200 when ML service is unreachable (fail-open), got %d", recDown.Code)
	}

	// 2. Slow ML service exceeding timeout -> fail-open (200)
	slowML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"anomaly_score":0.99,"is_anomaly":true}`))
	}))
	defer slowML.Close()

	statsSlow := &statsTracker{}
	poolSlow, err := newBackendPool(backend.URL, statsSlow)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlSlow := newMLScorer(slowML.URL, 40*time.Millisecond, "enforce", 0.8)
	hSlow := buildProxyHandler(poolSlow, newRateLimiter(600, 100), statsSlow, newIPBlocklist(""), nil, mlSlow, 600, 1024)

	reqSlow := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqSlow.RemoteAddr = "127.0.0.1:50071"
	recSlow := httptest.NewRecorder()
	hSlow.ServeHTTP(recSlow, reqSlow)
	if recSlow.Code != http.StatusOK {
		t.Fatalf("expected 200 when ML service times out (fail-open), got %d", recSlow.Code)
	}
}

func TestHandlerMLAndRedisStatsCounters(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	mlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"anomaly_score":0.91,"is_anomaly":true}`))
	}))
	defer mlSrv.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	rc := newRedisClient("redis://127.0.0.1:59997/0", 30*time.Millisecond)

	// 1. Monitor mode increments ml_anomalies_monitored and redis_fallbacks
	mlMon := newMLScorer(mlSrv.URL, 200*time.Millisecond, "monitor", 0.8)
	hMon := buildProxyHandler(pool, newRateLimiter(600, 100), stats, newIPBlocklist(""), rc, mlMon, 600, 1024)

	r1 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r1.RemoteAddr = "127.0.0.1:50080"
	w1 := httptest.NewRecorder()
	hMon.ServeHTTP(w1, r1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 in monitor mode, got %d", w1.Code)
	}

	// 2. Enforce mode increments ml_anomalies_blocked
	mlEnf := newMLScorer(mlSrv.URL, 200*time.Millisecond, "enforce", 0.8)
	hEnf := buildProxyHandler(pool, newRateLimiter(600, 100), stats, newIPBlocklist(""), rc, mlEnf, 600, 1024)

	r2 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r2.RemoteAddr = "127.0.0.1:50081"
	w2 := httptest.NewRecorder()
	hEnf.ServeHTTP(w2, r2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 in enforce mode, got %d", w2.Code)
	}

	// 3. Unreachable ML increments ml_errors
	mlDown := newMLScorer("http://127.0.0.1:59996", 30*time.Millisecond, "enforce", 0.8)
	hDown := buildProxyHandler(pool, newRateLimiter(600, 100), stats, newIPBlocklist(""), rc, mlDown, 600, 1024)

	r3 := httptest.NewRequest(http.MethodGet, "/health", nil)
	r3.RemoteAddr = "127.0.0.1:50082"
	w3 := httptest.NewRecorder()
	hDown.ServeHTTP(w3, r3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 when ML is down, got %d", w3.Code)
	}

	snap := stats.snapshot(pool)
	if snap.MLAnomaliesMonitor != 1 {
		t.Fatalf("expected ml_anomalies_monitored=1, got %d", snap.MLAnomaliesMonitor)
	}
	if snap.MLAnomaliesBlocked != 1 {
		t.Fatalf("expected ml_anomalies_blocked=1, got %d", snap.MLAnomaliesBlocked)
	}
	if snap.MLErrors != 1 {
		t.Fatalf("expected ml_errors=1, got %d", snap.MLErrors)
	}
	if snap.RedisFallbacks != 3 {
		t.Fatalf("expected redis_fallbacks=3, got %d", snap.RedisFallbacks)
	}
}

func startMockRESP2Server(t *testing.T, blockedIPs map[string]bool) (addr string, closeFn func()) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen on mock RESP2 port: %v", err)
	}

	var mu sync.Mutex
	counts := make(map[string]int)
	expires := make(map[string]int)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				reader := bufio.NewReader(c)

				for {
					line, readErr := reader.ReadString('\n')
					if readErr != nil {
						if readErr != io.EOF {
							_ = readErr
						}
						return
					}
					line = strings.TrimSuffix(line, "\r\n")
					if !strings.HasPrefix(line, "*") {
						return
					}
					argc, convErr := strconv.Atoi(line[1:])
					if convErr != nil || argc <= 0 {
						return
					}

					args := make([]string, 0, argc)
					for i := 0; i < argc; i++ {
						bulkLenLine, err := reader.ReadString('\n')
						if err != nil {
							return
						}
						bulkLenLine = strings.TrimSuffix(bulkLenLine, "\r\n")
						if !strings.HasPrefix(bulkLenLine, "$") {
							return
						}
						bulkLen, err := strconv.Atoi(bulkLenLine[1:])
						if err != nil || bulkLen < 0 {
							return
						}
						valBuf := make([]byte, bulkLen+2)
						if _, err := io.ReadFull(reader, valBuf); err != nil {
							return
						}
						args = append(args, string(valBuf[:bulkLen]))
					}

					cmd := strings.ToUpper(args[0])
					mu.Lock()
					switch cmd {
					case "EXISTS":
						if len(args) == 2 && blockedIPs[args[1]] {
							_, _ = fmt.Fprint(c, ":1\r\n")
						} else {
							_, _ = fmt.Fprint(c, ":0\r\n")
						}
					case "INCR":
						if len(args) == 2 {
							counts[args[1]]++
							_, _ = fmt.Fprintf(c, ":%d\r\n", counts[args[1]])
						} else {
							_, _ = fmt.Fprint(c, ":0\r\n")
						}
					case "EXPIRE":
						if len(args) == 3 {
							sec, _ := strconv.Atoi(args[2])
							expires[args[1]] = sec
							_, _ = fmt.Fprint(c, ":1\r\n")
						} else {
							_, _ = fmt.Fprint(c, ":0\r\n")
						}
					default:
						_, _ = fmt.Fprint(c, "+OK\r\n")
					}
					mu.Unlock()
				}
			}(conn)
		}
	}()

	return ln.Addr().String(), func() {
		_ = ln.Close()
		<-done
	}
}

func TestHandlerRedisBlockedIPAndRateLimit(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	redisAddr, closeRedis := startMockRESP2Server(t, map[string]bool{
		"sentinel:blocked_ip:198.51.100.25": true,
	})
	defer closeRedis()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	rc := newRedisClient("redis://"+redisAddr+"/0", 150*time.Millisecond)
	handler := buildProxyHandler(pool, newRateLimiter(600, 100), stats, newIPBlocklist(""), rc, nil, 1, 1024)

	// 1. IP blocked dynamically via Redis -> 403
	blockedReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	blockedReq.RemoteAddr = "198.51.100.25:50090"
	blockedRec := httptest.NewRecorder()
	handler.ServeHTTP(blockedRec, blockedReq)
	if blockedRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Redis-blocked IP, got %d", blockedRec.Code)
	}

	// 2. First request from allowed IP with rpm=1 -> 200
	okReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	okReq.RemoteAddr = "198.51.100.26:50091"
	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on first request with Redis rpm=1, got %d", okRec.Code)
	}

	// 3. Second request from same IP exceeds Redis rpm=1 -> 429
	limitedReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	limitedReq.RemoteAddr = "198.51.100.26:50092"
	limitedRec := httptest.NewRecorder()
	handler.ServeHTTP(limitedRec, limitedReq)
	if limitedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on second request with Redis rpm=1, got %d", limitedRec.Code)
	}
}
func TestHandlerMLAnomalyThreshold(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	// 1. Score below threshold (0.45 < 0.70, is_anomaly=false) -> allowed (200)
	lowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"anomaly_score":0.45,"is_anomaly":false}`))
	}))
	defer lowSrv.Close()

	statsLow := &statsTracker{}
	poolLow, err := newBackendPool(backend.URL, statsLow)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlLow := newMLScorer(lowSrv.URL, 200*time.Millisecond, "enforce", 0.70)
	hLow := buildProxyHandler(poolLow, newRateLimiter(600, 100), statsLow, newIPBlocklist(""), nil, mlLow, 600, 1024)

	reqLow := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqLow.RemoteAddr = "127.0.0.1:50100"
	recLow := httptest.NewRecorder()
	hLow.ServeHTTP(recLow, reqLow)
	if recLow.Code != http.StatusOK {
		t.Fatalf("expected 200 when anomaly_score (0.45) is below threshold (0.70), got %d", recLow.Code)
	}

	// 2. Score at threshold (0.70 >= 0.70, is_anomaly=false) -> blocked (403)
	atThresholdSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"anomaly_score":0.70,"is_anomaly":false}`))
	}))
	defer atThresholdSrv.Close()

	statsHigh := &statsTracker{}
	poolHigh, err := newBackendPool(backend.URL, statsHigh)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	mlHigh := newMLScorer(atThresholdSrv.URL, 200*time.Millisecond, "enforce", 0.70)
	hHigh := buildProxyHandler(poolHigh, newRateLimiter(600, 100), statsHigh, newIPBlocklist(""), nil, mlHigh, 600, 1024)

	reqHigh := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqHigh.RemoteAddr = "127.0.0.1:50101"
	recHigh := httptest.NewRecorder()
	hHigh.ServeHTTP(recHigh, reqHigh)
	if recHigh.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when anomaly_score (0.70) meets threshold (0.70), got %d", recHigh.Code)
	}
}
func TestStatsEndpointJSONShapeAndInitialZeros(t *testing.T) {
	stats := &statsTracker{}
	pool, err := newBackendPool("http://127.0.0.1:18081,http://127.0.0.1:18082", stats)
	if err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}
	handler := buildProxyHandler(pool, newRateLimiter(60, 10), stats, newIPBlocklist(""), nil, nil, 60, 1024)

	req := httptest.NewRequest(http.MethodGet, "/_sentinel/stats", nil)
	req.RemoteAddr = "127.0.0.1:50200"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /_sentinel/stats, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected application/json content type, got %q", ct)
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("failed to unmarshal stats JSON: %v", err)
	}

	zeroCounterKeys := []string{
		"total_requests",
		"allowed",
		"blocked_403",
		"rate_limited_429",
		"ml_anomalies_monitored",
		"ml_anomalies_blocked",
		"ml_errors",
		"redis_fallbacks",
	}

	for _, key := range zeroCounterKeys {
		val, ok := raw[key]
		if !ok {
			t.Errorf("missing expected key %q in /_sentinel/stats JSON", key)
			continue
		}
		if val != float64(0) {
			t.Errorf("expected %s=0 initially, got %v", key, val)
		}
	}

	if _, ok := raw["healthy_backends"]; !ok {
		t.Errorf("missing expected key \"healthy_backends\" in /_sentinel/stats JSON")
	}
}
func TestDecisionReasonsAndMLBehavioralPayload(t *testing.T) {
	var seenPayload map[string]any
	scorer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/score" {
			http.NotFound(w, r)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("failed to decode /score payload: %v", err)
		}
		seenPayload = payload
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"score":0.92,"anomaly":true,"model_version":"isoforest-v1"}`))
	}))
	defer scorer.Close()

	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	stats := &statsTracker{}
	pool, err := newBackendPool(backend.URL, stats)
	if err != nil {
		t.Fatalf("failed to build backend pool: %v", err)
	}

	// Monitor mode: anomaly is recorded under ml_anomaly_monitor and forwarded
	monitorHandler := buildProxyHandler(
		pool,
		newRateLimiter(60, 1),
		stats,
		newIPBlocklist(""),
		nil,
		newMLScorer(scorer.URL, 500*time.Millisecond, "monitor", 0.8),
		60,
		1024,
	)

	req1 := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req1.RemoteAddr = "10.20.0.1:1234"
	rec1 := httptest.NewRecorder()
	monitorHandler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 in monitor mode, got %d", rec1.Code)
	}

	// Second immediate request exceeds burst=1 -> rate_limit_exceeded
	req2 := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req2.RemoteAddr = "10.20.0.1:1234"
	rec2 := httptest.NewRecorder()
	monitorHandler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on burst overflow, got %d", rec2.Code)
	}

	// Enforce mode: anomaly above threshold is blocked with 403 and ml_anomaly_enforce reason
	enforceHandler := buildProxyHandler(
		pool,
		newRateLimiter(60, 5),
		stats,
		newIPBlocklist(""),
		nil,
		newMLScorer(scorer.URL, 500*time.Millisecond, "enforce", 0.8),
		60,
		1024,
	)

	req3 := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req3.RemoteAddr = "10.20.0.2:1234"
	rec3 := httptest.NewRecorder()
	enforceHandler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("expected 403 in enforce mode, got %d", rec3.Code)
	}

	if seenPayload == nil {
		t.Fatalf("expected /score payload to be captured")
	}
	expectedFeatureKeys := []string{
		"requests_per_sec",
		"mean_interval_ms",
		"std_interval_ms",
		"unique_paths",
		"repeated_path_ratio",
		"err_4xx_ratio",
		"mean_latency_ms",
	}
	for _, key := range expectedFeatureKeys {
		if _, ok := seenPayload[key]; !ok {
			t.Errorf("missing expected behavioral feature key %q in /score payload", key)
		}
	}

	reasons := stats.reasonsSnapshot()
	if reasons["ml_anomaly_monitor"] < 1 {
		t.Errorf("expected ml_anomaly_monitor >= 1, got %v", reasons)
	}
	if reasons["rate_limit_exceeded"] < 1 {
		t.Errorf("expected rate_limit_exceeded >= 1, got %v", reasons)
	}
	if reasons["ml_anomaly_enforce"] < 1 {
		t.Errorf("expected ml_anomaly_enforce >= 1, got %v", reasons)
	}
}

func TestAsyncEventQueueWritesJSONL(t *testing.T) {
	dir := t.TempDir()
	logPath := dir + "/events.jsonl"

	q := newAsyncEventQueue(16, logPath, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.start(ctx)

	q.enqueue(securityEvent{
		Timestamp:  "2026-12-08T06:20:00Z",
		ClientIP:   "127.0.0.1",
		Method:     "GET",
		Path:       "/.env",
		StatusCode: 403,
		RiskScore:  0.85,
		Decision:   "BLOCK_403",
		Reason:     "security_policy",
		LatencyMs:  0.12,
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(logPath)
		if err == nil && len(data) > 0 {
			if !strings.Contains(string(data), `/.env`) {
				t.Fatalf("unexpected jsonl content: %s", string(data))
			}
			cancel()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for events jsonl at %s", logPath)
}

func TestLoadAndValidateConfigDefaultsAndErrors(t *testing.T) {
	t.Setenv("LISTEN_ADDR", "")
	t.Setenv("RATE_LIMIT_RPM", "")
	t.Setenv("RATE_LIMIT_BURST", "")
	t.Setenv("MAX_BODY_BYTES", "")
	t.Setenv("HEALTH_CHECK_INTERVAL_SEC", "")
	t.Setenv("ML_SERVICE_TIMEOUT_MS", "")
	t.Setenv("ML_ANOMALY_THRESHOLD", "")
	t.Setenv("ML_MODE", "")

	cfg, err := loadAndValidateConfig()
	if err != nil {
		t.Fatalf("expected valid default config, got error: %v", err)
	}
	if cfg.ListenAddr != ":8080" || cfg.RPM != 10 || cfg.Burst != 5 || cfg.MLMode != "monitor" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	invalidCases := []struct {
		key string
		val string
	}{
		{"LISTEN_ADDR", "not-a-valid-addr"},
		{"RATE_LIMIT_RPM", "0"},
		{"RATE_LIMIT_BURST", "-2"},
		{"MAX_BODY_BYTES", "abc"},
		{"HEALTH_CHECK_INTERVAL_SEC", "0"},
		{"ML_SERVICE_TIMEOUT_MS", "-10"},
		{"ML_ANOMALY_THRESHOLD", "1.5"},
		{"ML_MODE", "invalid_mode"},
	}

	for _, tc := range invalidCases {
		t.Setenv(tc.key, tc.val)
		if _, err := loadAndValidateConfig(); err == nil {
			t.Fatalf("expected error for %s=%q, got nil", tc.key, tc.val)
		}
		t.Setenv(tc.key, "")
	}
}

func TestEvaluatePolicyDecisionPrecedenceAndReasons(t *testing.T) {
	allow := newIPAllowlist("10.99.0.1")
	block := newIPBlocklist("10.99.0.2")

	reqBlockedPath, _ := http.NewRequest(http.MethodGet, "http://proxy/.env", nil)
	decAllow := evaluatePolicyDecision("10.99.0.1", reqBlockedPath, allow, block, nil, false, true, 0.95, 0.9)
	if decAllow.Action != "ALLOW" || decAllow.RiskScore != 0.0 || decAllow.MatchedRules[0] != "explicit_allowlist" {
		t.Fatalf("expected allowlist to win with ALLOW, got %+v", decAllow)
	}

	decBlock := evaluatePolicyDecision("10.99.0.2", reqBlockedPath, allow, block, nil, false, false, 0.0, 0.0)
	if decBlock.Action != "BLOCK" || len(decBlock.MatchedRules) < 2 {
		t.Fatalf("expected BLOCK with ip_blocklist and blocked_path, got %+v", decBlock)
	}

	reqNormal, _ := http.NewRequest(http.MethodGet, "http://proxy/health", nil)
	decThrottle := evaluatePolicyDecision("10.99.0.3", reqNormal, allow, block, nil, false, false, 0.0, 0.2)
	if decThrottle.Action != "THROTTLE" || decThrottle.Reasons[0] != "rate_limit_exceeded" {
		t.Fatalf("expected THROTTLE on rate limit exceedance, got %+v", decThrottle)
	}

	decMLBlock := evaluatePolicyDecision("10.99.0.4", reqNormal, allow, block, nil, true, true, 0.91, 0.1)
	if decMLBlock.Action != "BLOCK" || decMLBlock.Reasons[0] != "ml_anomaly" {
		t.Fatalf("expected BLOCK on ML anomaly enforcement, got %+v", decMLBlock)
	}
}

func TestReputationStatesAndAdaptiveRPM(t *testing.T) {
	rt := newReputationTracker()
	if got := rt.reputationStateFor("10.50.0.1"); got != reputationNormal {
		t.Fatalf("expected NORMAL for unknown IP, got %s", got)
	}

	rt.recordOutcome("10.50.0.1", true, 0.30)
	if got := rt.reputationStateFor("10.50.0.1"); got != reputationSuspicious {
		t.Fatalf("expected SUSPICIOUS after 0.30 penalty, got %s", got)
	}
	if eff := rt.adaptiveRPM("10.50.0.1", 60); eff >= 60 || eff < 1 {
		t.Fatalf("expected throttled adaptive RPM below 60, got %d", eff)
	}

	rt.recordOutcome("10.50.0.1", true, 0.65)
	if got := rt.reputationStateFor("10.50.0.1"); got != reputationBlocked {
		t.Fatalf("expected BLOCKED at high risk, got %s", got)
	}
}

func TestPersistenceResilienceWhenPGUnreachable(t *testing.T) {
	logFile := t.TempDir() + "/resilient_events.jsonl"
	pgWriter := newPGLiveWriter("postgres://sentinel:secret@127.0.0.1:59999/sentinel_db?sslmode=disable")
	q := newAsyncEventQueue(64, logFile, pgWriter)

	ctx, cancel := context.WithCancel(context.Background())
	q.start(ctx)

	q.enqueue(securityEvent{
		Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
		ClientIP:   "198.51.100.77",
		Method:     http.MethodGet,
		Path:       "/api/test",
		StatusCode: http.StatusOK,
		RiskScore:  0.05,
		Decision:   "ALLOW_200",
		Reason:     "default_allow",
		LatencyMs:  1.25,
	})

	time.Sleep(80 * time.Millisecond)
	cancel()
	time.Sleep(50 * time.Millisecond)

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("failed reading fallback event log: %v", err)
	}
	if !strings.Contains(string(data), "198.51.100.77") {
		t.Fatalf("expected event to persist in fallback log despite unreachable PG, got: %s", string(data))
	}
}

func TestControlPlaneHealthAndAuthGuard(t *testing.T) {
	stats := &statsTracker{}
	pool, err := newBackendPool("http://127.0.0.1:18081", stats)
	if err != nil {
		t.Fatalf("newBackendPool failed: %v", err)
	}
	for _, b := range pool.backends {
		b.healthy.Store(true)
	}
	handler := buildProxyHandler(pool, newRateLimiter(10, 5), stats, newIPBlocklist(""), nil, nil, 10, 1048576)

	reqHealth, _ := http.NewRequest(http.MethodGet, "http://proxy/_sentinel/health", nil)
	recHealth := httptest.NewRecorder()
	handler.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK || !strings.Contains(recHealth.Body.String(), `"healthy_backends":1`) {
		t.Fatalf("unexpected /_sentinel/health response: code=%d body=%s", recHealth.Code, recHealth.Body.String())
	}
	if stats.total.Load() != 0 {
		t.Fatalf("expected /_sentinel/health not to increment stats.total, got %d", stats.total.Load())
	}

	t.Setenv("CONTROL_PLANE_TOKEN", "secret-cp-token")
	reqUnauth, _ := http.NewRequest(http.MethodGet, "http://proxy/_sentinel/config", nil)
	recUnauth := httptest.NewRecorder()
	handler.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
	}

	reqAuth, _ := http.NewRequest(http.MethodGet, "http://proxy/_sentinel/config", nil)
	reqAuth.Header.Set("Authorization", "Bearer secret-cp-token")
	recAuth := httptest.NewRecorder()
	handler.ServeHTTP(recAuth, reqAuth)
	if recAuth.Code != http.StatusOK || !strings.Contains(recAuth.Body.String(), `"auth_required":true`) {
		t.Fatalf("expected 200 with valid bearer token, got code=%d body=%s", recAuth.Code, recAuth.Body.String())
	}
}
