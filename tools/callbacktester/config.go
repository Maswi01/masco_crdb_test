package main

import "os"

type Config struct {
	DBUser     string
	DBPassword string
	DBHost     string
	DBPort     string
	DBName     string
	JWTSecret  string
}

func LoadConfig() Config {
	return Config{
		DBUser:     getEnv("DB_USER", "maswi"),
		DBPassword: getEnv("DB_PASSWORD", "Maswi6464"),
		DBHost:     getEnv("DB_HOST", "db.mascocredit.co.tz"),
		DBPort:     getEnv("DB_PORT", "3306"),
		DBName:     getEnv("DB_NAME", "masco_crdb"),
		JWTSecret:  getEnv("JWT_SECRET", "super-secret-change-me"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
