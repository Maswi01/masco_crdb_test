package handlers

import (
	"database/sql"
	"fmt"
)

type seedPermission struct {
	Name        string
	Resource    string
	Action      string
	Description string
	// Roles (matched case-insensitively by name) that receive the permission.
	Roles []string
}

// Sensitive operations were previously all behind system.read. They now have dedicated
// permissions, granted by default only to the System Admin role (branch creation is also
// granted to Director, which could already create branches).
var seedPermissions = []seedPermission{
	{"Terminal Access", "system", "terminal", "Execute commands from the server terminal", []string{"System Admin"}},
	{"Deploy System", "system", "deploy", "Deploy backend and frontend builds", []string{"System Admin"}},
	{"Restart Services", "system", "restart", "Restart backend and IPsec services", []string{"System Admin"}},
	{"Configure System", "system", "config", "Modify IPsec tunnel configuration and secrets", []string{"System Admin"}},
	{"Manage Branches", "branches", "manage", "Create and modify branches", []string{"System Admin", "Director"}},
	{"Restructure Mandate", "mandates", "restructure", "Restructure an active mandate", []string{"System Admin", "Director"}},
	{"Mandate Status Lookup", "mandates", "status", "Query mandate status from CRDB", []string{"System Admin", "Director", "Operator"}},
}

// EnsureSecurityPermissions idempotently creates the dedicated sensitive-operation permissions
// and grants them to the default roles. It never removes anything and never touches
// permissions that already exist, so it is safe to run at every startup.
func EnsureSecurityPermissions(db *sql.DB) error {
	for _, p := range seedPermissions {
		if _, err := db.Exec(`
			INSERT INTO permissions (name, resource, action, description)
			SELECT ?, ?, ?, ? FROM DUAL
			WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = ? AND action = ?)
		`, p.Name, p.Resource, p.Action, p.Description, p.Resource, p.Action); err != nil {
			return fmt.Errorf("seed permission %s.%s: %w", p.Resource, p.Action, err)
		}
		for _, role := range p.Roles {
			if _, err := db.Exec(`
				INSERT INTO role_permissions (role_id, permission_id)
				SELECT r.id, pm.id FROM roles r, permissions pm
				WHERE LOWER(r.name) = LOWER(?) AND pm.resource = ? AND pm.action = ?
				AND NOT EXISTS (
					SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id
				)
			`, role, p.Resource, p.Action); err != nil {
				return fmt.Errorf("grant %s.%s to %s: %w", p.Resource, p.Action, role, err)
			}
		}
	}
	return nil
}
