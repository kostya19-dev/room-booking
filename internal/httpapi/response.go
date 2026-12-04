package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds 1 MiB")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body or unknown fields")
		}
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain one JSON object")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_id", "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func pagination(w http.ResponseWriter, r *http.Request) (booking.Page, bool) {
	page := booking.Page{Limit: 20}
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		page.Limit, err = strconv.Atoi(raw)
		if err != nil || page.Limit < 1 || page.Limit > 100 {
			writeError(w, http.StatusBadRequest, "invalid_pagination", "limit must be between 1 and 100")
			return page, false
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		page.Offset, err = strconv.Atoi(raw)
		if err != nil || page.Offset < 0 || page.Offset > 1000000 {
			writeError(w, http.StatusBadRequest, "invalid_pagination", "offset must be between 0 and 1000000")
			return page, false
		}
	}
	return page, true
}

func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidInput), errors.Is(err, booking.ErrInvalidRoom), errors.Is(err, booking.ErrInvalidPeriod),
		errors.Is(err, booking.ErrInvalidStatus), errors.Is(err, booking.ErrInvalidFilter),
		errors.Is(err, booking.ErrInvalidTitle):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, auth.ErrCredentials), errors.Is(err, auth.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	case errors.Is(err, auth.ErrEmailTaken), errors.Is(err, booking.ErrRoomExists):
		writeError(w, http.StatusConflict, "already_exists", err.Error())
	case errors.Is(err, booking.ErrConflict):
		writeError(w, http.StatusConflict, "booking_conflict", err.Error())
	case errors.Is(err, booking.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	default:
		a.logger.ErrorContext(r.Context(), "request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
