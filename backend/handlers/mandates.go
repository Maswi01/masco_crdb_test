package handlers

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"masco_crdb_backend/config"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// MandatesHandler handles mandate-related endpoints
type MandatesHandler struct {
	DB              *sql.DB
	TokenManager    *TokenManager
	PaymentsHandler *PaymentsHandler
	AuditLogger     *AuditLogger
}

// CreateMandateRequest is the payload for creating a mandate
type CreateMandateRequest struct {
	CustomerID        int     `json:"customerId"`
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

func logChecksumDebug(flow string, requestID string, debitLast4 string, partnerID string, hashingSalt string, checksum string) {
	maskedSalt := ""
	if len(hashingSalt) <= 8 {
		maskedSalt = hashingSalt
	} else {
		maskedSalt = hashingSalt[:4] + "..." + hashingSalt[len(hashingSalt)-4:]
	}
	fmt.Printf("[CRDB CHECKSUM DEBUG] flow=%s requestId=%q requestIdLen=%d debitLast4=%q debitLast4Len=%d partnerId=%q partnerIdLen=%d saltMask=%q saltLen=%d checksum=%s\n",
		flow,
		requestID,
		len(requestID),
		debitLast4,
		len(debitLast4),
		partnerID,
		len(partnerID),
		maskedSalt,
		len(hashingSalt),
		checksum,
	)
}

// convertDDMMYYYYToISO converts DD/MM/YYYY to YYYY-MM-DD (stub)
func convertDDMMYYYYToISO(date string) string {
	// Support both DD/MM/YYYY and DD-MM-YYYY
	if len(date) == 10 {
		if date[2] == '/' && date[5] == '/' {
			// DD/MM/YYYY
			return date[6:] + "-" + date[3:5] + "-" + date[0:2]
		} else if date[2] == '-' && date[5] == '-' {
			// DD-MM-YYYY
			return date[6:] + "-" + date[3:5] + "-" + date[0:2]
		}
	}
	return date
}
func (h *MandatesHandler) RecentCrdbCalls(w http.ResponseWriter, r *http.Request) {
	// Outbound requests (from database crdb_requests_logs)
	type OutboundEntry struct {
		Time        time.Time `json:"time"`
		URL         string    `json:"url"`
		Checksum    string    `json:"checksum"`
		RequestBody string    `json:"request_body"`
		Curl        string    `json:"curl"`
		HTTPStatus  int       `json:"http_status"`
		CRDBCode    int       `json:"crdb_code"`
		CRDBMessage string    `json:"crdb_message"`
		RawResponse string    `json:"raw_response"`
		Direction   string    `json:"direction"`
	}

	// Query outbound requests from database
	var outbound []OutboundEntry
	rows, err := h.DB.Query(`
		SELECT created_at, url, checksum, request_body, http_status, crdb_code, crdb_message, raw_response, curl_command
		FROM crdb_requests_logs
		ORDER BY created_at DESC
		LIMIT 50
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var e OutboundEntry
			var requestBody, rawResponse, curlCmd sql.NullString
			if err := rows.Scan(&e.Time, &e.URL, &e.Checksum, &requestBody, &e.HTTPStatus, &e.CRDBCode, &e.CRDBMessage, &rawResponse, &curlCmd); err == nil {
				e.RequestBody = requestBody.String
				e.RawResponse = rawResponse.String
				e.Direction = "outbound"
				e.Curl = curlCmd.String
				outbound = append(outbound, e)
			}
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "failed to read outbound requests", http.StatusInternalServerError)
			return
		}
	}

	// Callbacks (from mandates/payments, all rows)
	type CallbackEntry struct {
		ID        int       `json:"id"`
		Type      string    `json:"type"`
		Reference int       `json:"reference"`
		Status    string    `json:"status"`
		RequestId string    `json:"requestId"`
		UpdatedAt time.Time `json:"updatedAt"`
		Direction string    `json:"direction"`
	}
	var callbacks []CallbackEntry
	callbackRows, err := h.DB.Query(`SELECT id, 'mandate' as type, IFNULL(crdb_reference, 0), status, request_id, updated_at FROM mandates ORDER BY updated_at DESC LIMIT 10`)
	if err == nil {
		defer callbackRows.Close()
		for callbackRows.Next() {
			var e CallbackEntry
			if err := callbackRows.Scan(&e.ID, &e.Type, &e.Reference, &e.Status, &e.RequestId, &e.UpdatedAt); err == nil {
				e.Direction = "callback"
				callbacks = append(callbacks, e)
			}
		}
		if err := callbackRows.Err(); err != nil {
			http.Error(w, "failed to read mandate callbacks", http.StatusInternalServerError)
			return
		}
	}
	rows2, err2 := h.DB.Query(`SELECT id, 'payment' as type, IFNULL(transaction_reference, 0), status, request_id, updated_at FROM payments ORDER BY updated_at DESC LIMIT 10`)
	if err2 == nil {
		defer rows2.Close()
		for rows2.Next() {
			var e CallbackEntry
			if err := rows2.Scan(&e.ID, &e.Type, &e.Reference, &e.Status, &e.RequestId, &e.UpdatedAt); err == nil {
				e.Direction = "callback"
				callbacks = append(callbacks, e)
			}
		}
		if err := rows2.Err(); err != nil {
			http.Error(w, "failed to read payment callbacks", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Outbound  []OutboundEntry `json:"outbound"`
		Callbacks []CallbackEntry `json:"callbacks"`
	}{
		Outbound:  outbound,
		Callbacks: callbacks,
	})
}

// Unified CRDB callback handler for both mandate and payment status updates
type CrdbUnifiedCallback struct {
	CallbackType string          `json:"callbackType"`
	RequestId    string          `json:"requestId"`
	Status       string          `json:"status"`
	Data         json.RawMessage `json:"data"`
}

// flexibleInt unmarshals from either a JSON number (10212), a JSON float
// (18050.0), or a quoted JSON string ("10212"). CRDB sends the reference as
// a float, which would otherwise fail to decode into a plain int.
type flexibleInt int

func (f *flexibleInt) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	s = strings.Trim(s, `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	// Parse as float first so values like "18050.0" are accepted, then
	// truncate to an int (references are whole numbers).
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*f = flexibleInt(int(n))
	return nil
}

// flexibleFloat unmarshals from either a JSON number (1000.00) or a quoted
// JSON string ("1000.00"). CRDB may send monetary amounts in either form.
type flexibleFloat float64

func (f *flexibleFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	s = strings.Trim(s, `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*f = flexibleFloat(n)
	return nil
}

type CrdbMandateStatusData struct {
	Reference flexibleInt `json:"reference"`
	Status    string      `json:"status"`
}

type CrdbPaymentStatusData struct {
	Reference            flexibleInt    `json:"reference"`
	PhoneNumber          *string        `json:"phoneNumber,omitempty"`
	AccountNumber        *string        `json:"accountNumber,omitempty"`
	Amount               *flexibleFloat `json:"amount,omitempty"`
	TransferResponse     *string        `json:"transferResponse,omitempty"`
	TransactionReference *string        `json:"transactionReference,omitempty"`
	CollectionDate       *string        `json:"collectionDate,omitempty"`
	TransactionDateTime  *string        `json:"transactionDateTime,omitempty"`
	Remarks              *string        `json:"remarks,omitempty"`
}

// POST /api/crdb/callback
func (h *MandatesHandler) CrdbUnifiedCallback(w http.ResponseWriter, r *http.Request) {
	// Read the raw body once so we can log exactly what CRDB sent if parsing fails.
	rawBody, readErr := io.ReadAll(r.Body)
	if readErr != nil {
		fmt.Printf("[CALLBACK DEBUG] body read error: %v\n", readErr)
		http.Error(w, "failed to read callback body", http.StatusBadRequest)
		return
	}
	contentType := r.Header.Get("Content-Type")
	// Strip a UTF-8 BOM if present; some clients prepend it and it breaks JSON decoding.
	rawBody = bytes.TrimPrefix(rawBody, []byte{0xEF, 0xBB, 0xBF})

	fmt.Printf("[CALLBACK DEBUG] received remote=%s content-type=%q len=%d raw=%q\n", r.RemoteAddr, contentType, len(rawBody), string(rawBody))

	// reasonPtr returns a pointer to a string, used to record parse failures.
	reasonPtr := func(s string) *string { return &s }

	var cb CrdbUnifiedCallback
	if err := json.Unmarshal(rawBody, &cb); err != nil {
		fmt.Printf("[CALLBACK PARSE ERROR] content-type=%q err=%v raw=%q\n", contentType, err, string(rawBody))
		h.logCallback("unknown", "", 0, "parse_error", reasonPtr(err.Error()), nil, nil, json.RawMessage(rawBody))
		http.Error(w, "invalid callback payload", http.StatusBadRequest)
		return
	}

	fmt.Printf("[CALLBACK DEBUG] parsed callbackType=%q requestId=%q status=%q data=%q\n", cb.CallbackType, cb.RequestId, cb.Status, string(cb.Data))

	switch cb.CallbackType {
	case "REQUEST_STATUS":
		{
			var data CrdbMandateStatusData
			if err := json.Unmarshal(cb.Data, &data); err != nil {
				fmt.Printf("[CALLBACK PARSE ERROR] mandate data content-type=%q err=%v raw=%q data=%q\n", contentType, err, string(rawBody), string(cb.Data))
				h.logCallback("mandate", cb.RequestId, 0, "parse_error", reasonPtr(err.Error()), nil, nil, cb.Data)
				http.Error(w, "invalid mandate status data", http.StatusBadRequest)
				return
			}

			fmt.Printf("[CALLBACK DEBUG] mandate data reference=%d status=%q\n", int(data.Reference), data.Status)

			// Check current mandate status
			var currentStatus string
			err := h.DB.QueryRow(`SELECT status FROM mandates WHERE request_id = ?`, cb.RequestId).Scan(&currentStatus)
			if err != nil && err != sql.ErrNoRows {
				fmt.Printf("[CALLBACK DEBUG] mandate lookup db error: %v\n", err)
				http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
				return
			}
			fmt.Printf("[CALLBACK DEBUG] mandate currentStatus=%q (sqlNoRows=%t) for requestId=%q\n", currentStatus, err == sql.ErrNoRows, cb.RequestId)

			callbackStatus := strings.ToLower(data.Status)
			if currentStatus == "Cancelled" || currentStatus == "Completed" || currentStatus == "Rejected" {
				fmt.Printf("[CALLBACK DEBUG] rejecting callback for terminal mandate requestId=%q currentStatus=%q status=%q\n", cb.RequestId, currentStatus, data.Status)
				http.Error(w, currentStatus+" mandate cannot receive status callbacks", http.StatusBadRequest)
				return
			}

			// If mandate is Active, only accept cancellation callbacks
			if currentStatus == "Active" {
				if callbackStatus != "cancelled" && callbackStatus != "canceled" {
					fmt.Printf("[CALLBACK DEBUG] rejecting non-cancellation callback for Active mandate requestId=%q status=%q\n", cb.RequestId, data.Status)
					http.Error(w, "Active mandate can only receive cancellation callbacks", http.StatusBadRequest)
					return
				}
			}

			// Normalize status to match database ENUM values
			status := "Waiting Approval"
			switch callbackStatus {
			case "approved", "success", "successful":
				status = "Active"
			case "rejected", "failed":
				status = "Rejected"
			case "cancelled", "canceled":
				status = "Cancelled"
			default:
				status = "Waiting Approval"
			}

			// Log callback with original status from CRDB
			h.logCallback("mandate", cb.RequestId, int(data.Reference), data.Status, nil, nil, nil, cb.Data)

			res, err := h.DB.Exec(`UPDATE mandates SET status = ?, crdb_reference = ? WHERE request_id = ? AND status NOT IN ('Cancelled', 'Completed', 'Rejected')`, status, int(data.Reference), cb.RequestId)
			if err != nil {
				fmt.Printf("[CALLBACK DEBUG] mandate update db error: %v\n", err)
				http.Error(w, "Database update failed: "+err.Error(), http.StatusInternalServerError)
				return
			}
			rows, _ := res.RowsAffected()
			var respMsg string
			if rows > 0 {
				respMsg = "Mandate status updated to " + status
			} else {
				respMsg = "Mandate not found for update"
			}
			fmt.Printf("[CALLBACK DEBUG] mandate update done requestId=%q newStatus=%q rowsAffected=%d\n", cb.RequestId, status, rows)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestId":  cb.RequestId,
				"receivedAt": time.Now(),
				"message":    respMsg,
			})
			return
		}
	case "PAYMENT_STATUS":
		var data CrdbPaymentStatusData
		if err := json.Unmarshal(cb.Data, &data); err != nil {
			fmt.Printf("[CALLBACK PARSE ERROR] payment data content-type=%q err=%v raw=%q data=%q\n", contentType, err, string(rawBody), string(cb.Data))
			http.Error(w, "invalid payment status data", http.StatusBadRequest)
			return
		}

		// Delegate to PaymentsHandler
		err := h.PaymentsHandler.HandlePaymentCallback(cb.RequestId, cb.Status, data, cb.Data, h.logCallback)
		if err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "Mandate not found or not Active", http.StatusBadRequest)
			} else {
				http.Error(w, "Failed to create payment record: "+err.Error(), http.StatusInternalServerError)
			}
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"requestId":  cb.RequestId,
			"receivedAt": time.Now(),
			"message":    "Payment created successfully",
		})
		return
	default:
		fmt.Printf("[CALLBACK DEBUG] unhandled callbackType=%q requestId=%q raw=%q\n", cb.CallbackType, cb.RequestId, string(rawBody))
		http.Error(w, "unsupported callbackType: "+cb.CallbackType, http.StatusBadRequest)
		return
	}
}

func (h *MandatesHandler) CreateMandate(w http.ResponseWriter, r *http.Request) {
	var req CreateMandateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	// Extract user id from JWT using secret from config
	userID := 0
	authHeader := r.Header.Get("Authorization")
	jwtSecret := loadJWTSecret(h.DB)
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		token, _ := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
			return []byte(jwtSecret), nil
		})
		if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
			if sub, ok := claims["sub"].(float64); ok {
				userID = int(sub)
			}
		}
	}
	if userID == 0 {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}

	cfg := loadCRDBConfig()
	requestID := uuid.New().String()

	// Use last 4 digits of debit account for checksum
	debitLast4 := req.DebitAccount
	if len(debitLast4) > 4 {
		debitLast4 = debitLast4[len(debitLast4)-4:]
	}
	inputForHashing := requestID + debitLast4 + cfg.PartnerID + cfg.HashingSalt
	hash := sha256.Sum256([]byte(inputForHashing))
	checksum := hex.EncodeToString(hash[:])
	logChecksumDebug("CreateMandate", requestID, debitLast4, cfg.PartnerID, cfg.HashingSalt, checksum)

	// Use struct with PascalCase JSON tags to match CRDB API
	type crdbMandateRequest struct {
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
	// Convert startDate and endDate to ISO format for DB
	startDateISO := convertDDMMYYYYToISO(req.StartDate)
	endDateISO := convertDDMMYYYYToISO(req.EndDate)
	payload := crdbMandateRequest{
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
	}
	body, _ := json.Marshal(payload)

	token, err := h.TokenManager.GetToken()
	if err != nil {
		http.Error(w, "failed to get CRDB token", http.StatusBadGateway)
		return
	}

	httpReq, _ := http.NewRequest(
		http.MethodPost,
		cfg.SimbankingEP,
		bytes.NewBuffer(body),
	)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("RequestId", requestID)
	httpReq.Header.Set("AppVersion", "1.0.0")
	httpReq.Header.Set("AppId", "MASCO")
	httpReq.Header.Set("Channel", "MASCO")
	httpReq.Close = true

	// Log request details for debugging
	tokenPrefix := token
	if len(token) > 20 {
		tokenPrefix = token[:20]
	}
	fmt.Printf("[CRDB MANDATE REQUEST] URL=%s RequestId=%s TokenPrefix=%s... BodyLength=%d\n",
		cfg.SimbankingEP, requestID, tokenPrefix, len(body))

	// Use configurable timeout for CRDB gateway (default 120s)
	// Force HTTP/1.1 and disable keep-alive to match curl behavior while honoring
	// the configured CRDB timeout for slow upstream header responses.
	client := newCRDBHTTPClient(cfg.TimeoutSeconds)

	startTime := time.Now()
	fmt.Printf("[CRDB] Sending request to %s...\n", cfg.SimbankingEP)
	resp, err := client.Do(httpReq)
	elapsed := time.Since(startTime)
	fmt.Printf("[CRDB] Request completed in %v (err=%v)\n", elapsed, err)

	if err != nil {
		fmt.Printf("[CRDB CONNECTION ERROR] CreateMandate URL=%s Error=%v Duration=%v\n", cfg.SimbankingEP, err, elapsed)
		http.Error(w, fmt.Sprintf("CRDB unreachable: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	rawResp, _ := io.ReadAll(resp.Body)
	fmt.Printf("[CRDB MANDATE RESPONSE] StatusCode=%d Duration=%v\n", resp.StatusCode, elapsed)

	// Handle 401 Unauthorized - token might be expired/invalid
	if resp.StatusCode == http.StatusUnauthorized {
		fmt.Println("[CRDB AUTH ERROR] Received 401 - invalidating cached token and retrying once")
		h.TokenManager.Invalidate()

		// Retry once with fresh token
		newToken, retryErr := h.TokenManager.GetToken()
		if retryErr != nil {
			http.Error(w, "failed to refresh CRDB token", http.StatusBadGateway)
			return
		}

		// Build new request with fresh token
		httpReq.Header.Set("Authorization", "Bearer "+newToken)
		retryStart := time.Now()
		resp, err = client.Do(httpReq)
		retryElapsed := time.Since(retryStart)

		if err != nil {
			fmt.Printf("[CRDB RETRY ERROR] URL=%s Error=%v Duration=%v\n", cfg.SimbankingEP, err, retryElapsed)
			http.Error(w, fmt.Sprintf("CRDB unreachable after retry: %v", err), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		rawResp, _ = io.ReadAll(resp.Body)
		fmt.Printf("[CRDB RETRY RESPONSE] StatusCode=%d Duration=%v\n", resp.StatusCode, retryElapsed)
		token = newToken // Update token for logging
	}

	// Build curl command for frontend display (multiline for readability)
	curlCmd := fmt.Sprintf(
		"curl -X POST '%s' \\\n  -H 'Content-Type: application/json' \\\n  -H 'Accept: application/json' \\\n  -H 'Authorization: Bearer %s' \\\n  -H 'RequestId: %s' \\\n  -H 'AppVersion: 1.0.0' \\\n  -H 'AppId: MASCO' \\\n  -H 'Channel: MASCO' \\\n  -d '%s'",
		cfg.SimbankingEP,
		token,
		requestID,
		string(body),
	)
	appendCrdbCallLog(crdbCallLog{
		Time:        time.Now(),
		URL:         cfg.SimbankingEP,
		Checksum:    checksum,
		RequestBody: string(body),
		Curl:        curlCmd,
		HTTPStatus:  resp.StatusCode,
		RawResponse: string(rawResp),
	})

	// Parse CRDB response to extract code and message for database logging
	fixForParse := func(b []byte) []byte {
		if unq, err := strconv.Unquote(string(b)); err == nil {
			b = []byte(unq)
		}
		re := regexp.MustCompile(`,\s*([}\]])`)
		return re.ReplaceAll(b, []byte("$1"))
	}

	var crdbResp struct {
		ResponseHeader struct {
			StatusCode    int                    `json:"StatusCode"`
			StatusMessage string                 `json:"StatusMessage"`
			StatusDesc    string                 `json:"StatusDesc"`
			ErrorCode     string                 `json:"ErrorCode"`
			ErrorMessage  string                 `json:"ErrorMessage"`
			ErrorMetadata map[string]interface{} `json:"ErrorMetadata"`
		} `json:"ResponseHeader"`
	}
	crdbCode := 0
	crdbMessage := ""
	errorMsg := ""
	if err := json.Unmarshal(fixForParse(rawResp), &crdbResp); err == nil {
		crdbCode = crdbResp.ResponseHeader.StatusCode
		if strings.TrimSpace(crdbResp.ResponseHeader.ErrorMessage) != "" {
			crdbMessage = strings.TrimSpace(crdbResp.ResponseHeader.ErrorMessage)
		} else if strings.TrimSpace(crdbResp.ResponseHeader.StatusDesc) != "" {
			crdbMessage = strings.TrimSpace(crdbResp.ResponseHeader.StatusDesc)
		} else if strings.TrimSpace(crdbResp.ResponseHeader.StatusMessage) != "" {
			crdbMessage = strings.TrimSpace(crdbResp.ResponseHeader.StatusMessage)
		}
	}
	if crdbCode == 0 && resp.StatusCode == http.StatusOK {
		crdbCode = 1000
	}
	if crdbMessage == "" && resp.StatusCode == http.StatusOK {
		crdbMessage = "Success"
	}

	// Log to database
	if resp.StatusCode != http.StatusOK {
		errorMsg = crdbMessage
		if errorMsg == "" {
			errorMsg = "CRDB rejected mandate"
		}
	}
	h.logOutboundRequest(requestID, cfg.SimbankingEP, checksum, resp.StatusCode, crdbCode, crdbMessage, body, rawResp, errorMsg, token, curlCmd)

	if resp.StatusCode != http.StatusOK {
		msg := "CRDB rejected mandate"
		if strings.TrimSpace(crdbResp.ResponseHeader.ErrorMessage) != "" {
			msg = strings.TrimSpace(crdbResp.ResponseHeader.ErrorMessage)
		} else if strings.TrimSpace(crdbResp.ResponseHeader.StatusDesc) != "" {
			msg = strings.TrimSpace(crdbResp.ResponseHeader.StatusDesc)
		} else if strings.TrimSpace(crdbResp.ResponseHeader.StatusMessage) != "" {
			msg = strings.TrimSpace(crdbResp.ResponseHeader.StatusMessage)
		} else if crdbMessage != "" {
			msg = crdbMessage
		}

		if code := strings.TrimSpace(crdbResp.ResponseHeader.ErrorCode); code != "" {
			msg = fmt.Sprintf("%s (%s)", msg, code)
		}

		if len(crdbResp.ResponseHeader.ErrorMetadata) > 0 {
			for _, v := range crdbResp.ResponseHeader.ErrorMetadata {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					msg += ": " + strings.TrimSpace(s)
					break
				}
			}
		}
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Debug: log what is being inserted
	fmt.Printf("[MANDATE INSERT] customer_id=%v, total_amount=%v, installment_amount=%v, start_date=%v, end_date=%v, frequency=%v, frequency_type=%v, request_id=%v\n",
		req.CustomerID,
		req.TotalAmount,
		req.InstallmentAmount,
		startDateISO,
		endDateISO,
		req.Frequency,
		req.FrequencyType,
		requestID,
	)

	// Ensure frequencyType is always lowercased to match enum
	freqType := strings.ToLower(req.FrequencyType)
	fmt.Printf("[MANDATE INSERT DEBUG] customer_id=%v, total_amount=%v, installment_amount=%v, start_date=%v, end_date=%v, frequency=%v, frequency_type=%v, bill_details=%v, status=%v, created_by=%v, request_id=%v\n",
		req.CustomerID,
		req.TotalAmount,
		req.InstallmentAmount,
		startDateISO,
		endDateISO,
		req.Frequency,
		freqType,
		req.BillDetails,
		"Waiting Approval",
		userID,
		requestID,
	)
	_, err = h.DB.Exec(`
			      INSERT INTO mandates (
				      customer_id, total_amount, installment_amount,
				      start_date, end_date, frequency, frequency_type,
				      bill_details, status, created_by, created_at, request_id
			      ) VALUES (?,?,?,?,?,?,?,?,?,?,NOW(),?)
		      `,
		req.CustomerID,
		req.TotalAmount,
		req.InstallmentAmount,
		startDateISO,
		endDateISO,
		req.Frequency,
		freqType,
		req.BillDetails,
		"Waiting Approval",
		userID,
		requestID,
	)

	if err != nil {
		fmt.Printf("[MANDATE INSERT SQL ERROR] %v\n", err)
		http.Error(w, "db insert failed", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(userID, "CREATE_MANDATE", "mandates", 0, nil, req, GetIPAddress(r))
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":     "SUCCESS",
		"request_id": requestID,
	})
}

func loadJWTSecret(_ *sql.DB) string {
	// If you have a global config, use that instead of DB
	// Here, we just call LoadConfig from config.go
	// You may want to optimize this to avoid loading config on every request
	cfg := config.LoadConfig()
	return cfg.JWTSecret
}

/* =========================================================
   LIQUIDATE MANDATE
========================================================= */

type LiquidateMandateRequest struct {
	MandateID    int    `json:"mandate_id"`
	PhoneNumber  string `json:"phone_number"`
	DebitAccount string `json:"debit_account"`
	RequestID    string `json:"request_id"`
}

func (h *MandatesHandler) LiquidateMandate(w http.ResponseWriter, r *http.Request) {
	var req LiquidateMandateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if req.MandateID == 0 {
		http.Error(w, "mandate_id required", http.StatusBadRequest)
		return
	}

	// Fetch customer_id and request_id from the mandate record using the provided mandate_id
	var customerID int
	var originalRequestID string
	err := h.DB.QueryRow("SELECT customer_id, request_id FROM mandates WHERE id = ?", req.MandateID).Scan(&customerID, &originalRequestID)
	if err != nil {
		http.Error(w, "Invalid mandate_id or mandate not found", http.StatusBadRequest)
		return
	}

	today := time.Now()
	tomorrow := today.Add(24 * time.Hour)
	// Format as dd-MM-yyyy for CRDB
	startDate := today.Format("02-01-2006")
	endDate := tomorrow.Format("02-01-2006")

	// Only use needed fields for hashing and payload
	liquidationReq := struct {
		PhoneNumber  string
		DebitAccount string
		BillDetails  string
	}{
		PhoneNumber:  req.PhoneNumber,
		DebitAccount: req.DebitAccount,
		BillDetails:  "Liquidation",
	}

	requestID := originalRequestID // Use original mandate's request ID

	// Extract user id from JWT (same as CreateMandate)
	userID := 0
	authHeader := r.Header.Get("Authorization")
	jwtSecret := loadJWTSecret(h.DB)
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		token, _ := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
			return []byte(jwtSecret), nil
		})
		if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
			if sub, ok := claims["sub"].(float64); ok {
				userID = int(sub)
			}
		}
	}
	if userID == 0 {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}

	// Prepare CRDB request (reuse logic from CreateMandate)
	cfg := loadCRDBConfig()
	// Use the original request ID from the frontend, do not generate a new one
	// requestID is already set from req.RequestID above
	debitLast4 := liquidationReq.DebitAccount
	if len(debitLast4) > 4 {
		debitLast4 = debitLast4[len(debitLast4)-4:]
	}
	inputForHashing := requestID + debitLast4 + cfg.PartnerID + cfg.HashingSalt
	hash := sha256.Sum256([]byte(inputForHashing))
	checksum := hex.EncodeToString(hash[:])
	logChecksumDebug("LiquidateMandate", requestID, debitLast4, cfg.PartnerID, cfg.HashingSalt, checksum)

	type crdbMandateRequest struct {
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
	payload := crdbMandateRequest{
		PartnerId:         cfg.PartnerID,
		Checksum:          checksum,
		PhoneNumber:       liquidationReq.PhoneNumber,
		DebitAccount:      liquidationReq.DebitAccount,
		TotalAmount:       "0.00",
		InstallmentAmount: "0.00",
		StartDate:         startDate,
		EndDate:           endDate,
		Frequency:         "1",
		FrequencyType:     "DAILY",
		BillDetails:       liquidationReq.BillDetails,
	}
	body, _ := json.Marshal(payload)

	httpReq, _ := http.NewRequest(
		http.MethodPost,
		cfg.SimbankingEP,
		bytes.NewBuffer(body),
	)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	token, err := h.TokenManager.GetToken()
	if err != nil {
		http.Error(w, "failed to get CRDB token", http.StatusBadGateway)
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("RequestId", requestID)
	httpReq.Header.Set("AppVersion", "1.0.0")
	httpReq.Header.Set("AppId", "MASCO")
	httpReq.Header.Set("Channel", "MASCO")

	// Use configurable timeout for CRDB gateway (default 120s)
	client := newCRDBHTTPClient(cfg.TimeoutSeconds)
	resp, err := client.Do(httpReq)
	if err != nil {
		fmt.Printf("[CRDB CONNECTION ERROR] LiquidateMandate URL=%s Error=%v\n", cfg.SimbankingEP, err)
		http.Error(w, fmt.Sprintf("CRDB unreachable: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	rawResp, _ := io.ReadAll(resp.Body)

	// Build curl command for frontend display (multiline for readability)
	curlCmd := fmt.Sprintf(
		"curl -X POST '%s' \\\n  -H 'Content-Type: application/json' \\\n  -H 'Accept: application/json' \\\n  -H 'Authorization: Bearer %s' \\\n  -H 'RequestId: %s' \\\n  -H 'AppVersion: 1.0.0' \\\n  -H 'AppId: MASCO' \\\n  -H 'Channel: MASCO' \\\n  -d '%s'",
		cfg.SimbankingEP,
		token,
		requestID,
		string(body),
	)
	appendCrdbCallLog(crdbCallLog{
		Time:        time.Now(),
		URL:         cfg.SimbankingEP,
		Checksum:    checksum,
		RequestBody: string(body),
		Curl:        curlCmd,
		HTTPStatus:  resp.StatusCode,
		RawResponse: string(rawResp),
	})

	// Parse CRDB response to extract code and message for database logging
	fixForParse := func(b []byte) []byte {
		if unq, err := strconv.Unquote(string(b)); err == nil {
			b = []byte(unq)
		}
		re := regexp.MustCompile(`,\s*([}\]])`)
		return re.ReplaceAll(b, []byte("$1"))
	}

	var crdbResp struct {
		ResponseHeader struct {
			StatusCode    int                    `json:"StatusCode"`
			StatusMessage string                 `json:"StatusMessage"`
			StatusDesc    string                 `json:"StatusDesc"`
			ErrorCode     string                 `json:"ErrorCode"`
			ErrorMessage  string                 `json:"ErrorMessage"`
			ErrorMetadata map[string]interface{} `json:"ErrorMetadata"`
		} `json:"ResponseHeader"`
	}
	crdbCode := 0
	crdbMessage := ""
	errorMsg := ""
	if err := json.Unmarshal(fixForParse(rawResp), &crdbResp); err == nil {
		crdbCode = crdbResp.ResponseHeader.StatusCode
		if crdbResp.ResponseHeader.StatusMessage != "" {
			crdbMessage = crdbResp.ResponseHeader.StatusMessage
		} else if crdbResp.ResponseHeader.ErrorMessage != "" {
			crdbMessage = crdbResp.ResponseHeader.ErrorMessage
		}
	}
	if crdbCode == 0 && resp.StatusCode == http.StatusOK {
		crdbCode = 1000
	}
	if crdbMessage == "" && resp.StatusCode == http.StatusOK {
		crdbMessage = "Success"
	}

	// Log to database
	if resp.StatusCode != http.StatusOK {
		errorMsg = crdbMessage
		if errorMsg == "" {
			errorMsg = "CRDB rejected liquidation"
		}
	}
	h.logOutboundRequest(requestID, cfg.SimbankingEP, checksum, resp.StatusCode, crdbCode, crdbMessage, body, rawResp, errorMsg, token, curlCmd)

	if resp.StatusCode != http.StatusOK {
		msg := "CRDB rejected liquidation"
		if crdbMessage != "" {
			msg = crdbMessage
		}
		// If ErrorMetadata has a value, append it
		if len(crdbResp.ResponseHeader.ErrorMetadata) > 0 {
			for _, v := range crdbResp.ResponseHeader.ErrorMetadata {
				if s, ok := v.(string); ok && s != "" {
					msg += ": " + s
					break
				}
			}
		}
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Update the status of the existing mandate to 'Cancelled'
	_, err = h.DB.Exec(`UPDATE mandates SET status = 'Cancelled' WHERE request_id = ?`, requestID)
	if err != nil {
		fmt.Printf("[LIQUIDATION UPDATE ERROR] %v\n", err)
		http.Error(w, "db update failed", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(userID, "LIQUIDATE_MANDATE", "mandates", req.MandateID, nil, req, GetIPAddress(r))
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":     "SUCCESS",
		"request_id": requestID,
	})
}

/* =========================================================
   CALLBACK AUDIT LOG
========================================================= */

type CallbackLogEntry struct {
	ID                   int      `json:"id"`
	CallbackType         string   `json:"callback_type"`
	RequestId            string   `json:"request_id"`
	Reference            int      `json:"reference"`
	Status               string   `json:"status"`
	Amount               *float64 `json:"amount"`
	TransactionReference *string  `json:"transaction_reference"`
	FailureReason        *string  `json:"failure_reason"`
	RawCallback          string   `json:"raw_callback"`
	ReceivedAt           string   `json:"received_at"`
}

type CallbackLogsResponse struct {
	Total int                `json:"total"`
	Logs  []CallbackLogEntry `json:"logs"`
}

func (h *MandatesHandler) GetCallbackLogs(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	callbackType := r.URL.Query().Get("type")   // 'mandate', 'payment', or empty for all
	status := r.URL.Query().Get("status")       // 'success', 'failed', or empty for all
	startDate := r.URL.Query().Get("startDate") // YYYY-MM-DD
	endDate := r.URL.Query().Get("endDate")     // YYYY-MM-DD
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Build WHERE clause
	var whereConditions []string
	var args []interface{}

	if callbackType != "" && (callbackType == "mandate" || callbackType == "payment") {
		whereConditions = append(whereConditions, "callback_type = ?")
		args = append(args, callbackType)
	}

	if status != "" {
		whereConditions = append(whereConditions, "status = ?")
		args = append(args, status)
	}

	if startDate != "" {
		whereConditions = append(whereConditions, "DATE(received_at) >= ?")
		args = append(args, startDate)
	}

	if endDate != "" {
		whereConditions = append(whereConditions, "DATE(received_at) <= ?")
		args = append(args, endDate)
	}

	whereClause := ""
	if len(whereConditions) > 0 {
		whereClause = "WHERE " + strings.Join(whereConditions, " AND ")
	}

	// Get total count
	countQuery := "SELECT COUNT(*) FROM callback_logs " + whereClause
	var total int
	if err := h.DB.QueryRow(countQuery, args...).Scan(&total); err != nil {
		http.Error(w, "failed to get callback logs count", http.StatusInternalServerError)
		return
	}

	// Get paginated logs
	query := `
		SELECT id, callback_type, request_id, reference, status, amount, transaction_reference, failure_reason, raw_callback, received_at
		FROM callback_logs
		` + whereClause + `
		ORDER BY received_at DESC
		LIMIT ? OFFSET ?
	`
	args = append(args, limit, offset)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		http.Error(w, "failed to query callback logs", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var logs []CallbackLogEntry
	for rows.Next() {
		var entry CallbackLogEntry
		if err := rows.Scan(&entry.ID, &entry.CallbackType, &entry.RequestId, &entry.Reference, &entry.Status, &entry.Amount, &entry.TransactionReference, &entry.FailureReason, &entry.RawCallback, &entry.ReceivedAt); err == nil {
			logs = append(logs, entry)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read callback logs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CallbackLogsResponse{
		Total: total,
		Logs:  logs,
	})
}

// Log callback to audit table
func (h *MandatesHandler) logCallback(callbackType string, requestId string, reference int, status string, remarks *string, amount *float64, txnRef *string, rawData json.RawMessage) {
	if h.DB == nil {
		return
	}
	failureReason := ""
	if remarks != nil {
		failureReason = *remarks
	}
	amountVal := 0.0
	if amount != nil {
		amountVal = *amount
	}
	txnRefVal := ""
	if txnRef != nil {
		txnRefVal = *txnRef
	}

	_, err := h.DB.Exec(`
		INSERT INTO callback_logs (callback_type, request_id, reference, status, amount, transaction_reference, failure_reason, raw_callback)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, callbackType, requestId, reference, status, amountVal, txnRefVal, failureReason, string(rawData))
	if err != nil {
		fmt.Printf("[CALLBACK LOG ERROR] %v\n", err)
	}
}

