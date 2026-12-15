// SPDX-License-Identifier: GPL-3.0-or-later
package frontend

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

func oidcOrigin(raw string) string {
	u, err := url.Parse(raw)
	if os.Getenv("DAGU_HOMELAB_LOCAL_PEER") == "" || err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return "https://" + u.Host
}

// Only the socket peer matters. Forwarded headers and Host are client input.
// Require a fresh native OIDC session even on normally public API routes.
func oidcIngress(local string, enabled bool, valid func(*http.Request, string) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer, _, err := net.SplitHostPort(r.RemoteAddr)
			if err == nil && peer == local {
				next.ServeHTTP(w, r)
				return
			}
			p := r.URL.Path
			clean := path.Clean(p)
			if !enabled || clean != strings.TrimSuffix(p, "/") && p != "/" || r.URL.RawPath != "" && strings.Contains(strings.ToLower(r.URL.RawPath), "%2f") {
				http.Error(w, "Forbidden", 403)
				return
			}
			switch clean {
			case "/setup", "/api/v1/auth/login", "/api/v1/auth/setup", "/proxy-login", "/metrics", "/mcp":
				http.Error(w, "Forbidden", 403)
				return
			}
			if strings.HasPrefix(clean, "/api/") {
				tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
				if r.Header.Get("Authorization") == "" {
					tok = r.URL.Query().Get("token")
					ok = true
				}
				if !ok || tok == "" || strings.HasPrefix(tok, "dagu_") || !valid(r, tok) {
					http.Error(w, "Unauthorized", 401)
					return
				}
			} else if strings.HasPrefix(clean, "/mcp/") || (r.Method != "GET" && r.Method != "HEAD") {
				http.Error(w, "Forbidden", 403)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (srv *Server) validOIDCSession(r *http.Request, token string) bool {
	claims, err := srv.authService.ValidateToken(token)
	if err != nil || claims.IssuedAt == nil || time.Since(claims.IssuedAt.Time) > 8*time.Hour {
		return false
	}
	user, err := srv.authService.GetUserFromToken(r.Context(), token)
	return err == nil && user.IsOIDCUser() && user.OIDCIssuer == srv.config.Server.Auth.OIDC.Issuer
}
