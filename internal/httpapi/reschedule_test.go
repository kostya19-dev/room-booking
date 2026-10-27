package httpapi_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kostya19-dev/room-booking/internal/booking"
)

type moveFixture struct {
	testAPI
	owner, other, admin string
	adminID             int64
	first, second       booking.Room
	start               time.Time
}

func setupMove(t *testing.T) moveFixture {
	t.Helper()
	api := setup(t)
	ctx := context.Background()
	for _, email := range []string{"owner@example.com", "other@example.com"} {
		if _, err := api.users.Register(ctx, email, "correct-password"); err != nil {
			t.Fatal(err)
		}
	}
	administrator, err := api.users.CreateAdmin(ctx, "admin@example.com", "correct-password")
	if err != nil {
		t.Fatal(err)
	}
	rooms := make([]booking.Room, 2)
	for i := range rooms {
		rooms[i], err = api.store.CreateRoom(ctx, fmt.Sprintf("Room %d", i), "Floor 2", 8)
		if err != nil {
			t.Fatal(err)
		}
	}
	return moveFixture{
		testAPI: api, owner: login(t, api, "owner@example.com"),
		other: login(t, api, "other@example.com"), admin: login(t, api, "admin@example.com"),
		adminID: administrator.ID, first: rooms[0], second: rooms[1],
		start: time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second),
	}
}

func moveBody(roomID int64, from, to time.Time) string {
	return fmt.Sprintf(`{"room_id":%d,"starts_at":%q,"ends_at":%q}`,
		roomID, from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano))
}

func movePath(id int64) string { return fmt.Sprintf("/api/v1/bookings/%d", id) }

func (f moveFixture) reserve(t *testing.T, roomID int64, from time.Time) booking.Booking {
	t.Helper()
	var result booking.Booking
	expect(t, f.request("POST", "/api/v1/bookings", f.owner,
		moveBody(roomID, from, from.Add(time.Hour))), 201, &result)
	return result
}

