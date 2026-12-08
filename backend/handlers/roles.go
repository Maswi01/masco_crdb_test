package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

type RolesHandler struct {
	DB          *sql.DB
	AuditLogger *AuditLogger
}

type Role struct {
	ID                      int    `json:"id"`
	Name                    string `json:"name"`
	Description             string `json:"description"`
	IsSystem                bool   `json:"is_system"`
	CanHaveMultipleBranches bool   `json:"can_have_multiple_branches"`
	CreatedAt               string `json:"created_at"`
}

type Permission struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

type RoleWithPermissions struct {
	Role        Role         `json:"role"`
	Permissions []Permission `json:"permissions"`
}

func (h *RolesHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name, description, is_system, can_have_multiple_branches, created_at FROM roles ORDER BY id ASC")
	if err != nil {
		http.Error(w, "failed to fetch roles", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var roles []Role
	for rows.Next() {
		var role Role
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.CanHaveMultipleBranches, &role.CreatedAt); err == nil {
			roles = append(roles, role)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read roles", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(roles)
}

func (h *RolesHandler) GetRolePermissions(w http.ResponseWriter, r *http.Request) {
	roleID := chi.URLParam(r, "id")

	var role Role
	err := h.DB.QueryRow("SELECT id, name, description, is_system, can_have_multiple_branches, created_at FROM roles WHERE id = ?", roleID).Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.CanHaveMultipleBranches, &role.CreatedAt)
	if err != nil {
		http.Error(w, "role not found", http.StatusNotFound)
		return
	}

	rows, err := h.DB.Query("SELECT p.id, p.name, p.resource, p.action, p.description FROM permissions p INNER JOIN role_permissions rp ON p.id = rp.permission_id WHERE rp.role_id = ? ORDER BY p.resource, p.action", roleID)
	if err != nil {
		http.Error(w, "failed to fetch permissions", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var permissions []Permission
	for rows.Next() {
		var perm Permission
		if err := rows.Scan(&perm.ID, &perm.Name, &perm.Resource, &perm.Action, &perm.Description); err == nil {
			permissions = append(permissions, perm)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read permissions", http.StatusInternalServerError)
		return
	}

	result := RoleWithPermissions{Role: role, Permissions: permissions}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (h *RolesHandler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name, resource, action, description FROM permissions ORDER BY resource, action")
	if err != nil {
		http.Error(w, "failed to fetch permissions", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var permissions []Permission
	for rows.Next() {
		var perm Permission
		if err := rows.Scan(&perm.ID, &perm.Name, &perm.Resource, &perm.Action, &perm.Description); err == nil {
			permissions = append(permissions, perm)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "failed to read permissions", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(permissions)
}

func (h *RolesHandler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name                    string `json:"name"`
		Description             string `json:"description"`
		CanHaveMultipleBranches bool   `json:"can_have_multiple_branches"`
		PermissionIDs           []int  `json:"permission_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := validateRoleFields(req.Name, req.Description); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := ensureCanGrantPermissionIDs(h.DB, r, req.PermissionIDs); err != nil {
		writeAccessError(w, err)
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		http.Error(w, "failed to create role", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	result, err := tx.Exec("INSERT INTO roles (name, description, is_system, can_have_multiple_branches) VALUES (?, ?, FALSE, ?)", req.Name, req.Description, req.CanHaveMultipleBranches)
	if err != nil {
		http.Error(w, "failed to create role", http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()

	// Attach permissions if provided
	for _, permID := range req.PermissionIDs {
		_, err := tx.Exec("INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?)", id, permID)
		if err != nil {
			http.Error(w, "failed to set role permissions", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to create role", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "CREATE_ROLE", "roles", int(id), nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "message": "Role created successfully"})
}

// UpdateRole updates name/description/can_have_multiple_branches for non-system roles
func (h *RolesHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	roleID := chi.URLParam(r, "id")

	var req struct {
		Name                    string `json:"name"`
		Description             string `json:"description"`
		CanHaveMultipleBranches bool   `json:"can_have_multiple_branches"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := validateRoleFields(req.Name, req.Description); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var isSystem bool
	err := h.DB.QueryRow("SELECT is_system FROM roles WHERE id = ?", roleID).Scan(&isSystem)
	if err != nil {
		http.Error(w, "role not found", http.StatusNotFound)
		return
	}

	if isSystem {
		http.Error(w, "cannot modify system roles", http.StatusForbidden)
		return
	}

	_, err = h.DB.Exec("UPDATE roles SET name = ?, description = ?, can_have_multiple_branches = ? WHERE id = ?", req.Name, req.Description, req.CanHaveMultipleBranches, roleID)
	if err != nil {
		http.Error(w, "failed to update role", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		rid, _ := strconv.Atoi(roleID)
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_ROLE", "roles", rid, nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "Role updated successfully"})
}

func (h *RolesHandler) UpdateRolePermissions(w http.ResponseWriter, r *http.Request) {
	roleID := chi.URLParam(r, "id")

	var req struct {
		PermissionIDs []int `json:"permission_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	var isSystem bool
	err := h.DB.QueryRow("SELECT is_system FROM roles WHERE id = ?", roleID).Scan(&isSystem)
	if err != nil {
		http.Error(w, "role not found", http.StatusNotFound)
		return
	}

	if isSystem {
		http.Error(w, "cannot modify system roles", http.StatusForbidden)
		return
	}

	if err := ensureCanGrantPermissionIDs(h.DB, r, req.PermissionIDs); err != nil {
		writeAccessError(w, err)
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		http.Error(w, "failed to update permissions", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("DELETE FROM role_permissions WHERE role_id = ?", roleID)
	if err != nil {
		http.Error(w, "failed to update permissions", http.StatusInternalServerError)
		return
	}

	for _, permID := range req.PermissionIDs {
		_, err = tx.Exec("INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?)", roleID, permID)
		if err != nil {
			http.Error(w, "failed to update permissions", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to update permissions", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		rid, _ := strconv.Atoi(roleID)
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_ROLE_PERMISSIONS", "role_permissions", rid, nil, req.PermissionIDs, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "Role permissions updated successfully"})
}

func (h *RolesHandler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	roleID := chi.URLParam(r, "id")

	var isSystem bool
	err := h.DB.QueryRow("SELECT is_system FROM roles WHERE id = ?", roleID).Scan(&isSystem)
	if err != nil {
		http.Error(w, "role not found", http.StatusNotFound)
		return
	}

	if isSystem {
		http.Error(w, "cannot delete system roles", http.StatusForbidden)
		return
	}

	_, err = h.DB.Exec("DELETE FROM roles WHERE id = ?", roleID)
	if err != nil {
		http.Error(w, "failed to delete role", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		rid, _ := strconv.Atoi(roleID)
		_ = h.AuditLogger.LogAction(actorID(r), "DELETE_ROLE", "roles", rid, "", "", GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "Role deleted successfully"})
}

func (h *RolesHandler) GetUserRolesAndPermissions(w http.ResponseWriter, r *http.Request) {
	userIDStr := chi.URLParam(r, "id")
	userID, _ := strconv.Atoi(userIDStr)

	roleRows, err := h.DB.Query("SELECT r.id, r.name, r.description, r.is_system FROM roles r INNER JOIN user_roles ur ON r.id = ur.role_id WHERE ur.user_id = ?", userID)
	if err != nil {
		http.Error(w, "failed to fetch user roles", http.StatusInternalServerError)
		return
	}
	defer roleRows.Close()

	var roles []Role
	for roleRows.Next() {
		var role Role
		if err := roleRows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem); err == nil {
			roles = append(roles, role)
		}
	}
	if err := roleRows.Err(); err != nil {
		http.Error(w, "failed to read user roles", http.StatusInternalServerError)
		return
	}

	permRows, err := h.DB.Query("SELECT DISTINCT p.id, p.name, p.resource, p.action, p.description FROM permissions p INNER JOIN role_permissions rp ON p.id = rp.permission_id INNER JOIN user_roles ur ON rp.role_id = ur.role_id WHERE ur.user_id = ? ORDER BY p.resource, p.action", userID)
	if err != nil {
		http.Error(w, "failed to fetch user permissions", http.StatusInternalServerError)
		return
	}
	defer permRows.Close()

	var permissions []Permission
	for permRows.Next() {
		var perm Permission
		if err := permRows.Scan(&perm.ID, &perm.Name, &perm.Resource, &perm.Action, &perm.Description); err == nil {
			permissions = append(permissions, perm)
		}
	}
	if err := permRows.Err(); err != nil {
		http.Error(w, "failed to read user permissions", http.StatusInternalServerError)
		return
	}

	branchRows, err := h.DB.Query(`
		SELECT b.id, b.branch_code 
		FROM users u 
		JOIN branches b ON u.branch_id = b.id 
		WHERE u.id = ?
	`, userID)
	if err != nil {
		http.Error(w, "failed to fetch branch access", http.StatusInternalServerError)
		return
	}
	defer branchRows.Close()

	var branchIDs []interface{}
	hasAllBranches := false

	if branchRows.Next() {
		var branchID int
		var branchCode string
		if err := branchRows.Scan(&branchID, &branchCode); err == nil {
			if branchCode == "HQ" {
				hasAllBranches = true
				branchIDs = []interface{}{} // Empty for HQ = all branches
			} else {
				branchIDs = []interface{}{branchID}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"roles": roles, "permissions": permissions, "branch_ids": branchIDs, "has_all_branches": hasAllBranches})
}

func (h *RolesHandler) UpdateUserRoles(w http.ResponseWriter, r *http.Request) {
	userIDStr := chi.URLParam(r, "id")
	userID, _ := strconv.Atoi(userIDStr)
	if userID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}

	var req struct {
		RoleIDs []int `json:"role_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := ensureNotSelf(r, userID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanManageUser(h.DB, r, userID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanGrantRoleIDs(h.DB, r, req.RoleIDs); err != nil {
		writeAccessError(w, err)
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		http.Error(w, "failed to update user roles", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("DELETE FROM user_roles WHERE user_id = ?", userID)
	if err != nil {
		http.Error(w, "failed to update user roles", http.StatusInternalServerError)
		return
	}

	for _, roleID := range req.RoleIDs {
		_, err = tx.Exec("INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)", userID, roleID)
		if err != nil {
			http.Error(w, "failed to update user roles", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to update user roles", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_USER_ROLES", "user_roles", userID, nil, req.RoleIDs, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "User roles updated successfully"})
}

func (h *RolesHandler) UpdateUserBranchAccess(w http.ResponseWriter, r *http.Request) {
	userIDStr := chi.URLParam(r, "id")
	userID, _ := strconv.Atoi(userIDStr)
	if userID <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}

	var req struct {
		BranchIDs      []int `json:"branch_ids"`
		HasAllBranches bool  `json:"has_all_branches"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if err := ensureNotSelf(r, userID); err != nil {
		writeAccessError(w, err)
		return
	}
	if err := ensureCanManageUser(h.DB, r, userID); err != nil {
		writeAccessError(w, err)
		return
	}
	if req.HasAllBranches {
		if callerAll, _, err := getUserBranchScope(h.DB, actorID(r)); err != nil || !callerAll {
			http.Error(w, "only all-branch users may grant all-branch access", http.StatusForbidden)
			return
		}
	} else if err := ensureBranchesAssignable(h.DB, r, req.BranchIDs); err != nil {
		writeAccessError(w, err)
		return
	}

	// Build comma-separated branch_ids string for users.branch_id column
	var branchIDsStr string
	if req.HasAllBranches {
		// HQ users don't store branch IDs (empty string)
		branchIDsStr = ""
	} else if len(req.BranchIDs) > 0 {
		// Zonal/Staff: store as comma-separated string
		idStrs := make([]string, len(req.BranchIDs))
		for i, bid := range req.BranchIDs {
			idStrs[i] = fmt.Sprintf("%d", bid)
		}
		branchIDsStr = strings.Join(idStrs, ",")
	} else {
		// Empty assignment
		branchIDsStr = ""
	}

	// Update users table with comma-separated branch_ids
	const updateQ = `UPDATE users SET branch_id = ? WHERE id = ?`
	if _, err := h.DB.Exec(updateQ, branchIDsStr, userID); err != nil {
		log.Printf("Failed to update branch_id for user %d", userID)
		http.Error(w, "failed to update branch access", http.StatusInternalServerError)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_USER_BRANCH_ACCESS", "users", userID, nil, req, GetIPAddress(r))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":          "Branch access updated successfully",
		"branch_ids":       req.BranchIDs,
		"has_all_branches": req.HasAllBranches,
		"stored_value":     branchIDsStr,
	})
}
