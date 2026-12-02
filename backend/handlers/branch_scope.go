package handlers

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// getUserBranchScope determines whether a user can access all branches and, if not,
// returns the allowed branch IDs parsed from users.branch_id.
func getUserBranchScope(db *sql.DB, userID int) (bool, []int, error) {
	roleRows, err := db.Query(`
		SELECT LOWER(TRIM(r.name))
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ?
	`, userID)
	if err != nil {
		return false, nil, err
	}
	defer roleRows.Close()

	hasAllBranches := false
	for roleRows.Next() {
		var roleName string
		if err := roleRows.Scan(&roleName); err != nil {
			return false, nil, err
		}
		if roleName == "system admin" || roleName == "director" {
			hasAllBranches = true
			break
		}
	}
	if err := roleRows.Err(); err != nil {
		return false, nil, err
	}

	if hasAllBranches {
		return true, nil, nil
	}

	var branchIDsRaw string
	err = db.QueryRow(`SELECT COALESCE(branch_id, '') FROM users WHERE id = ?`, userID).Scan(&branchIDsRaw)
	if err != nil {
		return false, nil, err
	}

	branchIDs := make([]int, 0)
	for _, part := range strings.Split(branchIDsRaw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, convErr := strconv.Atoi(part)
		if convErr == nil && id > 0 {
			branchIDs = append(branchIDs, id)
		}
	}

	if len(branchIDs) == 0 {
		return false, nil, fmt.Errorf("no branch access configured for user")
	}

	return false, branchIDs, nil
}

func inClausePlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}
