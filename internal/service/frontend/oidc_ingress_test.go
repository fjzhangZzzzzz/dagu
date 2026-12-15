// SPDX-License-Identifier: GPL-3.0-or-later
package frontend

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOIDCIngress(t *testing.T) {
	for _, tc := range []struct {
		target, token  string
		local, enabled bool
		want           int
	}{
		{"/", "", false, true, 200}, {"/oidc-login", "", false, true, 200}, {"/oidc-callback?state=x", "", false, true, 200},
		{"/api/v1/auth/login", "oidc", false, true, 403}, {"/api/v1/auth/setup", "", false, true, 403},
		{"/api/v1/auth/me", "dagu_key", false, true, 401}, {"/api/v1/auth/me", "local", false, true, 401},
		{"/api/v1/auth/me", "oidc", false, true, 200}, {"/api/v1/auth/me", "oidc", false, false, 403},
		{"/api/v1/auth/login", "", true, false, 200}, {"/api/v1/auth/me", "dagu_key", true, true, 200},
		{"/api/v1/events?token=dagu_key", "", false, true, 401}, {"/api/v1/events?token=oidc", "", false, true, 200},
	} {
		r := httptest.NewRequest("GET", tc.target, nil)
		if tc.local {
			r.RemoteAddr = "127.0.0.1:123"
		}
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		oidcIngress("127.0.0.1", tc.enabled, func(_ *http.Request, v string) bool { return v == "oidc" })(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}
