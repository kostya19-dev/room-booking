package config

import (
	"strings"
	"testing"
	"time"
)

func setEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/rooms")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("TOKEN_TTL", "")
	t.Setenv("BOOKING_HORIZON", "")
}

func TestLoadDefaults(t *testing.T) {
	setEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != ":8080" || cfg.TokenTTL != 2*time.Hour || cfg.Horizon != 90*24*time.Hour || cfg.MigrationsDir != "migrations" {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	for _, tt := range []struct{ name, value string }{
		{"DATABASE_URL", ""},
		{"JWT_SECRET", "short"},
		{"TOKEN_TTL", "30s"},
		{"TOKEN_TTL", "25h"},
		{"TOKEN_TTL", "soon"},
		{"BOOKING_HORIZON", "1h"},
		{"BOOKING_HORIZON", "9000h"},
	} {
		t.Run(tt.name+"="+tt.value, func(t *testing.T) {
			setEnv(t)
			t.Setenv(tt.name, tt.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
