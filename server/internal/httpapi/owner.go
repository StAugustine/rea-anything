package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
)

const (
	ownerCookie       = "rea_owner"
	ownerTokenBytes   = 32
	ownerCookieMaxAge = 365 * 24 * 60 * 60
	bearerPrefix      = "Bearer "
)

func validToken(token string) bool {
	if len(token) != ownerTokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}

func ownerID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func presentedToken(r *http.Request) string {
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, bearerPrefix) {
		return strings.TrimPrefix(header, bearerPrefix)
	}
	if cookie, err := r.Cookie(ownerCookie); err == nil {
		return cookie.Value
	}
	return ""
}

func knownOwner(r *http.Request) (string, bool) {
	token := presentedToken(r)
	if !validToken(token) {
		return "", false
	}
	return ownerID(token), true
}

func (a *API) issueOwner(w http.ResponseWriter, r *http.Request) (owner, token string, err error) {
	raw := make([]byte, ownerTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate owner token: %w", err)
	}
	token = hex.EncodeToString(raw)
	http.SetCookie(w, &http.Cookie{
		Name: ownerCookie, Value: token, Path: "/", MaxAge: ownerCookieMaxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: a.SecureCookies || r.TLS != nil,
	})
	return ownerID(token), token, nil
}
