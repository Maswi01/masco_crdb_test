# Testing Guide for CRDB Mandate System

## ✅ Setup Complete

You now have testing infrastructure set up with:
- **go-sqlmock**: Mock database for tests (no real DB needed)
- **testify/assert**: Better test assertions
- **SQL Server driver**: For integration tests with your real database

## Running Tests

### Run All Tests
```bash
cd backend
go test ./handlers -v
```

### Run Specific Tests
```bash
go test ./handlers -run TestGenerateSecurePassword -v
```

### Run with Coverage
```bash
go test ./handlers -cover
go test ./handlers -coverprofile=coverage.out
go tool cover -html=coverage.out  # View coverage in browser
```

### Watch Mode (auto-run on file changes)
```bash
# Install entr first: sudo apt install entr
find . -name '*.go' | entr -c go test ./handlers -v
```

##What We Have Now

### ✅ Working Tests
- `TestGenerateSecurePassword` - verifies secure password generation
- `TestGenerateSecurePassword_Uniqueness` - ensures passwords are unique

### Test Results
```
=== RUN   TestGenerateSecurePassword
--- PASS: TestGenerateSecurePassword (0.00s)
=== RUN   TestGenerateSecurePassword_Uniqueness  
--- PASS: TestGenerateSecurePassword_Uniqueness (0.00s)
PASS
ok      masco_crdb_backend/handlers     0.005s
```

## Adding More Tests

### 1. Test with Mock Database (No SQL Server needed)

Create new tests in `backend/handlers/auth_test.go`:

```go
package handlers

import (
	"testing"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
)

func TestLoginInvalidEmail(t *testing.T) {
	// Create mock database
	db, mock, _ := sqlmock.New()
	defer db.Close()
	
	// Tell mock what to expect
	mock.ExpectQuery("SELECT (.+) FROM users").
		WillReturnError(sql.ErrNoRows)
	
	handler := &AuthHandler{DB: db}
	
	// Test your handler
	// Assert results
}
```

### 2. Test with Real SQL Server (Integration Tests)

Configure test database connection in `.env.test`:

```bash
TEST_DB_HOST=your-sql-server
TEST_DB_PORT=1433
TEST_DB_NAME=crdb_test
TEST_DB_USER=test_user
TEST_DB_PASSWORD=test_password
```

Then run:
```bash
go test ./handlers -tags=integration -v
```

## Next Steps

### Week 1: Add Critical Tests
1. ✅ Password generation (DONE)
2. Login validation
3. Permission checks  
4. Mandate creation validation

### Week 2: Expand Coverage
5. Customer CRUD operations
6. Payment calculations
7. RBAC enforcement

## Examples of Real-World Scenarios Tests Catch

### Scenario 1: Joint Account Bug
```go
// This test would catch if someone accidentally removed joint account blocking
func TestCustomer_JointAccount_Blocked(t *testing.T) {
	accountInfo := map[string]string{"JointAccount": "true"}
	// Assert that registration is blocked
}
```

### Scenario 2: Negative Amount
```go
// Catches if validation is removed
func TestMandate_NegativeAmount_Rejected(t *testing.T) {
	mandate := CreateMandateRequest{TotalAmount: -100}
	// Assert error returned
}
```

### Scenario 3: Password Security
```go
// Ensures passwords stay secure
func TestPassword_NotHardcoded(t *testing.T) {
	pwd1, _ := generateSecurePassword(16)
	pwd2, _ := generateSecurePassword(16)
	assert.NotEqual(t, pwd1, pwd2, "passwords must be random")
}
```

## Benefits You're Getting

1. **Catch Bugs Early**: Tests run in 0.005 seconds, find issues before production
2. **Refactor Safely**: Change code, run tests, know nothing broke
3. **Document Code**: Tests show how to use your functions
4. **Sleep Better**: Deploy confidently knowing tests pass

## Commands Reference

```bash
# Run tests
go test ./handlers -v

# Run with coverage
go test ./handlers -cover

# Run specific test
go test ./handlers -run TestGenerateSecurePassword

# Run tests in parallel
go test ./handlers -v -parallel 4

# Verbose output
go test ./handlers -v -count=1  # Disable cache

# Check for race conditions
go test ./handlers -race
```

## Resources

- [Go Testing Documentation](https://golang.org/pkg/testing/)
- [Testify](https://github.com/stretchr/testify)
- [go-sqlmock](https://github.com/DATA-DOG/go-sqlmock)

---

**You now have a working test suite!** Start small, add tests as you go, and build confidence in your code.
