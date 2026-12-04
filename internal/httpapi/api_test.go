package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
	"github.com/kostya19-dev/room-booking/internal/httpapi"
	"github.com/kostya19-dev/room-booking/internal/postgres"
)

type testAPI struct {
	handler http.Handler
	pool    *pgxpool.Pool
	store   *postgres.Store
	users   *auth.Service
}

func setup(t *testing.T) testAPI {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(base.Close)
	schema := fmt.Sprintf("rb_test_%d", time.Now().UnixNano())
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := base.Exec(ctx, "DROP SCHEMA "+schemaSQL+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	cfg.MaxConns = 12
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.New(pool)
	if err := store.Migrate(ctx, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(strings.Repeat("integration-key-", 3), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	users, err := auth.New(store, tokens)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return testAPI{
		handler: httpapi.New(users, booking.New(store, 90*24*time.Hour), pool.Ping, logger),
		pool:    pool, store: store, users: users,
	}
}

func (a testAPI) request(method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	a.handler.ServeHTTP(recorder, request)
	return recorder
}

func expect(t *testing.T, response *httptest.ResponseRecorder, status int, target any) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status=%d, want %d, body=%s", response.Code, status, response.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
}

func login(t *testing.T, api testAPI, email string) string {
	t.Helper()
	body := fmt.Sprintf(`{"email":%q,"password":"correct-password"}`, email)
	var session auth.Session
	expect(t, api.request(http.MethodPost, "/api/v1/auth/login", "", body), 200, &session)
	if session.TokenType != "Bearer" || session.AccessToken == "" {
		t.Fatal("missing access token")
	}
	return session.AccessToken
}

func TestAPI(t *testing.T) {
	api := setup(t)
	ctx := context.Background()
	_, err := api.users.CreateAdmin(ctx, "admin@example.com", "correct-password")
	if err != nil {
		t.Fatal(err)
	}
	admin := login(t, api, "admin@example.com")

	t.Run("registration and login", func(t *testing.T) {
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":" First@Example.com ","password":"correct-password"}`), 201, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":"first@example.com","password":"correct-password"}`), 409, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":"second@example.com","password":"correct-password"}`), 201, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":"invalid","password":"short"}`), 400, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":"third@example.com","password":"correct-password","role":"admin"}`), 400, nil)
		expect(t, api.request("POST", "/api/v1/auth/login", "", `{"email":"first@example.com","password":"wrong-password"}`), 401, nil)
		expect(t, api.request("POST", "/api/v1/auth/login", "", `{"email":"missing@example.com","password":"wrong-password"}`), 401, nil)
	})
	first := login(t, api, "FIRST@example.com")
	second := login(t, api, "second@example.com")
	var current auth.User
	expect(t, api.request("GET", "/api/v1/me", first, ""), 200, &current)
	if current.Email != "first@example.com" || current.Role != "user" {
		t.Fatalf("unexpected user: %+v", current)
	}

	var room booking.Room
	t.Run("room permissions", func(t *testing.T) {
		body := `{"name":"Meeting room","location":"Floor 2","capacity":8}`
		expect(t, api.request("POST", "/api/v1/rooms", "", body), 401, nil)
		expect(t, api.request("POST", "/api/v1/rooms", first, body), 403, nil)
		expect(t, api.request("POST", "/api/v1/rooms", admin, body), 201, &room)
		expect(t, api.request("POST", "/api/v1/rooms", admin, `{"name":"meeting ROOM","location":"Floor 3","capacity":4}`), 409, nil)
		expect(t, api.request("POST", "/api/v1/rooms", admin, `{"name":"bad","location":"Floor 2","capacity":0}`), 400, nil)
		expect(t, api.request("GET", "/api/v1/rooms?limit=0", first, ""), 400, nil)
		expect(t, api.request("GET", "/api/v1/rooms?offset=-1", first, ""), 400, nil)
		expect(t, api.request("GET", "/api/v1/rooms/not-a-number", first, ""), 400, nil)
		var rooms []booking.Room
		expect(t, api.request("GET", "/api/v1/rooms?limit=1", first, ""), 200, &rooms)
		if len(rooms) != 1 {
			t.Fatalf("unexpected room count: %d", len(rooms))
		}
	})

	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	body := func(from, to time.Time) string {
		return fmt.Sprintf(`{"room_id":%d,"starts_at":%q,"ends_at":%q}`, room.ID, from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano))
	}
	var booked booking.Booking
	t.Run("concurrent booking", func(t *testing.T) {
		const attempts = 12
		responses := make([]*httptest.ResponseRecorder, attempts)
		var wg sync.WaitGroup
		gate := make(chan struct{})
		for i := range attempts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				responses[i] = api.request("POST", "/api/v1/bookings", first, body(start, start.Add(time.Hour)))
			}()
		}
		close(gate)
		wg.Wait()
		created, conflicts := 0, 0
		for _, response := range responses {
			switch response.Code {
			case http.StatusCreated:
				created++
				expect(t, response, 201, &booked)
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("unexpected concurrent response: %d %s", response.Code, response.Body.String())
			}
		}
		if created != 1 || conflicts != attempts-1 {
			t.Fatalf("created=%d conflicts=%d", created, conflicts)
		}
		var count int
		if err := api.pool.QueryRow(ctx, "SELECT count(*) FROM bookings WHERE room_id=$1 AND cancelled_at IS NULL", room.ID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("database count=%d error=%v", count, err)
		}
	})

	t.Run("boundaries and timezones", func(t *testing.T) {
		var adjacent booking.Booking
		expect(t, api.request("POST", "/api/v1/bookings", second, body(start.Add(time.Hour), start.Add(2*time.Hour))), 201, &adjacent)
		local := start.In(time.FixedZone("UTC+3", 3*3600))
		expect(t, api.request("POST", "/api/v1/bookings", second, body(local, local.Add(time.Hour))), 409, nil)
		expect(t, api.request("POST", "/api/v1/bookings", first, body(start, start)), 400, nil)
		expect(t, api.request("POST", "/api/v1/bookings", first, body(start, start.Add(time.Nanosecond))), 400, nil)
		expect(t, api.request("POST", "/api/v1/bookings", first, body(start, start.Add(25*time.Hour))), 400, nil)
		expect(t, api.request("POST", "/api/v1/bookings", first, body(start.Add(-48*time.Hour), start.Add(-47*time.Hour))), 400, nil)
		expect(t, api.request("POST", "/api/v1/bookings", first, strings.Replace(body(start, start.Add(time.Hour)), fmt.Sprintf(`"room_id":%d`, room.ID), `"room_id":999999`, 1)), 404, nil)
	})

	t.Run("free intervals", func(t *testing.T) {
		query := url.Values{
			"from": {start.Add(-time.Hour).Format(time.RFC3339)},
			"to":   {start.Add(3 * time.Hour).Format(time.RFC3339)},
		}
		var free []booking.Interval
		path := fmt.Sprintf("/api/v1/rooms/%d/availability?%s", room.ID, query.Encode())
		expect(t, api.request("GET", path, first, ""), 200, &free)
		if len(free) != 2 || !free[0].EndsAt.Equal(start) || !free[1].StartsAt.Equal(start.Add(2*time.Hour)) {
			t.Fatalf("unexpected free intervals: %v", free)
		}
		expect(t, api.request("GET", fmt.Sprintf("/api/v1/rooms/%d/availability", room.ID), first, ""), 400, nil)
	})

	t.Run("ownership and cancellation", func(t *testing.T) {
		var own []booking.Booking
		expect(t, api.request("GET", "/api/v1/bookings", first, ""), 200, &own)
		if len(own) != 1 || own[0].ID != booked.ID {
			t.Fatalf("unexpected personal bookings: %v", own)
		}
		path := fmt.Sprintf("/api/v1/bookings/%d", booked.ID)
		expect(t, api.request("DELETE", path, second, ""), 404, nil)
		expect(t, api.request("DELETE", path, first, ""), 204, nil)
		expect(t, api.request("DELETE", path, first, ""), 204, nil)
		var replacement booking.Booking
		expect(t, api.request("POST", "/api/v1/bookings", second, body(start, start.Add(time.Hour))), 201, &replacement)
		expect(t, api.request("DELETE", fmt.Sprintf("/api/v1/bookings/%d", replacement.ID), admin, ""), 204, nil)
		expect(t, api.request("GET", "/api/v1/bookings", first, ""), 200, &own)
		if own[0].CancelledAt == nil {
			t.Fatal("cancellation history was lost")
		}
	})

	t.Run("request validation", func(t *testing.T) {
		expect(t, api.request("GET", "/api/v1/me", "broken-token", ""), 401, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", "{} {}"), 400, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", ""), 415, nil)
		expect(t, api.request("POST", "/api/v1/auth/register", "", `{"email":"`+strings.Repeat("a", 1<<20)+`"}`), 413, nil)
		expect(t, api.request("GET", "/healthz", "", ""), 200, nil)
	})

	t.Run("roles are rechecked", func(t *testing.T) {
		if _, err := api.pool.Exec(ctx, "UPDATE users SET role='user' WHERE email='admin@example.com'"); err != nil {
			t.Fatal(err)
		}
		expect(t, api.request("POST", "/api/v1/rooms", admin, `{"name":"Forbidden","location":"Floor 2","capacity":2}`), 403, nil)
	})

	t.Run("migrations", func(t *testing.T) {
		if err := api.store.Migrate(ctx, "../../migrations"); err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob("../../migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		var count int
		if err := api.pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil || count != len(files) {
			t.Fatalf("migration count=%d error=%v", count, err)
		}
		modified := t.TempDir()
		if err := os.WriteFile(filepath.Join(modified, "001_init.sql"), []byte("SELECT 1;"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := api.store.Migrate(ctx, modified); err == nil {
			t.Fatal("modified migration was accepted")
		}
	})
}
