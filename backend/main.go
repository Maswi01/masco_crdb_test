package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"masco_crdb_backend/config"
	"masco_crdb_backend/handlers"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func parseAllowedOrigins(raw string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for _, candidate := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(candidate)
		if origin != "" {
			allowed[origin] = struct{}{}
		}
	}
	return allowed
}

func originMatchesHost(origin, host string) bool {
	if origin == "" || host == "" {
		return false
	}
	return origin == "http://"+host || origin == "https://"+host
}

func corsMiddleware(allowedOrigins map[string]struct{}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")

			allowOrigin := false
			if origin != "" {
				if len(allowedOrigins) == 0 {
					allowOrigin = originMatchesHost(origin, r.Host)
				} else {
					_, allowOrigin = allowedOrigins[origin]
				}
			}

			if allowOrigin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}

			if r.Method == http.MethodOptions {
				if origin != "" && !allowOrigin {
					http.Error(w, "origin not allowed", http.StatusForbidden)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func resolveFrontendDistDir() string {
	if explicit := strings.TrimSpace(os.Getenv("FRONTEND_DIST_DIR")); explicit != "" {
		return explicit
	}

	candidates := []string{
		"../frontend/dist",
		"./frontend/dist",
		"./dist",
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}

	return ""
}

func makeStaticFallbackHandler(distDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}

		requestedPath := r.URL.Path
		if requestedPath == "/" {
			requestedPath = "/index.html"
		}

		cleaned := filepath.Clean(strings.TrimPrefix(requestedPath, "/"))
		if cleaned == "." || strings.HasPrefix(cleaned, "..") {
			http.NotFound(w, r)
			return
		}

		candidate := filepath.Join(distDir, cleaned)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			http.ServeFile(w, r, candidate)
			return
		}

		if filepath.Ext(cleaned) == "" {
			htmlCandidate := filepath.Join(distDir, cleaned+".html")
			if info, err := os.Stat(htmlCandidate); err == nil && !info.IsDir() {
				http.ServeFile(w, r, htmlCandidate)
				return
			}
		}

		http.NotFound(w, r)
	}
}

