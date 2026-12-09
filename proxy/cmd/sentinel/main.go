package main

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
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

type reputationState string

const (
	reputationTrusted     reputationState = "TRUSTED"
	reputationNormal      reputationState = "NORMAL"
	reputationSuspicious  reputationState = "SUSPICIOUS"
	reputationThrottled   reputationState = "THROTTLED"
	reputationQuarantined reputationState = "QUARANTINED"
	reputationBlocked     reputationState = "BLOCKED"
)

func classifyReputationState(riskScore float64, violations int) reputationState {
	if riskScore >= 0.90 || violations >= 10 {
		return reputationBlocked
	}
	if riskScore >= 0.75 || violations >= 6 {
		return reputationQuarantined
	}
	if riskScore >= 0.50 || violations >= 3 {
		return reputationThrottled
	}
	if riskScore >= 0.25 || violations >= 1 {
		return reputationSuspicious
	}
	if riskScore == 0.0 && violations == 0 {
		return reputationTrusted
	}
	return reputationNormal
}

func (rt *reputationTracker) reputationStateFor(ip string) reputationState {
	if rt == nil {
		return reputationNormal
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	cb, ok := rt.clients[ip]
	if !ok {
		return reputationNormal
	}
	return classifyReputationState(cb.riskScore, cb.violations)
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

type pgConfig struct {
	host     string
	port     string
	user     string
	password string
	dbname   string
}

func parsePGConfig(dsn string) (pgConfig, error) {
	cfg := pgConfig{
		host:   "127.0.0.1",
		port:   "5432",
		user:   "sentinel",
		dbname: "sentinel",
	}
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return cfg, fmt.Errorf("empty DATABASE_URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" {
		return cfg, fmt.Errorf("invalid DATABASE_URL: %w", err)
	}
	if u.Hostname() != "" {
		cfg.host = u.Hostname()
	}
	if u.Port() != "" {
		cfg.port = u.Port()
	}
	if u.User != nil {
		if u.User.Username() != "" {
			cfg.user = u.User.Username()
		}
		if pw, ok := u.User.Password(); ok {
			cfg.password = pw
		}
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName != "" {
		cfg.dbname = dbName
	}
	return cfg, nil
}

type pgLiveWriter struct {
	dsn  string
	mu   sync.Mutex
	conn net.Conn
}

func newPGLiveWriter(dsn string) *pgLiveWriter {
	if strings.TrimSpace(dsn) == "" {
		return nil
	}
	return &pgLiveWriter{dsn: strings.TrimSpace(dsn)}
}

func (p *pgLiveWriter) closeLocked() {
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
}

func writePGStartup(conn net.Conn, cfg pgConfig) error {
	params := []string{"user", cfg.user, "database", cfg.dbname, "client_encoding", "UTF8"}
	var body []byte
	for i := 0; i < len(params); i += 2 {
		body = append(body, params[i]...)
		body = append(body, 0)
		body = append(body, params[i+1]...)
		body = append(body, 0)
	}
	body = append(body, 0)

	totalLen := uint32(4 + 4 + len(body))
	pkt := make([]byte, totalLen)
	binary.BigEndian.PutUint32(pkt[0:4], totalLen)
	binary.BigEndian.PutUint32(pkt[4:8], 196608) // protocol 3.0
	copy(pkt[8:], body)
	_, err := conn.Write(pkt)
	return err
}

func readPGMsg(conn net.Conn) (byte, []byte, error) {
	hdr := make([]byte, 5)
	if _, err := conn.Read(hdr); err != nil {
		return 0, nil, err
	}
	msgType := hdr[0]
	msgLen := binary.BigEndian.Uint32(hdr[1:5])
	if msgLen < 4 || msgLen > 16*1024*1024 {
		return 0, nil, fmt.Errorf("invalid pg message length: %d", msgLen)
	}
	payload := make([]byte, msgLen-4)
	rem := payload
	for len(rem) > 0 {
		n, err := conn.Read(rem)
		if err != nil {
			return 0, nil, err
		}
		rem = rem[n:]
	}
	return msgType, payload, nil
}

func sendPGPassword(conn net.Conn, cfg pgConfig, authType uint32, salt []byte) error {
	var secret string
	switch authType {
	case 3: // cleartext
		secret = cfg.password
	case 5: // md5
		if len(salt) < 4 {
			return fmt.Errorf("short md5 salt")
		}
		h1 := fmt.Sprintf("%x", md5.Sum([]byte(cfg.password+cfg.user)))
		h2 := fmt.Sprintf("%x", md5.Sum(append([]byte(h1), salt[:4]...)))
		secret = "md5" + h2
	default:
		return fmt.Errorf("unsupported pg auth type: %d", authType)
	}
	pkt := make([]byte, 4+1+len(secret)+1)
	binary.BigEndian.PutUint32(pkt[0:4], uint32(len(pkt)))
	pkt[4] = 'p'
	copy(pkt[5:], secret)
	_, err := conn.Write(pkt)
	return err
}

func (p *pgLiveWriter) connectLocked() (net.Conn, error) {
	if p.conn != nil {
		return p.conn, nil
	}
	cfg, err := parsePGConfig(p.dsn)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(cfg.host, cfg.port), 2*time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := writePGStartup(conn, cfg); err != nil {
		_ = conn.Close()
		return nil, err
	}
	for {
		typeByte, payload, err := readPGMsg(conn)
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		switch typeByte {
		case 'R':
			if len(payload) < 4 {
				_ = conn.Close()
				return nil, fmt.Errorf("malformed auth packet")
			}
			authCode := binary.BigEndian.Uint32(payload[0:4])
			if authCode == 0 {
				continue
			}
			if err := sendPGPassword(conn, cfg, authCode, payload[4:]); err != nil {
				_ = conn.Close()
				return nil, err
			}
		case 'Z':
			_ = conn.SetDeadline(time.Time{})
			p.conn = conn
			return conn, nil
		case 'E':
			_ = conn.Close()
			return nil, fmt.Errorf("postgres startup error: %s", string(payload))
		}
	}
}

func sqlQuote(s string) string {
	clean := strings.ReplaceAll(s, "\x00", "")
	return "'" + strings.ReplaceAll(clean, "'", "''") + "'"
}

func (p *pgLiveWriter) writeEvent(ev securityEvent) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	conn, err := p.connectLocked()
	if err != nil {
		return err
	}

	isBlocked := 0
	violations := 0
	statusLabel := "normal"
	if ev.Decision == "BLOCK_403" {
		isBlocked = 1
		violations = 1
		statusLabel = "flagged"
	} else if ev.Decision == "THROTTLE_429" {
		violations = 1
		statusLabel = "throttled"
	}

	sql := fmt.Sprintf(
		"INSERT INTO security_events (occurred_at, client_ip, method, path, status_code, risk_score, ml_score, decision, reason, latency_ms) VALUES (%s, %s, %s, %s, %d, %f, %f, %s, %s, %f); "+
			"INSERT INTO clients (client_ip, reputation_score, status, violations, total_requests, blocked_requests) VALUES (%s, %f, %s, %d, 1, %d) "+
			"ON CONFLICT (client_ip) DO UPDATE SET reputation_score = GREATEST(clients.reputation_score, EXCLUDED.reputation_score), status = EXCLUDED.status, violations = clients.violations + EXCLUDED.violations, last_seen = NOW(), total_requests = clients.total_requests + 1, blocked_requests = clients.blocked_requests + EXCLUDED.blocked_requests;",
		sqlQuote(ev.Timestamp), sqlQuote(ev.ClientIP), sqlQuote(ev.Method), sqlQuote(ev.Path),
		ev.StatusCode, ev.RiskScore, ev.MLScore, sqlQuote(ev.Decision), sqlQuote(ev.Reason), ev.LatencyMs,
		sqlQuote(ev.ClientIP), ev.RiskScore, sqlQuote(statusLabel), violations, isBlocked,
	)

	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	pkt := make([]byte, 4+1+len(sql)+1)
	binary.BigEndian.PutUint32(pkt[0:4], uint32(len(pkt)))
	pkt[4] = 'Q'
	copy(pkt[5:], sql)
	if _, err := conn.Write(pkt); err != nil {
		p.closeLocked()
		return err
	}

	for {
		typeByte, payload, err := readPGMsg(conn)
		if err != nil {
			p.closeLocked()
			return err
		}
		switch typeByte {
		case 'Z':
			_ = conn.SetDeadline(time.Time{})
			return nil
		case 'E':
			_ = conn.SetDeadline(time.Time{})
			return fmt.Errorf("postgres query error: %s", string(payload))
		}
	}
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
	ch       chan securityEvent
	dropped  atomic.Uint64
	logPath  string
	pgWriter *pgLiveWriter
	mu       sync.Mutex
}

func newAsyncEventQueue(bufferSize int, logPath string, pgWriter *pgLiveWriter) *asyncEventQueue {
	if bufferSize < 16 {
		bufferSize = 256
	}
	q := &asyncEventQueue{
		ch:       make(chan securityEvent, bufferSize),
		logPath:  strings.TrimSpace(logPath),
		pgWriter: pgWriter,
	}
	go func() {
		for ev := range q.ch {
			q.writeEvent(ev)
		}
	}()
	return q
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
	if q == nil {
		return
	}
	if q.pgWriter != nil {
		if err := q.pgWriter.writeEvent(ev); err == nil {
			return
		}
	}
	if q.logPath == "" {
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
	if _, err := f.Write(append(b, '\n')); err != nil {
	} else {
	}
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

	riskSum    atomic.Uint64
	riskCount  atomic.Uint64
	eventQueue *asyncEventQueue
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
		AvgRiskScore:       s.avgRisk(),
		DroppedEvents: func() uint64 {
			if s.eventQueue == nil {
				return 0
			}
			return s.eventQueue.dropped.Load()
		}(),
		Reasons:         s.reasonsSnapshot(),
		HealthyBackends: pool.healthyURLs(),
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

type proxyConfig struct {
	ListenAddr           string
	BackendList          string
	RPM                  int
	Burst                int
	MaxBodyBytes         int64
	HealthIntervalSec    int
	BlockedIPs           string
	MLServiceURL         string
	MLTimeoutMs          int
	MLMode               string
	MLThreshold          float64
	DatabaseURL          string
	SecurityEventLogPath string
}

func parseStrictPositiveInt(key string, fallback int) (int, error) {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, val)
	}
	return parsed, nil
}

func parseStrictPositiveInt64(key string, fallback int64) (int64, error) {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, val)
	}
	return parsed, nil
}

func parseStrictThreshold(key string, fallback float64) (float64, error) {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0.0 || parsed > 1.0 {
		return 0, fmt.Errorf("%s must be a number between 0.0 and 1.0, got %q", key, val)
	}
	return parsed, nil
}

func validateListenAddr(addr string) error {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return errors.New("LISTEN_ADDR cannot be empty")
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil {
		return fmt.Errorf("LISTEN_ADDR %q must be host:port: %w", addr, err)
	}
	_ = host
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("LISTEN_ADDR port %q out of range (1-65535)", port)
	}
	return nil
}

