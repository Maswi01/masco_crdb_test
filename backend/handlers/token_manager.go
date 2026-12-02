package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

// TokenManager handles fetching and refreshing the CRDB OAuth2 token.
type TokenManager struct {
	clientID     string
	clientSecret string
	scope        string
	tokenURL     string
	basicAuth    string

	mu               sync.Mutex
	token            string
	expiresAt        time.Time
	lastRefreshError error
	refreshing       bool
	refreshWait      chan struct{}
	ticker           *time.Ticker
	stopChan         chan struct{}
}

// Invalidate clears the cached token (for use after 401 Unauthorized)
func (tm *TokenManager) Invalidate() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.token = ""
	tm.expiresAt = time.Time{}
	log.Println("[TokenManager] Token invalidated due to 401 response")
}

func NewTokenManager() *TokenManager {
	tm := &TokenManager{
		clientID:     os.Getenv("CRDB_CLIENT_ID"),
		clientSecret: os.Getenv("CRDB_CLIENT_SECRET"),
		scope:        os.Getenv("CRDB_SCOPE"),
		tokenURL:     os.Getenv("CRDB_TOKEN_URL"),
		basicAuth:    os.Getenv("CRDB_BASIC_AUTH"),
		stopChan:     make(chan struct{}),
	}

	return tm
}

// StartBackgroundRefresh starts the background token refresh goroutine
// This should be called once during application startup
func (tm *TokenManager) StartBackgroundRefresh() {
	log.Println("[TokenManager] Starting background token refresh service")

	// Fetch token immediately on startup with persistent retry
	log.Println("[TokenManager] Fetching initial token...")
	if err := tm.refreshTokenWithRetry(); err != nil {
		log.Printf("[TokenManager] CRITICAL: Initial token fetch failed after all retries: %v\n", err)
		log.Println("[TokenManager] Will retry on next 55-minute cycle")
	} else {
		log.Println("[TokenManager] Initial token fetched successfully")
	}

	// Start background refresh goroutine
	go func() {
		// Refresh every 55 minutes
		ticker := time.NewTicker(55 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-tm.stopChan:
				log.Println("[TokenManager] Background refresh stopped")
				return
			case <-ticker.C:
				log.Println("[TokenManager] 55-minute refresh cycle triggered")
				if err := tm.refreshTokenWithRetry(); err != nil {
					log.Printf("[TokenManager] Failed to refresh token after retries: %v\n", err)
				}
			}
		}
	}()
}

// refreshTokenWithRetry attempts to refresh the token with exponential backoff retry
func (tm *TokenManager) refreshTokenWithRetry() error {
	maxRetries := 10
	retryInterval := 30 * time.Second

	for attempt := 1; attempt <= maxRetries; attempt++ {
		err := tm.refreshTokenNow()
		if err == nil {
			log.Println("[TokenManager] Token refreshed successfully")
			tm.mu.Lock()
			tm.lastRefreshError = nil
			tm.mu.Unlock()
			return nil
		}

		log.Printf("[TokenManager] Refresh attempt %d/%d failed: %v (retrying in 30s)\n", attempt, maxRetries, err)

		if attempt < maxRetries {
			time.Sleep(retryInterval)
		}
	}

	// All retries exhausted
	finalErr := errors.New("token refresh failed after all retry attempts")
	tm.mu.Lock()
	tm.lastRefreshError = finalErr
	tm.mu.Unlock()
	return finalErr
}

// refreshTokenNow fetches a new token and updates the cache
func (tm *TokenManager) refreshTokenNow() error {
	token, expiresIn, err := tm.fetchToken()
	if err != nil {
		return err
	}

	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.token = token
	tm.expiresAt = time.Now().Add(time.Duration(expiresIn) * time.Second)
	tm.lastRefreshError = nil
	log.Printf("[TokenManager] Cached new token; expires at %s (in ~%d seconds)\n", tm.expiresAt.Format(time.RFC3339), expiresIn)
	return nil
}

// GetToken returns the cached token (always non-blocking)
// Handlers should call this to get the pre-fetched token
func (tm *TokenManager) GetToken() (string, error) {
	tm.mu.Lock()
	// Return cached token if valid (with 5-minute safety buffer)
	if tm.token != "" && time.Now().Before(tm.expiresAt.Add(-5*time.Minute)) {
		token := tm.token
		tm.mu.Unlock()
		return token, nil
	}

	// If another goroutine is already refreshing, wait for it
	if tm.refreshing && tm.refreshWait != nil {
		waitCh := tm.refreshWait
		tm.mu.Unlock()
		<-waitCh
		tm.mu.Lock()
		if tm.token != "" && time.Now().Before(tm.expiresAt.Add(-5*time.Minute)) {
			token := tm.token
			tm.mu.Unlock()
			return token, nil
		}
		if tm.lastRefreshError != nil {
			err := tm.lastRefreshError
			tm.mu.Unlock()
			return "", err
		}
		tm.mu.Unlock()
		return "", errors.New("no valid token after refresh")
	}

	// Start on-demand refresh with short retry to avoid repeated first-request failures
	log.Println("[TokenManager] No valid cached token; performing on-demand refresh")
	refreshDone := make(chan struct{})
	tm.refreshing = true
	tm.refreshWait = refreshDone
	tm.mu.Unlock()

	maxAttempts := 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := tm.refreshTokenNow(); err == nil {
			lastErr = nil
			break
		} else {
			lastErr = err
			log.Printf("[TokenManager] On-demand refresh attempt %d/%d failed: %v\n", attempt, maxAttempts, err)
			if attempt < maxAttempts {
				time.Sleep(5 * time.Second)
			}
		}
	}

	tm.mu.Lock()
	tm.refreshing = false
	if tm.refreshWait != nil {
		close(tm.refreshWait)
		tm.refreshWait = nil
	}
	if lastErr != nil {
		tm.lastRefreshError = lastErr
		tm.mu.Unlock()
		return "", lastErr
	}
	token := tm.token
	tm.mu.Unlock()
	if token == "" {
		return "", errors.New("no token available after refresh")
	}
	return token, nil
}

// GetCachedToken is an alias for GetToken (preferred name)
func (tm *TokenManager) GetCachedToken() (string, error) {
	return tm.GetToken()
}

// StopBackgroundRefresh stops the background refresh goroutine (for graceful shutdown)
func (tm *TokenManager) StopBackgroundRefresh() {
	log.Println("[TokenManager] Stopping background token refresh service")
	close(tm.stopChan)
}

func (tm *TokenManager) fetchToken() (string, int, error) {
	data := []byte("grant_type=client_credentials&scope=" + tm.scope)
	req, err := http.NewRequest("POST", tm.tokenURL, bytes.NewBuffer(data))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if tm.basicAuth != "" {
		req.Header.Set("Authorization", "Basic "+tm.basicAuth)
	}

	// Token endpoint can be slow on pre-prod; use a slightly higher timeout
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return "", 0, errors.New("token fetch failed with status " + resp.Status + ": " + string(body))
	}

	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", 0, err
	}
	if result.AccessToken == "" {
		return "", 0, errors.New("no access_token in response")
	}
	return result.AccessToken, result.ExpiresIn, nil
}
