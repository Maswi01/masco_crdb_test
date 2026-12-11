package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractCRDBStatus(t *testing.T) {
	cases := map[string]string{
		`{"ResponseHeader":{"StatusCode":1000,"StatusMessage":"Success"},"ResponseData":{"Status":"APPROVED"}}`: "APPROVED",
		`{"ResponseData":{"mandateStatus":"Cancelled","Status":"x"}}`:                                           "Cancelled",
		`{"ResponseHeader":{"Status":"hidden"}}`:                                                                "",
		`not json`:                                                                                              "",
	}
	for body, want := range cases {
		assert.Equal(t, want, extractCRDBStatus([]byte(body)), body)
	}
}

func TestCompareStatuses(t *testing.T) {
	assert.Equal(t, "match", compareStatuses("Active", "APPROVED"))
	assert.Equal(t, "mismatch", compareStatuses("Active", "Cancelled"))
	assert.Equal(t, "unknown", compareStatuses("Active", "SOMETHING_ELSE"))
	assert.Equal(t, "unknown", compareStatuses("", "Active"))
}

func TestLookupMandateStatuses_Validation(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()
	h := &MandatesHandler{DB: db}
	post := func(body string) *httptest.ResponseRecorder {
		req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates/status-lookup", strings.NewReader(body)), 5, "mandates.status")
		w := httptest.NewRecorder()
		h.LookupMandateStatuses(w, req)
		return w
	}
	assert.Equal(t, http.StatusBadRequest, post(`{"request_ids":[]}`).Code)
	assert.Equal(t, http.StatusBadRequest, post(`{"request_ids":["../etc/passwd"]}`).Code)

	ids := make([]string, maxStatusLookupIDs+1)
	for i := range ids {
		ids[i] = "request-id-" + strings.Repeat("a", 4) + string(rune('A'+i%26)) + string(rune('a'+i/26))
	}
	b, _ := json.Marshal(map[string]any{"request_ids": ids})
	assert.Equal(t, http.StatusBadRequest, post(string(b)).Code)

	t.Setenv("CRDB_MANDATE_STATUS_EP", "")
	assert.Equal(t, http.StatusInternalServerError, post(`{"request_ids":["abcdef12-3456"]}`).Code)
}

func TestRestructureMandate_OnlyActiveMandatesAreAccepted(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT customer_id FROM mandates").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(10))
	mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(2))
	expectScope(mock, 5, []string{"operator"}, "2")
	mock.ExpectQuery("SELECT customer_id, request_id, status").WithArgs(44).WillReturnRows(
		sqlmock.NewRows([]string{"customer_id", "request_id", "status", "total", "inst", "start", "end", "freq", "ftype", "bill", "ref"}).
			AddRow(10, "req-1", "Completed", 1000.0, 100.0, "2026-01-01", "2026-12-01", 1, "monthly", "x", 7))

	// A nil TokenManager would panic if the handler ever reached the CRDB call.
	h := &MandatesHandler{DB: db}
	body, _ := json.Marshal(map[string]any{"mandateId": 44})
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates/restructure", bytes.NewReader(body)), 5, "mandates.restructure")
	w := httptest.NewRecorder()
	h.RestructureMandate(w, req)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRestructureMandate_OutOfBranchMandateIsRejected(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT customer_id FROM mandates").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(10))
	mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(3))
	expectScope(mock, 5, []string{"operator"}, "2")

	h := &MandatesHandler{DB: db}
	body, _ := json.Marshal(map[string]any{"mandateId": 44})
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates/restructure", bytes.NewReader(body)), 5, "mandates.restructure")
	w := httptest.NewRecorder()
	h.RestructureMandate(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyRestructure_ClosesOldRowAndInsertsReplacement(t *testing.T) {
	create := CreateMandateRequest{CustomerID: 10, TotalAmount: 500, InstallmentAmount: 50, StartDate: "01-02-2026", EndDate: "01-12-2026", Frequency: 1, FrequencyType: "MONTHLY"}

	t.Run("success", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE mandates SET status = 'Cancelled'").WithArgs(44).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO mandates .*'Waiting Approval'").
			WithArgs(10, 500.0, 50.0, sqlmock.AnyArg(), sqlmock.AnyArg(), 1, "monthly", "", 5, "req-new", int64(7), 44).
			WillReturnResult(sqlmock.NewResult(45, 1))
		mock.ExpectCommit()
		h := &MandatesHandler{DB: db}
		id, err := h.applyRestructure(44, "req-new", create, 5, sql.NullInt64{Int64: 7, Valid: true})
		require.NoError(t, err)
		assert.Equal(t, int64(45), id)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("mandate no longer active rolls back", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE mandates SET status = 'Cancelled'").WithArgs(44).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()
		h := &MandatesHandler{DB: db}
		_, err := h.applyRestructure(44, "req-new", create, 5, sql.NullInt64{})
		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestParseRestructureSuccess(t *testing.T) {
	raw := `{"ResponseBody":{"Reference":10942,"RequestId":"08932c7a-1e8b-468f-bea3-e5de9d7b0dba"},"ResponseHeader":{"RequestId":"1aede94b-bc88-4846-aef8-1c77c1cbc209","StatusCode":1000,"StatusDesc":"OK","StatusMessage":"Success"}}`
	got := parseRestructureSuccess([]byte(raw))
	assert.Equal(t, "08932c7a-1e8b-468f-bea3-e5de9d7b0dba", got.RequestID)
	assert.Equal(t, sql.NullInt64{Int64: 10942, Valid: true}, got.Reference)

	assert.Equal(t, "", parseRestructureSuccess([]byte(`{"ResponseHeader":{"RequestId":"old"}}`)).RequestID)
	assert.Equal(t, "", parseRestructureSuccess([]byte(`not json`)).RequestID)
}
