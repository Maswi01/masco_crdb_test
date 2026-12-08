package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

/* -------------------- HTTP hardening -------------------- */

// cspPolicy restricts where scripts, styles and connections may come from.
// 'unsafe-inline' is limited to styles because the UI libraries inject <style> tags.
const cspPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; " +
	"manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// SecurityHeaders adds defensive response headers to every response.
// API responses are marked non-cacheable so financial data never lands in shared or disk caches.
func SecurityHeaders(next http.Handler) http.Handler {
	cspHeader := "Content-Security-Policy"
	if strings.EqualFold(os.Getenv("CSP_REPORT_ONLY"), "true") {
		cspHeader = "Content-Security-Policy-Report-Only"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set(cspHeader, cspPolicy)
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || filepath.Ext(r.URL.Path) == "" || strings.HasSuffix(r.URL.Path, ".html") {
			h.Set("Cache-Control", "no-store")
			h.Set("Pragma", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

// MaxBodyBytes caps request bodies so a client cannot exhaust memory with huge payloads.
func MaxBodyBytes(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

/* -------------------- Client IP -------------------- */

var (
	trustedProxyMu   sync.RWMutex
	trustedProxyNets []*net.IPNet
)

// SetTrustedProxies configures extra proxy CIDRs/IPs (comma separated) whose
// X-Forwarded-For / X-Real-IP headers are trusted. Loopback is always trusted
// because the backend listens on 127.0.0.1 behind nginx.
func SetTrustedProxies(raw string) {
	nets := parseIPList(raw)
	trustedProxyMu.Lock()
	trustedProxyNets = nets
	trustedProxyMu.Unlock()
}

func parseIPList(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil {
				if ip.To4() != nil {
					part += "/32"
				} else {
					part += "/128"
				}
			}
		}
		if _, n, err := net.ParseCIDR(part); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

func isTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	trustedProxyMu.RLock()
	defer trustedProxyMu.RUnlock()
	for _, n := range trustedProxyNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP returns the real client address. Forwarding headers are honoured only
// when the direct peer is a trusted proxy, so clients cannot spoof their address.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if !isTrustedProxy(peer) {
		return host
	}
	if v := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); v != nil {
		return v.String()
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if v := net.ParseIP(strings.TrimSpace(parts[i])); v != nil {
			return v.String()
		}
	}
	return host
}

// actorID returns the authenticated user performing the request (0 if unauthenticated).
func actorID(r *http.Request) int {
	id, _ := r.Context().Value(UserIDKey).(int)
	return id
}

/* -------------------- Login brute-force protection -------------------- */

const (
	loginMaxFailures = 5
	loginWindow      = 15 * time.Minute
	loginLockout     = 15 * time.Minute
)

type loginState struct {
	failures    int
	windowStart time.Time
	lockedUntil time.Time
}

// LoginGuard tracks failed logins per account and per client IP and locks them out
// temporarily once the threshold is reached.
type LoginGuard struct {
	mu     sync.Mutex
	states map[string]*loginState
	now    func() time.Time
}

func NewLoginGuard() *LoginGuard {
	return &LoginGuard{states: make(map[string]*loginState), now: time.Now}
}

var defaultLoginGuard = NewLoginGuard()

func (g *LoginGuard) keys(email, ip string) []string {
	return []string{"email:" + strings.ToLower(strings.TrimSpace(email)), "ip:" + ip}
}

func (g *LoginGuard) gcLocked(now time.Time) {
	if len(g.states) < 5000 {
		return
	}
	for k, s := range g.states {
		if now.After(s.lockedUntil) && now.Sub(s.windowStart) > loginWindow {
			delete(g.states, k)
		}
	}
}

// Locked reports whether login is currently blocked, and for how long.
func (g *LoginGuard) Locked(email, ip string) (bool, time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	var wait time.Duration
	for _, k := range g.keys(email, ip) {
		if s, ok := g.states[k]; ok && now.Before(s.lockedUntil) {
			if d := s.lockedUntil.Sub(now); d > wait {
				wait = d
			}
		}
	}
	return wait > 0, wait
}

// Failure records a failed attempt; it returns true if the attempt triggered a lockout.
func (g *LoginGuard) Failure(email, ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	g.gcLocked(now)
	locked := false
	for _, k := range g.keys(email, ip) {
		s, ok := g.states[k]
		if !ok || now.Sub(s.windowStart) > loginWindow {
			s = &loginState{windowStart: now}
			g.states[k] = s
		}
		s.failures++
		if s.failures >= loginMaxFailures {
			s.lockedUntil = now.Add(loginLockout)
			s.failures = 0
			s.windowStart = now
			locked = true
		}
	}
	return locked
}

// Success clears the failure counter for the account.
func (g *LoginGuard) Success(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.states, "email:"+strings.ToLower(strings.TrimSpace(email)))
}

// dummyPasswordHash is compared against when the account does not exist, so that
// response time does not reveal which email addresses are registered.
var dummyPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("masco-timing-equalizer"), bcrypt.DefaultCost)

