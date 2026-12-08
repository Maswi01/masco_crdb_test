package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func okHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	})
}

func ctxWith(r *http.Request, userID int, perms ...string) *http.Request {
	ctx := context.WithValue(r.Context(), UserIDKey, userID)
	ctx = context.WithValue(ctx, UserPermissionsKey, perms)
	return r.WithContext(ctx)
}

func signToken(t *testing.T, method jwt.SigningMethod, claims jwt.MapClaims, key interface{}) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	require.NoError(t, err)
	return s
}

/* -------------------- Authentication (RequireAuth) -------------------- */

func TestRequireAuth_RejectsInvalidTokens(t *testing.T) {
	future := time.Now().Add(10 * time.Minute).Unix()
	past := time.Now().Add(-10 * time.Minute).Unix()

	cases := map[string]string{
		"wrong algorithm HS512": signToken(t, jwt.SigningMethodHS512, jwt.MapClaims{"user_id": 1, "exp": future}, testSecret),
		"none algorithm":        signToken(t, jwt.SigningMethodNone, jwt.MapClaims{"user_id": 1, "exp": future}, jwt.UnsafeAllowNoneSignatureType),
		"expired":               signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1, "exp": past}, testSecret),
		"missing exp":           signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1}, testSecret),
		"refresh token":         signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1, "exp": future, "type": "refresh"}, testSecret),
		"wrong secret":          signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1, "exp": future}, []byte("another-secret-another-secret-123")),
		"missing user_id":       signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"exp": future}, testSecret),
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			db, _, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			called := false
			am := &AuthMiddleware{DB: db, JWTSecret: testSecret}
			req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			am.RequireAuth(okHandler(&called)).ServeHTTP(w, req)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.False(t, called)
		})
	}
}

func TestRequireAuth_MissingOrMalformedHeader(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()
	am := &AuthMiddleware{DB: db, JWTSecret: testSecret}
	for _, h := range []string{"", "Token abc", "abc"} {
		called := false
		req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		if h != "" {
			req.Header.Set("Authorization", h)
		}
		w := httptest.NewRecorder()
		am.RequireAuth(okHandler(&called)).ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.False(t, called)
	}
}

func TestRequireAuth_InactiveOrDeletedUserIsRejected(t *testing.T) {
	token := signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 7, "exp": time.Now().Add(time.Minute).Unix()}, testSecret)

	for name, setup := range map[string]func(sqlmock.Sqlmock){
		"blocked": func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT status FROM users").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("Blocked"))
		},
		"deleted": func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT status FROM users").WithArgs(7).WillReturnError(sql.ErrNoRows)
		},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			setup(mock)
			called := false
			am := &AuthMiddleware{DB: db, JWTSecret: testSecret}
			req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			am.RequireAuth(okHandler(&called)).ServeHTTP(w, req)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.False(t, called)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRequireAuth_ActiveUserLoadsPermissions(t *testing.T) {
	token := signToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 7, "exp": time.Now().Add(time.Minute).Unix()}, testSecret)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery("SELECT status FROM users").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("Active"))
	mock.ExpectQuery("SELECT DISTINCT CONCAT").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("customers.read"))

	var gotID int
	var gotPerms []string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = actorID(r)
		gotPerms, _ = r.Context().Value(UserPermissionsKey).([]string)
	})
	am := &AuthMiddleware{DB: db, JWTSecret: testSecret}
	req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	am.RequireAuth(next).ServeHTTP(w, req)
	assert.Equal(t, 7, gotID)
	assert.Equal(t, []string{"customers.read"}, gotPerms)
	assert.NoError(t, mock.ExpectationsWereMet())
}

/* -------------------- Login brute force protection -------------------- */

