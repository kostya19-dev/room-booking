package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/kostya19-dev/room-booking/internal/auth"
)

type userHandler func(http.ResponseWriter, *http.Request, auth.User)

func (a *API) authorize(next userHandler, adminOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			a.fail(w, r, auth.ErrUnauthorized)
			return
		}
		user, err := a.auth.Authenticate(r.Context(), parts[1])
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if adminOnly && user.Role != "admin" {
			writeError(w, http.StatusForbidden, "forbidden", "administrator role is required")
			return
		}
		next(w, r, user)
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (a *API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		writer := &responseWriter{ResponseWriter: w}
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Cache-Control", "no-store")
		defer func() {
			if panicValue := recover(); panicValue != nil {
				a.logger.ErrorContext(ctx, "handler panic", "error", panicValue)
				if writer.status == 0 {
					writeError(writer, http.StatusInternalServerError, "internal_error", "internal server error")
				}
			}
			status := writer.status
			if status == 0 {
				status = http.StatusOK
			}
			a.logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", status, "duration", time.Since(started))
		}()
		next.ServeHTTP(writer, r)
	})
}
