package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DBUser       string
	DBPassword   string
	DBHost       string
	DBPort       string
	DBName       string
	JWTSecret    string
	PartnerID    string
	HashingSalt  string
	SimbankingEP string
	AuthToken    string
	ListenAddr   string
	AllowedCORS  string
}

func LoadConfig() Config {
	return Config{
		DBUser:       getEnv("DB_USER"),
		DBPassword:   getEnv("DB_PASSWORD"),
		DBHost:       getEnv("DB_HOST"),
		DBPort:       getEnv("DB_PORT"),
		DBName:       getEnv("DB_NAME"),
		JWTSecret:    getEnv("JWT_SECRET"),
		PartnerID:    getEnv("CRDB_PARTNER_ID"),
		HashingSalt:  getEnv("CRDB_HASHING_SALT"),
		SimbankingEP: getEnv("SIMBANKING_EP"),
		AuthToken:    getEnv("CRDB_AUTH_TOKEN"),
		ListenAddr:   getEnvDefault("LISTEN_ADDR", "127.0.0.1:8080"),
		AllowedCORS:  getEnv("CORS_ALLOWED_ORIGINS"),
	}
}

func getEnv(key string) string {
	return os.Getenv(key)
}

func getEnvDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func ValidateRequiredEnv() error {
	required := []string{
		"DB_USER",
		"DB_PASSWORD",
		"DB_HOST",
		"DB_PORT",
		"DB_NAME",
		"JWT_SECRET",
		"CRDB_PARTNER_ID",
		"CRDB_HASHING_SALT",
		"SIMBANKING_EP",
		"CRDB_CLIENT_ID",
		"CRDB_CLIENT_SECRET",
		"CRDB_SCOPE",
		"CRDB_TOKEN_URL",
		"CRDB_BASIC_AUTH",
	}

	missing := make([]string, 0)
	for _, key := range required {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			missing = append(missing, key)
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return nil
}