func TestLogin_LocksOutAfterRepeatedFailures(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	for i := 0; i < loginMaxFailures; i++ {
		mock.ExpectQuery("SELECT (.+) FROM users").WithArgs("victim@example.com").WillReturnError(sql.ErrNoRows)
	}

	h := &AuthHandler{DB: db, JWTSecret: testSecret, LoginGuard: NewLoginGuard()}
	attempt := func() *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": "victim@example.com", "password": "wrong-password-1"})
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
		w := httptest.NewRecorder()
		h.Login(w, req)
		return w
	}

	for i := 0; i < loginMaxFailures; i++ {
		assert.Equal(t, http.StatusUnauthorized, attempt().Code)
	}
	// The next attempt is rejected before the database is queried.
	w := attempt()
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.NotEmpty(t, w.Header().Get("Retry-After"))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestLoginGuard_UnlocksAfterWindowAndSuccessResets(t *testing.T) {
	g := NewLoginGuard()
	now := time.Now()
	g.now = func() time.Time { return now }

	for i := 0; i < loginMaxFailures; i++ {
		g.Failure("a@example.com", "10.0.0.1")
	}
	locked, _ := g.Locked("a@example.com", "10.0.0.2")
	assert.True(t, locked, "the account is locked regardless of source address")
	locked, _ = g.Locked("other@example.com", "10.0.0.1")
	assert.True(t, locked, "the source address is locked regardless of account")

	now = now.Add(loginLockout + time.Minute)
	locked, _ = g.Locked("a@example.com", "10.0.0.1")
	assert.False(t, locked)

	g.Failure("b@example.com", "10.0.0.9")
	g.Success("b@example.com")
	locked, _ = g.Locked("b@example.com", "10.0.0.9")
	assert.False(t, locked)
}

func TestValidatePasswordPolicy(t *testing.T) {
	assert.Error(t, ValidatePasswordPolicy("short1"))
	assert.Error(t, ValidatePasswordPolicy("onlylettersnodigits"))
	assert.Error(t, ValidatePasswordPolicy("12345678901234"))
	assert.Error(t, ValidatePasswordPolicy(strings.Repeat("a1", 40)), "bcrypt truncates beyond 72 bytes")
	assert.NoError(t, ValidatePasswordPolicy("correct-horse-battery-9"))
}

/* -------------------- HTTP hardening -------------------- */

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/customers", nil))
	for _, name := range []string{"Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy", "Permissions-Policy"} {
		assert.NotEmpty(t, w.Header().Get(name), name)
	}
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Empty(t, w.Header().Get("Strict-Transport-Security"), "HSTS must not be sent over plain HTTP")

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.NotEmpty(t, w.Header().Get("Strict-Transport-Security"))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"), "HTML routes must not be cached")

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/main-abc.js", nil))
	assert.Empty(t, w.Header().Get("Cache-Control"), "hashed static assets stay cacheable")
}

func TestMaxBodyBytes(t *testing.T) {
	var readErr error
	h := MaxBodyBytes(16)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]string
		readErr = json.NewDecoder(r.Body).Decode(&v)
	}))
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":"`+strings.Repeat("x", 100)+`"}`))
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.Error(t, readErr)
}

func TestClientIP_TrustsForwardingHeadersOnlyFromProxies(t *testing.T) {
	SetTrustedProxies("")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.50:4321"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	req.Header.Set("X-Real-IP", "1.2.3.4")
	assert.Equal(t, "203.0.113.50", ClientIP(req), "spoofed headers from an untrusted peer are ignored")

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:4321"
	req.Header.Set("X-Forwarded-For", "9.9.9.9, 198.51.100.7")
	assert.Equal(t, "198.51.100.7", ClientIP(req), "the rightmost XFF entry (added by our proxy) is used")

	req.Header.Set("X-Real-IP", "198.51.100.8")
	assert.Equal(t, "198.51.100.8", ClientIP(req))

	SetTrustedProxies("10.0.0.0/8")
	defer SetTrustedProxies("")
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.1.2.3:1"
	req.Header.Set("X-Real-IP", "198.51.100.9")
	assert.Equal(t, "198.51.100.9", ClientIP(req))
}

/* -------------------- Redaction -------------------- */

func TestRedaction(t *testing.T) {
	assert.NotContains(t, RedactString("Authorization: Bearer abc.def.ghi"), "abc.def.ghi")
	assert.NotContains(t, RedactString(`password=hunter2 other=1`), "hunter2")
	assert.NotContains(t, redactCurl("curl -H 'Authorization: Bearer SECRETTOKEN' -d '{}'"), "SECRETTOKEN")

	out := RedactJSON(map[string]interface{}{"email": "a@b.c", "password": "hunter2", "nested": map[string]interface{}{"psk": "topsecret", "name": "x"}})
	assert.NotContains(t, out, "hunter2")
	assert.NotContains(t, out, "topsecret")
	assert.Contains(t, out, "a@b.c")
}

