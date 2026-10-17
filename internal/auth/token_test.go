package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokens(t *testing.T) {
	secret := strings.Repeat("a", 32)
	tokens, err := NewTokens(secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	raw, expires, err := tokens.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	id, err := tokens.Parse(raw)
	if err != nil || id != 42 || !expires.After(time.Now()) {
		t.Fatalf("unexpected token result: id=%d expires=%v error=%v", id, expires, err)
	}

	tests := []struct {
		name   string
		alter  func(*jwt.RegisteredClaims)
		method jwt.SigningMethod
		key    string
	}{
		{name: "expired", alter: func(c *jwt.RegisteredClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }},
		{name: "missing expiration", alter: func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil }},
		{name: "wrong issuer", alter: func(c *jwt.RegisteredClaims) { c.Issuer = "another-service" }},
		{name: "wrong audience", alter: func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"another-api"} }},
		{name: "invalid subject", alter: func(c *jwt.RegisteredClaims) { c.Subject = "-1" }},
		{name: "future issue time", alter: func(c *jwt.RegisteredClaims) { c.IssuedAt = jwt.NewNumericDate(time.Now().Add(time.Hour)) }},
		{name: "wrong algorithm", method: jwt.SigningMethodHS512},
		{name: "wrong signature", key: strings.Repeat("b", 32)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{
				Issuer: "room-booking", Subject: "42", Audience: jwt.ClaimStrings{"room-booking-api"},
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			}
			if tt.alter != nil {
				tt.alter(&claims)
			}
			method := tt.method
			if method == nil {
				method = jwt.SigningMethodHS256
			}
			key := tt.key
			if key == "" {
				key = secret
			}
			raw, err := jwt.NewWithClaims(method, claims).SignedString([]byte(key))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tokens.Parse(raw); err == nil {
				t.Fatal("invalid token was accepted")
			}
		})
	}
	if _, err := tokens.Parse("not-a-token"); err == nil {
		t.Fatal("malformed token was accepted")
	}
}
