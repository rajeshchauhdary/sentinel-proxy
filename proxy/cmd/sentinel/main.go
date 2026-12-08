package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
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

func writeJSONError(w http.ResponseWriter, status int, code string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error":   code,
		"message": message,
		"status":  status,
	})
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

type redisClient struct {
	addr    string
	db      string
	timeout time.Duration
}

func newRedisClient(rawURL string, timeout time.Duration) *redisClient {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		log.Printf("[REDIS] invalid REDIS_URL %q (%v); running without Redis", rawURL, err)
		return nil
	}
	host := parsed.Host
	if host == "" {
		host = strings.TrimPrefix(trimmed, "redis://")
	}
	if _, _, splitErr := net.SplitHostPort(host); splitErr != nil {
		host = net.JoinHostPort(host, "6379")
	}
	db := strings.TrimPrefix(parsed.Path, "/")
	if db == "" {
		db = "0"
	}
	return &redisClient{
		addr:    host,
		db:      db,
		timeout: timeout,
	}
}

func (rc *redisClient) doCommand(args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", rc.addr, rc.timeout)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(rc.timeout))

	var sb strings.Builder
	sb.WriteString("*" + strconv.Itoa(len(args)) + "\r\n")
	for _, arg := range args {
		sb.WriteString("$" + strconv.Itoa(len(arg)) + "\r\n" + arg + "\r\n")
	}
	if _, err := conn.Write([]byte(sb.String())); err != nil {
		return "", err
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(buf[:n])), nil
}

func (rc *redisClient) isIPBlocked(ip string) bool {
	if rc == nil {
		return false
	}
	resp, err := rc.doCommand("EXISTS", "sentinel:blocked_ip:"+ip)
	if err != nil {
		return false
	}
	return strings.HasPrefix(resp, ":1")
}

func (rc *redisClient) allowRate(ip string, rpm int) (bool, bool) {
	if rc == nil || rpm <= 0 {
		return false, false
	}
	key := "sentinel:rate:" + ip
	resp, err := rc.doCommand("INCR", key)
	if err != nil {
		return false, false
	}
	if !strings.HasPrefix(resp, ":") {
		return false, false
	}
	countStr := strings.TrimPrefix(strings.Split(resp, "\r\n")[0], ":")
	count, err := strconv.Atoi(countStr)
	if err != nil {
		return false, false
	}
	if count == 1 {
		_, _ = rc.doCommand("EXPIRE", key, "60")
	}
	return count <= rpm, true
}

type mlScorer struct {
	baseURL   string
	mode      string
	threshold float64
	client    *http.Client
}

type mlScoreResponse struct {
	Score        float64 `json:"score"`
	Anomaly      bool    `json:"anomaly"`
	AnomalyScore float64 `json:"anomaly_score"`
	IsAnomaly    bool    `json:"is_anomaly"`
	ModelVersion string  `json:"model_version"`
}

func (r mlScoreResponse) effectiveScore() float64 {
	if r.Score > 0 || r.AnomalyScore == 0 {
		return r.Score
	}
	return r.AnomalyScore
}

func (r mlScoreResponse) effectiveAnomaly() bool {
	return r.Anomaly || r.IsAnomaly
}

func getEnvFloat(key string, fallback float64) float64 {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if parsed, err := strconv.ParseFloat(val, 64); err == nil && parsed >= 0 {
			return parsed
		}
	}
	return fallback
}

func newMLScorer(rawURL string, timeout time.Duration, mode string, threshold float64) *mlScorer {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if trimmed == "" {
		return nil
	}
	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	if normalizedMode != "enforce" && normalizedMode != "shadow" {
		normalizedMode = "monitor"
	}
	return &mlScorer{
		baseURL:   trimmed,
		mode:      normalizedMode,
		threshold: threshold,
		client:    &http.Client{Timeout: timeout},
	}
}