func loadAndValidateConfig() (proxyConfig, error) {
	listenAddr := strings.TrimSpace(getEnv("LISTEN_ADDR", ":8080"))
	if err := validateListenAddr(listenAddr); err != nil {
		return proxyConfig{}, err
	}

	defaultBackend := strings.TrimSpace(getEnv("BACKEND_URL", "http://localhost:8081"))
	backendList := strings.TrimSpace(getEnv("BACKEND_URLS", defaultBackend))
	if backendList == "" {
		return proxyConfig{}, errors.New("BACKEND_URLS cannot be empty")
	}

	rpm, err := parseStrictPositiveInt("RATE_LIMIT_RPM", 10)
	if err != nil {
		return proxyConfig{}, err
	}
	burst, err := parseStrictPositiveInt("RATE_LIMIT_BURST", 5)
	if err != nil {
		return proxyConfig{}, err
	}
	maxBodyBytes, err := parseStrictPositiveInt64("MAX_BODY_BYTES", 1048576)
	if err != nil {
		return proxyConfig{}, err
	}
	healthIntervalSec, err := parseStrictPositiveInt("HEALTH_CHECK_INTERVAL_SEC", 5)
	if err != nil {
		return proxyConfig{}, err
	}
	mlTimeoutMs, err := parseStrictPositiveInt("ML_SERVICE_TIMEOUT_MS", 150)
	if err != nil {
		return proxyConfig{}, err
	}
	mlThreshold, err := parseStrictThreshold("ML_ANOMALY_THRESHOLD", 0.8)
	if err != nil {
		return proxyConfig{}, err
	}

	mlMode := strings.ToLower(strings.TrimSpace(getEnv("ML_MODE", "monitor")))
	switch mlMode {
	case "off", "monitor", "shadow", "enforce":
	default:
		return proxyConfig{}, fmt.Errorf("ML_MODE %q must be one of: off, monitor, shadow, enforce", mlMode)
	}

	return proxyConfig{
		ListenAddr:           listenAddr,
		BackendList:          backendList,
		RPM:                  rpm,
		Burst:                burst,
		MaxBodyBytes:         maxBodyBytes,
		HealthIntervalSec:    healthIntervalSec,
		BlockedIPs:           getEnv("BLOCKED_IPS", ""),
		MLServiceURL:         strings.TrimSpace(getEnv("ML_SERVICE_URL", "")),
		MLTimeoutMs:          mlTimeoutMs,
		MLMode:               mlMode,
		MLThreshold:          mlThreshold,
		DatabaseURL:          strings.TrimSpace(getEnv("DATABASE_URL", "")),
		SecurityEventLogPath: strings.TrimSpace(getEnv("SECURITY_EVENT_LOG_PATH", "")),
	}, nil
}

