package handlers

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var trailingCommaRe = regexp.MustCompile(`,\s*([}\]])`)

// restructureInFlight stops two concurrent restructures of the same request_id from both reaching CRDB.
var restructureInFlight sync.Map

// RestructureMandateRequest reschedules an Active mandate under its existing request_id.
type RestructureMandateRequest struct {
	MandateID         int     `json:"mandateId"`
	PhoneNumber       string  `json:"phoneNumber"`
	DebitAccount      string  `json:"debitAccount"`
	TotalAmount       float64 `json:"totalAmount"`
	InstallmentAmount float64 `json:"installmentAmount"`
	StartDate         string  `json:"startDate"`
	EndDate           string  `json:"endDate"`
	Frequency         int     `json:"frequency"`
	FrequencyType     string  `json:"frequencyType"`
	BillDetails       string  `json:"billDetails"`
}

type crdbMandatePayload struct {
	PartnerId         string `json:"PartnerId"`
	Checksum          string `json:"Checksum"`
	PhoneNumber       string `json:"PhoneNumber"`
	DebitAccount      string `json:"DebitAccount"`
	TotalAmount       string `json:"TotalAmount"`
	InstallmentAmount string `json:"InstallmentAmount"`
	StartDate         string `json:"StartDate"`
	EndDate           string `json:"EndDate"`
	Frequency         string `json:"Frequency"`
	FrequencyType     string `json:"FrequencyType"`
	BillDetails       string `json:"BillDetails"`
}

// crdbRestructureResult is what CRDB issues for a restructure: a new request id and reference that
// identify the replacement mandate in later status callbacks.
type crdbRestructureResult struct {
	RequestID string
	Reference sql.NullInt64
}

// parseRestructureSuccess reads ResponseBody.RequestId and ResponseBody.Reference from a successful response.
func parseRestructureSuccess(raw []byte) crdbRestructureResult {
	b := raw
	if unq, err := strconv.Unquote(string(b)); err == nil {
		b = []byte(unq)
	}
	b = trailingCommaRe.ReplaceAll(b, []byte("$1"))

	var parsed struct {
		ResponseBody struct {
			RequestID string      `json:"RequestId"`
			Reference interface{} `json:"Reference"`
		} `json:"ResponseBody"`
	}
	var out crdbRestructureResult
	if err := json.Unmarshal(b, &parsed); err != nil {
		return out
	}
	out.RequestID = strings.TrimSpace(parsed.ResponseBody.RequestID)
	switch v := parsed.ResponseBody.Reference.(type) {
	case float64:
		out.Reference = sql.NullInt64{Int64: int64(v), Valid: true}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			out.Reference = sql.NullInt64{Int64: n, Valid: true}
		}
	}
	return out
}

// parseCRDBFailure extracts the CRDB status code, a log message and a user-facing failure message.
func parseCRDBFailure(raw []byte, httpStatus int) (code int, logMsg string, userMsg string) {
	b := raw
	if unq, err := strconv.Unquote(string(b)); err == nil {
		b = []byte(unq)
	}
	b = trailingCommaRe.ReplaceAll(b, []byte("$1"))

	var parsed struct {
		ResponseHeader struct {
			StatusCode    int                    `json:"StatusCode"`
			StatusMessage string                 `json:"StatusMessage"`
			StatusDesc    string                 `json:"StatusDesc"`
			ErrorCode     string                 `json:"ErrorCode"`
			ErrorMessage  string                 `json:"ErrorMessage"`
			ErrorMetadata map[string]interface{} `json:"ErrorMetadata"`
		} `json:"ResponseHeader"`
	}
	hdr := &parsed.ResponseHeader
	if err := json.Unmarshal(b, &parsed); err == nil {
		code = hdr.StatusCode
		for _, s := range []string{hdr.ErrorMessage, hdr.StatusDesc, hdr.StatusMessage} {
			if s = strings.TrimSpace(s); s != "" {
				logMsg = s
				break
			}
		}
	}
	if code == 0 && httpStatus == http.StatusOK {
		code = 1000
	}
	if logMsg == "" && httpStatus == http.StatusOK {
		logMsg = "Success"
	}

	userMsg = logMsg
	if userMsg == "" {
		userMsg = "CRDB rejected restructure"
	}
	if c := strings.TrimSpace(hdr.ErrorCode); c != "" {
		userMsg = fmt.Sprintf("%s (%s)", userMsg, c)
	}
	for _, v := range hdr.ErrorMetadata {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			userMsg += ": " + strings.TrimSpace(s)
			break
		}
	}
	return code, logMsg, userMsg
}