func (m *mlScorer) evaluate(r *http.Request, ip string, stats *statsTracker) (blocked bool, score float64) {
	if m == nil {
		return false, 0
	}

	endpoint := m.baseURL
	if !strings.HasSuffix(endpoint, "/score") {
		endpoint += "/score"
	}

	totalReq := float64(stats.total.Load())
	if totalReq < 1 {
		totalReq = 1
	}
	err4xx := float64(stats.b403.Load() + stats.m405.Load() + stats.r429.Load() + stats.p413.Load())
	payload := map[string]any{
		"ip":                  ip,
		"method":              r.Method,
		"path":                r.URL.Path,
		"query_len":           len(r.URL.RawQuery),
		"user_agent":          r.Header.Get("User-Agent"),
		"requests_per_sec":    totalReq,
		"mean_interval_ms":    0.0,
		"std_interval_ms":     0.0,
		"unique_paths":        1,
		"repeated_path_ratio": 1.0,
		"err_4xx_ratio":       err4xx / totalReq,
		"mean_latency_ms":     0.0,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		stats.mlErrors.Add(1)
		stats.recordReason("ml_scorer_error")
		return false, 0
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, strings.NewReader(string(rawBody)))
	if err != nil {
		stats.mlErrors.Add(1)
		stats.recordReason("ml_scorer_error")
		return false, 0
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		stats.mlErrors.Add(1)
		stats.recordReason("ml_scorer_error")
		return false, 0
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		stats.mlErrors.Add(1)
		stats.recordReason("ml_scorer_error")
		return false, 0
	}

	var out mlScoreResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		stats.mlErrors.Add(1)
		stats.recordReason("ml_scorer_error")
		return false, 0
	}

	isAnomalous := out.effectiveAnomaly() || out.effectiveScore() >= m.threshold
	if !isAnomalous {
		return false, out.effectiveScore()
	}

	if m.mode == "enforce" {
		stats.mlBlocked.Add(1)
		stats.recordReason("ml_anomaly_enforce")
		return true, out.effectiveScore()
	}

	stats.mlMonitored.Add(1)
	stats.recordReason("ml_anomaly_monitor")
	log.Printf("[ML] monitor anomaly detected for %s %s from %s (score=%.3f)", r.Method, r.URL.Path, ip, out.effectiveScore())
	return false, out.effectiveScore()
}

type clientBehavior struct {
	timestamps []time.Time
	paths      []string
	riskScore  float64
	violations int
	lastSeen   time.Time
}

type reputationTracker struct {
	mu      sync.Mutex
	clients map[string]*clientBehavior
}

func newReputationTracker() *reputationTracker {
	return &reputationTracker{
		clients: make(map[string]*clientBehavior),
	}
}

