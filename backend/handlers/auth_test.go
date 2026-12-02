package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"golang.org/x/crypto/bcrypt"
)

func TestDatabaseHelpersReturnIterationErrors(t *testing.T) {
	for _, test := range []struct {
		name  string
		query string
		read  func(*sql.DB) error
	}{
		{"branch scope", "SELECT LOWER", func(db *sql.DB) error {
			allBranches, branches, err := getUserBranchScope(db, 1)
			assert.False(t, allBranches)
			assert.Empty(t, branches)
			return err
		}},
		{"sessions", "SELECT session_id", func(db *sql.DB) error {
			sessions, err := (&SessionManager{DB: db}).GetActiveSessions(1, "current-token")
			assert.Nil(t, sessions)
			return err
		}},
		{"audit logs", "SELECT id", func(db *sql.DB) error {
			logs, err := (&AuditLogger{DB: db}).GetUserAuditLogs(1, 10)
			assert.Nil(t, logs)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if !assert.NoError(t, err) {
				return
			}
			defer db.Close()
			iterationErr := errors.New("database iteration interrupted")
			mock.ExpectQuery(test.query).WillReturnRows(sqlmock.NewRows([]string{"value"}).
				AddRow("unused").RowError(0, iterationErr))
			assert.ErrorIs(t, test.read(db), iterationErr)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestLogin_InvalidPayload(t *testing.T) {
	db, _, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	handler := &AuthHandler{DB: db, JWTSecret: []byte("test-secret")}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader([]byte("not-json")))
	w := httptest.NewRecorder()

	handler.Login(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLogin_InvalidEmail(t *testing.T) {
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery("SELECT (.+) FROM users").
		WithArgs("missing@example.com").
		WillReturnError(sql.ErrNoRows)

	handler := &AuthHandler{DB: db, JWTSecret: []byte("test-secret")}

	payload := LoginRequest{Email: "missing@example.com", Password: "password"}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.Login(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestLogin_InvalidPassword(t *testing.T) {
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	correctPassword := "CorrectPassword123!"
	hash, _ := bcrypt.GenerateFromPassword([]byte(correctPassword), bcrypt.DefaultCost)

	rows := sqlmock.NewRows([]string{"id", "first_name", "last_name", "email", "password_hash", "branch_ids_str"}).
		AddRow(1, "John", "Doe", "john@example.com", string(hash), "1")

	mock.ExpectQuery("SELECT (.+) FROM users").
		WithArgs("john@example.com").
		WillReturnRows(rows)

	handler := &AuthHandler{DB: db, JWTSecret: []byte("test-secret")}

	payload := LoginRequest{Email: "john@example.com", Password: "WrongPassword"}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.Login(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}
