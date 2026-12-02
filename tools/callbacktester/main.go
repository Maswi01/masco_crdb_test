package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// This mini-system runs as a small HTTP server that:
//   - Exposes a fake CRDB mandate endpoint at /sim/mandate.
//   - Provides a simple HTML frontend at / to view received mandates
//     and send callbacks into the main backend's /api/crdb/callback.

// Payloads mirror the backend's CrdbCallbackPayload and nested data.

type callbackPayload struct {
	CallbackType string          `json:"callbackType"`
	RequestID    string          `json:"requestId"`
	Status       string          `json:"status"`
	Data         json.RawMessage `json:"data"`
}

// Simulated mandate request payload (matches backend's simbankingRequest).
type simMandateRequest struct {
	Checksum          string `json:"Checksum"`
	PartnerID         string `json:"PartnerId"`
	PhoneNumber       string `json:"PhoneNumber"`
	DebitAccount      string `json:"DebitAccount"`
	TotalAmount       string `json:"TotalAmount"`
	InstallmentAmount string `json:"InstallmentAmount"`
	StartDate         string `json:"StartDate"`
	EndDate           string `json:"EndDate"`
	FrequencyType     string `json:"FrequencyType"`
	Frequency         string `json:"Frequency"`
	BillDetails       string `json:"BillDetails"`
}

type receivedMandate struct {
	RequestID string            `json:"requestId"`
	Ref       int               `json:"reference"`
	Payload   simMandateRequest `json:"payload"`
	Received  time.Time         `json:"receivedAt"`
	Status    string            `json:"status"` // Local simulator status: Waiting Approval, Active, Rejected, Cancelled
}

type serverState struct {
	backendBase string
	mu          sync.Mutex
	mandates    []receivedMandate
	nextRef     int

	db        *sql.DB
	jwtSecret []byte
}

func main() {
	listen := flag.String("listen", ":9090", "Address to listen on, e.g. :9090")
	backend := flag.String("backend", "https://system.mascocredit.co.tz", "Base URL of the main backend (no trailing slash)")
	flag.Parse()

	cfg := LoadConfig()
	db, err := OpenDB(cfg)
	if err != nil {
		log.Fatalf("failed to open DB: %v", err)
	}

	s := &serverState{
		backendBase: *backend,
		nextRef:     1000,
		db:          db,
		jwtSecret:   []byte(cfg.JWTSecret),
	}

	http.HandleFunc("/", s.handleIndex)
	http.HandleFunc("/auth/login", s.handleLogin)
	http.HandleFunc("/sim/mandate", s.handleSimMandate)
	http.HandleFunc("/sim/state", s.handleState)
	http.HandleFunc("/sim/callback", s.handleProxyCallback)

	log.Printf("callback tester listening on %s (backend=%s)", *listen, *backend)
	if err := http.ListenAndServe(*listen, nil); err != nil {
		log.Fatalf("listen: %v", err)
	}
}

// handleIndex serves the simple static HTML UI.
func (s *serverState) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	wd, err := os.Getwd()
	if err != nil {
		http.Error(w, "failed to determine working directory", http.StatusInternalServerError)
		return
	}
	// Support running either from repo root (go run ./tools/callbacktester)
	// or from the callbacktester folder (cd tools/callbacktester; go run .).
	rootRelative := filepath.Join(wd, "tools", "callbacktester", "static", "index.html")
	localRelative := filepath.Join(wd, "static", "index.html")
	path := ""
	if _, err := os.Stat(rootRelative); err == nil {
		path = rootRelative
	} else if _, err := os.Stat(localRelative); err == nil {
		path = localRelative
	} else {
		http.Error(w, "index.html not found", http.StatusInternalServerError)
		return
	}
	http.ServeFile(w, r, path)
}

// handleSimMandate simulates the CRDB mandate endpoint the backend calls.
// Point SIMBANKING_EP in the backend to http://localhost:9090/sim/mandate
// to route CreateMandate through this mini-system.
func (s *serverState) handleSimMandate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req simMandateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("sim/mandate: invalid payload: %v", err)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	reqID := r.Header.Get("RequestId")
	if reqID == "" {
		// fall back to timestamp-based id
		reqID = fmt.Sprintf("SIM-%d", time.Now().UnixNano())
	}

	s.mu.Lock()
	ref := s.nextRef
	s.nextRef++
	s.mandates = append(s.mandates, receivedMandate{
		RequestID: reqID,
		Ref:       ref,
		Payload:   req,
		Received:  time.Now(),
		Status:    "Waiting Approval",
	})
	s.mu.Unlock()

	resp := map[string]any{
		"statusCode": 200,
		"message":    "Success",
		"requestId":  reqID,
		"data": map[string]any{
			"requestId": reqID,
			"reference": ref,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// handleState returns the in-memory list of mandates received by the simulator.
func (s *serverState) handleState(w http.ResponseWriter, r *http.Request) {
	if !s.requireAuth(w, r) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"mandates": s.mandates,
	})
}