func TestRedactedIPsecRequestHidesPSK(t *testing.T) {
	req := IPsecTunnelUpdateRequest{Name: "uat", PSK: "supersecret"}
	assert.Equal(t, redactedPlacehold, redactedIPsecRequest(req).PSK)
	assert.Equal(t, "supersecret", req.PSK, "the original request is not mutated")
}

/* -------------------- CRDB callback authentication -------------------- */

func TestCallbackAuth(t *testing.T) {
	SetTrustedProxies("")
	body := `{"callbackType":"REQUEST_STATUS"}`
	mac := hmac.New(sha256.New, []byte("hmac-key"))
	mac.Write([]byte(body))
	sig := hex.EncodeToString(mac.Sum(nil))

	run := func(cfg CallbackAuthConfig, mutate func(*http.Request)) (int, bool) {
		called := false
		var gotBody string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			b := new(bytes.Buffer)
			_, _ = b.ReadFrom(r.Body)
			gotBody = b.String()
		})
		req := httptest.NewRequest(http.MethodPost, "/api/crdb/callback", strings.NewReader(body))
		req.RemoteAddr = "198.51.100.20:5555"
		if mutate != nil {
			mutate(req)
		}
		w := httptest.NewRecorder()
		CallbackAuth(cfg)(next).ServeHTTP(w, req)
		if called {
			assert.Equal(t, body, gotBody, "the body must still be readable by the handler")
		}
		return w.Code, called
	}

	code, called := run(CallbackAuthConfig{}, nil)
	assert.Equal(t, http.StatusOK, code, "unconfigured callback keeps the legacy open behaviour")
	assert.True(t, called)

	cfg := CallbackAuthConfig{SharedSecret: "s3cret-value"}
	code, called = run(cfg, nil)
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.False(t, called)
	code, _ = run(cfg, func(r *http.Request) { r.Header.Set("X-Callback-Secret", "wrong") })
	assert.Equal(t, http.StatusUnauthorized, code)
	code, called = run(cfg, func(r *http.Request) { r.Header.Set("X-Callback-Secret", "s3cret-value") })
	assert.Equal(t, http.StatusOK, code)
	assert.True(t, called)
	code, _ = run(cfg, func(r *http.Request) { r.Header.Set("Authorization", "Bearer s3cret-value") })
	assert.Equal(t, http.StatusOK, code)

	cfg = CallbackAuthConfig{HMACSecret: "hmac-key"}
	code, _ = run(cfg, func(r *http.Request) { r.Header.Set("X-Callback-Signature", "deadbeef") })
	assert.Equal(t, http.StatusUnauthorized, code)
	code, called = run(cfg, func(r *http.Request) { r.Header.Set("X-Callback-Signature", sig) })
	assert.Equal(t, http.StatusOK, code)
	assert.True(t, called)

	cfg = CallbackAuthConfig{AllowedIPs: "198.51.100.0/24"}
	code, _ = run(cfg, nil)
	assert.Equal(t, http.StatusOK, code)
	code, _ = run(cfg, func(r *http.Request) { r.RemoteAddr = "203.0.113.9:1" })
	assert.Equal(t, http.StatusUnauthorized, code)

	cfg = CallbackAuthConfig{AllowedIPs: "not-an-ip"}
	code, _ = run(cfg, nil)
	assert.Equal(t, http.StatusUnauthorized, code, "an unparsable allow-list fails closed")
}

/* -------------------- Input validation -------------------- */

func validMandate() CreateMandateRequest {
	return CreateMandateRequest{
		CustomerID: 1, PhoneNumber: "255712345678", DebitAccount: "0150123456789",
		TotalAmount: 100000, InstallmentAmount: 10000, StartDate: "01-01-2030", EndDate: "01-06-2030",
		Frequency: 1, FrequencyType: "MONTHLY", BillDetails: "loan",
	}
}

