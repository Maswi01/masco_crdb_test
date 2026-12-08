package handlers

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
)

type UsersHandler struct {
	DB             *sql.DB
	AuditLogger    *AuditLogger
	SessionManager *SessionManager
}

type UpdateUserRequest struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	BranchID  int    `json:"branch_id"`
}

var allowedUserStatuses = map[string]bool{"Active": true, "Blocked": true, "Inactive": true}

// validateUserIdentity checks name and email fields server-side.
func validateUserIdentity(first, last, email string) error {
	for label, v := range map[string]string{"first_name": first, "last_name": last} {
		if strings.TrimSpace(v) == "" || len(v) > 100 || hasControlChars(v) {
			return fmt.Errorf("invalid %s", label)
		}
	}
	if len(email) > 254 || hasControlChars(email) {
		return fmt.Errorf("invalid email")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return fmt.Errorf("invalid email")
	}
	return nil
}

func hasControlChars(s string) bool {
	for _, c := range s {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

func (h *UsersHandler) audit(r *http.Request, action string, targetID int, oldV, newV interface{}) {
	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), action, "users", targetID, oldV, newV, GetIPAddress(r))
	}
}

func (h *UsersHandler) revokeSessions(userID int) {
	if h.SessionManager != nil {
		if err := h.SessionManager.RevokeAllUserSessions(userID); err != nil {
			log.Printf("[SESSION] failed to revoke sessions for user %d", userID)
		}
	}
}

type CreateUserRequest struct {
	FirstName   string   `json:"first_name"`
	LastName    string   `json:"last_name"`
	Email       string   `json:"email"`
	BranchID    int      `json:"branch_id"`
	Permissions []string `json:"permissions"`
}

type UpdateUserStatusRequest struct {
	Status string `json:"status"`
}

type UpdateUserPermissionsRequest struct {
	Permissions []string `json:"permissions"`
}

// generateSecurePassword creates a cryptographically secure random password
func generateSecurePassword(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
	password := make([]byte, length)
	for i := range password {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		password[i] = charset[num.Int64()]
	}
	return string(password), nil
}

