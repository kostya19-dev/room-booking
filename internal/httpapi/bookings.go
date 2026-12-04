package httpapi

import (
	"net/http"
	"time"

	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
)

type bookingInput struct {
	RoomID   int64     `json:"room_id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

func (a *API) createBooking(w http.ResponseWriter, r *http.Request, user auth.User) {
	var input struct {
		bookingInput
		Title string `json:"title"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	result, err := a.bookings.CreateBooking(r.Context(), input.RoomID, user.ID,
		booking.Interval{StartsAt: input.StartsAt, EndsAt: input.EndsAt}, input.Title)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *API) bookingsList(w http.ResponseWriter, r *http.Request, user auth.User) {
	page, ok := pagination(w, r)
	if !ok {
		return
	}
	results, err := a.bookings.Bookings(r.Context(), user.ID, r.URL.Query().Get("status"), page)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (a *API) cancelBooking(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.bookings.CancelBooking(r.Context(), id, user.ID, user.Role == "admin"); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) rescheduleBooking(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input bookingInput
	if !readJSON(w, r, &input) {
		return
	}
	result, err := a.bookings.RescheduleBooking(r.Context(), id, input.RoomID, user.ID, user.Role == "admin",
		booking.Interval{StartsAt: input.StartsAt, EndsAt: input.EndsAt})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) bookingDetails(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	result, err := a.bookings.Booking(r.Context(), id, user.ID, user.Role == "admin")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
