package handlers

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

/* -------------------- CRDB CONFIG STUB -------------------- */

type crdbConfig struct {
	PartnerID             string
	HashingSalt           string
	SimbankingEP          string
	AuthToken             string
	TimeoutSeconds        int
	AccountBasicDetailsEP string
	MandateStatusEP       string
	Channel               string
	AppID                 string
	AppVersion            string
}

// setChannelHeaders adds the partner identification headers CRDB expects on every call.
func (c crdbConfig) setChannelHeaders(h http.Header) {
	h.Set("Channel", c.Channel)
	h.Set("AppId", c.AppID)
	h.Set("AppVersion", c.AppVersion)
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadCRDBConfig() crdbConfig {
	// Determine timeout seconds (ENV overrides; default 120s)
	crdbTimeoutSec := 120
	if v := os.Getenv("CRDB_HTTP_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			crdbTimeoutSec = n
		}
	}

	return crdbConfig{
		PartnerID:             normalizeCRDBValue(os.Getenv("CRDB_PARTNER_ID")),
		HashingSalt:           normalizeCRDBValue(os.Getenv("CRDB_HASHING_SALT")),
		SimbankingEP:          normalizeCRDBValue(os.Getenv("SIMBANKING_EP")),
		AuthToken:             os.Getenv("CRDB_AUTH_TOKEN"),
		TimeoutSeconds:        crdbTimeoutSec,
		AccountBasicDetailsEP: normalizeCRDBValue(os.Getenv("CRDB_ACCOUNT_DETAILS_EP")),
		MandateStatusEP:       normalizeCRDBValue(os.Getenv("CRDB_MANDATE_STATUS_EP")),
		Channel:               envOrDefault("CRDB_CHANNEL", "MASCO"),
		AppID:                 envOrDefault("CRDB_APP_ID", "MASCO"),
		AppVersion:            envOrDefault("CRDB_APP_VERSION", "1.0.0"),
	}
}

func normalizeCRDBValue(v string) string {
	return strings.TrimSpace(v)
}

func newCRDBHTTPClient(timeoutSeconds int) *http.Client {
	crdbTimeout := time.Duration(timeoutSeconds) * time.Second
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	transport.MaxIdleConns = 0
	transport.MaxIdleConnsPerHost = 0
	transport.IdleConnTimeout = 0
	transport.ForceAttemptHTTP2 = false
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.ExpectContinueTimeout = 1 * time.Second
	transport.ResponseHeaderTimeout = 0

	return &http.Client{
		Timeout:   crdbTimeout,
		Transport: transport,
	}
}

/* -------------------- CRDB CALL LOGGING -------------------- */

type crdbCallLog struct {
	Time        time.Time `json:"time"`
	URL         string    `json:"url"`
	Checksum    string    `json:"checksum"`
	RequestBody string    `json:"request_body"`
	Curl        string    `json:"curl"`
	HTTPStatus  int       `json:"http_status"`
	CRDBCode    int       `json:"crdb_code"`
	CRDBMessage string    `json:"crdb_message"`
	RawResponse string    `json:"raw_response"`
}

var (
	crdbCallLogs   []crdbCallLog
	crdbCallLogsMu sync.Mutex
)

const maxCrdbCallLogs = 50

func appendCrdbCallLog(logEntry crdbCallLog) {
	crdbCallLogsMu.Lock()
	defer crdbCallLogsMu.Unlock()

	crdbCallLogs = append([]crdbCallLog{logEntry}, crdbCallLogs...)
	if len(crdbCallLogs) > maxCrdbCallLogs {
		crdbCallLogs = crdbCallLogs[:maxCrdbCallLogs]
	}
}
