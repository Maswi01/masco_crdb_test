package handlers

import (
	"database/sql"
	"fmt"
	"log"
	"masco_crdb_backend/models"
	"time"

	"github.com/google/uuid"
)

const (
	SessionDuration      = 15 * time.Minute
	RefreshTokenDuration = 30 * 24 * time.Hour
)

type SessionManager struct {
	DB *sql.DB
}

func NewSessionManager(db *sql.DB) *SessionManager {
	return &SessionManager{DB: db}
}

func (sm *SessionManager) CreateSession(userID int, token, refreshToken, deviceInfo, ipAddress, userAgent string) (string, error) {
	sessionID := uuid.New().String()
	expiresAt := time.Now().Add(SessionDuration)
	const q = "INSERT INTO session_tokens (user_id, session_id, token, refresh_token, device_info, ip_address, user_agent, expires_at, is_active, revoked, created_at, last_activity) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, 0, NOW(), NOW())"
	_, err := sm.DB.Exec(q, userID, sessionID, hashToken(token), hashToken(refreshToken), deviceInfo, ipAddress, userAgent, expiresAt)
	if err != nil {
		// Token hashes are never logged; lengths help spot column-size overflows.
		log.Printf("[SESSION DEBUG] SQL failed: %s | args: user_id=%d session_id=%s device_info_len=%d ip=%q user_agent_len=%d expires_at=%s | error: %v",
			q, userID, sessionID, len(deviceInfo), ipAddress, len(userAgent), expiresAt.Format(time.RFC3339), err)
		return "", fmt.Errorf("failed to create session: %w", err)
	}
	return sessionID, nil
}

func (sm *SessionManager) GetSession(token string) (*models.Session, error) {
	var session models.Session
	var revokedAt sql.NullTime
	err := sm.DB.QueryRow("SELECT id, user_id, session_id, token, refresh_token, device_info, ip_address, user_agent, expires_at, last_activity, is_active, revoked, revoked_at, created_at FROM session_tokens WHERE token = ?", hashToken(token)).Scan(&session.ID, &session.UserID, &session.SessionID, &session.Token, &session.RefreshToken, &session.DeviceInfo, &session.IPAddress, &session.UserAgent, &session.ExpiresAt, &session.LastActivity, &session.IsActive, &session.Revoked, &revokedAt, &session.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	if revokedAt.Valid {
		session.RevokedAt = &revokedAt.Time
	}
	return &session, nil
}

func (sm *SessionManager) ValidateSession(token string) (int, bool) {
	session, err := sm.GetSession(token)
	if err != nil {
		return 0, false
	}
	if session.Revoked || !session.IsActive {
		return 0, false
	}
	inactivityDuration := time.Since(session.LastActivity)
	if inactivityDuration > SessionDuration {
		sm.RevokeSession(token)
		return 0, false
	}
	go sm.UpdateLastActivity(token)
	return session.UserID, true
}

func (sm *SessionManager) UpdateLastActivity(token string) error {
	newExpiry := time.Now().Add(SessionDuration)
	_, err := sm.DB.Exec("UPDATE session_tokens SET last_activity = NOW(), expires_at = ? WHERE token = ? AND revoked = 0 AND is_active = 1", newExpiry, hashToken(token))
	return err
}

func (sm *SessionManager) RevokeSession(token string) error {
	_, err := sm.DB.Exec("UPDATE session_tokens SET revoked = 1, is_active = 0, revoked_at = NOW() WHERE token = ?", hashToken(token))
	return err
}

func (sm *SessionManager) RevokeSessionByID(sessionID string, userID int) error {
	_, err := sm.DB.Exec("UPDATE session_tokens SET revoked = 1, is_active = 0, revoked_at = NOW() WHERE session_id = ? AND user_id = ?", sessionID, userID)
	return err
}

func (sm *SessionManager) RevokeAllUserSessions(userID int) error {
	_, err := sm.DB.Exec("UPDATE session_tokens SET revoked = 1, is_active = 0, revoked_at = NOW() WHERE user_id = ? AND revoked = 0", userID)
	return err
}

// RevokeOtherUserSessions ends every session of the user except the one identified by currentToken.
func (sm *SessionManager) RevokeOtherUserSessions(userID int, currentToken string) error {
	_, err := sm.DB.Exec("UPDATE session_tokens SET revoked = 1, is_active = 0, revoked_at = NOW() WHERE user_id = ? AND revoked = 0 AND token <> ?", userID, hashToken(currentToken))
	return err
}

func (sm *SessionManager) GetActiveSessions(userID int, currentToken string) ([]models.SessionListResponse, error) {
	rows, err := sm.DB.Query("SELECT session_id, device_info, ip_address, last_activity, created_at, token FROM session_tokens WHERE user_id = ? AND revoked = 0 AND is_active = 1 AND last_activity > DATE_SUB(NOW(), INTERVAL 15 MINUTE) ORDER BY last_activity DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []models.SessionListResponse
	for rows.Next() {
		var s models.SessionListResponse
		var token string
		if err := rows.Scan(&s.SessionID, &s.DeviceInfo, &s.IPAddress, &s.LastActivity, &s.CreatedAt, &token); err != nil {
			continue
		}
		s.IsCurrent = (token == hashToken(currentToken))
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, nil
}

func (sm *SessionManager) CleanupExpiredSessions() error {
	result, err := sm.DB.Exec("DELETE FROM session_tokens WHERE last_activity < DATE_SUB(NOW(), INTERVAL 7 DAY)")
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows > 0 {
		fmt.Printf("[SESSION CLEANUP] Deleted %d expired sessions\n", rows)
	}
	return nil
}

func (sm *SessionManager) RefreshSession(refreshToken string) (newToken, newRefreshToken string, err error) {
	var sessionID string
	var userID int
	var revoked bool
	var lastActivity time.Time
	err = sm.DB.QueryRow("SELECT session_id, user_id, revoked, last_activity FROM session_tokens WHERE refresh_token = ?", hashToken(refreshToken)).Scan(&sessionID, &userID, &revoked, &lastActivity)
	if err == sql.ErrNoRows {
		return "", "", fmt.Errorf("refresh token not found")
	}
	if err != nil {
		return "", "", err
	}
	if revoked {
		return "", "", fmt.Errorf("session revoked")
	}
	if time.Since(lastActivity) > RefreshTokenDuration {
		return "", "", fmt.Errorf("refresh token expired")
	}
	return "NEW_TOKEN", "NEW_REFRESH_TOKEN", nil
}
