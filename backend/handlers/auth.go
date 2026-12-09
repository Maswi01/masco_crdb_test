package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	DB             *sql.DB
	JWTSecret      []byte
	SessionManager *SessionManager
	AuditLogger    *AuditLogger
	LoginGuard     *LoginGuard
}

func (h *AuthHandler) loginGuard() *LoginGuard {
	if h.LoginGuard != nil {
		return h.LoginGuard
	}
	return defaultLoginGuard
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RoleInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type LoginResponse struct {
	Token          string     `json:"token"`
	Email          string     `json:"email"`
	FirstName      string     `json:"first_name"`
	LastName       string     `json:"last_name"`
	BranchID       int        `json:"branch_id"`
	BranchName     string     `json:"branch_name"`
	Permissions    []string   `json:"permissions"`
	Roles          []RoleInfo `json:"roles"`
	BranchIDs      []int      `json:"branch_ids"`
	HasAllBranches bool       `json:"has_all_branches"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	ipAddress := GetIPAddress(r)

	guard := h.loginGuard()
	if locked, wait := guard.Locked(req.Email, ipAddress); locked {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(wait.Seconds())+1))
		http.Error(w, "too many failed attempts, try again later", http.StatusTooManyRequests)
		return
	}

	failLogin := func(userID int, reason string) {
		guard.Failure(req.Email, ipAddress)
		if h.AuditLogger != nil {
			// Never log the submitted password; only the attempted account and reason
			_ = h.AuditLogger.LogAction(userID, "LOGIN_FAILED", "users", userID, "", fmt.Sprintf("Reason: %s, Email: %s", reason, truncate(req.Email, 100)), ipAddress)
		}
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
	}

	if len(req.Email) == 0 || len(req.Email) > 254 || len(req.Password) == 0 || len(req.Password) > maxPasswordBytes {
		failLogin(0, "invalid_input")
		return
	}

	const qUser = `
		SELECT u.id, u.first_name, u.last_name, u.email, u.password_hash,
		       COALESCE(u.branch_id, '') AS branch_ids_str
		FROM users u
		WHERE u.email = ? AND u.status = 'Active' AND u.deleted_at IS NULL
		LIMIT 1;
	`
	var (
		userID                     int
		firstName, lastName, email string
		passwordHash               string
		branchIDsStr               string
	)
	err := h.DB.QueryRow(qUser, req.Email).Scan(&userID, &firstName, &lastName, &email, &passwordHash, &branchIDsStr)
	if err == sql.ErrNoRows {
		// Burn comparable CPU time so response timing does not reveal valid emails
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(req.Password))
		failLogin(0, "unknown_or_inactive_user")
		return
	} else if err != nil {
		log.Printf("[LOGIN DEBUG] user lookup SQL failed: %s | error: %v", qUser, err)
		http.Error(w, "error fetching user", http.StatusInternalServerError)
		return
	}

	// Verify password using bcrypt hash stored in password_hash
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		failLogin(userID, "bad_password")
		return
	}
	guard.Success(req.Email)

	// Parse branch_ids from comma-separated string in users.branch_id
	var branchIDs []int
	var branchName string
	if branchIDsStr != "" {
		idStrs := strings.Split(branchIDsStr, ",")
		for _, idStr := range idStrs {
			idStr = strings.TrimSpace(idStr)
			var bid int
			if _, err := fmt.Sscanf(idStr, "%d", &bid); err == nil && bid > 0 {
				branchIDs = append(branchIDs, bid)
			}
		}

		// Get branch name for the first branch (for display)
		if len(branchIDs) > 0 {
			err := h.DB.QueryRow(`
				SELECT COALESCE(b.branch_name, '') 
				FROM branches b 
				WHERE b.id = ?
			`, branchIDs[0]).Scan(&branchName)
			if err != nil {
				branchName = ""
			}
		}
	}

	// Get primary branch ID (first one) for backward compatibility
	primaryBranchID := 0
	if len(branchIDs) > 0 {
		primaryBranchID = branchIDs[0]
	}

	// Get user roles
	roles := []RoleInfo{}
	roleRows, err := h.DB.Query(`
		SELECT r.id, r.name
		FROM user_roles ur
		JOIN roles r ON ur.role_id = r.id
		WHERE ur.user_id = ?
		ORDER BY r.id
	`, userID)
	if err == nil {
		defer roleRows.Close()
		for roleRows.Next() {
			var role RoleInfo
			if roleRows.Scan(&role.ID, &role.Name) == nil {
				roles = append(roles, role)
			}
		}
		if err := roleRows.Err(); err != nil {
			http.Error(w, "Failed to read roles", http.StatusInternalServerError)
			return
		}
	}

	// Get all permissions from user's roles (DISTINCT)
	perms := []string{}
	permRows, err := h.DB.Query(`
		SELECT DISTINCT CONCAT(p.resource, '.', p.action) as permission_code
		FROM user_roles ur
		JOIN role_permissions rp ON ur.role_id = rp.role_id
		JOIN permissions p ON rp.permission_id = p.id
		WHERE ur.user_id = ?
		ORDER BY permission_code
	`, userID)
	if err == nil {
		defer permRows.Close()
		for permRows.Next() {
			var perm string
			if permRows.Scan(&perm) == nil {
				perms = append(perms, perm)
			} else {
				log.Printf("login perms scan error for user %d", userID)
			}
		}
		if err := permRows.Err(); err != nil {
			http.Error(w, "Failed to read permissions", http.StatusInternalServerError)
			return
		}
	} else {
		log.Printf("login perms query error for user %d: %v", userID, err)
	}
	log.Printf("login perms for user %d: %v", userID, perms)

	// Role-based branch access rules:
	// - System admin, Director: all branches (empty branchIDs array)
	// - Zonal: multiple branches from users.branch_id (comma-separated)
	// - Staff, Branch Manager: single branch from users.branch_id
	// A user with no assigned branch gets no branch access (fail closed), matching the API scoping.
	hasAllBranches := false

	// Collect role names in lower-case
	roleNames := make([]string, 0, len(roles))
	for _, r := range roles {
		roleNames = append(roleNames, strings.ToLower(strings.TrimSpace(r.Name)))
	}

	// Helper: check if any role matches
	hasRole := func(name string) bool {
		name = strings.ToLower(strings.TrimSpace(name))
		for _, rn := range roleNames {
			if rn == name {
				return true
			}
		}
		return false
	}

	if hasRole("system admin") || hasRole("director") {
		hasAllBranches = true
		branchIDs = []int{} // Empty = all branches
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"user_id": userID,
		"sub":     userID,
		"email":   email,
		"iat":     now.Unix(),
		"jti":     uuid.New().String(),
		"exp":     now.Add(SessionDuration).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(h.JWTSecret)
	if err != nil {
		http.Error(w, "error issuing token", http.StatusInternalServerError)
		return
	}

	// Generate refresh token
	refreshClaims := jwt.MapClaims{
		"user_id": userID,
		"type":    "refresh",
		"iat":     now.Unix(),
		"jti":     uuid.New().String(),
		"exp":     now.Add(RefreshTokenDuration).Unix(),
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	signedRefresh, err := refreshToken.SignedString(h.JWTSecret)
	if err != nil {
		http.Error(w, "error issuing refresh token", http.StatusInternalServerError)
		return
	}

	// Create session in database
	userAgent := r.Header.Get("User-Agent")
	deviceInfo := extractDeviceInfo(userAgent)

	sessionID, err := h.SessionManager.CreateSession(userID, signed, signedRefresh, deviceInfo, ipAddress, userAgent)
	if err != nil {
		log.Printf("[SESSION ERROR] Failed to create session for user %d: %v", userID, err)
		http.Error(w, "could not start session", http.StatusInternalServerError)
		return
	}

	// Log successful login
	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(userID, "LOGIN", "users", userID, "", fmt.Sprintf("Device: %s, IP: %s", deviceInfo, ipAddress), ipAddress)
	}

	resp := LoginResponse{
		Token:          signed,
		Email:          email,
		FirstName:      firstName,
		LastName:       lastName,
		BranchID:       primaryBranchID,
		BranchName:     branchName,
		Permissions:    perms,
		Roles:          roles,
		BranchIDs:      branchIDs,
		HasAllBranches: hasAllBranches,
	}

	fmt.Printf("[LOGIN SUCCESS] User: %s, SessionID: %s, IP: %s\n", email, sessionID, ipAddress)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// ChangePassword allows the currently authenticated user to change their own password.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	// The route sits behind RequireAuth, which already validated the token and session
	userID := actorID(r)
	if userID == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	currentToken := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		http.Error(w, "current_password and new_password are required", http.StatusBadRequest)
		return
	}
	if err := ValidatePasswordPolicy(req.NewPassword); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.NewPassword == req.CurrentPassword {
		http.Error(w, "new password must differ from the current password", http.StatusBadRequest)
		return
	}

	// Load current password hash for this user
	const q = `SELECT password_hash FROM users WHERE id = ? AND status = 'Active' AND deleted_at IS NULL`
	var existingHash string
	if err := h.DB.QueryRow(q, userID).Scan(&existingHash); err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		http.Error(w, "error fetching user", http.StatusInternalServerError)
		return
	}

	// Verify current password
	if err := bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(req.CurrentPassword)); err != nil {
		if h.AuditLogger != nil {
			_ = h.AuditLogger.LogAction(userID, "CHANGE_PASSWORD_FAILED", "users", userID, "", "Current password incorrect", GetIPAddress(r))
		}
		http.Error(w, "current password is incorrect", http.StatusUnauthorized)
		return
	}

	// Hash and update to new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "failed to hash password", http.StatusInternalServerError)
		return
	}

	const updateQ = `UPDATE users SET password_hash = ? WHERE id = ?;`
	if _, err := h.DB.Exec(updateQ, string(newHash), userID); err != nil {
		http.Error(w, "failed to update password", http.StatusInternalServerError)
		return
	}

	// A password change ends every other session of this account
	if h.SessionManager != nil {
		if err := h.SessionManager.RevokeOtherUserSessions(userID, currentToken); err != nil {
			log.Printf("[SESSION] failed to revoke other sessions after password change for user %d", userID)
		}
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(userID, "CHANGE_PASSWORD", "users", userID, "", "Password changed", GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// Logout revokes the current session
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "missing authorization header", http.StatusUnauthorized)
		return
	}

	tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	userID, _ := r.Context().Value(UserIDKey).(int)
	ipAddress := GetIPAddress(r)

	// Revoke session
	if h.SessionManager != nil {
		err := h.SessionManager.RevokeSession(tokenString)
		if err != nil {
			log.Printf("[LOGOUT ERROR] Failed to revoke session for user %d", userID)
		}
	}

	// Log logout action
	if h.AuditLogger != nil && userID > 0 {
		_ = h.AuditLogger.LogAction(userID, "LOGOUT", "users", userID, "", fmt.Sprintf("IP: %s", ipAddress), ipAddress)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "logged out successfully"})
}

// GetActiveSessions returns all active sessions for the current user
func (h *AuthHandler) GetActiveSessions(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(UserIDKey).(int)
	if !ok || userID == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	authHeader := r.Header.Get("Authorization")
	currentToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))

	sessions, err := h.SessionManager.GetActiveSessions(userID, currentToken)
	if err != nil {
		http.Error(w, "failed to fetch sessions", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sessions)
}

// RevokeSession revokes a specific session by session_id
func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(UserIDKey).(int)
	if !ok || userID == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	err := h.SessionManager.RevokeSessionByID(req.SessionID, userID)
	if err != nil {
		http.Error(w, "failed to revoke session", http.StatusInternalServerError)
		return
	}

	ipAddress := GetIPAddress(r)
	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(userID, "REVOKE_SESSION", "session_tokens", 0, "", fmt.Sprintf("SessionID: %s, IP: %s", req.SessionID, ipAddress), ipAddress)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "session revoked successfully"})
}

// Helper function to extract device info from User-Agent
func extractDeviceInfo(userAgent string) string {
	if strings.Contains(userAgent, "Mobile") {
		return "Mobile"
	} else if strings.Contains(userAgent, "Tablet") {
		return "Tablet"
	} else if strings.Contains(userAgent, "Windows") {
		return "Windows"
	} else if strings.Contains(userAgent, "Macintosh") || strings.Contains(userAgent, "Mac OS") {
		return "Mac"
	} else if strings.Contains(userAgent, "Linux") {
		return "Linux"
	}
	return "Unknown"
}
