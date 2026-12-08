package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	errForbidden = errors.New("forbidden")
	errNotFound  = errors.New("not found")
	errInvalid   = errors.New("invalid")
)

// permissionsFromContext returns the permissions loaded by RequireAuth for the caller.
func permissionsFromContext(r *http.Request) map[string]bool {
	set := map[string]bool{}
	perms, _ := r.Context().Value(UserPermissionsKey).([]string)
	for _, p := range perms {
		set[p] = true
	}
	return set
}

// loadUserPermissionSet loads the effective (role-derived) permissions of a user.
func loadUserPermissionSet(db *sql.DB, userID int) (map[string]bool, error) {
	rows, err := db.Query(`
		SELECT DISTINCT CONCAT(p.resource, '.', p.action)
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN user_roles ur ON rp.role_id = ur.role_id
		WHERE ur.user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		set[code] = true
	}
	return set, rows.Err()
}

func isSubset(sub, super map[string]bool) (bool, string) {
	for p := range sub {
		if !super[p] {
			return false, p
		}
	}
	return true, ""
}

// ensureCanManageUser blocks privilege escalation through user administration:
// a caller may only modify users whose effective permissions are a subset of the
// caller's own, so a delegated user manager can never touch (or reset the
// password of) an administrator that holds permissions they lack.
func ensureCanManageUser(db *sql.DB, r *http.Request, targetID int) error {
	if targetID <= 0 {
		return errNotFound
	}
	caller := permissionsFromContext(r)
	target, err := loadUserPermissionSet(db, targetID)
	if err != nil {
		return err
	}
	if ok, missing := isSubset(target, caller); !ok {
		return fmt.Errorf("%w: target user holds permission %q that you do not have", errForbidden, missing)
	}
	return nil
}

// ensureNotSelf prevents a user from altering their own roles, status or access.
func ensureNotSelf(r *http.Request, targetID int) error {
	if actorID(r) == targetID {
		return fmt.Errorf("%w: you cannot perform this action on your own account", errForbidden)
	}
	return nil
}

func isAllBranchRole(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "system admin" || n == "director"
}

// ensureCanGrantPermissionIDs verifies every permission id exists and is held by the caller.
func ensureCanGrantPermissionIDs(db *sql.DB, r *http.Request, ids []int) error {
	caller := permissionsFromContext(r)
	for _, id := range ids {
		var code string
		err := db.QueryRow(`SELECT CONCAT(resource, '.', action) FROM permissions WHERE id = ?`, id).Scan(&code)
		if err == sql.ErrNoRows {
			return fmt.Errorf("%w: unknown permission id %d", errInvalid, id)
		}
		if err != nil {
			return err
		}
		if !caller[code] {
			return fmt.Errorf("%w: you cannot grant permission %q", errForbidden, code)
		}
	}
	return nil
}

// ensureCanGrantRoleIDs verifies every role exists, its permissions are held by the
// caller, and all-branch roles are only granted by callers who have all-branch access.
func ensureCanGrantRoleIDs(db *sql.DB, r *http.Request, roleIDs []int) error {
	caller := permissionsFromContext(r)
	callerAll, _, scopeErr := getUserBranchScope(db, actorID(r))
	if scopeErr != nil {
		callerAll = false
	}
	for _, id := range roleIDs {
		var name string
		err := db.QueryRow(`SELECT name FROM roles WHERE id = ?`, id).Scan(&name)
		if err == sql.ErrNoRows {
			return fmt.Errorf("%w: unknown role id %d", errInvalid, id)
		}
		if err != nil {
			return err
		}
		if isAllBranchRole(name) && !callerAll {
			return fmt.Errorf("%w: only all-branch users may assign the %q role", errForbidden, name)
		}
		rows, err := db.Query(`
			SELECT CONCAT(p.resource, '.', p.action)
			FROM permissions p JOIN role_permissions rp ON rp.permission_id = p.id
			WHERE rp.role_id = ?`, id)
		if err != nil {
			return err
		}
		var missing string
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				rows.Close()
				return err
			}
			if !caller[code] && missing == "" {
				missing = code
			}
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			return rowsErr
		}
		if missing != "" {
			return fmt.Errorf("%w: role %q grants permission %q that you do not have", errForbidden, name, missing)
		}
	}
	return nil
}

// ensureBranchesAssignable verifies the branches exist and the caller may assign them.
func ensureBranchesAssignable(db *sql.DB, r *http.Request, branchIDs []int) error {
	callerAll, allowed, err := getUserBranchScope(db, actorID(r))
	if err != nil {
		return fmt.Errorf("%w: no branch access configured for your account", errForbidden)
	}
	allowedSet := map[int]bool{}
	for _, id := range allowed {
		allowedSet[id] = true
	}
	for _, id := range branchIDs {
		if id <= 0 {
			return fmt.Errorf("%w: invalid branch id %d", errInvalid, id)
		}
		var exists int
		if err := db.QueryRow(`SELECT id FROM branches WHERE id = ?`, id).Scan(&exists); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("%w: unknown branch id %d", errInvalid, id)
			}
			return err
		}
		if !callerAll && !allowedSet[id] {
			return fmt.Errorf("%w: you cannot assign branch %d", errForbidden, id)
		}
	}
	return nil
}

// userCanAccessBranch reports whether the user's branch scope includes branchID.
func userCanAccessBranch(db *sql.DB, userID, branchID int) (bool, error) {
	all, ids, err := getUserBranchScope(db, userID)
	if err != nil {
		return false, nil // no scope configured: fail closed
	}
	if all {
		return true, nil
	}
	for _, id := range ids {
		if id == branchID {
			return true, nil
		}
	}
	return false, nil
}

// userCanAccessCustomer checks the customer's branch against the user's scope.
// A missing customer yields errNotFound; an out-of-scope customer is reported the same way.
func userCanAccessCustomer(db *sql.DB, userID, customerID int) error {
	var branchID sql.NullInt64
	err := db.QueryRow(`SELECT branch_id FROM customers WHERE id = ? AND deleted_at IS NULL`, customerID).Scan(&branchID)
	if err == sql.ErrNoRows {
		return errNotFound
	}
	if err != nil {
		return err
	}
	ok, err := userCanAccessBranch(db, userID, int(branchID.Int64))
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound
	}
	return nil
}

// userCanAccessMandate checks the mandate's customer branch against the user's scope.
func userCanAccessMandate(db *sql.DB, userID, mandateID int) error {
	var customerID int
	err := db.QueryRow(`SELECT customer_id FROM mandates WHERE id = ?`, mandateID).Scan(&customerID)
	if err == sql.ErrNoRows {
		return errNotFound
	}
	if err != nil {
		return err
	}
	return userCanAccessCustomer(db, userID, customerID)
}

// writeAccessError maps helper errors to HTTP responses without leaking internals.
func writeAccessError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, errInvalid):
		http.Error(w, strings.TrimPrefix(err.Error(), "invalid: "), http.StatusBadRequest)
	case errors.Is(err, errForbidden):
		http.Error(w, strings.TrimPrefix(err.Error(), "forbidden: "), http.StatusForbidden)
	default:
		http.Error(w, "request could not be processed", http.StatusInternalServerError)
	}
}

// validateRoleFields validates role names/descriptions. Names that carry implicit
// all-branch access are reserved so a custom role cannot impersonate them.
func validateRoleFields(name, description string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || hasControlChars(name) {
		return errors.New("invalid role name")
	}
	if len(description) > 500 || hasControlChars(description) {
		return errors.New("invalid role description")
	}
	if isAllBranchRole(name) {
		return errors.New("this role name is reserved")
	}
	return nil
}
