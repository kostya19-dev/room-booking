package httpapi_test

import (
	"testing"
)

func TestChangePassword(t *testing.T) {
	f := setupMove(t)
	path := "/api/v1/me/password"
	expect(t, f.request("POST", path, "", `{"current_password":"correct-password","new_password":"another-password"}`), 401, nil)
	expect(t, f.request("POST", path, f.owner, `{"current_password":"wrong-password","new_password":"another-password"}`), 401, nil)
	expect(t, f.request("POST", path, f.owner, `{"current_password":"correct-password","new_password":"short"}`), 400, nil)
	expect(t, f.request("POST", path, f.owner, `{"current_password":"correct-password","new_password":"another-password"}`), 204, nil)
	expect(t, f.request("POST", "/api/v1/auth/login", "", `{"email":"owner@example.com","password":"correct-password"}`), 401, nil)
	expect(t, f.request("POST", "/api/v1/auth/login", "", `{"email":"owner@example.com","password":"another-password"}`), 200, nil)
	expect(t, f.request("POST", "/api/v1/auth/login", "", `{"email":"other@example.com","password":"correct-password"}`), 200, nil)
}
