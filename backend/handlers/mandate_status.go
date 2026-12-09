package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
)

const (
	maxStatusLookupIDs  = 50
	statusLookupWorkers = 5
)

var statusRequestIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

type MandateStatusRequest struct {
	RequestIDs []string `json:"request_ids"`
}

// MandateStatusResult compares the CRDB status of one mandate with ours. Nothing is written locally.
type MandateStatusResult struct {
	RequestID    string          `json:"request_id"`
	LocalStatus  string          `json:"local_status,omitempty"`
	CRDBStatus   string          `json:"crdb_status,omitempty"`
	Match        string          `json:"match"` // match | mismatch | unknown
	HTTPStatus   int             `json:"http_status,omitempty"`
	Error        string          `json:"error,omitempty"`
	CRDBResponse json.RawMessage `json:"crdb_response,omitempty"`
}

// normalizeMandateStatus maps a CRDB status word onto our status values; "" means unrecognised.
func normalizeMandateStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "approved", "success", "successful", "active":
		return "Active"
	case "rejected", "failed", "declined":
		return "Rejected"
	case "cancelled", "canceled":
		return "Cancelled"
	case "completed", "complete", "expired", "closed":
		return "Completed"
	case "pending", "waiting", "waiting approval", "waiting_approval", "awaiting approval":
		return "Waiting Approval"
	}
	return ""
}

// extractCRDBStatus finds the status string in a CRDB response whose exact shape is not fixed.
func extractCRDBStatus(raw []byte) string {
	b := raw
	if unq, err := strconv.Unquote(string(b)); err == nil {
		b = []byte(unq)
	}
	b = trailingCommaRe.ReplaceAll(b, []byte("$1"))
	var doc interface{}
	if err := json.Unmarshal(b, &doc); err != nil {
		return ""
	}
	var find func(v interface{}, key string, depth int) string
	find = func(v interface{}, key string, depth int) string {
		if depth > 6 {
			return ""
		}
		switch t := v.(type) {
		case map[string]interface{}:
			for k, val := range t {
				if strings.EqualFold(k, key) {
					if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
						return strings.TrimSpace(s)
					}
				}
			}
			for k, val := range t {
				if strings.EqualFold(k, "ResponseHeader") {
					continue
				}
				if s := find(val, key, depth+1); s != "" {
					return s
				}
			}
		case []interface{}:
			for _, val := range t {
				if s := find(val, key, depth+1); s != "" {
					return s
				}
			}
		}
		return ""
	}
	for _, key := range []string{"MandateStatus", "RequestStatus", "PaymentStatus", "Status", "State"} {
		if s := find(doc, key, 0); s != "" {
			return s
		}
	}
	return ""
}

func compareStatuses(local, crdb string) string {
	norm := normalizeMandateStatus(crdb)
	if norm == "" || local == "" {
		return "unknown"
	}
	if strings.EqualFold(strings.TrimSpace(local), norm) {
		return "match"
	}
	return "mismatch"
}

