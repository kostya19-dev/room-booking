package httpapi

import (
	"net/http"

	"github.com/kostya19-dev/room-booking/internal/auth"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !readJSON(w, r, &input) {
		return
	}
	user, err := a.auth.Register(r.Context(), input.Email, input.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !readJSON(w, r, &input) {
		return
	}
	session, err := a.auth.Login(r.Context(), input.Email, input.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (a *API) me(w http.ResponseWriter, r *http.Request, user auth.User) {
	writeJSON(w, http.StatusOK, user)
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request, user auth.User) {
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if err := a.auth.ChangePassword(r.Context(), user, input.CurrentPassword, input.NewPassword); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