func TestValidateCreateMandate(t *testing.T) {
	ok := validMandate()
	assert.NoError(t, validateCreateMandate(&ok))

	mutations := map[string]func(*CreateMandateRequest){
		"no customer":           func(r *CreateMandateRequest) { r.CustomerID = 0 },
		"bad phone":             func(r *CreateMandateRequest) { r.PhoneNumber = "12; DROP TABLE" },
		"bad account":           func(r *CreateMandateRequest) { r.DebitAccount = "../../etc" },
		"negative total":        func(r *CreateMandateRequest) { r.TotalAmount = -1 },
		"zero installment":      func(r *CreateMandateRequest) { r.InstallmentAmount = 0 },
		"installment > total":   func(r *CreateMandateRequest) { r.InstallmentAmount = r.TotalAmount + 1 },
		"huge amount":           func(r *CreateMandateRequest) { r.TotalAmount = 1e15 },
		"bad frequency":         func(r *CreateMandateRequest) { r.Frequency = 0 },
		"bad frequency type":    func(r *CreateMandateRequest) { r.FrequencyType = "SOMETIMES" },
		"bad start":             func(r *CreateMandateRequest) { r.StartDate = "tomorrow" },
		"end before start":      func(r *CreateMandateRequest) { r.EndDate = "01-01-2029" },
		"control chars in bill": func(r *CreateMandateRequest) { r.BillDetails = "a\nb" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			req := validMandate()
			mutate(&req)
			assert.Error(t, validateCreateMandate(&req))
		})
	}
}

func TestValidateCustomerAndBranchFields(t *testing.T) {
	assert.NoError(t, validateCustomerFields("Amina", "", "Juma", "12345", "0150123456789", "255712345678"))
	assert.Error(t, validateCustomerFields("<script>alert(1)</script>", "", "Juma", "12345", "0150123456789", ""))
	assert.Error(t, validateCustomerFields("Amina", "", "Juma", "12345", "0150'; DROP TABLE x;--", ""))
	assert.Error(t, validateCustomerFields("", "", "Juma", "12345", "0150123456789", ""))

	assert.NoError(t, validateBranchFields(CreateBranchRequest{BranchName: "Arusha", BranchCode: "ARU", Location: "Main St"}))
	assert.Error(t, validateBranchFields(CreateBranchRequest{BranchName: "Arusha", BranchCode: "bad code!", Location: "Main St"}))
	assert.Error(t, validateBranchFields(CreateBranchRequest{BranchName: "Arusha", BranchCode: "ARU", Location: "<img onerror=x>"}))
}

func TestValidateIPsecUpdate(t *testing.T) {
	good := IPsecTunnelUpdateRequest{
		Name: "masco-uat", LocalGateway: "10.0.0.1", RemoteGateway: "vpn.example.com",
		LocalSubnets: []string{"10.1.0.0/24"}, RemoteSubnets: []string{"192.168.0.0/16"},
		LocalID: "@masco", RemoteID: "@crdb", PSK: "a-long-random-key",
	}
	assert.NoError(t, validateIPsecUpdate(&good))

	bad := map[string]func(*IPsecTunnelUpdateRequest){
		"name with newline": func(r *IPsecTunnelUpdateRequest) { r.Name = "x\nconn evil" },
		"name with space":   func(r *IPsecTunnelUpdateRequest) { r.Name = "a b" },
		"gateway injection": func(r *IPsecTunnelUpdateRequest) { r.RemoteGateway = "1.1.1.1\nauto=start" },
		"subnet injection":  func(r *IPsecTunnelUpdateRequest) { r.LocalSubnets = []string{"10.0.0.0/8\nleftfirewall=no"} },
		"id with quote":     func(r *IPsecTunnelUpdateRequest) { r.LocalID = `a" : PSK "x` },
		"psk with quote":    func(r *IPsecTunnelUpdateRequest) { r.PSK = `abc" \n 1.1.1.1 : PSK "pwn` },
		"psk with newline":  func(r *IPsecTunnelUpdateRequest) { r.PSK = "abc\n1.1.1.1 : PSK \"pwn\"" },
		"too many subnets":  func(r *IPsecTunnelUpdateRequest) { r.RemoteSubnets = make([]string, 40) },
	}
	for name, mutate := range bad {
		t.Run(name, func(t *testing.T) {
			req := good
			req.LocalSubnets = append([]string(nil), good.LocalSubnets...)
			req.RemoteSubnets = append([]string(nil), good.RemoteSubnets...)
			mutate(&req)
			assert.Error(t, validateIPsecUpdate(&req))
		})
	}
}