type policyDecision struct {
	Action       string
	RiskScore    float64
	Reasons      []string
	MatchedRules []string
	ModelVersion string
}

type ipAllowlist struct {
	allowed map[string]struct{}
}

func newIPAllowlist(csv string) *ipAllowlist {
	set := make(map[string]struct{})
	for _, item := range strings.Split(csv, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			set[trimmed] = struct{}{}
		}
	}
	return &ipAllowlist{allowed: set}
}

func (a *ipAllowlist) isAllowed(ip string) bool {
	if a == nil || len(a.allowed) == 0 {
		return false
	}
	_, ok := a.allowed[ip]
	return ok
}

func evaluatePolicyDecision(
	ip string,
	r *http.Request,
	allowlist *ipAllowlist,
	blocklist *ipBlocklist,
	redis *redisClient,
	rateAllowed bool,
	mlBlocked bool,
	mlScore float64,
	repRisk float64,
) policyDecision {
	if allowlist.isAllowed(ip) {
		return policyDecision{
			Action:       "ALLOW",
			RiskScore:    0.0,
			Reasons:      []string{"allowlist_match"},
			MatchedRules: []string{"explicit_allowlist"},
			ModelVersion: "none",
		}
	}

	var matched []string
	var reasons []string
	risk := 0.0

	if blocklist.isBlocked(ip) || redis.isIPBlocked(ip) {
		matched = append(matched, "ip_blocklist")
		reasons = append(reasons, "ip_blocklist")
		if 0.90 > risk {
			risk = 0.90
		}
	}
	if isBlockedPath(r.URL.Path) {
		matched = append(matched, "blocked_path")
		reasons = append(reasons, "security_policy")
		if 0.85 > risk {
			risk = 0.85
		}
	}
	if hasThreatPattern(r) {
		matched = append(matched, "threat_query_pattern")
		if len(reasons) == 0 || reasons[len(reasons)-1] != "security_policy" {
			reasons = append(reasons, "security_policy")
		}
		if 0.85 > risk {
			risk = 0.85
		}
	}
	if hasBlockedUserAgent(r) {
		matched = append(matched, "blocked_user_agent")
		if len(reasons) == 0 || reasons[len(reasons)-1] != "security_policy" {
			reasons = append(reasons, "security_policy")
		}
		if 0.80 > risk {
			risk = 0.80
		}
	}
	if len(matched) > 0 {
		return policyDecision{
			Action:       "BLOCK",
			RiskScore:    risk,
			Reasons:      reasons,
			MatchedRules: matched,
			ModelVersion: "rule-engine-v1",
		}
	}

	if !rateAllowed {
		rateRisk := computeEnsembleRisk(0.0, repRisk, true)
		return policyDecision{
			Action:       "THROTTLE",
			RiskScore:    rateRisk,
			Reasons:      []string{"rate_limit_exceeded"},
			MatchedRules: []string{"rate_limit_policy"},
			ModelVersion: "rate-limiter-v1",
		}
	}

	if mlBlocked {
		mlRisk := computeEnsembleRisk(mlScore, repRisk, false)
		return policyDecision{
			Action:       "BLOCK",
			RiskScore:    mlRisk,
			Reasons:      []string{"ml_anomaly"},
			MatchedRules: []string{"ml_enforce_rule"},
			ModelVersion: "isoforest-v1",
		}
	}

	return policyDecision{
		Action:       "ALLOW",
		RiskScore:    computeEnsembleRisk(mlScore, repRisk, false),
		Reasons:      []string{"default_allow"},
		MatchedRules: []string{},
		ModelVersion: "isoforest-v1",
	}
}

