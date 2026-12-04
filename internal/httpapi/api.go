package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
)

type API struct {
	auth     *auth.Service
	bookings *booking.Service
	ping     func(context.Context) error
	logger   *slog.Logger
}

func New(authService *auth.Service, bookings *booking.Service, ping func(context.Context) error, logger *slog.Logger) http.Handler {
	api := &API{auth: authService, bookings: bookings, ping: ping, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", api.health)
	mux.HandleFunc("POST /api/v1/auth/register", api.register)
	mux.HandleFunc("POST /api/v1/auth/login", api.login)
	mux.HandleFunc("GET /api/v1/me", api.authorize(api.me, false))
	mux.HandleFunc("POST /api/v1/me/password", api.authorize(api.changePassword, false))
	mux.HandleFunc("GET /api/v1/rooms", api.authorize(api.rooms, false))
	mux.HandleFunc("POST /api/v1/rooms", api.authorize(api.createRoom, true))
	mux.HandleFunc("GET /api/v1/rooms/available", api.authorize(api.availableRooms, false))
	mux.HandleFunc("GET /api/v1/rooms/{id}", api.authorize(api.room, false))
	mux.HandleFunc("PATCH /api/v1/rooms/{id}", api.authorize(api.updateRoom, true))
	mux.HandleFunc("GET /api/v1/rooms/{id}/availability", api.authorize(api.availability, false))
	mux.HandleFunc("POST /api/v1/bookings", api.authorize(api.createBooking, false))
	mux.HandleFunc("GET /api/v1/bookings", api.authorize(api.bookingsList, false))
	mux.HandleFunc("GET /api/v1/bookings/{id}", api.authorize(api.bookingDetails, false))
	mux.HandleFunc("PUT /api/v1/bookings/{id}", api.authorize(api.rescheduleBooking, false))
	mux.HandleFunc("DELETE /api/v1/bookings/{id}", api.authorize(api.cancelBooking, false))
	return api.middleware(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