func TestRunCommandTimeoutAndOutputCap(t *testing.T) {
	_, err := runCommandTimeout(200*time.Millisecond, "sleep", "5")
	assert.Error(t, err)

	out, err := runCommandTimeout(5*time.Second, "sh", "-c", "head -c 400000 /dev/zero | tr '\\0' a")
	assert.NoError(t, err)
	assert.LessOrEqual(t, len(out), maxCommandOutput+64)
	assert.Contains(t, out, "[output truncated]")
}

/* -------------------- Permission separation -------------------- */

func TestSensitiveSystemPermissionsAreSeparate(t *testing.T) {
	// system.read alone (monitoring) must not unlock terminal, deploy, restart or config.
	for _, perm := range []string{"system.terminal", "system.deploy", "system.restart", "system.config", "branches.manage"} {
		called := false
		h := RequirePermission(perm)(okHandler(&called))
		req := ctxWith(httptest.NewRequest(http.MethodPost, "/", nil), 1, "system.read", "customers.read")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, perm)
		assert.False(t, called, perm)
	}
}

func TestEnsureSecurityPermissionsIsIdempotentSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	for _, p := range seedPermissions {
		mock.ExpectExec("INSERT INTO permissions").WillReturnResult(sqlmock.NewResult(0, 0))
		for range p.Roles {
			mock.ExpectExec("INSERT INTO role_permissions").WillReturnResult(sqlmock.NewResult(0, 0))
		}
	}
	assert.NoError(t, EnsureSecurityPermissions(db))
	assert.NoError(t, mock.ExpectationsWereMet())
}

/* -------------------- Branch isolation (IDOR) -------------------- */

func expectScope(mock sqlmock.Sqlmock, userID int, roles []string, branchCSV string) {
	rows := sqlmock.NewRows([]string{"name"})
	for _, r := range roles {
		rows.AddRow(r)
	}
	mock.ExpectQuery("SELECT LOWER").WithArgs(userID).WillReturnRows(rows)
	if len(roles) == 0 || !(strings.Contains(strings.Join(roles, ","), "admin") || strings.Contains(strings.Join(roles, ","), "director")) {
		mock.ExpectQuery("SELECT COALESCE").WithArgs(userID).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(branchCSV))
	}
}

func TestUserCanAccessCustomer_BranchIsolation(t *testing.T) {
	t.Run("customer in another branch is reported as not found", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(3))
		expectScope(mock, 5, []string{"operator"}, "2")
		assert.ErrorIs(t, userCanAccessCustomer(db, 5, 10), errNotFound)
	})
	t.Run("customer in an assigned branch is allowed", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(2))
		expectScope(mock, 5, []string{"operator"}, "1, 2")
		assert.NoError(t, userCanAccessCustomer(db, 5, 10))
	})
	t.Run("all-branch role is allowed", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(99))
		expectScope(mock, 5, []string{"director"}, "")
		assert.NoError(t, userCanAccessCustomer(db, 5, 10))
	})
	t.Run("user without any branch fails closed", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(2))
		expectScope(mock, 5, []string{"operator"}, "")
		assert.ErrorIs(t, userCanAccessCustomer(db, 5, 10), errNotFound)
	})
	t.Run("missing customer", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnError(sql.ErrNoRows)
		assert.ErrorIs(t, userCanAccessCustomer(db, 5, 10), errNotFound)
	})
}

func TestUserCanAccessMandate_BranchIsolation(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT customer_id FROM mandates").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(10))
	mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(3))
	expectScope(mock, 5, []string{"operator"}, "2")
	assert.ErrorIs(t, userCanAccessMandate(db, 5, 44), errNotFound)
}