// ListUsers returns users with optional pagination and search.
func (h *UsersHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	queryParams := r.URL.Query()
	pageStr := queryParams.Get("page")
	pageSizeStr := queryParams.Get("page_size")
	search := strings.TrimSpace(queryParams.Get("search"))
	usePagination := pageStr != "" || pageSizeStr != "" || search != ""

	page := 1
	pageSize := 20
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if ps, err := strconv.Atoi(pageSizeStr); err == nil && ps > 0 && ps <= 200 {
		pageSize = ps
	}

	// map of userID -> *userRow for JSON response
	type userRow struct {
		ID          int       `json:"id"`
		FirstName   string    `json:"first_name"`
		LastName    string    `json:"last_name"`
		Email       string    `json:"email"`
		BranchName  string    `json:"branch_name"`
		Status      string    `json:"status"`
		CreatedAt   time.Time `json:"created_at"`
		CreatedBy   string    `json:"created_by"`
		Permissions []string  `json:"permissions"`
	}

	// If no pagination/search, fallback to original behaviour
	if !usePagination {
		const q = `
			SELECT u.id, u.first_name, u.last_name, u.email,
			       COALESCE(b.branch_name, '') AS branch_name,
			       u.status, u.created_at, COALESCE(creator.first_name, ''), COALESCE(creator.last_name, '')
			FROM users u
			LEFT JOIN branches b ON u.branch_id = b.id
			LEFT JOIN users creator ON u.created_by = creator.id
			WHERE u.deleted_at IS NULL;
    	`

		rows, err := h.DB.Query(q)
		if err != nil {
			http.Error(w, "failed to query users", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		usersMap := make(map[int]*userRow)

		for rows.Next() {
			var u userRow
			var creatorFirst, creatorLast string
			var createdAt sql.NullTime

			if err := rows.Scan(
				&u.ID,
				&u.FirstName,
				&u.LastName,
				&u.Email,
				&u.BranchName,
				&u.Status,
				&createdAt,
				&creatorFirst,
				&creatorLast,
			); err != nil {
				log.Printf("ListUsers scan error: %v", err)
				http.Error(w, "failed to scan user", http.StatusInternalServerError)
				return
			}

			if createdAt.Valid {
				u.CreatedAt = createdAt.Time
			} else {
				u.CreatedAt = time.Time{}
			}

			u.CreatedBy = creatorFirst + " " + creatorLast
			u.Permissions = []string{}
			usersMap[u.ID] = &u
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "failed to read users", http.StatusInternalServerError)
			return
		}

		// load permissions for all users in one query
		const qPerms = `
        SELECT up.user_id, p.permission_code
        FROM user_permissions up
        JOIN permissions p ON up.permission_id = p.id;
    	`
		permRows, err := h.DB.Query(qPerms)
		if err == nil {
			defer permRows.Close()
			for permRows.Next() {
				var userID int
				var code string
				if err := permRows.Scan(&userID, &code); err != nil {
					continue
				}
				if u, ok := usersMap[userID]; ok {
					u.Permissions = append(u.Permissions, code)
				}
			}
			if err := permRows.Err(); err != nil {
				http.Error(w, "failed to read user permissions", http.StatusInternalServerError)
				return
			}
		}

		var result []userRow
		for _, u := range usersMap {
			result = append(result, *u)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
		return
	}

	// Paginated + searchable path
	whereParts := []string{"u.deleted_at IS NULL"}
	args := []any{}
	if search != "" {
		pattern := "%" + search + "%"
		whereParts = append(whereParts, "(u.first_name LIKE ? OR u.last_name LIKE ? OR u.email LIKE ? OR b.branch_name LIKE ?)")
		args = append(args, pattern, pattern, pattern, pattern)
	}
	whereClause := strings.Join(whereParts, " AND ")

	var total int
	countQuery := "SELECT COUNT(*) FROM users u LEFT JOIN branches b ON u.branch_id = b.id WHERE " + whereClause
	if err := h.DB.QueryRow(countQuery, args...).Scan(&total); err != nil {
		http.Error(w, "failed to count users", http.StatusInternalServerError)
		return
	}

	listQuery := `
		SELECT u.id, u.first_name, u.last_name, u.email,
		       COALESCE(b.branch_name, '') AS branch_name,
		       u.status, u.created_at, COALESCE(creator.first_name, ''), COALESCE(creator.last_name, '')
		FROM users u
		LEFT JOIN branches b ON u.branch_id = b.id
		LEFT JOIN users creator ON u.created_by = creator.id
		WHERE ` + whereClause + `
		ORDER BY u.created_at DESC
		LIMIT ? OFFSET ?;
	`
	argsWithPage := append(args, pageSize, (page-1)*pageSize)
	rows, err := h.DB.Query(listQuery, argsWithPage...)
	if err != nil {
		http.Error(w, "failed to query users", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	usersMap := make(map[int]*userRow)
	var userIDs []int
	for rows.Next() {
		var u userRow
		var creatorFirst, creatorLast string
		var createdAt sql.NullTime
		if err := rows.Scan(
			&u.ID,
			&u.FirstName,
			&u.LastName,
			&u.Email,
			&u.BranchName,
			&u.Status,
			&createdAt,
			&creatorFirst,
			&creatorLast,
		); err != nil {
			log.Printf("ListUsers scan error: %v", err)
			http.Error(w, "failed to scan user", http.StatusInternalServerError)
			return
		}

		if createdAt.Valid {
			u.CreatedAt = createdAt.Time
		}
		u.CreatedBy = strings.TrimSpace(creatorFirst + " " + creatorLast)
		u.Permissions = []string{}
		usersMap[u.ID] = &u
		userIDs = append(userIDs, u.ID)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read users", http.StatusInternalServerError)
		return
	}

	// load permissions only for paged users
	if len(userIDs) > 0 {
		// build IN clause placeholders
		placeholders := make([]string, 0, len(userIDs))
		permArgs := make([]any, 0, len(userIDs))
		for _, id := range userIDs {
			placeholders = append(placeholders, "?")
			permArgs = append(permArgs, id)
		}
		permQuery := "SELECT up.user_id, p.permission_code FROM user_permissions up JOIN permissions p ON up.permission_id = p.id WHERE up.user_id IN (" + strings.Join(placeholders, ",") + ")"
		permRows, err := h.DB.Query(permQuery, permArgs...)
		if err == nil {
			defer permRows.Close()
			for permRows.Next() {
				var userID int
				var code string
				if err := permRows.Scan(&userID, &code); err != nil {
					continue
				}
				if u, ok := usersMap[userID]; ok {
					u.Permissions = append(u.Permissions, code)
				}
			}
			if err := permRows.Err(); err != nil {
				http.Error(w, "failed to read user permissions", http.StatusInternalServerError)
				return
			}
		}
	}

	var result []userRow
	for _, u := range usersMap {
		result = append(result, *u)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data":      result,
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

// CreateUser creates a new user with a default password and assigns permissions.
func (h *UsersHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := validateUserIdentity(req.FirstName, req.LastName, req.Email); err != nil || req.BranchID <= 0 {
		http.Error(w, "missing or invalid required fields", http.StatusBadRequest)
		return
	}
	if err := ensureBranchesAssignable(h.DB, r, []int{req.BranchID}); err != nil {
		writeAccessError(w, err)
		return
	}
	callerPerms := permissionsFromContext(r)
	for _, code := range req.Permissions {
		if !callerPerms[code] {
			http.Error(w, "you cannot grant a permission you do not hold", http.StatusForbidden)
			return
		}
	}

	defaultPassword, err := generateSecurePassword(16)
	if err != nil {
		http.Error(w, "failed to generate password", http.StatusInternalServerError)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(defaultPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "failed to hash password", http.StatusInternalServerError)
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		http.Error(w, "failed to begin tx", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	const insertUser = `
        INSERT INTO users (first_name, last_name, email, branch_id, password_hash, status, created_at)
        VALUES (?, ?, ?, ?, ?, 'Active', NOW());
    `
	res, err := tx.Exec(insertUser, req.FirstName, req.LastName, req.Email, req.BranchID, string(hash))
	if err != nil {
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}
	userID, err := res.LastInsertId()
	if err != nil {
		http.Error(w, "failed to read user id", http.StatusInternalServerError)
		return
	}

	if len(req.Permissions) > 0 {
		// insert permissions
		const qPermID = `SELECT id FROM permissions WHERE permission_code = ? LIMIT 1;`
		const insertUserPerm = `INSERT INTO user_permissions (user_id, permission_id) VALUES (?, ?);`
		for _, code := range req.Permissions {
			var permID int
			if err := tx.QueryRow(qPermID, code).Scan(&permID); err != nil {
				continue
			}
			if _, err := tx.Exec(insertUserPerm, userID, permID); err != nil {
				continue
			}
		}
	}

	// No need to insert into user_branch_access - branch access is determined by user's branch_id
	// HQ users get all branches automatically, others get their own branch

	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to commit tx", http.StatusInternalServerError)
		return
	}

	h.audit(r, "CREATE_USER", int(userID), nil, map[string]interface{}{
		"email": req.Email, "first_name": req.FirstName, "last_name": req.LastName,
		"branch_id": req.BranchID, "permissions": req.Permissions,
	})

	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":         userID,
		"email":      req.Email,
		"first_name": req.FirstName,
		"last_name":  req.LastName,
	})
}

// UpdateUser updates a user's basic information (name, email, branch).
func (h *UsersHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	targetID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || targetID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}

	var req UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := validateUserIdentity(req.FirstName, req.LastName, req.Email); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := ensureCanManageUser(h.DB, r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}

	// Branch is only changed when explicitly provided; a missing value keeps the current assignment
	if req.BranchID != 0 {
		if actorID(r) == targetID {
			var current string
			if err := h.DB.QueryRow(`SELECT COALESCE(branch_id, '') FROM users WHERE id = ?`, targetID).Scan(&current); err != nil || current != strconv.Itoa(req.BranchID) {
				http.Error(w, "you cannot change your own branch assignment", http.StatusForbidden)
				return
			}
		}
		if err := ensureBranchesAssignable(h.DB, r, []int{req.BranchID}); err != nil {
			writeAccessError(w, err)
			return
		}
		const q = `UPDATE users SET first_name = ?, last_name = ?, email = ?, branch_id = ? WHERE id = ? AND deleted_at IS NULL;`
		if _, err := h.DB.Exec(q, req.FirstName, req.LastName, req.Email, req.BranchID, targetID); err != nil {
			http.Error(w, "failed to update user", http.StatusInternalServerError)
			return
		}
	} else {
		const q = `UPDATE users SET first_name = ?, last_name = ?, email = ? WHERE id = ? AND deleted_at IS NULL;`
		if _, err := h.DB.Exec(q, req.FirstName, req.LastName, req.Email, targetID); err != nil {
			http.Error(w, "failed to update user", http.StatusInternalServerError)
			return
		}
	}

	h.audit(r, "UPDATE_USER", targetID, nil, req)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// UpdateUserStatus sets a user's status (e.g., Active / Blocked).
func (h *UsersHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	targetID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || targetID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}

	var req UpdateUserStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.Status == "" {
		http.Error(w, "status is required", http.StatusBadRequest)
		return
	}
	if !allowedUserStatuses[req.Status] {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	if err := ensureNotSelf(r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanManageUser(h.DB, r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}

	const q = `UPDATE users SET status = ? WHERE id = ? AND deleted_at IS NULL;`
	if _, err := h.DB.Exec(q, req.Status, targetID); err != nil {
		http.Error(w, "failed to update status", http.StatusInternalServerError)
		return
	}
	if req.Status != "Active" {
		h.revokeSessions(targetID)
	}

	h.audit(r, "UPDATE_USER_STATUS", targetID, nil, map[string]string{"status": req.Status})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// UpdateUserPermissions replaces a user's permissions with the provided list of permission codes.
func (h *UsersHandler) UpdateUserPermissions(w http.ResponseWriter, r *http.Request) {
	targetID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || targetID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	userID := targetID

	var req UpdateUserPermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if err := ensureNotSelf(r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanManageUser(h.DB, r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}
	callerPerms := permissionsFromContext(r)
	for _, code := range req.Permissions {
		if !callerPerms[code] {
			http.Error(w, "you cannot grant a permission you do not hold", http.StatusForbidden)
			return
		}
	}

	tx, err := h.DB.Begin()
	if err != nil {
		http.Error(w, "failed to begin tx", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Clear existing permissions
	const deletePerms = `DELETE FROM user_permissions WHERE user_id = ?;`
	if _, err := tx.Exec(deletePerms, userID); err != nil {
		http.Error(w, "failed to clear permissions", http.StatusInternalServerError)
		return
	}

	// Re-insert based on provided permission codes
	const qPermID = `SELECT id FROM permissions WHERE permission_code = ? LIMIT 1;`
	const insertUserPerm = `INSERT INTO user_permissions (user_id, permission_id) VALUES (?, ?);`
	for _, code := range req.Permissions {
		var permID int
		if err := tx.QueryRow(qPermID, code).Scan(&permID); err != nil {
			// Unknown permission code; skip it silently
			continue
		}
		if _, err := tx.Exec(insertUserPerm, userID, permID); err != nil {
			// If one insert fails, skip and continue with others
			continue
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to commit tx", http.StatusInternalServerError)
		return
	}

	h.audit(r, "UPDATE_USER_PERMISSIONS", targetID, nil, map[string]interface{}{"permissions": req.Permissions})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// ResetUserPassword resets a user's password to a default temporary value.
func (h *UsersHandler) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	targetID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || targetID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	if err := ensureNotSelf(r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanManageUser(h.DB, r, targetID); err != nil {
		writeAccessError(w, err)
		return
	}

	// Generate a secure random password
	newPassword, err := generateSecurePassword(16)
	if err != nil {
		http.Error(w, "failed to generate password", http.StatusInternalServerError)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "failed to hash password", http.StatusInternalServerError)
		return
	}

	const q = `UPDATE users SET password_hash = ? WHERE id = ? AND deleted_at IS NULL;`
	if _, err := h.DB.Exec(q, string(hash), targetID); err != nil {
		http.Error(w, "failed to reset password", http.StatusInternalServerError)
		return
	}
	h.revokeSessions(targetID)

	h.audit(r, "RESET_USER_PASSWORD", targetID, nil, map[string]string{"note": "Password reset"})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":                 true,
		"temporary_password": newPassword,
	})
}