// Log outbound CRDB request to database
func (h *MandatesHandler) logOutboundRequest(requestId string, url string, checksum string, httpStatus int, crdbCode int, crdbMessage string, requestBody []byte, rawResponse []byte, errorMsg string, token string, curl string) {
	// Ensure JSON columns get valid, readable JSON. Try to repair common invalid JSON (trailing commas, quoted blobs),
	// pretty-print when valid, else store as a JSON string so inserts never fail.
	sanitizeForJSON := func(b []byte) string {
		if len(b) == 0 {
			return "null"
		}

		// If the response is already a quoted JSON string, unquote first.
		if unq, err := strconv.Unquote(string(b)); err == nil {
			b = []byte(unq)
		}

		fixTrailingCommas := func(in []byte) []byte {
			// Remove trailing commas before } or ]
			re := regexp.MustCompile(`,\s*([}\]])`)
			return re.ReplaceAll(in, []byte("$1"))
		}

		pretty := func(in []byte) string {
			var tmp interface{}
			if err := json.Unmarshal(in, &tmp); err != nil {
				return ""
			}
			buf, err := json.MarshalIndent(tmp, "", "  ")
			if err != nil {
				return ""
			}
			return string(buf)
		}

		if json.Valid(b) {
			if formatted := pretty(b); formatted != "" {
				return formatted
			}
			return string(b)
		}

		fixed := fixTrailingCommas(b)
		if json.Valid(fixed) {
			if formatted := pretty(fixed); formatted != "" {
				return formatted
			}
			return string(fixed)
		}

		// Last resort: store as JSON string
		wrapped, _ := json.Marshal(string(b))
		return string(wrapped)
	}

	requestBodyJSON := sanitizeForJSON(requestBody)
	rawResponseJSON := sanitizeForJSON(rawResponse)

	// Explicitly set created_at to avoid schemas without a default.
	_, err := h.DB.Exec(`
		INSERT INTO crdb_requests_logs (request_id, url, checksum, http_status, crdb_code, crdb_message, request_body, raw_response, error_message, crdb_token, curl_command, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())
	`, requestId, url, checksum, httpStatus, crdbCode, crdbMessage, requestBodyJSON, rawResponseJSON, errorMsg, token, curl)
	if err != nil {
		fmt.Printf("[OUTBOUND REQUEST LOG ERROR] req_id=%s status=%d err=%v\n", requestId, httpStatus, err)
	}
}