func main() {
	if err := config.ValidateRequiredEnv(); err != nil {
		log.Fatalf("environment validation failed: %v", err)
	}

	cfg := config.LoadConfig()
	allowedOrigins := parseAllowedOrigins(cfg.AllowedCORS)
	handlers.SetTrustedProxies(cfg.TrustedProxies)
	for _, w := range config.SecurityWarnings(cfg) {
		log.Printf("[SECURITY WARNING] %s", w)
	}

	db, err := OpenDB(cfg)
	if err != nil {

		log.Fatalf("failed to open DB: %v", err)
	}
	defer db.Close()

	if err := handlers.EnsureSecurityPermissions(db); err != nil {
		log.Printf("[SECURITY WARNING] could not seed sensitive-operation permissions: %v (apply backend/migrate_system_permissions.sql)", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(handlers.SecurityHeaders)
	r.Use(handlers.MaxBodyBytes(1 << 20))
	r.Use(corsMiddleware(allowedOrigins))
	r.Use(handlers.RateLimitMiddleware(100, 5*time.Minute))

	frontendDistDir := resolveFrontendDistDir()
	if frontendDistDir != "" {
		log.Printf("Serving frontend static files from %s", frontendDistDir)
		r.NotFound(makeStaticFallbackHandler(frontendDistDir))
	} else {
		log.Printf("Frontend dist directory not found; static page routes are disabled")
	}

	// Initialize managers
	sessionManager := handlers.NewSessionManager(db)
	auditLogger := handlers.NewAuditLogger(db)
	tokenManager := handlers.NewTokenManager()

	// Start background task for cleanup expired sessions (every hour)
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			_ = sessionManager.CleanupExpiredSessions()
		}
	}()

	authHandler := &handlers.AuthHandler{
		DB:             db,
		JWTSecret:      []byte(cfg.JWTSecret),
		SessionManager: sessionManager,
		AuditLogger:    auditLogger,
	}
	authMiddleware := &handlers.AuthMiddleware{
		DB:             db,
		JWTSecret:      []byte(cfg.JWTSecret),
		SessionManager: sessionManager,
	}
	customersHandler := &handlers.CustomersHandler{
		DB:           db,
		AuditLogger:  auditLogger,
		TokenManager: tokenManager,
	}
	paymentsHandler := &handlers.PaymentsHandler{DB: db}

	// Run in background so the HTTP server starts even if CRDB OAuth is unavailable.
	go tokenManager.StartBackgroundRefresh()

	mandatesHandler := &handlers.MandatesHandler{
		DB:              db,
		TokenManager:    tokenManager,
		PaymentsHandler: paymentsHandler,
		AuditLogger:     auditLogger,
	}
	reportHandler := &handlers.ReportHandler{DB: db}
	usersHandler := &handlers.UsersHandler{
		DB:             db,
		AuditLogger:    auditLogger,
		SessionManager: sessionManager,
	}
	systemHandler := &handlers.SystemHandler{
		StartTime:   time.Now(),
		Version:     "dev",
		AuditLogger: auditLogger,
	}
	rolesHandler := &handlers.RolesHandler{
		DB:          db,
		AuditLogger: auditLogger,
	}

	// Public routes (no auth required)
	r.Post("/api/auth/login", authHandler.Login)
	callbackAuth := handlers.CallbackAuth(handlers.CallbackAuthConfig{
		SharedSecret: cfg.CallbackSecret,
		HMACSecret:   cfg.CallbackHMACSecret,
		AllowedIPs:   cfg.CallbackAllowedIPs,
	})
	r.With(callbackAuth).Post("/api/crdb/callback", mandatesHandler.CrdbUnifiedCallback)

	// Protected routes (auth required)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.RequireAuth)

		r.Get("/api/docs", handlers.APIDocs)

		r.Post("/api/auth/change-password", authHandler.ChangePassword)
		r.Post("/api/auth/logout", authHandler.Logout)
		r.Get("/api/auth/sessions", authHandler.GetActiveSessions)
		r.Post("/api/auth/revoke-session", authHandler.RevokeSession)

		// Audit logs
		r.With(handlers.RequirePermission("system.read")).Get("/api/audit-logs", auditLogger.GetAuditLogs)

		// Customer routes
		r.With(handlers.RequireAnyPermission("customers.read", "customers.create")).Get("/api/customers", customersHandler.ListCustomers)
		r.With(handlers.RequirePermission("customers.create")).Post("/api/customers", customersHandler.CreateCustomer)
		r.With(handlers.RequirePermission("customers.create")).Put("/api/customers/{id}", customersHandler.UpdateCustomer)

		// Branch routes
		r.Get("/api/branches", customersHandler.ListBranches)
		r.With(handlers.RequirePermission("branches.manage")).Post("/api/branches", customersHandler.CreateBranch)
		r.With(handlers.RequireAnyPermission("customers.create", "customers.read")).Get("/api/crdb/account-details/{account}", customersHandler.GetAccountBasicDetails)

		// Mandate routes
		r.With(handlers.RequireAnyPermission("mandates.create", "mandates.liquidate", "reports.read")).Get("/api/mandates", reportHandler.ListMandatesReport)
		r.With(handlers.RequirePermission("mandates.create")).Post("/api/mandates", mandatesHandler.CreateMandate)
		r.With(handlers.RequirePermission("mandates.liquidate")).Post("/api/mandates/liquidate", mandatesHandler.LiquidateMandate)
		r.With(handlers.RequirePermission("mandates.restructure")).Post("/api/mandates/restructure", mandatesHandler.RestructureMandate)
		r.With(handlers.RequirePermission("mandates.status")).Post("/api/mandates/status-lookup", mandatesHandler.LookupMandateStatuses)

		// Payment routes
		r.With(handlers.RequirePermission("reports.read")).Get("/api/payments", reportHandler.ListPaymentsReport)
		r.With(handlers.RequirePermission("reports.read")).Get("/api/reports/monthly-collection", reportHandler.MonthlyCollectionReport)
		r.With(handlers.RequirePermission("reports.read")).Get("/api/reports/collection-exceptions", reportHandler.CollectionExceptionsReport)
		r.With(handlers.RequirePermission("reports.read")).Get("/api/reports/period-collection", reportHandler.PeriodCollectionReport)

		// Users management
		r.With(handlers.RequirePermission("users.manage")).Get("/api/users", usersHandler.ListUsers)
		r.With(handlers.RequirePermission("users.manage")).Post("/api/users", usersHandler.CreateUser)
		r.With(handlers.RequirePermission("users.manage")).Patch("/api/users/{id}", usersHandler.UpdateUser)
		r.With(handlers.RequirePermission("users.manage")).Patch("/api/users/{id}/status", usersHandler.UpdateUserStatus)
		r.With(handlers.RequirePermission("users.manage")).Post("/api/users/{id}/reset-password", usersHandler.ResetUserPassword)
		r.With(handlers.RequirePermission("users.manage")).Patch("/api/users/{id}/permissions", usersHandler.UpdateUserPermissions)

		// Roles and Permissions
		r.With(handlers.RequireAnyPermission("roles.manage", "users.manage")).Get("/api/roles", rolesHandler.ListRoles)
		r.With(handlers.RequirePermission("roles.manage")).Get("/api/roles/{id}/permissions", rolesHandler.GetRolePermissions)
		r.With(handlers.RequirePermission("roles.manage")).Get("/api/permissions", rolesHandler.ListPermissions)
		r.With(handlers.RequirePermission("roles.manage")).Post("/api/roles", rolesHandler.CreateRole)
		r.With(handlers.RequirePermission("roles.manage")).Patch("/api/roles/{id}", rolesHandler.UpdateRole)
		r.With(handlers.RequirePermission("roles.manage")).Patch("/api/roles/{id}/permissions", rolesHandler.UpdateRolePermissions)
		r.With(handlers.RequirePermission("roles.manage")).Delete("/api/roles/{id}", rolesHandler.DeleteRole)
		r.With(handlers.RequirePermission("users.manage")).Get("/api/users/{id}/roles-permissions", rolesHandler.GetUserRolesAndPermissions)
		r.With(handlers.RequirePermission("users.manage")).Patch("/api/users/{id}/roles", rolesHandler.UpdateUserRoles)
		r.With(handlers.RequirePermission("users.manage")).Patch("/api/users/{id}/branch-access", rolesHandler.UpdateUserBranchAccess)

		// CRDB logs
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/crdb-calls", mandatesHandler.RecentCrdbCalls)
		r.With(handlers.RequirePermission("system.read")).Get("/api/crdb/callback-logs", mandatesHandler.GetCallbackLogs)

		// System / backend status endpoints
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/status", systemHandler.Status)
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/service-status", systemHandler.ServiceStatus)
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/ipsec-status", systemHandler.IPsecStatus)
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/ipsec-tunnels", systemHandler.IPsecTunnels)
		r.With(handlers.RequirePermission("system.read")).Get("/api/system/ipsec-tunnel-logs", systemHandler.IPsecTunnelLogs)
		r.With(handlers.RequirePermission("system.config")).Post("/api/system/ipsec-tunnel/update", systemHandler.UpdateIPsecTunnel)
		r.With(handlers.RequirePermission("system.restart")).Post("/api/system/backend-restart", systemHandler.RestartBackend)
		r.With(handlers.RequirePermission("system.restart")).Post("/api/system/ipsec-restart", systemHandler.RestartIPsec)
		r.With(handlers.RequirePermission("system.deploy")).Post("/api/system/deploy-backend", systemHandler.DeployBackend)
		r.With(handlers.RequirePermission("system.deploy")).Post("/api/system/deploy-frontend", systemHandler.DeployFrontend)
		r.With(handlers.RequirePermission("system.terminal")).Post("/api/system/terminal", systemHandler.Terminal)
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute, // long enough for the CRDB gateway and frontend deploy calls
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
	log.Printf("Backend listening on %s", cfg.ListenAddr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
