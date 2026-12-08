package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"masco_crdb_backend/models"
	"net/http"
	neturl "net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

var (
	accountNumberRe = regexp.MustCompile(`^[A-Za-z0-9-]{4,32}$`)
	checkNumberRe   = regexp.MustCompile(`^[A-Za-z0-9/_.\- ]{1,50}$`)
	phoneNumberRe   = regexp.MustCompile(`^[0-9+() -]{6,20}$`)
	branchCodeRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,20}$`)
)

func validPersonName(s string, required bool) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return !required
	}
	return len(s) <= 100 && !hasControlChars(s) && !strings.ContainsAny(s, "<>")
}

// validateCustomerFields applies server-side validation regardless of frontend checks.
func validateCustomerFields(first, middle, surname, check, account, phone string) error {
	if !validPersonName(first, true) || !validPersonName(middle, false) || !validPersonName(surname, true) {
		return errors.New("invalid customer name")
	}
	if !checkNumberRe.MatchString(check) {
		return errors.New("invalid check number")
	}
	if !accountNumberRe.MatchString(account) {
		return errors.New("invalid account number")
	}
	if phone != "" && !phoneNumberRe.MatchString(phone) {
		return errors.New("invalid phone number")
	}
	return nil
}

func validateBranchFields(req CreateBranchRequest) error {
	if !validPersonName(req.BranchName, true) || !branchCodeRe.MatchString(req.BranchCode) {
		return errors.New("invalid branch name or code")
	}
	if len(req.Location) > 200 || hasControlChars(req.Location) || strings.ContainsAny(req.Location, "<>") {
		return errors.New("invalid location")
	}
	if req.ContactPhone != "" && !phoneNumberRe.MatchString(req.ContactPhone) {
		return errors.New("invalid contact phone")
	}
	return nil
}

// ensureBranchWritable confirms the branch exists and is within the caller's scope.
func (h *CustomersHandler) ensureBranchWritable(r *http.Request, branchID int) error {
	if branchID <= 0 {
		return fmt.Errorf("%w: invalid branch id", errInvalid)
	}
	var exists int
	if err := h.DB.QueryRow(`SELECT id FROM branches WHERE id = ?`, branchID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("%w: unknown branch", errInvalid)
		}
		return err
	}
	ok, err := userCanAccessBranch(h.DB, actorID(r), branchID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: you do not have access to this branch", errForbidden)
	}
	return nil
}

type CustomersHandler struct {
	DB           *sql.DB
	AuditLogger  *AuditLogger
	TokenManager *TokenManager
}

// Branch represents a bank branch for dropdowns and listings.
type Branch struct {
	ID           int    `json:"id"`
	BranchName   string `json:"branch_name"`
	BranchCode   string `json:"branch_code"`
	Location     string `json:"location"`
	ContactPhone string `json:"contact_phone"`
}

// CreateBranchRequest represents payload to create a new branch.
type CreateBranchRequest struct {
	BranchName   string `json:"branch_name"`
	BranchCode   string `json:"branch_code"`
	Location     string `json:"location"`
	ContactPhone string `json:"contact_phone"`
}

func (h *CustomersHandler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	queryParams := r.URL.Query()
	pageStr := queryParams.Get("page")
	pageSizeStr := queryParams.Get("page_size")
	search := strings.TrimSpace(queryParams.Get("search"))
	branchIDFilterStr := strings.TrimSpace(queryParams.Get("branch_id"))
	createdFrom := strings.TrimSpace(queryParams.Get("created_from"))
	createdTo := strings.TrimSpace(queryParams.Get("created_to"))
	usePagination := pageStr != "" || pageSizeStr != "" || search != "" || branchIDFilterStr != "" || createdFrom != "" || createdTo != ""

	page := 1
	pageSize := 20
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if ps, err := strconv.Atoi(pageSizeStr); err == nil && ps > 0 && ps <= 200 {
		pageSize = ps
	}

	branchIDFilter := 0
	if branchIDFilterStr != "" {
		parsed, err := strconv.Atoi(branchIDFilterStr)
		if err != nil || parsed <= 0 {
			http.Error(w, "invalid branch_id", http.StatusBadRequest)
			return
		}
		branchIDFilter = parsed
	}

	if createdFrom != "" {
		if _, err := time.Parse("2006-01-02", createdFrom); err != nil {
			http.Error(w, "invalid created_from date format, use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
	}

	if createdTo != "" {
		if _, err := time.Parse("2006-01-02", createdTo); err != nil {
			http.Error(w, "invalid created_to date format, use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
	}

	// If no pagination/search params provided, return full list (backwards compatible)
	if !usePagination {
		q := `
			SELECT c.id, c.first_name, c.middle_name, c.surname,
			       c.check_number, c.account_number, c.phone_number,
			       c.branch_id, b.branch_name, c.status, c.created_at
			FROM customers c
			JOIN branches b ON c.branch_id = b.id
			WHERE c.deleted_at IS NULL
		`
		args := make([]any, 0)
		if !hasAllBranches {
			q += " AND c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
			for _, id := range branchIDs {
				args = append(args, id)
			}
		}
		q += ";"

		rows, err := h.DB.Query(q, args...)
		if err != nil {
			http.Error(w, "failed to query customers", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var customers []models.Customer
		for rows.Next() {
			var c models.Customer
			if err := rows.Scan(
				&c.ID,
				&c.FirstName,
				&c.MiddleName,
				&c.Surname,
				&c.CheckNumber,
				&c.AccountNumber,
				&c.PhoneNumber,
				&c.BranchID,
				&c.BranchName,
				&c.Status,
				&c.CreatedAt,
			); err != nil {
				http.Error(w, "failed to scan row", http.StatusInternalServerError)
				return
			}
			customers = append(customers, c)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "failed to read customers", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(customers)
		return
	}

	// Paginated + searchable query
	whereParts := []string{"c.deleted_at IS NULL"}
	args := []any{}
	if !hasAllBranches {
		whereParts = append(whereParts, "c.branch_id IN ("+inClausePlaceholders(len(branchIDs))+")")
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}

	if branchIDFilter > 0 {
		whereParts = append(whereParts, "c.branch_id = ?")
		args = append(args, branchIDFilter)
	}

	if search != "" {
		pattern := "%" + search + "%"
		whereParts = append(whereParts, "(c.first_name LIKE ? OR c.middle_name LIKE ? OR c.surname LIKE ? OR c.account_number LIKE ? OR c.phone_number LIKE ?)")
		args = append(args, pattern, pattern, pattern, pattern, pattern)
	}

	if createdFrom != "" {
		whereParts = append(whereParts, "DATE(c.created_at) >= ?")
		args = append(args, createdFrom)
	}

	if createdTo != "" {
		whereParts = append(whereParts, "DATE(c.created_at) <= ?")
		args = append(args, createdTo)
	}

	whereClause := strings.Join(whereParts, " AND ")
	countQuery := "SELECT COUNT(*) FROM customers c JOIN branches b ON c.branch_id = b.id WHERE " + whereClause

	var total int
	if err := h.DB.QueryRow(countQuery, args...).Scan(&total); err != nil {
		http.Error(w, "failed to count customers", http.StatusInternalServerError)
		return
	}

	listQuery := `
		SELECT c.id, c.first_name, c.middle_name, c.surname,
		       c.check_number, c.account_number, c.phone_number,
		       c.branch_id, b.branch_name, c.status, c.created_at
		FROM customers c
		JOIN branches b ON c.branch_id = b.id
		WHERE ` + whereClause + `
		ORDER BY c.created_at DESC
		LIMIT ? OFFSET ?;
	`
	argsWithPage := append(args, pageSize, (page-1)*pageSize)
	rows, err := h.DB.Query(listQuery, argsWithPage...)
	if err != nil {
		http.Error(w, "failed to query customers", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var customers []models.Customer
	for rows.Next() {
		var c models.Customer
		if err := rows.Scan(
			&c.ID,
			&c.FirstName,
			&c.MiddleName,
			&c.Surname,
			&c.CheckNumber,
			&c.AccountNumber,
			&c.PhoneNumber,
			&c.BranchID,
			&c.BranchName,
			&c.Status,
			&c.CreatedAt,
		); err != nil {
			http.Error(w, "failed to scan row", http.StatusInternalServerError)
			return
		}
		customers = append(customers, c)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read customers", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data":      customers,
		"page":      page,
		"page_size": pageSize,
		"total":     total,
		"total_pages": func() int {
			if pageSize == 0 {
				return 0
			}
			return (total + pageSize - 1) / pageSize
		}(),
	})
}

// ListBranches returns all active branches for use in dropdowns.
func (h *CustomersHandler) ListBranches(w http.ResponseWriter, r *http.Request) {
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	q := `
		SELECT id, branch_name, branch_code, location, contact_phone
		FROM branches
	`
	args := make([]any, 0)
	if !hasAllBranches {
		q += " WHERE id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}
	q += " ORDER BY branch_name"

	rows, err := h.DB.Query(q, args...)
	if err != nil {
		http.Error(w, "failed to query branches", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var branches []Branch
	for rows.Next() {
		var b Branch
		if err := rows.Scan(&b.ID, &b.BranchName, &b.BranchCode, &b.Location, &b.ContactPhone); err != nil {
			http.Error(w, "failed to scan branch", http.StatusInternalServerError)
			return
		}
		branches = append(branches, b)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read branches", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(branches)
}

// CreateBranch inserts a new branch into the branches table.
func (h *CustomersHandler) CreateBranch(w http.ResponseWriter, r *http.Request) {
	var req CreateBranchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.BranchName == "" || req.BranchCode == "" {
		http.Error(w, "branch_name and branch_code are required", http.StatusBadRequest)
		return
	}

	if err := validateBranchFields(req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	const q = `
		INSERT INTO branches (branch_name, branch_code, location, contact_phone, created_at)
		VALUES (?, ?, ?, ?, NOW());
	`

	res, err := h.DB.Exec(q, req.BranchName, req.BranchCode, req.Location, req.ContactPhone)
	if err != nil {
		http.Error(w, "failed to create branch", http.StatusInternalServerError)
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		http.Error(w, "failed to read inserted id", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "CREATE_BRANCH", "branches", int(id), nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":            id,
		"branch_name":   req.BranchName,
		"branch_code":   req.BranchCode,
		"location":      req.Location,
		"contact_phone": req.ContactPhone,
	})
}

// GetAccountBasicDetails fetches account info (name and status flags) from CRDB.
func (h *CustomersHandler) GetAccountBasicDetails(w http.ResponseWriter, r *http.Request) {
	account := strings.TrimSpace(chi.URLParam(r, "account"))
	if account == "" {
		http.Error(w, "account number is required", http.StatusBadRequest)
		return
	}
	// Strict format check: the value is appended to an upstream URL path
	if !accountNumberRe.MatchString(account) {
		http.Error(w, "invalid account number", http.StatusBadRequest)
		return
	}
	if h.TokenManager == nil {
		http.Error(w, "token manager not configured", http.StatusInternalServerError)
		return
	}

	cfg := loadCRDBConfig()
	if cfg.AccountBasicDetailsEP == "" {
		http.Error(w, "CRDB account details endpoint not configured", http.StatusInternalServerError)
		return
	}

	token, err := h.TokenManager.GetToken()
	if err != nil {
		http.Error(w, "failed to get CRDB token", http.StatusBadGateway)
		return
	}

	requestID := uuid.New().String()
	url := strings.TrimRight(cfg.AccountBasicDetailsEP, "/") + "/" + neturl.PathEscape(account)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		http.Error(w, "failed to build request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("RequestId", requestID)
	req.Header.Set("Channel", "MASCO")
	req.Header.Set("AppId", "MASCO")
	req.Header.Set("AppVersion", "1.0.0")

	client := newCRDBHTTPClient(cfg.TimeoutSeconds)
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[CRDB ACCOUNT DETAILS] request failed: %v", err)
		http.Error(w, "CRDB unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	bodyPreview := strings.TrimSpace(string(body))
	if len(bodyPreview) > 500 {
		bodyPreview = bodyPreview[:500] + "..."
	}

	// Build the curl command for troubleshooting; the bearer token is never stored or returned
	curl := fmt.Sprintf(`curl -X GET "%s" \
  -H "Accept: application/json" \
  -H "Authorization: Bearer %s" \
  -H "RequestId: %s" \
	  -H "Channel: MASCO" \
	  -H "AppId: MASCO" \
  -H "AppVersion: 1.0.0"`, url, redactedPlacehold, requestID)

	// Log to crdb_requests_logs
	_, _ = h.DB.Exec(`
		INSERT INTO crdb_requests_logs (request_id, url, checksum, request_body, http_status, crdb_code, crdb_message, raw_response, curl_command, created_at)
		VALUES (?, ?, '', '', ?, 0, '', ?, ?, NOW())
	`, requestID, url, resp.StatusCode, string(body), curl)

	if resp.StatusCode == http.StatusNotFound {
		log.Printf("[CRDB ACCOUNT DETAILS] account=%s request_id=%s status=%d body=%s", account, requestID, resp.StatusCode, bodyPreview)
		http.Error(w, "account not found", http.StatusNotFound)
		return
	}
	if resp.StatusCode >= 400 {
		log.Printf("[CRDB ACCOUNT DETAILS] account=%s request_id=%s status=%d body=%s", account, requestID, resp.StatusCode, bodyPreview)
		http.Error(w, fmt.Sprintf("CRDB rejected account lookup (status %d)", resp.StatusCode), http.StatusBadGateway)
		return
	}

	var parsed struct {
		ResponseData *struct {
			RequestId              string `json:"RequestId"`
			AccountId              string `json:"AccountId"`
			PrimaryCustomerId      string `json:"PrimaryCustomerId"`
			CurrencyCode           string `json:"CurrencyCode"`
			AccountDescription     string `json:"AccountDescription"`
			AccountName            string `json:"AccountName"`
			BranchSortCode         string `json:"BranchSortCode"`
			ChargeFundingAccount   string `json:"ChargeFundingAccount"`
			AccountRightsIndicator string `json:"AccountRightsIndicator"`
			Dormant                string `json:"Dormant"`
			Stopped                string `json:"Stopped"`
			Closed                 string `json:"Closed"`
			JointAccount           string `json:"JointAccount"`
			OpenDate               string `json:"OpenDate"`
			TakeOnDateDate         string `json:"TakeOnDateDate"`
		} `json:"ResponseData"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.ResponseData == nil {
		http.Error(w, "invalid response from CRDB", http.StatusBadGateway)
		return
	}

	respData := parsed.ResponseData

	// Treat empty account/name as not found instead of returning a blank record
	if strings.TrimSpace(respData.AccountId) == "" || strings.TrimSpace(respData.AccountName) == "" {
		http.Error(w, "account not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"crdb_response": respData,
		"curl_command":  curl,
	})
}