func TestEnsureBranchesAssignable(t *testing.T) {
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/", nil), 5)

	t.Run("cannot assign a branch outside own scope", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		expectScope(mock, 5, []string{"user manager"}, "2")
		mock.ExpectQuery("SELECT id FROM branches").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		assert.ErrorIs(t, ensureBranchesAssignable(db, req, []int{7}), errForbidden)
	})
	t.Run("can assign an owned branch", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		expectScope(mock, 5, []string{"user manager"}, "2")
		mock.ExpectQuery("SELECT id FROM branches").WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
		assert.NoError(t, ensureBranchesAssignable(db, req, []int{2}))
	})
	t.Run("unknown branch id is invalid", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		expectScope(mock, 5, []string{"system admin"}, "")
		mock.ExpectQuery("SELECT id FROM branches").WithArgs(999).WillReturnError(sql.ErrNoRows)
		assert.ErrorIs(t, ensureBranchesAssignable(db, req, []int{999}), errInvalid)
	})
}

/* -------------------- Privilege escalation -------------------- */

func TestEnsureCanManageUser_BlocksHigherPrivilegedTargets(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	req := ctxWith(httptest.NewRequest(http.MethodPatch, "/", nil), 5, "users.manage", "customers.read")

	mock.ExpectQuery("SELECT DISTINCT CONCAT").WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("users.manage").AddRow("system.terminal"))
	assert.ErrorIs(t, ensureCanManageUser(db, req, 2), errForbidden)

	mock.ExpectQuery("SELECT DISTINCT CONCAT").WithArgs(3).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("customers.read"))
	assert.NoError(t, ensureCanManageUser(db, req, 3))
}

func TestEnsureNotSelf(t *testing.T) {
	req := ctxWith(httptest.NewRequest(http.MethodPatch, "/", nil), 5)
	assert.ErrorIs(t, ensureNotSelf(req, 5), errForbidden)
	assert.NoError(t, ensureNotSelf(req, 6))
}

func TestEnsureCanGrantRoleIDs(t *testing.T) {
	t.Run("non all-branch caller cannot grant an all-branch role", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		req := ctxWith(httptest.NewRequest(http.MethodPatch, "/", nil), 5, "users.manage")
		expectScope(mock, 5, []string{"user manager"}, "2")
		mock.ExpectQuery("SELECT name FROM roles").WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow("System Admin"))
		assert.ErrorIs(t, ensureCanGrantRoleIDs(db, req, []int{1}), errForbidden)
	})
	t.Run("cannot grant a role carrying permissions the caller lacks", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		req := ctxWith(httptest.NewRequest(http.MethodPatch, "/", nil), 5, "users.manage")
		expectScope(mock, 5, []string{"user manager"}, "2")
		mock.ExpectQuery("SELECT name FROM roles").WithArgs(9).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow("Ops"))
		mock.ExpectQuery("SELECT CONCAT").WithArgs(9).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow("system.terminal"))
		assert.ErrorIs(t, ensureCanGrantRoleIDs(db, req, []int{9}), errForbidden)
	})
}

func TestEnsureCanGrantPermissionIDs(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	req := ctxWith(httptest.NewRequest(http.MethodPatch, "/", nil), 5, "roles.manage", "reports.read")
	mock.ExpectQuery("SELECT CONCAT").WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("reports.read"))
	assert.NoError(t, ensureCanGrantPermissionIDs(db, req, []int{1}))
	mock.ExpectQuery("SELECT CONCAT").WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("system.terminal"))
	assert.ErrorIs(t, ensureCanGrantPermissionIDs(db, req, []int{2}), errForbidden)
	mock.ExpectQuery("SELECT CONCAT").WithArgs(3).WillReturnError(sql.ErrNoRows)
	assert.ErrorIs(t, ensureCanGrantPermissionIDs(db, req, []int{3}), errInvalid)
}

func TestValidateRoleFieldsReservesPrivilegedNames(t *testing.T) {
	assert.Error(t, validateRoleFields("System Admin", ""))
	assert.Error(t, validateRoleFields("  director ", ""))
	assert.Error(t, validateRoleFields("", ""))
	assert.NoError(t, validateRoleFields("Branch Supervisor", "Supervises a branch"))
}

