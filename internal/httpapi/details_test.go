package httpapi_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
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

func TestUpdateRoom(t *testing.T) {
	f := setupMove(t)
	path := fmt.Sprintf("/api/v1/rooms/%d", f.first.ID)
	var room booking.Room
	expect(t, f.request("PATCH", path, f.admin, `{"name":"  Board room ","capacity":12}`), 200, &room)
	if room.Name != "Board room" || room.Capacity != 12 || room.Location != f.first.Location || room.ID != f.first.ID {
		t.Fatalf("%+v", room)
	}
	expect(t, f.request("PATCH", path, f.admin, `{"location":"Floor 5"}`), 200, &room)
	if room.Name != "Board room" || room.Location != "Floor 5" || room.Capacity != 12 {
		t.Fatalf("%+v", room)
	}
	expect(t, f.request("PATCH", path, f.owner, `{"capacity":20}`), 403, nil)
	expect(t, f.request("PATCH", path, f.admin, `{"name":"room 1"}`), 409, nil)
	for _, body := range []string{`{}`, `{"name":" "}`, `{"capacity":0}`, `{"capacity":1001}`, `{"floor":3}`} {
		expect(t, f.request("PATCH", path, f.admin, body), 400, nil)
	}
	expect(t, f.request("PATCH", "/api/v1/rooms/999999", f.admin, `{"capacity":5}`), 404, nil)
}

func TestAvailableRooms(t *testing.T) {
	f := setupMove(t)
	hall, err := f.store.CreateRoom(context.Background(), "Hall", "Floor 1", 40)
	if err != nil {
		t.Fatal(err)
	}
	f.reserve(t, f.first.ID, f.start)
	cancelled := f.reserve(t, f.second.ID, f.start)
	expect(t, f.request("DELETE", movePath(cancelled.ID), f.owner, ""), 204, nil)
	query := func(from, to time.Time, extra string) []int64 {
		t.Helper()
		path := "/api/v1/rooms/available?from=" + url.QueryEscape(from.Format(time.RFC3339)) +
			"&to=" + url.QueryEscape(to.Format(time.RFC3339)) + extra
		var rooms []booking.Room
		expect(t, f.request("GET", path, f.other, ""), 200, &rooms)
		ids := make([]int64, 0, len(rooms))
		for _, room := range rooms {
			ids = append(ids, room.ID)
		}
		return ids
	}
	if got := fmt.Sprint(query(f.start.Add(30*time.Minute), f.start.Add(90*time.Minute), "")); got != fmt.Sprint([]int64{f.second.ID, hall.ID}) {
		t.Fatalf("overlapping: %s", got)
	}
	if got := fmt.Sprint(query(f.start.Add(time.Hour), f.start.Add(2*time.Hour), "")); got != fmt.Sprint([]int64{f.first.ID, f.second.ID, hall.ID}) {
		t.Fatalf("adjacent: %s", got)
	}
	if got := fmt.Sprint(query(f.start, f.start.Add(time.Hour), "&min_capacity=10")); got != fmt.Sprint([]int64{hall.ID}) {
		t.Fatalf("capacity: %s", got)
	}
	expect(t, f.request("GET", "/api/v1/rooms/available?from=x&to=y", f.other, ""), 400, nil)
	path := "/api/v1/rooms/available?from=" + url.QueryEscape(f.start.Format(time.RFC3339)) +
		"&to=" + url.QueryEscape(f.start.Add(48*time.Hour).Format(time.RFC3339))
	expect(t, f.request("GET", path, f.other, ""), 400, nil)
}

func TestBookingTitle(t *testing.T) {
	f := setupMove(t)
	body := fmt.Sprintf(`{"room_id":%d,"starts_at":%q,"ends_at":%q,"title":"  Sprint planning "}`,
		f.first.ID, f.start.Format(time.RFC3339), f.start.Add(time.Hour).Format(time.RFC3339))
	var created booking.Booking
	expect(t, f.request("POST", "/api/v1/bookings", f.owner, body), 201, &created)
	if created.Title != "Sprint planning" {
		t.Fatalf("title=%q", created.Title)
	}
	var moved booking.Booking
	expect(t, f.request("PUT", movePath(created.ID), f.owner, moveBody(f.second.ID, f.start, f.start.Add(time.Hour))), 200, &moved)
	var got booking.Booking
	expect(t, f.request("GET", movePath(created.ID), f.owner, ""), 200, &got)
	if moved.Title != created.Title || got.Title != created.Title {
		t.Fatalf("moved=%q got=%q", moved.Title, got.Title)
	}
	untitled := f.reserve(t, f.first.ID, f.start.Add(3*time.Hour))
	if untitled.Title != "" {
		t.Fatalf("title=%q", untitled.Title)
	}
	long := fmt.Sprintf(`{"room_id":%d,"starts_at":%q,"ends_at":%q,"title":%q}`, f.first.ID,
		f.start.Add(5*time.Hour).Format(time.RFC3339), f.start.Add(6*time.Hour).Format(time.RFC3339), strings.Repeat("я", 201))
	expect(t, f.request("POST", "/api/v1/bookings", f.owner, long), 400, nil)
}

func TestBookingHorizon(t *testing.T) {
	f := setupMove(t)
	far := time.Now().UTC().Add(91 * 24 * time.Hour).Truncate(time.Second)
	response := f.request("POST", "/api/v1/bookings", f.owner, moveBody(f.first.ID, far, far.Add(time.Hour)))
	expect(t, response, 400, nil)
	if !strings.Contains(response.Body.String(), "within 90 days") {
		t.Fatal(response.Body.String())
	}
	near := f.reserve(t, f.first.ID, f.start)
	expect(t, f.request("PUT", movePath(near.ID), f.owner, moveBody(f.first.ID, far, far.Add(time.Hour))), 400, nil)
	edge := time.Now().UTC().Add(89 * 24 * time.Hour).Truncate(time.Second)
	f.reserve(t, f.second.ID, edge)
}
