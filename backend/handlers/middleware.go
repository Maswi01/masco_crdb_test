package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const (
	UserIDKey          contextKey = "userID"
	UserPermissionsKey contextKey = "userPermissions"
)

// AuthMiddleware handles authentication and authorization
type AuthMiddleware struct {
	DB             *sql.DB
	JWTSecret      []byte
	SessionManager *SessionManager
}

// RequireAuth validates JWT and loads user permissions into context
func (am *AuthMiddleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Missing authorization header", http.StatusUnauthorized)
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			http.Error(w, "Invalid authorization header format", http.StatusUnauthorized)
			return
		}

		// Parse and validate JWT: only HS256 is accepted and an expiry is mandatory
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			return am.JWTSecret, nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())

		if err != nil || !token.Valid {
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}

		// Extract user ID from claims
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			http.Error(w, "Invalid token claims", http.StatusUnauthorized)
			return
		}

		// Refresh tokens must never be usable as access tokens
		if tokenType, _ := claims["type"].(string); tokenType == "refresh" {
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}

		userIDFloat, ok := claims["user_id"].(float64)
		if !ok {
			http.Error(w, "Invalid user_id in token", http.StatusUnauthorized)
			return
		}
		userID := int(userIDFloat)

		// Validate session in database (check if not revoked, expired)
		if am.SessionManager != nil {
			validUserID, valid := am.SessionManager.ValidateSession(tokenString)
			if !valid || validUserID != userID {
				http.Error(w, "Session expired or revoked", http.StatusUnauthorized)
				return
			}
		}

		// The account must still be active: blocked or deleted users lose access immediately
		var status string
		err = am.DB.QueryRow(`SELECT status FROM users WHERE id = ? AND deleted_at IS NULL`, userID).Scan(&status)
		if err == sql.ErrNoRows || (err == nil && status != "Active") {
			if am.SessionManager != nil {
				_ = am.SessionManager.RevokeAllUserSessions(userID)
			}
			http.Error(w, "Account is not active", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "Failed to verify account", http.StatusInternalServerError)
			return
		}

		// Load user permissions from database
		query := `
SELECT DISTINCT CONCAT(p.resource, '.', p.action) as permission_code
FROM permissions p
INNER JOIN role_permissions rp ON p.id = rp.permission_id
INNER JOIN user_roles ur ON rp.role_id = ur.role_id
WHERE ur.user_id = ?
ORDER BY permission_code
`
		rows, err := am.DB.Query(query, userID)
		if err != nil {
			http.Error(w, "Failed to load permissions", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var permissions []string
		for rows.Next() {
			var permission string
			if err := rows.Scan(&permission); err != nil {
				http.Error(w, "Failed to scan permissions", http.StatusInternalServerError)
				return
			}
			permissions = append(permissions, permission)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "Failed to read permissions", http.StatusInternalServerError)
			return
		}

		// Store user ID and permissions in context
		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		ctx = context.WithValue(ctx, UserPermissionsKey, permissions)

		// Call next handler with updated context
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequirePermission checks if user has a specific permission
func RequirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			permissions, ok := r.Context().Value(UserPermissionsKey).([]string)
			if !ok {
				http.Error(w, "Unauthorized", http.StatusForbidden)
				return
			}

			hasPermission := false
			for _, p := range permissions {
				if p == permission {
					hasPermission = true
					break
				}
			}

			if !hasPermission {
				http.Error(w, fmt.Sprintf("Missing required permission: %s", permission), http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyPermission checks if user has any of the specified permissions
func RequireAnyPermission(permissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userPermissions, ok := r.Context().Value(UserPermissionsKey).([]string)
			if !ok {
				http.Error(w, "Unauthorized", http.StatusForbidden)
				return
			}

			hasPermission := false
			for _, requiredPerm := range permissions {
				for _, userPerm := range userPermissions {
					if userPerm == requiredPerm {
						hasPermission = true
						break
					}
				}
				if hasPermission {
					break
				}
			}

			if !hasPermission {
				http.Error(w, fmt.Sprintf("Missing any of required permissions: %v", permissions), http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitMiddleware provides a simple fixed-window rate limiter per client IP.
// It defaults to allowing maxRequests within the given window duration.
func RateLimitMiddleware(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	type clientBucket struct {
		count     int
		expiresAt time.Time
	}

	buckets := make(map[string]*clientBucket)
	var mu sync.Mutex

	// Cleanup goroutine to remove expired buckets periodically
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			mu.Lock()
			now := time.Now()
			for ip, bucket := range buckets {
				if now.After(bucket.expiresAt) {
					delete(buckets, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Exempt the CRDB callback endpoint: callbacks are server-to-server
			// from CRDB's gateway and must never be throttled.
			if r.URL.Path == "/api/crdb/callback" {
				next.ServeHTTP(w, r)
				return
			}

			ip := ClientIP(r)
			mu.Lock()
			bucket, ok := buckets[ip]
			now := time.Now()
			if !ok || now.After(bucket.expiresAt) {
				bucket = &clientBucket{count: 0, expiresAt: now.Add(window)}
				buckets[ip] = bucket
			}

			bucket.count++
			remaining := maxRequests - bucket.count
			resetSeconds := int(bucket.expiresAt.Sub(now).Seconds())

			// Set rate limit headers for transparency
			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
			w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
			w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", resetSeconds))

			if bucket.count > maxRequests {
				mu.Unlock()
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			mu.Unlock()

			next.ServeHTTP(w, r)
		})
	}
}