func (rt *reputationTracker) observe(ip, reqPath string, now time.Time) (rps, meanIntervalMs, stdIntervalMs, repRisk float64, uniquePaths int, repeatedRatio float64) {
	if rt == nil {
		return 1.0, 0.0, 0.0, 0.0, 1, 1.0
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()

	cb, ok := rt.clients[ip]
	if !ok {
		cb = &clientBehavior{lastSeen: now}
		rt.clients[ip] = cb
	}
	cb.lastSeen = now
	cb.timestamps = append(cb.timestamps, now)
	cb.paths = append(cb.paths, reqPath)
	if len(cb.timestamps) > 64 {
		cb.timestamps = cb.timestamps[len(cb.timestamps)-64:]
	}
	if len(cb.paths) > 64 {
		cb.paths = cb.paths[len(cb.paths)-64:]
	}

	pathCounts := make(map[string]int, len(cb.paths))
	maxPathCount := 0
	for _, p := range cb.paths {
		pathCounts[p]++
		if pathCounts[p] > maxPathCount {
			maxPathCount = pathCounts[p]
		}
	}
	uniquePaths = len(pathCounts)
	if uniquePaths < 1 {
		uniquePaths = 1
	}
	repeatedRatio = float64(maxPathCount) / float64(len(cb.paths))

	n := len(cb.timestamps)
	if n < 2 {
		return 1.0, 0.0, 0.0, cb.riskScore, uniquePaths, repeatedRatio
	}

	elapsedSec := cb.timestamps[n-1].Sub(cb.timestamps[0]).Seconds()
	if elapsedSec < 0.001 {
		elapsedSec = 0.001
	}
	rps = float64(n) / elapsedSec

	intervals := make([]float64, n-1)
	sum := 0.0
	for i := 1; i < n; i++ {
		dtMs := float64(cb.timestamps[i].Sub(cb.timestamps[i-1])) / float64(time.Millisecond)
		intervals[i-1] = dtMs
		sum += dtMs
	}
	meanIntervalMs = sum / float64(len(intervals))

	varSq := 0.0
	for _, iv := range intervals {
		diff := iv - meanIntervalMs
		varSq += diff * diff
	}
	stdIntervalMs = math.Sqrt(varSq / float64(len(intervals)))

	cb.riskScore = math.Max(0.0, cb.riskScore*0.92)
	return rps, meanIntervalMs, stdIntervalMs, cb.riskScore, uniquePaths, repeatedRatio
}

func (rt *reputationTracker) recordOutcome(ip string, penalized bool, delta float64) float64 {
	if rt == nil {
		return 0.0
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()

	cb, ok := rt.clients[ip]
	if !ok {
		cb = &clientBehavior{lastSeen: time.Now()}
		rt.clients[ip] = cb
	}
	if penalized {
		cb.violations++
		cb.riskScore = math.Min(1.0, cb.riskScore+delta)
	} else {
		cb.riskScore = math.Max(0.0, cb.riskScore-delta)
	}
	return cb.riskScore
}

func (rt *reputationTracker) adaptiveRPM(ip string, baseRPM int) int {
	if baseRPM <= 1 {
		return 1
	}
	if rt == nil {
		return baseRPM
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()

	cb, ok := rt.clients[ip]
	if !ok || cb.riskScore <= 0.25 {
		return baseRPM
	}
	scale := 1.0 - 0.75*((cb.riskScore-0.25)/0.75)
	if scale < 0.25 {
		scale = 0.25
	}
	eff := int(math.Round(float64(baseRPM) * scale))
	if eff < 1 {
		eff = 1
	}
	return eff
}

func computeEnsembleRisk(mlScore, repRisk float64, rateLimited bool) float64 {
	rateSignal := 0.0
	if rateLimited {
		rateSignal = 0.85
	}
	risk := 0.45*mlScore + 0.35*rateSignal + 0.20*repRisk
	if risk < 0.0 {
		return 0.0
	}
	if risk > 1.0 {
		return 1.0
	}
	return math.Round(risk*10000) / 10000
}

type securityEvent struct {
	Timestamp  string  `json:"timestamp"`
	ClientIP   string  `json:"client_ip"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	StatusCode int     `json:"status_code"`
	RiskScore  float64 `json:"risk_score"`
	MLScore    float64 `json:"ml_score"`
	Decision   string  `json:"decision"`
	Reason     string  `json:"reason"`
	LatencyMs  float64 `json:"latency_ms"`
}

type asyncEventQueue struct {
	ch      chan securityEvent
	dropped atomic.Uint64
	logPath string
	mu      sync.Mutex
}

func newAsyncEventQueue(bufferSize int, logPath string) *asyncEventQueue {
	if bufferSize < 16 {
		bufferSize = 256
	}
	return &asyncEventQueue{
		ch:      make(chan securityEvent, bufferSize),
		logPath: strings.TrimSpace(logPath),
	}
}

func (q *asyncEventQueue) enqueue(ev securityEvent) {
	if q == nil {
		return
	}
	select {
	case q.ch <- ev:
	default:
		q.dropped.Add(1)
	}
}

func (q *asyncEventQueue) writeEvent(ev securityEvent) {
	if q == nil || q.logPath == "" {
		return
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	f, err := os.OpenFile(q.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

func (q *asyncEventQueue) start(ctx context.Context) {
	if q == nil {
		return
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				for {
					select {
					case ev := <-q.ch:
						q.writeEvent(ev)
					default:
						return
					}
				}
			case ev := <-q.ch:
				q.writeEvent(ev)
			}
		}
	}()
}

type trafficStats struct {
	TotalRequests      uint64            `json:"total_requests"`
	Allowed            uint64            `json:"allowed"`
	Blocked403         uint64            `json:"blocked_403"`
	Method405          uint64            `json:"method_rejected_405"`
	RateLimited429     uint64            `json:"rate_limited_429"`
	PayloadTooBig      uint64            `json:"payload_too_large_413"`
	BackendDown503     uint64            `json:"backend_unavailable_503"`
	MLAnomaliesMonitor uint64            `json:"ml_anomalies_monitored"`
	MLAnomaliesBlocked uint64            `json:"ml_anomalies_blocked"`
	MLErrors           uint64            `json:"ml_errors"`
	RedisFallbacks     uint64            `json:"redis_fallbacks"`
	AvgRiskScore       float64           `json:"avg_risk_score"`
	DroppedEvents      uint64            `json:"dropped_events"`
	Reasons            map[string]uint64 `json:"reasons"`
	HealthyBackends    []string          `json:"healthy_backends"`
}

type statsTracker struct {
	total       atomic.Uint64
	allowed     atomic.Uint64
	b403        atomic.Uint64
	m405        atomic.Uint64
	r429        atomic.Uint64
	p413        atomic.Uint64
	u503        atomic.Uint64
	mlMonitored atomic.Uint64
	mlBlocked   atomic.Uint64
	mlErrors    atomic.Uint64
	redisFB     atomic.Uint64

	riskSum       atomic.Uint64
	riskCount     atomic.Uint64
	eventQueue    *asyncEventQueue
	reasonsMu  sync.Mutex
	reasons    map[string]uint64
}

func (s *statsTracker) recordRisk(score float64) {
	if s == nil {
		return
	}
	s.riskSum.Add(uint64(math.Round(score * 10000)))
	s.riskCount.Add(1)
}

func (s *statsTracker) avgRisk() float64 {
	if s == nil {
		return 0.0
	}
	cnt := s.riskCount.Load()
	if cnt == 0 {
		return 0.0
	}
	avg := float64(s.riskSum.Load()) / float64(cnt) / 10000.0
	return math.Round(avg*10000) / 10000
}

func (s *statsTracker) recordReason(reason string) {
	if s == nil || reason == "" {
		return
	}
	s.reasonsMu.Lock()
	if s.reasons == nil {
		s.reasons = make(map[string]uint64)
	}
	s.reasons[reason]++
	s.reasonsMu.Unlock()
}

func (s *statsTracker) reasonsSnapshot() map[string]uint64 {
	if s == nil {
		return map[string]uint64{}
	}
	s.reasonsMu.Lock()
	out := make(map[string]uint64, len(s.reasons))
	for k, v := range s.reasons {
		out[k] = v
	}
	s.reasonsMu.Unlock()
	return out
}

type backendNode struct {
	rawURL  string
	url     *url.URL
	proxy   *httputil.ReverseProxy
	healthy atomic.Bool
}

type backendPool struct {
	backends []*backendNode
	rrIndex  atomic.Uint64
}

func newBackendPool(rawList string, stats *statsTracker) (*backendPool, error) {
	parts := strings.Split(rawList, ",")
	var nodes []*backendNode

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		parsedURL, err := url.Parse(trimmed)
		if err != nil {
			return nil, err
		}

		rp := httputil.NewSingleHostReverseProxy(parsedURL)
		origDirector := rp.Director
		rp.Director = func(req *http.Request) {
			origDirector(req)
			ip := clientIP(req)
			if prior := req.Header.Get("X-Forwarded-For"); prior != "" {
				req.Header.Set("X-Forwarded-For", prior+", "+ip)
			} else {
				req.Header.Set("X-Forwarded-For", ip)
			}
			req.Header.Set("X-Real-IP", ip)
		}
		rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, proxyErr error) {
			var maxBytesErr *http.MaxBytesError
			if errors.As(proxyErr, &maxBytesErr) {
				stats.p413.Add(1)
				writeJSONError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds maximum allowed size")
				return
			}
			writeJSONError(w, http.StatusBadGateway, "bad_gateway", "Upstream backend error")
		}

		node := &backendNode{
			rawURL: trimmed,
			url:    parsedURL,
			proxy:  rp,
		}
		node.healthy.Store(true)
		nodes = append(nodes, node)
	}

	if len(nodes) == 0 {
		return nil, errors.New("no valid backends configured")
	}

	return &backendPool{backends: nodes}, nil
}

func (p *backendPool) nextHealthy() *backendNode {
	count := uint64(len(p.backends))
	start := p.rrIndex.Add(1) - 1
	for i := uint64(0); i < count; i++ {
		idx := (start + i) % count
		node := p.backends[idx]
		if node.healthy.Load() {
			return node
		}
	}
	return nil
}

func (p *backendPool) healthyURLs() []string {
	var out []string
	for _, node := range p.backends {
		if node.healthy.Load() {
			out = append(out, node.rawURL)
		}
	}
	return out
}

func (p *backendPool) startHealthChecks(ctx context.Context, interval time.Duration) {
	client := &http.Client{Timeout: 2 * time.Second}

	probe := func() {
		for _, node := range p.backends {
			healthURL := strings.TrimRight(node.rawURL, "/") + "/health"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
			if err != nil {
				node.healthy.Store(false)
				continue
			}

			resp, err := client.Do(req)
			if err != nil {
				if node.healthy.Swap(false) {
					log.Printf("[HEALTH] backend %s marked UNHEALTHY (%v)", node.rawURL, err)
				}
				continue
			}
			_ = resp.Body.Close()

			isOK := resp.StatusCode >= 200 && resp.StatusCode < 300
			prev := node.healthy.Swap(isOK)
			if isOK && !prev {
				log.Printf("[HEALTH] backend %s marked HEALTHY", node.rawURL)
			} else if !isOK && prev {
				log.Printf("[HEALTH] backend %s marked UNHEALTHY (status=%d)", node.rawURL, resp.StatusCode)
			}
		}
	}

	probe()
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				probe()
			}
		}
	}()
}

func (s *statsTracker) snapshot(pool *backendPool) trafficStats {
	return trafficStats{
		TotalRequests:      s.total.Load(),
		Allowed:            s.allowed.Load(),
		Blocked403:         s.b403.Load(),
		Method405:          s.m405.Load(),
		RateLimited429:     s.r429.Load(),
		PayloadTooBig:      s.p413.Load(),
		BackendDown503:     s.u503.Load(),
		MLAnomaliesMonitor: s.mlMonitored.Load(),
		MLAnomaliesBlocked: s.mlBlocked.Load(),
		MLErrors:           s.mlErrors.Load(),
		RedisFallbacks:     s.redisFB.Load(),
		AvgRiskScore:      s.avgRisk(),
		DroppedEvents:     func() uint64 { if s.eventQueue == nil { return 0 }; return s.eventQueue.dropped.Load() }(),
		Reasons:           s.reasonsSnapshot(),
		HealthyBackends:    pool.healthyURLs(),
	}
}

type ipBlocklist struct {
	blocked map[string]struct{}
}

func newIPBlocklist(raw string) *ipBlocklist {
	set := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		ip := strings.TrimSpace(part)
		if ip != "" {
			set[ip] = struct{}{}
		}
	}
	return &ipBlocklist{blocked: set}
}

func (b *ipBlocklist) isBlocked(ip string) bool {
	_, exists := b.blocked[ip]
	return exists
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

func hasThreatPattern(r *http.Request) bool {
	combined := strings.ToLower(r.RequestURI + " " + r.URL.EscapedPath() + "?" + r.URL.RawQuery)
	combined = strings.ReplaceAll(combined, "+", " ")
	suspiciousTokens := []string{
		"../",
		"..\\",
		"%2e%2e",
		"/etc/passwd",
		"/etc/shadow",
		"/proc/self",
		"win.ini",
		"<script",
		"javascript:",
		"onerror=",
		"onload=",
		"union select",
		"sleep(",
		"benchmark(",
	}
	for _, token := range suspiciousTokens {
		if strings.Contains(combined, token) {
			return true
		}
	}
	return false
}

func hasBlockedUserAgent(r *http.Request) bool {
	ua := strings.ToLower(r.Header.Get("User-Agent"))
	if ua == "" {
		return false
	}
	blockedAgents := []string{
		"sqlmap",
		"nikto",
		"nmap",
		"masscan",
		"dirbuster",
		"gobuster",
		"ffuf",
		"wpscan",
		"acunetix",
		"nessus",
	}
	for _, agent := range blockedAgents {
		if strings.Contains(ua, agent) {
			return true
		}
	}
	return false
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Sentinel-Proxy", "active")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if parsed, err := strconv.Atoi(val); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func buildProxyHandler(
	pool *backendPool,
	limiter *rateLimiter,
	stats *statsTracker,
	blocklist *ipBlocklist,
	redis *redisClient,
	ml *mlScorer,
	rpm int,
	maxBodyBytes int64,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ip := clientIP(r)
		setSecurityHeaders(w)

		if r.URL.Path == "/_sentinel/stats" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(stats.snapshot(pool))
			log.Printf("[PROXY] %s %s from %s -> status=200 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		stats.total.Add(1)

		if blocklist.isBlocked(ip) || redis.isIPBlocked(ip) {
			stats.b403.Add(1)
			stats.recordReason("ip_blocklist")
			writeJSONError(w, http.StatusForbidden, "ip_blocked", "Client IP is blocked")
			log.Printf("[PROXY] %s %s from %s -> status=403 blocked IP (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		if !isAllowedMethod(r.Method) {
			stats.m405.Add(1)
			stats.recordReason("method_not_allowed")
			writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "HTTP method is not allowed")
			log.Printf("[PROXY] %s %s from %s -> status=405 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		if isBlockedPath(r.URL.Path) || hasThreatPattern(r) || hasBlockedUserAgent(r) {
			stats.b403.Add(1)
			stats.recordReason("security_policy")
			writeJSONError(w, http.StatusForbidden, "request_blocked", "Request blocked by security policy")
			log.Printf("[PROXY] %s %s from %s -> status=403 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

				rep := newReputationTracker()
				_, _, _, priorRepRisk, _, _ := rep.observe(ip, r.URL.Path, start)
				effRPM := rep.adaptiveRPM(ip, rpm)

				allowedByRedis, redisUsed := redis.allowRate(ip, effRPM)
				if !redisUsed {
					if redis != nil {
						stats.redisFB.Add(1)
					}
					allowedByRedis = limiter.allow(ip)
				}
				if !allowedByRedis {
					stats.r429.Add(1)
					stats.recordReason("rate_limit_exceeded")
					if effRPM < rpm {
						stats.recordReason("adaptive_rate_limit")
					}
					updatedRisk := rep.recordOutcome(ip, true, 0.20)
					if stats.eventQueue != nil { stats.eventQueue.enqueue(securityEvent{Timestamp: start.UTC().Format(time.RFC3339Nano), ClientIP: ip, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusTooManyRequests, RiskScore: computeEnsembleRisk(0.0, updatedRisk, true), Decision: "THROTTLE_429", Reason: "rate_limit_exceeded", LatencyMs: float64(time.Since(start).Microseconds()) / 1000.0}) }
					stats.recordRisk(computeEnsembleRisk(0.0, updatedRisk, true))
					writeJSONError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded")
					log.Printf("[PROXY] %s %s from %s -> status=429 eff_rpm=%d rep_risk=%.2f (%s)",
						r.Method, r.URL.Path, ip, effRPM, updatedRisk, time.Since(start))
					return
				}

				mlBlocked, score := ml.evaluate(r, ip, stats)
				ensembleRisk := computeEnsembleRisk(score, priorRepRisk, false)
				stats.recordRisk(ensembleRisk)
				if score >= 0.75 {
					rep.recordOutcome(ip, true, 0.15)
				} else {
					rep.recordOutcome(ip, false, 0.03)
				}
				if mlBlocked {
					stats.b403.Add(1)
					if stats.eventQueue != nil { stats.eventQueue.enqueue(securityEvent{Timestamp: start.UTC().Format(time.RFC3339Nano), ClientIP: ip, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusForbidden, RiskScore: ensembleRisk, MLScore: score, Decision: "BLOCK_403", Reason: "ml_anomaly_enforce", LatencyMs: float64(time.Since(start).Microseconds()) / 1000.0}) }
					writeJSONError(w, http.StatusForbidden, "anomaly_detected", "Request flagged as anomalous by ML scoring")
					log.Printf("[PROXY] %s %s from %s -> status=403 ml_score=%.3f risk=%.3f (%s)",
						r.Method, r.URL.Path, ip, score, ensembleRisk, time.Since(start))
					return
				}

		targetNode := pool.nextHealthy()
		if targetNode == nil {
			stats.u503.Add(1)
			stats.recordReason("backend_unavailable")
			writeJSONError(w, http.StatusServiceUnavailable, "backends_unavailable", "All backends unavailable")
			log.Printf("[PROXY] %s %s from %s -> status=503 no healthy backend (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}

		stats.allowed.Add(1)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		targetNode.proxy.ServeHTTP(rec, r)

		duration := time.Since(start)
		log.Printf("[PROXY] %s %s from %s -> backend=%s status=%d (%s)",
			r.Method, r.URL.Path, ip, targetNode.rawURL, rec.status, duration)
	})
}

func main() {
	listenAddr := getEnv("LISTEN_ADDR", ":8080")
	defaultBackend := getEnv("BACKEND_URL", "http://localhost:8081")
	backendList := getEnv("BACKEND_URLS", defaultBackend)
	rpm := getEnvInt("RATE_LIMIT_RPM", 10)
	burst := getEnvInt("RATE_LIMIT_BURST", 5)
	maxBodyBytes := getEnvInt64("MAX_BODY_BYTES", 1048576)
	healthIntervalSec := getEnvInt("HEALTH_CHECK_INTERVAL_SEC", 5)
	blocklist := newIPBlocklist(getEnv("BLOCKED_IPS", ""))
	redis := newRedisClient(getEnv("REDIS_URL", ""), 150*time.Millisecond)
	mlTimeoutMs := getEnvInt("ML_SERVICE_TIMEOUT_MS", 150)
	mlMode := getEnv("ML_MODE", "monitor")
	mlThreshold := getEnvFloat("ML_ANOMALY_THRESHOLD", 0.8)
	ml := newMLScorer(getEnv("ML_SERVICE_URL", ""), time.Duration(mlTimeoutMs)*time.Millisecond, mlMode, mlThreshold)

	eventQueue := newAsyncEventQueue(1024, getEnv("SECURITY_EVENT_LOG_PATH", ""))
	stats := &statsTracker{eventQueue: eventQueue}
	pool, err := newBackendPool(backendList, stats)
	if err != nil {
		log.Fatalf("Invalid backend configuration %q: %v", backendList, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	eventQueue.start(ctx)
	pool.startHealthChecks(ctx, time.Duration(healthIntervalSec)*time.Second)

	limiter := newRateLimiter(rpm, burst)
	handler := buildProxyHandler(pool, limiter, stats, blocklist, redis, ml, rpm, maxBodyBytes)

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	redisStatus := "disabled"
	if redis != nil {
		redisStatus = "enabled"
	}
	mlStatus := "disabled"
	if ml != nil {
		mlStatus = "enabled"
	}
	log.Printf("SentinelProxy config: redis=%s ml=%s ml_mode=%s ml_threshold=%.2f ml_timeout_ms=%d",
		redisStatus, mlStatus, mlMode, mlThreshold, mlTimeoutMs)

	go func() {
		log.Printf("SentinelProxy running on http://localhost%s -> backends=%s (rpm=%d, burst=%d, max_body=%dB, blocked_ips=%d)",
			listenAddr, backendList, rpm, burst, maxBodyBytes, len(blocklist.blocked))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Proxy server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutdown signal received, draining connections...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Graceful shutdown error: %v", err)
	}
	log.Println("SentinelProxy stopped cleanly.")
}