package handlers

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
)

// CallbackAuthConfig describes the optional authentication applied to the inbound CRDB
// callback. Every configured check must pass. When nothing is configured the callback
// stays open (preserving the existing integration) and Enabled() reports false.
type CallbackAuthConfig struct {
	SharedSecret string // X-Callback-Secret header or "Authorization: Bearer <secret>"
	HMACSecret   string // hex HMAC-SHA256 of the raw body in X-Callback-Signature
	AllowedIPs   string // comma-separated IPs/CIDRs matched against the client address
}

func (c CallbackAuthConfig) Enabled() bool {
	return c.SharedSecret != "" || c.HMACSecret != "" || strings.TrimSpace(c.AllowedIPs) != ""
}

// CallbackAuth protects the public CRDB callback endpoint.
func CallbackAuth(cfg CallbackAuthConfig) func(http.Handler) http.Handler {
	allowed := parseIPList(cfg.AllowedIPs)
	return func(next http.Handler) http.Handler {
		if !cfg.Enabled() {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			deny := func(reason string) {
				log.Printf("[CALLBACK AUTH] rejected from %s: %s", ClientIP(r), reason)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			}

			// A configured allow-list that parsed to nothing must fail closed.
			if strings.TrimSpace(cfg.AllowedIPs) != "" {
				ip := net.ParseIP(ClientIP(r))
				ok := false
				if ip != nil {
					for _, n := range allowed {
						if n.Contains(ip) {
							ok = true
							break
						}
					}
				}
				if !ok {
					deny("source address not allowed")
					return
				}
			}

			if cfg.SharedSecret != "" {
				supplied := r.Header.Get("X-Callback-Secret")
				if supplied == "" {
					if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
						supplied = strings.TrimPrefix(auth, "Bearer ")
					}
				}
				if !constantTimeEqual(supplied, cfg.SharedSecret) {
					deny("invalid shared secret")
					return
				}
			}

			if cfg.HMACSecret != "" {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, "failed to read callback body", http.StatusBadRequest)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
				mac := hmac.New(sha256.New, []byte(cfg.HMACSecret))
				mac.Write(body)
				expected := hex.EncodeToString(mac.Sum(nil))
				supplied := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(r.Header.Get("X-Callback-Signature")), "sha256="))
				if !constantTimeEqual(supplied, expected) {
					deny("invalid signature")
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}