// postMandateToCRDB sends a mandate request to the creation endpoint under the given request id.
// It returns the CRDB HTTP status and, on rejection, a user-facing message; err is set when CRDB
// could not be reached or no token was available. On success the result carries the new request id
// and reference CRDB issued for the replacement mandate.
func (h *MandatesHandler) postMandateToCRDB(requestID string, req CreateMandateRequest) (int, string, crdbRestructureResult, error) {
	var none crdbRestructureResult
	cfg := loadCRDBConfig()

	debitLast4 := req.DebitAccount
	if len(debitLast4) > 4 {
		debitLast4 = debitLast4[len(debitLast4)-4:]
	}
	hash := sha256.Sum256([]byte(requestID + debitLast4 + cfg.PartnerID + cfg.HashingSalt))
	checksum := hex.EncodeToString(hash[:])
	logChecksumDebug("RestructureMandate", requestID, debitLast4)

	body, _ := json.Marshal(crdbMandatePayload{
		PartnerId:         cfg.PartnerID,
		Checksum:          checksum,
		PhoneNumber:       req.PhoneNumber,
		DebitAccount:      req.DebitAccount,
		TotalAmount:       fmt.Sprintf("%.2f", req.TotalAmount),
		InstallmentAmount: fmt.Sprintf("%.2f", req.InstallmentAmount),
		StartDate:         req.StartDate,
		EndDate:           req.EndDate,
		Frequency:         fmt.Sprintf("%d", req.Frequency),
		FrequencyType:     req.FrequencyType,
		BillDetails:       req.BillDetails,
	})

	client := newCRDBHTTPClient(cfg.TimeoutSeconds)
	send := func(token string) (int, []byte, error) {
		httpReq, err := http.NewRequest(http.MethodPost, cfg.SimbankingEP, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+token)
		httpReq.Header.Set("RequestId", requestID)
		cfg.setChannelHeaders(httpReq.Header)
		httpReq.Close = true
		resp, err := client.Do(httpReq)
		if err != nil {
			return 0, nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw, nil
	}

	token, err := h.TokenManager.GetToken()
	if err != nil {
		return 0, "failed to get CRDB token", none, err
	}
	started := time.Now()
	status, raw, err := send(token)
	if err == nil && status == http.StatusUnauthorized {
		fmt.Println("[CRDB AUTH ERROR] Restructure received 401 - invalidating cached token and retrying once")
		h.TokenManager.Invalidate()
		if token, err = h.TokenManager.GetToken(); err != nil {
			return 0, "failed to refresh CRDB token", none, err
		}
		status, raw, err = send(token)
	}
	fmt.Printf("[CRDB RESTRUCTURE] RequestId=%s status=%d duration=%v err=%v\n", requestID, status, time.Since(started), err)
	if err != nil {
		return 0, "CRDB unreachable", none, err
	}

	curl := fmt.Sprintf(
		"curl -X POST '%s' \\\n  -H 'Content-Type: application/json' \\\n  -H 'Accept: application/json' \\\n  -H 'Authorization: Bearer %s' \\\n  -H 'RequestId: %s' \\\n  -H 'AppVersion: %s' \\\n  -H 'AppId: %s' \\\n  -H 'Channel: %s' \\\n  -d '%s'",
		cfg.SimbankingEP, token, requestID, cfg.AppVersion, cfg.AppID, cfg.Channel, string(body))
	appendCrdbCallLog(crdbCallLog{
		Time:        time.Now(),
		URL:         cfg.SimbankingEP,
		Checksum:    checksum,
		RequestBody: string(body),
		Curl:        curl,
		HTTPStatus:  status,
		RawResponse: string(raw),
	})

	code, logMsg, userMsg := parseCRDBFailure(raw, status)
	errorMsg := ""
	if status != http.StatusOK {
		errorMsg = userMsg
	}
	h.logOutboundRequest(requestID, cfg.SimbankingEP, checksum, status, code, logMsg, body, raw, errorMsg, curl)

	if status != http.StatusOK {
		return status, userMsg, none, nil
	}
	return status, "", parseRestructureSuccess(raw), nil
}

// RestructureMandate reschedules an Active mandate: CRDB is called with the original request id, then the
// old row is closed ('Cancelled') and a new 'Waiting Approval' row under the new request_id CRDB issued replaces it.
// Like a new direct debit request, the new row becomes Active only when the customer's approval callback arrives.
func (h *MandatesHandler) RestructureMandate(w http.ResponseWriter, r *http.Request) {
	var req RestructureMandateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	userID := actorID(r)
	if userID == 0 {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	if req.MandateID <= 0 {
		http.Error(w, "mandateId is required", http.StatusBadRequest)
		return
	}
	if err := userCanAccessMandate(h.DB, userID, req.MandateID); err != nil {
		writeAccessError(w, err)
		return
	}

	var (
		customerID                          int
		requestID, status                   string
		oldTotal, oldInstallment            float64
		oldStart, oldEnd, oldFreqType, bill sql.NullString
		oldFrequency                        sql.NullInt64
		crdbRef                             sql.NullInt64
	)
	err := h.DB.QueryRow(`
		SELECT customer_id, request_id, status, total_amount, installment_amount,
		       CAST(start_date AS CHAR), CAST(end_date AS CHAR), frequency, frequency_type, bill_details, crdb_reference
		FROM mandates WHERE id = ?`, req.MandateID).
		Scan(&customerID, &requestID, &status, &oldTotal, &oldInstallment, &oldStart, &oldEnd, &oldFrequency, &oldFreqType, &bill, &crdbRef)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "mandate not found", http.StatusNotFound)
			return
		}
		fmt.Printf("[RESTRUCTURE] mandate lookup failed id=%d err=%v\n", req.MandateID, err)
		http.Error(w, "request could not be processed", http.StatusInternalServerError)
		return
	}
	if status != "Active" {
		http.Error(w, "only Active mandates can be restructured", http.StatusConflict)
		return
	}

	create := CreateMandateRequest{
		CustomerID:        customerID,
		PhoneNumber:       req.PhoneNumber,
		DebitAccount:      req.DebitAccount,
		TotalAmount:       req.TotalAmount,
		InstallmentAmount: req.InstallmentAmount,
		StartDate:         req.StartDate,
		EndDate:           req.EndDate,
		Frequency:         req.Frequency,
		FrequencyType:     req.FrequencyType,
		BillDetails:       req.BillDetails,
	}
	if err := validateCreateMandate(&create); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if _, busy := restructureInFlight.LoadOrStore(requestID, true); busy {
		http.Error(w, "a restructure for this mandate is already in progress", http.StatusConflict)
		return
	}
	defer restructureInFlight.Delete(requestID)

	crdbStatus, msg, result, err := h.postMandateToCRDB(requestID, create)
	if err != nil {
		http.Error(w, msg, http.StatusBadGateway)
		return
	}
	if crdbStatus != http.StatusOK {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// The replacement must be tracked under its own id, otherwise callbacks and status lookups cannot tell it from the old mandate.
	if result.RequestID == "" || result.RequestID == requestID {
		fmt.Printf("[RESTRUCTURE CRITICAL] CRDB accepted restructure but returned no new request id: mandate_id=%d old_request_id=%s new_request_id=%q payload=%+v\n",
			req.MandateID, requestID, result.RequestID, create)
		http.Error(w, "CRDB accepted the restructure but did not return a new request id; contact an administrator to reconcile request "+requestID, http.StatusBadGateway)
		return
	}

	newID, err := h.applyRestructure(req.MandateID, result.RequestID, create, userID, result.Reference)
	if err != nil {
		// CRDB already accepted the new schedule; local state must be reconciled by hand.
		fmt.Printf("[RESTRUCTURE CRITICAL] CRDB accepted restructure but local update failed: mandate_id=%d old_request_id=%s new_request_id=%s err=%v payload=%+v\n",
			req.MandateID, requestID, result.RequestID, err, create)
		http.Error(w, "CRDB accepted the restructure but the local update failed; contact an administrator to reconcile request "+result.RequestID, http.StatusInternalServerError)
		return
	}
	fmt.Printf("[RESTRUCTURE] success old_request_id=%s new_request_id=%s old_mandate_id=%d new_mandate_id=%d\n", requestID, result.RequestID, req.MandateID, newID)

	if h.AuditLogger != nil {
		old := map[string]any{
			"mandate_id":         req.MandateID,
			"request_id":         requestID,
			"crdb_reference":     crdbRef.Int64,
			"new_request_id":     result.RequestID,
			"total_amount":       oldTotal,
			"installment_amount": oldInstallment,
			"start_date":         oldStart.String,
			"end_date":           oldEnd.String,
			"frequency":          oldFrequency.Int64,
			"frequency_type":     oldFreqType.String,
			"bill_details":       bill.String,
		}
		_ = h.AuditLogger.LogActionJSON(userID, "RESTRUCTURE_MANDATE", "mandates", int(newID), old, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":              "SUCCESS",
		"request_id":          result.RequestID,
		"previous_request_id": requestID,
		"mandate_id":          newID,
		"previous_mandate_id": req.MandateID,
	})
}

