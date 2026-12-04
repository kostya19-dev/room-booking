package httpapi_test

import (
	"testing"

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