/* -------------------- Password policy -------------------- */

const (
	minPasswordLength = 10
	maxPasswordBytes  = 72 // bcrypt silently ignores anything beyond this
)

// ValidatePasswordPolicy enforces minimum strength for user-chosen passwords.
func ValidatePasswordPolicy(password string) error {
	if len(password) < minPasswordLength {
		return fmt.Errorf("password must be at least %d characters", minPasswordLength)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("password must be at most %d bytes", maxPasswordBytes)
	}
	var letter, digit bool
	for _, c := range password {
		if unicode.IsLetter(c) {
			letter = true
		} else if unicode.IsDigit(c) {
			digit = true
		}
	}
	if !letter || !digit {
		return errors.New("password must contain at least one letter and one digit")
	}
	return nil
}

/* -------------------- Token & secret helpers -------------------- */

// hashToken returns a SHA-256 hex digest. Session tokens are stored hashed so a
// database leak does not yield usable credentials.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

/* -------------------- Redaction -------------------- */

var (
	sensitiveKeyRe    = regexp.MustCompile(`(?i)(password|passwd|psk|secret|token|authorization|hash|salt|api[_-]?key)`)
	bearerRe          = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=\-]+`)
	kvSecretRe        = regexp.MustCompile(`(?i)\b([A-Za-z0-9_\-]*(?:pass(?:word|wd)?|secret|token|psk|api[_-]?key)[A-Za-z0-9_\-]*)(\s*[=:]\s*)("[^"]*"|'[^']*'|\S+)`)
	crdbBearerCurlRe  = regexp.MustCompile(`(?i)(Authorization:\s*Bearer\s+)[^'"\s]+`)
	redactedPlacehold = "[REDACTED]"
)

// RedactString masks bearer tokens and key=value style secrets in free text.
func RedactString(s string) string {
	s = bearerRe.ReplaceAllString(s, "${1}"+redactedPlacehold)
	s = kvSecretRe.ReplaceAllString(s, "${1}${2}"+redactedPlacehold)
	return s
}

// redactCurl masks the Authorization header in a stored/displayed curl command.
func redactCurl(s string) string {
	return crdbBearerCurlRe.ReplaceAllString(s, "${1}"+redactedPlacehold)
}

func redactValue(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, val := range t {
			if sensitiveKeyRe.MatchString(k) {
				t[k] = redactedPlacehold
			} else {
				t[k] = redactValue(val)
			}
		}
		return t
	case []interface{}:
		for i := range t {
			t[i] = redactValue(t[i])
		}
		return t
	case string:
		return RedactString(t)
	default:
		return v
	}
}

// RedactJSON marshals v after masking any sensitive fields.
func RedactJSON(v interface{}) string {
	if v == nil {
		return ""
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var generic interface{}
	if err := json.Unmarshal(raw, &generic); err != nil {
		return RedactString(string(raw))
	}
	out, err := json.Marshal(redactValue(generic))
	if err != nil {
		return ""
	}
	return string(out)
}