// applyRestructure cancels the old row and inserts the replacement, awaiting customer approval, in one transaction.
// newRequestID and crdbRef are the identifiers CRDB issued for the replacement.
func (h *MandatesHandler) applyRestructure(oldID int, newRequestID string, req CreateMandateRequest, userID int, crdbRef sql.NullInt64) (int64, error) {
	tx, err := h.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`UPDATE mandates SET status = 'Cancelled' WHERE id = ? AND status = 'Active'`, oldID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, errors.New("mandate is no longer Active")
	}

	ins, err := tx.Exec(`
		INSERT INTO mandates (
			customer_id, total_amount, installment_amount,
			start_date, end_date, frequency, frequency_type,
			bill_details, status, created_by, created_at, request_id,
			crdb_reference, restructured_from_id
		) VALUES (?,?,?,?,?,?,?,?,'Waiting Approval',?,NOW(),?,?,?)`,
		req.CustomerID,
		req.TotalAmount,
		req.InstallmentAmount,
		convertDDMMYYYYToISO(req.StartDate),
		convertDDMMYYYYToISO(req.EndDate),
		req.Frequency,
		strings.ToLower(req.FrequencyType),
		req.BillDetails,
		userID,
		newRequestID,
		crdbRef,
		oldID,
	)
	if err != nil {
		return 0, err
	}
	newID, err := ins.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newID, nil
}