// Get CRDB outbound requests logs
func (h *MandatesHandler) GetOutboundRequestsLogs(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	httpStatus := r.URL.Query().Get("httpStatus")
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Build WHERE clause
	var whereConditions []string
	var args []interface{}

	switch httpStatus {
	case "200":
		whereConditions = append(whereConditions, "http_status = ?")
		args = append(args, 200)
	case "4xx":
		whereConditions = append(whereConditions, "http_status >= ? AND http_status < ?")
		args = append(args, 400, 500)
	case "5xx":
		whereConditions = append(whereConditions, "http_status >= ?")
		args = append(args, 500)
	}

	whereClause := ""
	if len(whereConditions) > 0 {
		whereClause = "WHERE " + strings.Join(whereConditions, " AND ")
	}

	// Get total count
	countQuery := "SELECT COUNT(*) FROM crdb_requests_logs " + whereClause
	var total int
	if err := h.DB.QueryRow(countQuery, args...).Scan(&total); err != nil {
		http.Error(w, "failed to get requests logs count", http.StatusInternalServerError)
		return
	}

	// Get paginated logs
	query := `
		SELECT id, request_id, url, checksum, http_status, crdb_code, crdb_message, request_body, raw_response, error_message, created_at
		FROM crdb_requests_logs
		` + whereClause + `
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`
	args = append(args, limit, offset)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		http.Error(w, "failed to query requests logs", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type OutboundRequestLog struct {
		ID           int    `json:"id"`
		RequestId    string `json:"request_id"`
		URL          string `json:"url"`
		Checksum     string `json:"checksum"`
		HTTPStatus   int    `json:"http_status"`
		CRDBCode     int    `json:"crdb_code"`
		CRDBMessage  string `json:"crdb_message"`
		RequestBody  string `json:"request_body"`
		RawResponse  string `json:"raw_response"`
		ErrorMessage string `json:"error_message"`
		CreatedAt    string `json:"created_at"`
	}

	var logs []OutboundRequestLog
	for rows.Next() {
		var entry OutboundRequestLog
		if err := rows.Scan(&entry.ID, &entry.RequestId, &entry.URL, &entry.Checksum, &entry.HTTPStatus, &entry.CRDBCode, &entry.CRDBMessage, &entry.RequestBody, &entry.RawResponse, &entry.ErrorMessage, &entry.CreatedAt); err == nil {
			logs = append(logs, entry)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read request logs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"total": total,
		"logs":  logs,
	})
}
