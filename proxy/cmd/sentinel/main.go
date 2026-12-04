package main

import (
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

type ipBucket struct {
	tokens    float64
	lastCheck time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*ipBucket
	rate     float64 // tokens per second
	capacity float64
}

func newRateLimiter(requestsPerMinute int, burst int) *rateLimiter {
	return &rateLimiter{
		buckets:  make(map[string]*ipBucket),
		rate:     float64(requestsPerMinute) / 60.0,
		capacity: float64(burst),
	}
}

func (rl *rateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, exists := rl.buckets[ip]
	if !exists {
		rl.buckets[ip] = &ipBucket{
			tokens:    rl.capacity - 1,
			lastCheck: now,
		}
		return true
	}

	elapsed := now.Sub(b.lastCheck).Seconds()
	b.lastCheck = now
	b.tokens += elapsed * rl.rate
	if b.tokens > rl.capacity {
		b.tokens = rl.capacity
	}

	if b.tokens < 1.0 {
		return false
	}

	b.tokens -= 1.0
	return true
}

func isAllowedMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func isBlockedPath(path string) bool {
	blockedPrefixes := []string{
		"/admin",
		"/.env",
		"/.git",
		"/wp-admin",
		"/wp-login.php",
	}
	for _, prefix := range blockedPrefixes {
		if path == prefix || (len(path) > len(prefix) && path[:len(prefix)] == prefix && (path[len(prefix)] == '/' || prefix == "/.env")) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func main() {
	targetURL, err := url.Parse("http://localhost:8081")
	if err != nil {
		log.Fatalf("Invalid backend target URL: %v", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	limiter := newRateLimiter(10, 5)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		ip := clientIP(req)
		if prior := req.Header.Get("X-Forwarded-For"); prior != "" {
			req.Header.Set("X-Forwarded-For", prior+", "+ip)
		} else {
			req.Header.Set("X-Forwarded-For", ip)
		}
		req.Header.Set("X-Real-IP", ip)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ip := clientIP(r)

		if !isAllowedMethod(r.Method) {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			log.Printf("[PROXY] %s %s from %s -> status=405 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		if isBlockedPath(r.URL.Path) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			log.Printf("[PROXY] %s %s from %s -> status=403 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		if !limiter.allow(ip) {
			http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
			log.Printf("[PROXY] %s %s from %s -> status=429 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		proxy.ServeHTTP(rec, r)

		duration := time.Since(start)
		log.Printf("[PROXY] %s %s from %s -> status=%d (%s)",
			r.Method, r.URL.Path, ip, rec.status, duration)
	})

	log.Println("SentinelProxy running on http://localhost:8080 -> forwarding to http://localhost:8081")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatalf("Proxy server failed: %v", err)
	}
}