func isAuthorizedControlPlane(r *http.Request) bool {
	expected := strings.TrimSpace(os.Getenv("CONTROL_PLANE_TOKEN"))
	if expected == "" {
		return true
	}
	headerToken := strings.TrimSpace(r.Header.Get("X-Sentinel-Token"))
	if headerToken == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			headerToken = strings.TrimSpace(auth[7:])
		}
	}
	if headerToken == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(headerToken), []byte(expected)) == 1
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
	sharedRep := newReputationTracker()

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

		if r.URL.Path == "/_sentinel/health" && r.Method == http.MethodGet {
			healthyCount := 0
			totalCount := 0
			if pool != nil {
				totalCount = len(pool.backends)
				for _, b := range pool.backends {
					if b != nil && b.healthy.Load() {
						healthyCount++
					}
				}
			}
			status := "ok"
			if totalCount > 0 && healthyCount == 0 {
				status = "degraded"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":           status,
				"healthy_backends": healthyCount,
				"total_backends":   totalCount,
			})
			return
		}

		if r.URL.Path == "/_sentinel/config" && r.Method == http.MethodGet {
			if !isAuthorizedControlPlane(r) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing control-plane token")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rpm":            rpm,
				"max_body_bytes": maxBodyBytes,
				"ml_mode":        strings.ToLower(strings.TrimSpace(getEnv("ML_MODE", "monitor"))),
				"ml_threshold":   getEnvFloat("ML_ANOMALY_THRESHOLD", 0.8),
				"auth_required":  strings.TrimSpace(os.Getenv("CONTROL_PLANE_TOKEN")) != "",
			})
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
			if stats.eventQueue != nil {
				stats.eventQueue.enqueue(securityEvent{
					Timestamp:  start.UTC().Format(time.RFC3339Nano),
					ClientIP:   ip,
					Method:     r.Method,
					Path:       r.URL.Path,
					StatusCode: http.StatusForbidden,
					RiskScore:  0.85,
					Decision:   "BLOCK_403",
					Reason:     "security_policy",
					LatencyMs:  float64(time.Since(start).Microseconds()) / 1000.0,
				})
			}
			writeJSONError(w, http.StatusForbidden, "request_blocked", "Request blocked by security policy")
			log.Printf("[PROXY] %s %s from %s -> status=403 (%s)",
				r.Method, r.URL.Path, ip, time.Since(start))
			return
		}

		_, _, _, priorRepRisk, _, _ := sharedRep.observe(ip, r.URL.Path, start)
		effRPM := sharedRep.adaptiveRPM(ip, rpm)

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
			updatedRisk := sharedRep.recordOutcome(ip, true, 0.20)
			if stats.eventQueue != nil {
				stats.eventQueue.enqueue(securityEvent{Timestamp: start.UTC().Format(time.RFC3339Nano), ClientIP: ip, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusTooManyRequests, RiskScore: computeEnsembleRisk(0.0, updatedRisk, true), Decision: "THROTTLE_429", Reason: "rate_limit_exceeded", LatencyMs: float64(time.Since(start).Microseconds()) / 1000.0})
			}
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
			sharedRep.recordOutcome(ip, true, 0.15)
		} else {
			sharedRep.recordOutcome(ip, false, 0.03)
		}
		if mlBlocked {
			stats.b403.Add(1)
			if stats.eventQueue != nil {
				stats.eventQueue.enqueue(securityEvent{Timestamp: start.UTC().Format(time.RFC3339Nano), ClientIP: ip, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusForbidden, RiskScore: ensembleRisk, MLScore: score, Decision: "BLOCK_403", Reason: "ml_anomaly_enforce", LatencyMs: float64(time.Since(start).Microseconds()) / 1000.0})
			}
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
	cfg, err := loadAndValidateConfig()
	if err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}
	listenAddr := cfg.ListenAddr
	backendList := cfg.BackendList
	rpm := cfg.RPM
	burst := cfg.Burst
	maxBodyBytes := cfg.MaxBodyBytes
	healthIntervalSec := cfg.HealthIntervalSec
	blocklist := newIPBlocklist(cfg.BlockedIPs)
	redis := newRedisClient(getEnv("REDIS_URL", ""), 150*time.Millisecond)
	mlTimeoutMs := cfg.MLTimeoutMs
	mlMode := cfg.MLMode
	mlThreshold := cfg.MLThreshold
	var ml *mlScorer
	if mlMode != "off" {
		ml = newMLScorer(cfg.MLServiceURL, time.Duration(mlTimeoutMs)*time.Millisecond, mlMode, mlThreshold)
	}

	pgWriter := newPGLiveWriter(cfg.DatabaseURL)
	eventQueue := newAsyncEventQueue(1024, cfg.SecurityEventLogPath, pgWriter)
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
	log.Printf("SentinelProxy config: redis=%s ml=%s ml_mode=%s ml_threshold=%.2f ml_timeout_ms=%d event_log=%q",
		redisStatus, mlStatus, mlMode, mlThreshold, mlTimeoutMs, eventQueue.logPath)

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
