package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"masco_crdb_backend/models"
	"net/http"
	"strconv"
)

type AuditLogger struct {
	DB *sql.DB
}

func NewAuditLogger(db *sql.DB) *AuditLogger {
	return &AuditLogger{DB: db}
}

func (al *AuditLogger) LogAction(userID int, action, tableName string, recordID int, oldValue, newValue, ipAddress string) error {
	oldValue = RedactString(oldValue)
	newValue = RedactString(newValue)
	_, err := al.DB.Exec(`
INSERT INTO audit_log (user_id, action, table_name, record_id, old_value, new_value, ip_address, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, NOW())
`, userID, action, tableName, recordID, oldValue, newValue, ipAddress)
	if err != nil {
		fmt.Printf("[AUDIT LOG ERROR] %v\n", err)
		return err
	}
	return nil
}

func (al *AuditLogger) LogActionJSON(userID int, action, tableName string, recordID int, oldData, newData interface{}, ipAddress string) error {
	oldJSON := RedactJSON(oldData)
	newJSON := RedactJSON(newData)
	return al.LogAction(userID, action, tableName, recordID, oldJSON, newJSON, ipAddress)
}

func (al *AuditLogger) GetAuditLogs(w http.ResponseWriter, r *http.Request) {
	query := "SELECT al.id, al.user_id, al.action, al.table_name, al.record_id, al.old_value, al.new_value, al.ip_address, al.created_at, COALESCE(u.email, 'Unknown') as user_email FROM audit_log al LEFT JOIN users u ON al.user_id = u.id WHERE 1=1"
	args := []interface{}{}
	if userIDStr := r.URL.Query().Get("user_id"); userIDStr != "" {
		if userID, err := strconv.Atoi(userIDStr); err == nil {
			query += " AND al.user_id = ?"
			args = append(args, userID)
		}
	}
	if tableName := r.URL.Query().Get("table_name"); tableName != "" {
		query += " AND al.table_name = ?"
		args = append(args, tableName)
	}
	if action := r.URL.Query().Get("action"); action != "" {
		query += " AND al.action = ?"
		args = append(args, action)
	}
	query += " ORDER BY al.created_at DESC LIMIT 200"
	rows, err := al.DB.Query(query, args...)
	if err != nil {
		http.Error(w, "Failed to fetch audit logs", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type AuditLogResponse struct {
		models.AuditLog
		UserEmail string `json:"user_email"`
	}
	var logs []AuditLogResponse
	for rows.Next() {
		var log AuditLogResponse
		if err := rows.Scan(&log.ID, &log.UserID, &log.Action, &log.TableName, &log.RecordID, &log.OldValue, &log.NewValue, &log.IPAddress, &log.CreatedAt, &log.UserEmail); err != nil {
			continue
		}
		// Older entries may predate redaction; mask secrets on the way out as well.
		log.OldValue = RedactString(log.OldValue)
		log.NewValue = RedactString(log.NewValue)
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read audit logs", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(logs)
}

func (al *AuditLogger) GetUserAuditLogs(userID int, limit int) ([]models.AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := al.DB.Query("SELECT id, user_id, action, table_name, record_id, old_value, new_value, ip_address, created_at FROM audit_log WHERE user_id = ? ORDER BY created_at DESC LIMIT ?", userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var logs []models.AuditLog
	for rows.Next() {
		var log models.AuditLog
		if err := rows.Scan(&log.ID, &log.UserID, &log.Action, &log.TableName, &log.RecordID, &log.OldValue, &log.NewValue, &log.IPAddress, &log.CreatedAt); err != nil {
			continue
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

// GetIPAddress returns the client address, honouring forwarding headers only from trusted proxies.
func GetIPAddress(r *http.Request) string {
	return ClientIP(r)
}
