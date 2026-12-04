package config

import (
	"errors"
	"os"
	"time"
)

type Config struct {
	Address       string
	DatabaseURL   string
	JWTSecret     string
	TokenTTL      time.Duration
	Horizon       time.Duration
	MigrationsDir string
}

func Load() (Config, error) {
	cfg := Config{
		Address:       value("HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		MigrationsDir: value("MIGRATIONS_DIR", "migrations"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	var err error
	cfg.TokenTTL, err = time.ParseDuration(value("TOKEN_TTL", "2h"))
	if err != nil || cfg.TokenTTL < time.Minute || cfg.TokenTTL > 24*time.Hour {
		return Config{}, errors.New("TOKEN_TTL must be between 1m and 24h")
	}
	cfg.Horizon, err = time.ParseDuration(value("BOOKING_HORIZON", "2160h"))
	if err != nil || cfg.Horizon < 24*time.Hour || cfg.Horizon > 8760*time.Hour {
		return Config{}, errors.New("BOOKING_HORIZON must be between 24h and 8760h")
	}
	return cfg, nil
}

func value(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