// CreateCustomerRequest represents the payload to create a new customer.
type CreateCustomerRequest struct {
	FirstName     string `json:"first_name"`
	MiddleName    string `json:"middle_name"`
	Surname       string `json:"surname"`
	CheckNumber   string `json:"check_number"`
	AccountNumber string `json:"account_number"`
	PhoneNumber   string `json:"phone_number"`
	BranchID      int    `json:"branch_id"`
}

// CreateCustomer inserts a new customer into the database.
func (h *CustomersHandler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	var req CreateCustomerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.FirstName == "" || req.Surname == "" || req.CheckNumber == "" || req.AccountNumber == "" || req.BranchID == 0 {
		http.Error(w, "missing required fields", http.StatusBadRequest)
		return
	}
	if err := validateCustomerFields(req.FirstName, req.MiddleName, req.Surname, req.CheckNumber, req.AccountNumber, req.PhoneNumber); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The submitted branch must be one the caller is allowed to work in
	if err := h.ensureBranchWritable(r, req.BranchID); err != nil {
		writeAccessError(w, err)
		return
	}

	const q = `
		INSERT INTO customers (
			first_name, middle_name, surname,
			check_number, account_number, phone_number,
			branch_id, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'Active', NOW());
	`

	res, err := h.DB.Exec(q,
		req.FirstName,
		req.MiddleName,
		req.Surname,
		req.CheckNumber,
		req.AccountNumber,
		req.PhoneNumber,
		req.BranchID,
	)
	if err != nil {
		log.Printf("CreateCustomer: failed to create customer: %v", err)

		// Return clear validation-style errors for duplicate keys
		if mysqlErr, ok := err.(*mysql.MySQLError); ok && mysqlErr.Number == 1062 {
			msg := "duplicate value"
			if strings.Contains(mysqlErr.Message, "account_number") {
				msg = "account number already exists"
			} else if strings.Contains(mysqlErr.Message, "check_number") {
				msg = "check number already exists"
			}
			http.Error(w, msg, http.StatusBadRequest)
			return
		}

		http.Error(w, "failed to create customer", http.StatusInternalServerError)
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Printf("CreateCustomer: failed to read inserted id: %v", err)
		http.Error(w, "failed to read inserted id", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "CREATE_CUSTOMER", "customers", int(id), nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":             id,
		"first_name":     req.FirstName,
		"middle_name":    req.MiddleName,
		"surname":        req.Surname,
		"check_number":   req.CheckNumber,
		"account_number": req.AccountNumber,
		"phone_number":   req.PhoneNumber,
		"branch_id":      req.BranchID,
		"status":         "Active",
	})
}

