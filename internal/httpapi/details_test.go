package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/kostya19-dev/room-booking/internal/booking"
)

func TestBookingDetails(t *testing.T) {
	f := setupMove(t)
	created := f.reserve(t, f.first.ID, f.start)
	path := movePath(created.ID)
	for _, token := range []string{f.owner, f.admin} {
		var got booking.Booking
		expect(t, f.request("GET", path, token, ""), 200, &got)
		sameBooking(t, got, created)
	}
	expect(t, f.request("GET", path, f.other, ""), 404, nil)
	expect(t, f.request("GET", path, "", ""), 401, nil)
	expect(t, f.request("GET", movePath(created.ID+100), f.owner, ""), 404, nil)
	expect(t, f.request("GET", "/api/v1/bookings/abc", f.owner, ""), 400, nil)
}

func TestBookingsStatusFilter(t *testing.T) {
	f := setupMove(t)
	upcoming := f.reserve(t, f.first.ID, f.start)
	cancelled := f.reserve(t, f.first.ID, f.start.Add(2*time.Hour))
	expect(t, f.request("DELETE", movePath(cancelled.ID), f.owner, ""), 204, nil)
	var past int64
	err := f.pool.QueryRow(context.Background(), `
		INSERT INTO bookings (room_id, user_id, starts_at, ends_at)
		VALUES ($1, $2, now() - interval '3 hours', now() - interval '2 hours') RETURNING id`,
		f.first.ID, upcoming.UserID).Scan(&past)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]int64{
		"":                  {cancelled.ID, upcoming.ID, past},
		"?status=active":    {upcoming.ID, past},
		"?status=upcoming":  {upcoming.ID},
		"?status=cancelled": {cancelled.ID},
	} {
		var results []booking.Booking
		expect(t, f.request("GET", "/api/v1/bookings"+query, f.owner, ""), 200, &results)
		if len(results) != len(want) {
			t.Fatalf("%q: %+v", query, results)
		}
		for i := range want {
			if results[i].ID != want[i] {
				t.Fatalf("%q: %+v", query, results)
			}
		}
	}
	expect(t, f.request("GET", "/api/v1/bookings?status=old", f.owner, ""), 400, nil)
}

func TestRoomFilters(t *testing.T) {
	f := setupMove(t)
	ctx := context.Background()
	hall, err := f.store.CreateRoom(ctx, "Hall", "Floor 1", 40)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]int64{
		"":                                   {f.first.ID, f.second.ID, hall.ID},
		"?min_capacity=10":                   {hall.ID},
		"?location=floor%202":                {f.first.ID, f.second.ID},
		"?location=Floor%201&min_capacity=8": {hall.ID},
		"?location=Roof":                     {},
	} {
		var rooms []booking.Room
		expect(t, f.request("GET", "/api/v1/rooms"+query, f.owner, ""), 200, &rooms)
		if len(rooms) != len(want) {
			t.Fatalf("%q: %+v", query, rooms)
		}
		for i := range want {
			if rooms[i].ID != want[i] {
				t.Fatalf("%q: %+v", query, rooms)
			}
		}
	}
	for _, query := range []string{"?min_capacity=many", "?min_capacity=-1", "?min_capacity=1001"} {
		expect(t, f.request("GET", "/api/v1/rooms"+query, f.owner, ""), 400, nil)
	}
}
