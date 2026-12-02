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
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	DB             *sql.DB
	JWTSecret      []byte
	SessionManager *SessionManager
	AuditLogger    *AuditLogger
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
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	} else if err != nil {
		http.Error(w, "error fetching user", http.StatusInternalServerError)
		return
	}

	// Verify password using bcrypt hash stored in password_hash
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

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
	} else {
		// For Zonal, Staff, Branch Manager: use branch_ids already parsed from users.branch_id
		// If no branches assigned, treat as all (shouldn't happen, but defensive)
		if len(branchIDs) == 0 {
			hasAllBranches = true
		}
	}

	claims := jwt.MapClaims{
		"user_id": userID,
		"sub":     userID,
		"email":   email,
		"exp":     time.Now().Add(SessionDuration).Unix(),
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
		"exp":     time.Now().Add(RefreshTokenDuration).Unix(),
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	signedRefresh, err := refreshToken.SignedString(h.JWTSecret)
	if err != nil {
		http.Error(w, "error issuing refresh token", http.StatusInternalServerError)
		return
	}

	// Create session in database
	ipAddress := GetIPAddress(r)
	userAgent := r.Header.Get("User-Agent")
	deviceInfo := extractDeviceInfo(userAgent)

	sessionID, err := h.SessionManager.CreateSession(userID, signed, signedRefresh, deviceInfo, ipAddress, userAgent)
	if err != nil {
		fmt.Printf("[SESSION ERROR] Failed to create session: %v\n", err)
		// Continue even if session creation fails (for backward compatibility)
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
	// Extract and verify Bearer token
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "missing or invalid authorization header", http.StatusUnauthorized)
		return
	}

	tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if tokenString == "" {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return h.JWTSecret, nil
	})
	if err != nil || !token.Valid {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		http.Error(w, "invalid token claims", http.StatusUnauthorized)
		return
	}

	sub, ok := claims["sub"]
	if !ok {
		http.Error(w, "missing subject in token", http.StatusUnauthorized)
		return
	}

	var userID int
	switch v := sub.(type) {
	case float64:
		userID = int(v)
	case int:
		userID = v
	default:
		http.Error(w, "invalid subject in token", http.StatusUnauthorized)
		return
	}

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		http.Error(w, "current_password and new_password are required", http.StatusBadRequest)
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
			fmt.Printf("[LOGOUT ERROR] Failed to revoke session: %v\n", err)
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
