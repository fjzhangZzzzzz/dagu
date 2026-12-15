// SPDX-License-Identifier: GPL-3.0-or-later

package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/dagucloud/dagu/v2/internal/auth"
	"github.com/dagucloud/dagu/v2/internal/cmn/config"
	persisfile "github.com/dagucloud/dagu/v2/internal/persis/file"
	"github.com/dagucloud/dagu/v2/internal/persis/store"
	authservice "github.com/dagucloud/dagu/v2/internal/service/auth"
	frontendauth "github.com/dagucloud/dagu/v2/internal/service/frontend/auth"
	"github.com/dagucloud/dagu/v2/internal/service/oidcprovision"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestBuiltinOIDCStrictGroupLogin(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	type grant struct{ token, challenge string }
	var codes sync.Map
	mux := http.NewServeMux()
	idp := httptest.NewServer(mux)
	defer idp.Close()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": idp.URL, "authorization_endpoint": idp.URL + "/authorize",
			"token_endpoint": idp.URL + "/token", "jwks_uri": idp.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		entry, ok := codes.LoadAndDelete(r.PostFormValue("code"))
		digest := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !ok || entry.(grant).challenge != base64.RawURLEncoding.EncodeToString(digest[:]) {
			http.Error(w, "unknown code", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "test", "token_type": "Bearer", "id_token": entry.(grant).token,
		})
	})

	users, err := store.NewUserStore(persisfile.NewCollection(t.TempDir()))
	require.NoError(t, err)
	secret, err := auth.NewTokenSecretFromString(rand.Text())
	require.NoError(t, err)
	svc := authservice.New(users, authservice.Config{TokenSecret: secret, BcryptCost: 4})
	password := rand.Text()
	local, err := svc.CreateUser(ctx, authservice.CreateUserInput{
		Username: "admin", Password: password, Role: auth.RoleAdmin,
	})
	require.NoError(t, err)
	provision, err := oidcprovision.New(users, oidcprovision.Config{
		Issuer: idp.URL, AutoSignup: true, DefaultRole: auth.RoleViewer,
		RoleMapping: oidcprovision.RoleMapperConfig{
			GroupMappings:       map[string]string{"example-admins": "admin"},
			RoleAttributeStrict: true,
		},
	})
	require.NoError(t, err)
	cfg, err := frontendauth.InitBuiltinOIDCConfig(ctx, config.AuthOIDC{
		Issuer: idp.URL, ClientID: "dagu", ClientSecret: rand.Text(), ClientURL: "https://dagu.example.org",
		Scopes: []string{"openid", "email", "groups"},
	}, svc, provision, "")
	require.NoError(t, err)

	login := func(subject, group, verifierCase string) *url.URL {
		t.Helper()
		start := httptest.NewRecorder()
		frontendauth.BuiltinOIDCLoginHandler(cfg)(start, httptest.NewRequest(http.MethodGet, "/oidc-login", nil))
		require.Equal(t, http.StatusFound, start.Code)
		authorize, err := start.Result().Location()
		require.NoError(t, err)
		require.Equal(t, idp.URL+"/authorize", authorize.Scheme+"://"+authorize.Host+authorize.Path)
		q := authorize.Query()
		require.NotEmpty(t, q.Get("nonce"))
		require.NotEmpty(t, q.Get("state"))
		require.Equal(t, "S256", q.Get("code_challenge_method"))
		require.Len(t, q.Get("code_challenge"), 43)
		code := rand.Text()
		claims := jwt.MapClaims{
			"iss": idp.URL, "sub": subject, "aud": "dagu", "nonce": q.Get("nonce"),
			"exp": time.Now().Add(time.Minute).Unix(), "email": subject + "@example.org",
		}
		if group != "" {
			claims["groups"] = []string{group}
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		signed, err := token.SignedString(key)
		require.NoError(t, err)
		codes.Store(code, grant{signed, q.Get("code_challenge")})
		callback := httptest.NewRequest(http.MethodGet, q.Get("redirect_uri")+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), nil)
		for _, cookie := range start.Result().Cookies() {
			if cookie.Name == "dagu_oidc_verifier" {
				require.True(t, cookie.HttpOnly && cookie.Secure && cookie.SameSite == http.SameSiteLaxMode)
				switch verifierCase {
				case "missing":
					continue
				case "wrong":
					cookie.Value = rand.Text()
				}
			}
			callback.AddCookie(cookie)
		}
		result := httptest.NewRecorder()
		frontendauth.BuiltinOIDCCallbackHandler(cfg)(result, callback)
		require.Equal(t, http.StatusFound, result.Code)
		redirect, err := result.Result().Location()
		require.True(t, err == nil, "invalid callback redirect")
		require.True(t, redirect.Path == "/login", "unexpected callback path")
		require.False(t, redirect.Query().Has("token"), "token in callback query")
		return redirect
	}

	for _, verifierCase := range []string{"missing", "wrong"} {
		rejected := login("admin", "example-admins", verifierCase)
		require.True(t, rejected.Fragment == "" && rejected.Query().Has("error"), "accepted %s verifier", verifierCase)
	}
	success := login("admin", "example-admins", "valid")
	require.False(t, success.Query().Has("error"), "administrator login rejected")
	fragment, err := url.ParseQuery(success.Fragment)
	require.True(t, err == nil, "invalid session fragment")
	require.True(t, fragment.Get("token") != "", "missing session token")
	user, err := svc.GetUserFromToken(ctx, fragment.Get("token"))
	require.True(t, err == nil, "session verification failed")
	require.Equal(t, auth.RoleAdmin, user.Role)
	require.Equal(t, idp.URL, user.OIDCIssuer)
	require.Equal(t, "admin", user.OIDCSubject)
	require.NotEqual(t, local.ID, user.ID)

	// Deny both a first-time visitor and a previously admitted administrator.
	for _, tc := range []struct{ subject, group string }{
		{"other", "visitors"},
		{"missing-claim", ""},
		{"admin", "visitors"},
		{"admin", ""},
	} {
		rejected := login(tc.subject, tc.group, "valid")
		require.True(t, rejected.Fragment == "", "unexpected session for %s with group %q", tc.subject, tc.group)
		require.True(t, rejected.Query().Get("error") == oidcprovision.ErrNoRoleFound.Error(), "unexpected rejection reason for %s with group %q", tc.subject, tc.group)
	}
	count, err := svc.CountUsers(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	idp.Close()
	recovered, err := svc.Authenticate(ctx, local.Username, password)
	require.NoError(t, err)
	require.Equal(t, local.ID, recovered.ID)
}