func (f moveFixture) saved(t *testing.T, id int64) booking.Booking {
	t.Helper()
	var b booking.Booking
	err := f.pool.QueryRow(context.Background(), `
        SELECT id, room_id, user_id, starts_at, ends_at, created_at, cancelled_at FROM bookings WHERE id=$1`, id).
		Scan(&b.ID, &b.RoomID, &b.UserID, &b.StartsAt, &b.EndsAt, &b.CreatedAt, &b.CancelledAt)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func sameBooking(t *testing.T, got, want booking.Booking) {
	t.Helper()
	cancelledEqual := got.CancelledAt == nil && want.CancelledAt == nil
	if got.CancelledAt != nil && want.CancelledAt != nil {
		cancelledEqual = got.CancelledAt.Equal(*want.CancelledAt)
	}
	if got.ID != want.ID || got.RoomID != want.RoomID || got.UserID != want.UserID ||
		!got.StartsAt.Equal(want.StartsAt) || !got.EndsAt.Equal(want.EndsAt) ||
		!got.CreatedAt.Equal(want.CreatedAt) || !cancelledEqual {
		t.Fatalf("booking changed unexpectedly: got %+v, want %+v", got, want)
	}
}

func TestRescheduleBooking(t *testing.T) {
	f := setupMove(t)
	t.Run("move preserves identity and frees original slot", func(t *testing.T) {
		original := f.reserve(t, f.first.ID, f.start)
		from := f.start.Add(2 * time.Hour).In(time.FixedZone("UTC+3", 3*3600))
		body := moveBody(f.second.ID, from, from.Add(time.Hour))
		var moved booking.Booking
		expect(t, f.request("PUT", movePath(original.ID), f.owner, body), 200, &moved)
		wanted := original
		wanted.RoomID, wanted.StartsAt, wanted.EndsAt = f.second.ID, from.UTC(), from.Add(time.Hour).UTC()
		sameBooking(t, moved, wanted)
		sameBooking(t, f.saved(t, original.ID), wanted)
		expect(t, f.request("PUT", movePath(original.ID), f.owner, body), 200, &moved)
		sameBooking(t, moved, wanted)
		f.reserve(t, f.first.ID, f.start)
		expect(t, f.request("POST", "/api/v1/bookings", f.other, body), 409, nil)
		busy, err := f.store.BusyIntervals(context.Background(), f.second.ID,
			booking.Interval{StartsAt: from.Add(-time.Hour), EndsAt: from.Add(2 * time.Hour)})
		if err != nil || len(busy) != 1 || !busy[0].StartsAt.Equal(from) {
			t.Fatalf("busy=%v error=%v", busy, err)
		}
	})
	t.Run("conflict leaves original booking intact", func(t *testing.T) {
		from := f.start.Add(10 * time.Hour)
		original := f.reserve(t, f.first.ID, from)
		f.reserve(t, f.second.ID, from)
		expect(t, f.request("PUT", movePath(original.ID), f.owner,
			moveBody(f.second.ID, from, from.Add(time.Hour))), 409, nil)
		sameBooking(t, f.saved(t, original.ID), original)
		expect(t, f.request("POST", "/api/v1/bookings", f.other,
			moveBody(f.first.ID, from, from.Add(time.Hour))), 409, nil)
		// Примыкающие интервалы не считаются пересекающимися.
		expect(t, f.request("PUT", movePath(original.ID), f.owner,
			moveBody(f.second.ID, from.Add(time.Hour), from.Add(2*time.Hour))), 200, nil)
	})
	t.Run("owner and administrator permissions", func(t *testing.T) {
		from := f.start.Add(20 * time.Hour)
		original := f.reserve(t, f.first.ID, from)
		body := moveBody(f.second.ID, from, from.Add(time.Hour))
		expect(t, f.request("PUT", movePath(original.ID), "", body), 401, nil)
		expect(t, f.request("PUT", movePath(original.ID), f.other, body), 404, nil)
		sameBooking(t, f.saved(t, original.ID), original)
		var moved booking.Booking
		expect(t, f.request("PUT", movePath(original.ID), f.admin, body), 200, &moved)
		if moved.UserID != original.UserID {
			t.Fatal("administrator became the owner")
		}
		if _, err := f.pool.Exec(context.Background(), "UPDATE users SET role='user' WHERE id=$1", f.adminID); err != nil {
			t.Fatal(err)
		}
		expect(t, f.request("PUT", movePath(original.ID), f.admin,
			moveBody(f.first.ID, from, from.Add(time.Hour))), 404, nil)
		sameBooking(t, f.saved(t, original.ID), moved)
	})
	t.Run("validation and missing destination do not lose reservation", func(t *testing.T) {
		from := f.start.Add(30 * time.Hour)
		original := f.reserve(t, f.first.ID, from)
		valid := moveBody(f.second.ID, from, from.Add(time.Hour))
		for _, tc := range []struct {
			body   string
			status int
		}{
			{"{}", 400}, {"null", 400}, {"{", 400}, {valid + " {}", 400},
			{strings.Replace(valid, "{", `{"user_id":999,`, 1), 400},
			{moveBody(0, from, from.Add(time.Hour)), 400},
			{moveBody(f.second.ID, from, from), 400},
			{moveBody(f.second.ID, from, from.Add(time.Nanosecond)), 400},
			{moveBody(f.second.ID, from, from.Add(25*time.Hour)), 400},
			{moveBody(f.second.ID, from, from.Add(-time.Hour)), 400},
			{moveBody(f.second.ID, time.Now().Add(-time.Hour), time.Now()), 400},
			{moveBody(999999, from, from.Add(time.Hour)), 404},
		} {
			expect(t, f.request("PUT", movePath(original.ID), f.owner, tc.body), tc.status, nil)
			sameBooking(t, f.saved(t, original.ID), original)
		}
		expect(t, f.request("PUT", "/api/v1/bookings/bad", f.owner, valid), 400, nil)
		expect(t, f.request("PUT", movePath(999999), f.owner, valid), 404, nil)
		sameBooking(t, f.saved(t, original.ID), original)
	})
	t.Run("cancelled and started meetings cannot be moved", func(t *testing.T) {
		from := f.start.Add(40 * time.Hour)
		cancelled := f.reserve(t, f.first.ID, from)
		expect(t, f.request("DELETE", movePath(cancelled.ID), f.owner, ""), 204, nil)
		before := f.saved(t, cancelled.ID)
		expect(t, f.request("PUT", movePath(cancelled.ID), f.owner,
			moveBody(f.second.ID, from, from.Add(time.Hour))), 404, nil)
		sameBooking(t, f.saved(t, cancelled.ID), before)
		started := f.reserve(t, f.first.ID, from.Add(2*time.Hour))
		if _, err := f.pool.Exec(context.Background(), `UPDATE bookings SET starts_at=now()-interval '1 hour', ends_at=now()+interval '1 hour' WHERE id=$1`, started.ID); err != nil {
			t.Fatal(err)
		}
		before = f.saved(t, started.ID)
		expect(t, f.request("PUT", movePath(started.ID), f.owner,
			moveBody(f.second.ID, from, from.Add(time.Hour))), 404, nil)
		sameBooking(t, f.saved(t, started.ID), before)
	})
}

func TestConcurrentRescheduling(t *testing.T) {
	f := setupMove(t)
	t.Run("only one booking can take the destination", func(t *testing.T) {
		const attempts = 8
		originals := make([]booking.Booking, attempts)
		for i := range originals {
			originals[i] = f.reserve(t, f.first.ID, f.start.Add(time.Duration(i)*2*time.Hour))
		}
		responses := make([]*httptest.ResponseRecorder, attempts)
		target := f.start.Add(100 * time.Hour)
		body := moveBody(f.second.ID, target, target.Add(time.Hour))
		gate := make(chan struct{})
		var wg sync.WaitGroup
		for i := range attempts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				responses[i] = f.request("PUT", movePath(originals[i].ID), f.owner, body)
			}()
		}
		close(gate)
		wg.Wait()
		winners := 0
		for i, response := range responses {
			switch response.Code {
			case 200:
				winners++
				wanted := originals[i]
				wanted.RoomID, wanted.StartsAt, wanted.EndsAt = f.second.ID, target, target.Add(time.Hour)
				sameBooking(t, f.saved(t, wanted.ID), wanted)
			case 409:
				sameBooking(t, f.saved(t, originals[i].ID), originals[i])
			default:
				t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
			}
		}
		if winners != 1 {
			t.Fatalf("successful moves: %d", winners)
		}
	})
	t.Run("cancellation cannot be undone by a concurrent move", func(t *testing.T) {
		for i := range 8 {
			from := f.start.Add(time.Duration(200+i*3) * time.Hour)
			original := f.reserve(t, f.first.ID, from)
			gate := make(chan struct{})
			responses := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				<-gate
				responses <- f.request("PUT", movePath(original.ID), f.owner,
					moveBody(f.second.ID, from, from.Add(time.Hour)))
			}()
			close(gate)
			expect(t, f.request("DELETE", movePath(original.ID), f.owner, ""), 204, nil)
			moved := <-responses
			if moved.Code != 200 && moved.Code != 404 {
				t.Fatalf("move status=%d %s", moved.Code, moved.Body.String())
			}
			final := f.saved(t, original.ID)
			if final.CancelledAt == nil {
				t.Fatal("cancelled booking was revived")
			}
			expectedRoom := original.RoomID
			if moved.Code == 200 {
				expectedRoom = f.second.ID
			}
			if final.RoomID != expectedRoom {
				t.Fatalf("room=%d, expected %d", final.RoomID, expectedRoom)
			}
		}
	})
}