// LookupMandateStatuses queries CRDB for the status of one or many mandates by request id.
func (h *MandatesHandler) LookupMandateStatuses(w http.ResponseWriter, r *http.Request) {
	var req MandateStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	userID := actorID(r)
	if userID == 0 {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}

	seen := map[string]bool{}
	ids := make([]string, 0, len(req.RequestIDs))
	for _, id := range req.RequestIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if !statusRequestIDRe.MatchString(id) {
			http.Error(w, "invalid request id: "+id, http.StatusBadRequest)
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		http.Error(w, "request_ids is required", http.StatusBadRequest)
		return
	}
	if len(ids) > maxStatusLookupIDs {
		http.Error(w, fmt.Sprintf("at most %d request ids per lookup", maxStatusLookupIDs), http.StatusBadRequest)
		return
	}

	cfg := loadCRDBConfig()
	if cfg.MandateStatusEP == "" {
		http.Error(w, "CRDB mandate status endpoint not configured", http.StatusInternalServerError)
		return
	}
	if h.TokenManager == nil {
		http.Error(w, "token manager not configured", http.StatusInternalServerError)
		return
	}
	if _, err := h.TokenManager.GetToken(); err != nil {
		http.Error(w, "failed to get CRDB token", http.StatusBadGateway)
		return
	}

	results := make([]MandateStatusResult, len(ids))
	var toQuery []int
	for i, id := range ids {
		results[i] = MandateStatusResult{RequestID: id, Match: "unknown"}
		// Only mandates inside the caller's branch scope may be queried.
		var mandateID int
		var local string
		err := h.DB.QueryRow(`SELECT id, status FROM mandates WHERE request_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&mandateID, &local)
		if err == nil {
			err = userCanAccessMandate(h.DB, userID, mandateID)
		} else if errors.Is(err, sql.ErrNoRows) {
			err = errNotFound
		}
		if err != nil {
			if errors.Is(err, errNotFound) {
				results[i].Error = "mandate not found"
			} else {
				fmt.Printf("[MANDATE STATUS] local lookup failed request_id=%s err=%v\n", id, err)
				results[i].Error = "lookup failed"
			}
			continue
		}
		results[i].LocalStatus = local
		toQuery = append(toQuery, i)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for n := 0; n < statusLookupWorkers; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				h.lookupOneMandateStatus(cfg, &results[i])
			}
		}()
	}
	for _, i := range toQuery {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func (h *MandatesHandler) lookupOneMandateStatus(cfg crdbConfig, res *MandateStatusResult) {
	url := strings.TrimRight(cfg.MandateStatusEP, "/") + "/" + neturl.PathEscape(res.RequestID)
	client := newCRDBHTTPClient(cfg.TimeoutSeconds)

	var (
		status    int
		raw       []byte
		requestID string
		token     string
	)
	for attempt := 0; attempt < 2; attempt++ {
		var err error
		token, err = h.TokenManager.GetToken()
		if err != nil {
			res.Error = "failed to get CRDB token"
			return
		}
		requestID = uuid.New().String()
		httpReq, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			res.Error = "failed to build request"
			return
		}
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+token)
		httpReq.Header.Set("RequestId", requestID)
		httpReq.Header.Set("Channel", "MASCO")
		httpReq.Header.Set("AppId", "MASCO")
		httpReq.Header.Set("AppVersion", "1.0.0")

		resp, err := client.Do(httpReq)
		if err != nil {
			fmt.Printf("[MANDATE STATUS] request failed request_id=%s err=%v\n", res.RequestID, err)
			res.Error = "CRDB unreachable"
			return
		}
		raw, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		status = resp.StatusCode
		if status == http.StatusUnauthorized && attempt == 0 {
			h.TokenManager.Invalidate()
			continue
		}
		break
	}
	res.HTTPStatus = status

	curl := fmt.Sprintf("curl -X GET \"%s\" \\\n  -H \"Accept: application/json\" \\\n  -H \"Authorization: Bearer %s\" \\\n  -H \"RequestId: %s\" \\\n  -H \"Channel: MASCO\" \\\n  -H \"AppId: MASCO\" \\\n  -H \"AppVersion: 1.0.0\"",
		url, token, requestID)
	code, logMsg, userMsg := parseCRDBFailure(raw, status)
	errMsg := ""
	if status != http.StatusOK {
		errMsg = userMsg
	}
	h.logOutboundRequest(requestID, url, "", status, code, logMsg, nil, raw, errMsg, curl)
	fmt.Printf("[MANDATE STATUS] request_id=%s crdb_request_id=%s http=%d\n", res.RequestID, requestID, status)

	if len(raw) > 0 && json.Valid(raw) {
		res.CRDBResponse = json.RawMessage(raw)
	}
	if status != http.StatusOK {
		res.Error = fmt.Sprintf("CRDB returned status %d: %s", status, userMsg)
		return
	}
	res.CRDBStatus = extractCRDBStatus(raw)
	if res.CRDBStatus == "" {
		res.Error = "status not found in CRDB response"
		return
	}
	res.Match = compareStatuses(res.LocalStatus, res.CRDBStatus)
}