// handleProxyCallback accepts a callback payload from the mini-frontend
// and forwards it to the real backend /api/crdb/callback endpoint.
func (s *serverState) handleProxyCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireAuth(w, r) {
		return
	}
	defer r.Body.Close()

	var payload callbackPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		log.Printf("sim/callback: invalid payload: %v", err)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	// Update local simulator status for REQUEST_STATUS callbacks so the
	// frontend can group mandates into Waiting Approval / Active / Cancelled.
	if payload.CallbackType == "REQUEST_STATUS" {
		s.mu.Lock()
		for i := range s.mandates {
			if s.mandates[i].RequestID != payload.RequestID {
				continue
			}
			cur := s.mandates[i].Status
			switch payload.Status {
			case "APPROVED":
				if cur == "" || cur == "Waiting Approval" {
					s.mandates[i].Status = "Active"
				}
			case "REJECTED":
				if cur == "" || cur == "Waiting Approval" {
					s.mandates[i].Status = "Rejected"
				}
			case "CANCELLED":
				s.mandates[i].Status = "Cancelled"
			}
			break
		}
		s.mu.Unlock()
	}

	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("sim/callback: marshal error: %v", err)
		http.Error(w, "marshal error", http.StatusInternalServerError)
		return
	}

	url := fmt.Sprintf("%s/api/crdb/callback", s.backendBase)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		log.Printf("sim/callback: build request error: %v", err)
		http.Error(w, "failed to build backend request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("sim/callback: backend HTTP error: %v", err)
		http.Error(w, "backend unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Read backend response so we can optionally update local simulator
	// status (e.g. mark mandates Fully Paid) before returning it.
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("sim/callback: read response error: %v", err)
		http.Error(w, "failed to read backend response", http.StatusBadGateway)
		return
	}

	if payload.CallbackType == "PAYMENT_STATUS" {
		var backendResp struct {
			MandateStatus string `json:"mandate_status"`
		}
		if err := json.Unmarshal(respBody, &backendResp); err == nil && backendResp.MandateStatus != "" {
			s.mu.Lock()
			for i := range s.mandates {
				if s.mandates[i].RequestID == payload.RequestID {
					s.mandates[i].Status = backendResp.MandateStatus
					break
				}
			}
			s.mu.Unlock()
		}
	}

	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	if _, err := w.Write(respBody); err != nil {
		log.Printf("sim/callback: write response error: %v", err)
	}
}

// handleLogin authenticates against the same users table as the main system
// and issues a short-lived JWT that can be used to call /sim/state and
// /sim/callback. /sim/mandate remains unauthenticated so the main backend
// can continue posting mandates.
type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string `json:"token"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

func (s *serverState) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	const qUser = `
		SELECT u.id, u.first_name, u.last_name, u.email, u.password_hash
		FROM users u
		WHERE u.email = ? AND u.status = 'Active' AND u.deleted_at IS NULL
		LIMIT 1;
	`
	var (
		userID                     int
		firstName, lastName, email string
		passwordHash               string
	)
	err := s.db.QueryRow(qUser, req.Email).Scan(&userID, &firstName, &lastName, &email, &passwordHash)
	if err == sql.ErrNoRows {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	} else if err != nil {
		log.Printf("login: query error: %v", err)
		http.Error(w, "error fetching user", http.StatusInternalServerError)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	claims := jwt.MapClaims{
		"sub":   userID,
		"email": email,
		"exp":   time.Now().Add(8 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		log.Printf("login: sign token error: %v", err)
		http.Error(w, "error issuing token", http.StatusInternalServerError)
		return
	}

	resp := loginResponse{
		Token:     signed,
		Email:     email,
		FirstName: firstName,
		LastName:  lastName,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// requireAuth validates a Bearer token issued by handleLogin (or the main
// backend, as long as JWT_SECRET matches). It is used to guard admin-style
// simulator endpoints like /sim/state and /sim/callback.
func (s *serverState) requireAuth(w http.ResponseWriter, r *http.Request) bool {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "missing or invalid authorization header", http.StatusUnauthorized)
		return false
	}

	tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if tokenString == "" {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return false
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return false
	}

	return true
}
