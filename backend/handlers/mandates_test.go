package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
)

func TestRecentCrdbCallsReadsMandateCallbackRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if !assert.NoError(t, err) {
		return
	}
	defer db.Close()
	mock.ExpectQuery("SELECT created_at, url").
		WillReturnRows(sqlmock.NewRows([]string{"created_at"}))
	mock.ExpectQuery("SELECT id, 'mandate'").WillReturnRows(sqlmock.NewRows([]string{
		"id", "type", "reference", "status", "request_id", "updated_at",
	}).AddRow(42, "mandate", 123, "Active", "REQ-42", time.Now()))
	mock.ExpectQuery("SELECT id, 'payment'").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	request := httptest.NewRequest(http.MethodGet, "/api/crdb/recent", nil)
	response := httptest.NewRecorder()
	(&MandatesHandler{DB: db}).RecentCrdbCalls(response, request)
	assert.Equal(t, http.StatusOK, response.Code)
	var result struct {
		Callbacks []struct {
			ID        int    `json:"id"`
			Type      string `json:"type"`
			Direction string `json:"direction"`
		} `json:"callbacks"`
	}
	if assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &result)) && assert.Len(t, result.Callbacks, 1) {
		assert.Equal(t, 42, result.Callbacks[0].ID)
		assert.Equal(t, "mandate", result.Callbacks[0].Type)
		assert.Equal(t, "callback", result.Callbacks[0].Direction)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestConvertDDMMYYYYToISO(t *testing.T) {
	assert.Equal(t, "2024-12-31", convertDDMMYYYYToISO("31/12/2024"))
	assert.Equal(t, "2024-12-31", convertDDMMYYYYToISO("31-12-2024"))
	assert.Equal(t, "2024-12-31", convertDDMMYYYYToISO("2024-12-31"))
}

func TestCrdbUnifiedCallback_InvalidJSON(t *testing.T) {
	h := &MandatesHandler{}

	req := httptest.NewRequest(http.MethodPost, "/api/crdb/callback", bytes.NewReader([]byte("not-json")))
	w := httptest.NewRecorder()

	h.CrdbUnifiedCallback(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCrdbUnifiedCallback_TerminalMandateCannotBeReactivated(t *testing.T) {
	for _, current := range []string{"Cancelled", "Completed", "Rejected"} {
		db, mock, err := sqlmock.New()
		if !assert.NoError(t, err) {
			return
		}
		mock.ExpectQuery("SELECT status FROM mandates WHERE request_id").WithArgs("REQ-1").
			WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(current))
		body := []byte(`{"callbackType":"REQUEST_STATUS","requestId":"REQ-1","status":"APPROVED","data":{"reference":1,"status":"approved"}}`)
		w := httptest.NewRecorder()
		(&MandatesHandler{DB: db}).CrdbUnifiedCallback(w, httptest.NewRequest(http.MethodPost, "/api/crdb/callback", bytes.NewReader(body)))
		assert.Equal(t, http.StatusBadRequest, w.Code, current)
		assert.NoError(t, mock.ExpectationsWereMet(), current)
		db.Close()
	}
}

func TestCrdbUnifiedCallback_InvalidMandateData(t *testing.T) {
	h := &MandatesHandler{}

	payload := map[string]any{
		"callbackType": "REQUEST_STATUS",
		"requestId":    "REQ-123",
		"status":       "APPROVED",
		"data":         "not-an-object",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/crdb/callback", bytes.NewReader(body))
	w := httptest.NewRecorder()

	h.CrdbUnifiedCallback(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
