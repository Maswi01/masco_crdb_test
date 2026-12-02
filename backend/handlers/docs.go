package handlers

import (
	"encoding/json"
	"net/http"
)

// APIDocs returns a lightweight API documentation payload.
// This is not a full OpenAPI spec but provides quick reference to available endpoints.
func APIDocs(w http.ResponseWriter, r *http.Request) {
	docs := map[string]any{
		"info": map[string]string{
			"title":       "Masco CRDB Mandate API",
			"description": "Lightweight API reference.",
		},
		"endpoints": []map[string]string{
			{"method": "POST", "path": "/api/auth/login", "desc": "Authenticate and return JWT"},
			{"method": "GET", "path": "/api/customers", "desc": "List customers (supports page, page_size, search)"},
			{"method": "POST", "path": "/api/customers", "desc": "Create customer"},
			{"method": "GET", "path": "/api/branches", "desc": "List branches"},
			{"method": "POST", "path": "/api/branches", "desc": "Create branch"},
			{"method": "GET", "path": "/api/users", "desc": "List users (supports page, page_size, search)"},
			{"method": "POST", "path": "/api/users", "desc": "Create user"},
			{"method": "PATCH", "path": "/api/users/{id}", "desc": "Update user"},
			{"method": "PATCH", "path": "/api/users/{id}/status", "desc": "Update user status"},
			{"method": "PATCH", "path": "/api/users/{id}/permissions", "desc": "Update user permissions"},
			{"method": "POST", "path": "/api/mandates", "desc": "Create mandate"},
			{"method": "POST", "path": "/api/mandates/liquidate", "desc": "Liquidate mandate"},
			{"method": "GET", "path": "/api/mandates", "desc": "List mandates"},
			{"method": "GET", "path": "/api/audit-logs", "desc": "List audit logs (filters supported)"},
			{"method": "GET", "path": "/api/roles", "desc": "List roles"},
			{"method": "POST", "path": "/api/roles", "desc": "Create role"},
			{"method": "PATCH", "path": "/api/roles/{id}", "desc": "Update role"},
			{"method": "PATCH", "path": "/api/roles/{id}/permissions", "desc": "Update role permissions"},
		},
		"pagination": map[string]string{
			"page":      "1-based page number (optional)",
			"page_size": "items per page (default 20, max 200)",
			"search":    "search term applied to common text fields",
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(docs)
}