func TestWriteAccessErrorMapping(t *testing.T) {
	for err, want := range map[error]int{
		errNotFound:                http.StatusNotFound,
		errForbidden:               http.StatusForbidden,
		errInvalid:                 http.StatusBadRequest,
		errors.New("sql: secret!"): http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		writeAccessError(w, err)
		assert.Equal(t, want, w.Code)
		assert.NotContains(t, w.Body.String(), "secret!")
	}
}

/* -------------------- Payment callback replay protection -------------------- */

func TestHandlePaymentCallback_DuplicateTransactionIsIgnored(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery("SELECT id, status, total_amount FROM mandates").WithArgs("req-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "status", "total_amount"}).AddRow(1, "Active", 100000.0))
	mock.ExpectQuery("SELECT COUNT").WithArgs(1, "TXN-1").WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(1))
	// No INSERT is expected: a replayed callback must not create a second payment.

	txn := "TXN-1"
	amount := flexibleFloat(5000)
	h := &PaymentsHandler{DB: db}
	err = h.HandlePaymentCallback("req-1", "success", CrdbPaymentStatusData{Amount: &amount, TransactionReference: &txn}, nil,
		func(string, string, int, string, *string, *float64, *string, json.RawMessage) {})
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

/* -------------------- Handler-level checks -------------------- */

func TestCreateMandate_OutOfBranchCustomerIsRejectedBeforeCRDBCall(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(3))
	expectScope(mock, 5, []string{"operator"}, "2")

	// A nil TokenManager would panic if the handler ever reached the CRDB call.
	h := &MandatesHandler{DB: db}
	body, _ := json.Marshal(validMandate())
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates", bytes.NewReader(body)), 5, "mandates.create")
	w := httptest.NewRecorder()
	h.CreateMandate(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateMandate_InvalidInputIsRejectedServerSide(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()
	h := &MandatesHandler{DB: db}
	bad := validMandate()
	bad.TotalAmount = -5
	body, _ := json.Marshal(bad)
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates", bytes.NewReader(body)), 5, "mandates.create")
	w := httptest.NewRecorder()
	h.CreateMandate(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLiquidateMandate_OutOfBranchMandateIsRejected(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT customer_id FROM mandates").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(10))
	mock.ExpectQuery("SELECT branch_id FROM customers").WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"b"}).AddRow(3))
	expectScope(mock, 5, []string{"operator"}, "2")

	h := &MandatesHandler{DB: db}
	body, _ := json.Marshal(map[string]interface{}{"mandate_id": 44, "phone_number": "255712345678", "debit_account": "0150123456789"})
	req := ctxWith(httptest.NewRequest(http.MethodPost, "/api/mandates/liquidate", bytes.NewReader(body)), 5, "mandates.liquidate")
	w := httptest.NewRecorder()
	h.LiquidateMandate(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChangePassword_PolicyAndSessionRevocation(t *testing.T) {
	t.Run("weak new password is rejected", func(t *testing.T) {
		db, _, _ := sqlmock.New()
		defer db.Close()
		h := &AuthHandler{DB: db, JWTSecret: testSecret}
		body, _ := json.Marshal(map[string]string{"current_password": "old-password-1", "new_password": "short"})
		req := ctxWith(httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)), 5)
		w := httptest.NewRecorder()
		h.ChangePassword(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("other sessions are revoked after a successful change", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		hash, _ := bcrypt.GenerateFromPassword([]byte("old-password-1"), bcrypt.MinCost)
		mock.ExpectQuery("SELECT password_hash FROM users").WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"h"}).AddRow(string(hash)))
		mock.ExpectExec("UPDATE users SET password_hash").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE session_tokens SET revoked = 1").WithArgs(5, hashToken("current-token")).WillReturnResult(sqlmock.NewResult(0, 2))

		h := &AuthHandler{DB: db, JWTSecret: testSecret, SessionManager: &SessionManager{DB: db}}
		body, _ := json.Marshal(map[string]string{"current_password": "old-password-1", "new_password": "a-better-password-2"})
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer current-token")
		req = ctxWith(req, 5)
		w := httptest.NewRecorder()
		h.ChangePassword(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
