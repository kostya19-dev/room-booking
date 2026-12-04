package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
)

func (a *API) createRoom(w http.ResponseWriter, r *http.Request, user auth.User) {
	var input struct {
		Name     string `json:"name"`
		Location string `json:"location"`
		Capacity int    `json:"capacity"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	room, err := a.bookings.CreateRoom(r.Context(), input.Name, input.Location, input.Capacity)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/rooms/"+strconv.FormatInt(room.ID, 10))
	writeJSON(w, http.StatusCreated, room)
}

func (a *API) rooms(w http.ResponseWriter, r *http.Request, user auth.User) {
	page, ok := pagination(w, r)
	if !ok {
		return
	}
	filter := booking.RoomFilter{Location: r.URL.Query().Get("location")}
	if raw := r.URL.Query().Get("min_capacity"); raw != "" {
		var err error
		if filter.MinCapacity, err = strconv.Atoi(raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_filter", "min_capacity must be an integer")
			return
		}
	}
	rooms, err := a.bookings.Rooms(r.Context(), filter, page)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rooms)
}

func (a *API) room(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	room, err := a.bookings.Room(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, room)
}

func (a *API) availability(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, errFrom := time.Parse(time.RFC3339Nano, r.URL.Query().Get("from"))
	to, errTo := time.Parse(time.RFC3339Nano, r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil {
		writeError(w, http.StatusBadRequest, "invalid_period", "from and to must use RFC3339 with a timezone")
		return
	}
	free, err := a.bookings.Availability(r.Context(), id, booking.Interval{StartsAt: from, EndsAt: to})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, free)
}

func (a *API) updateRoom(w http.ResponseWriter, r *http.Request, user auth.User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input booking.RoomPatch
	if !readJSON(w, r, &input) {
		return
	}
	room, err := a.bookings.UpdateRoom(r.Context(), id, input)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, room)
}

func (a *API) availableRooms(w http.ResponseWriter, r *http.Request, user auth.User) {
	from, errFrom := time.Parse(time.RFC3339Nano, r.URL.Query().Get("from"))
	to, errTo := time.Parse(time.RFC3339Nano, r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil {
		writeError(w, http.StatusBadRequest, "invalid_period", "from and to must use RFC3339 with a timezone")
		return
	}
	minCapacity := 0
	if raw := r.URL.Query().Get("min_capacity"); raw != "" {
		var err error
		if minCapacity, err = strconv.Atoi(raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_filter", "min_capacity must be an integer")
			return
		}
	}
	rooms, err := a.bookings.AvailableRooms(r.Context(), booking.Interval{StartsAt: from, EndsAt: to}, minCapacity)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rooms)
}