// UpdateCustomerRequest represents the payload to update a customer.
type UpdateCustomerRequest struct {
	FirstName     string `json:"first_name"`
	MiddleName    string `json:"middle_name"`
	Surname       string `json:"surname"`
	CheckNumber   string `json:"check_number"`
	AccountNumber string `json:"account_number"`
	PhoneNumber   string `json:"phone_number"`
	BranchID      int    `json:"branch_id"`
}

// UpdateCustomer updates an existing customer in the database.
func (h *CustomersHandler) UpdateCustomer(w http.ResponseWriter, r *http.Request) {
	customerIDStr := chi.URLParam(r, "id")
	customerID, err := strconv.Atoi(customerIDStr)
	if err != nil {
		http.Error(w, "invalid customer id", http.StatusBadRequest)
		return
	}

	var req UpdateCustomerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.FirstName == "" || req.Surname == "" || req.CheckNumber == "" || req.AccountNumber == "" || req.BranchID == 0 {
		http.Error(w, "missing required fields", http.StatusBadRequest)
		return
	}
	if err := validateCustomerFields(req.FirstName, req.MiddleName, req.Surname, req.CheckNumber, req.AccountNumber, req.PhoneNumber); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Check customer exists and lies within the caller's branch scope (out-of-scope reads as not found)
	if err := userCanAccessCustomer(h.DB, actorID(r), customerID); err != nil {
		if errors.Is(err, errNotFound) {
			http.Error(w, "customer not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to check customer", http.StatusInternalServerError)
		return
	}
	if err := h.ensureBranchWritable(r, req.BranchID); err != nil {
		writeAccessError(w, err)
		return
	}

	const q = `
		UPDATE customers
		SET first_name = ?, middle_name = ?, surname = ?,
		    check_number = ?, account_number = ?, phone_number = ?, branch_id = ?
		WHERE id = ? AND deleted_at IS NULL
	`

	_, err = h.DB.Exec(q,
		req.FirstName,
		req.MiddleName,
		req.Surname,
		req.CheckNumber,
		req.AccountNumber,
		req.PhoneNumber,
		req.BranchID,
		customerID,
	)
	if err != nil {
		log.Printf("UpdateCustomer: failed to update customer: %v", err)

		// Return clear validation-style errors for duplicate keys
		if mysqlErr, ok := err.(*mysql.MySQLError); ok && mysqlErr.Number == 1062 {
			msg := "duplicate value"
			if strings.Contains(mysqlErr.Message, "account_number") {
				msg = "account number already exists"
			} else if strings.Contains(mysqlErr.Message, "check_number") {
				msg = "check number already exists"
			}
			http.Error(w, msg, http.StatusBadRequest)
			return
		}

		http.Error(w, "failed to update customer", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_CUSTOMER", "customers", customerID, nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":             customerID,
		"first_name":     req.FirstName,
		"middle_name":    req.MiddleName,
		"surname":        req.Surname,
		"check_number":   req.CheckNumber,
		"account_number": req.AccountNumber,
		"phone_number":   req.PhoneNumber,
		"branch_id":      req.BranchID,
	})
}
