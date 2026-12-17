package main

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const (
	tokenHeader = "X-CassFr-Token"
	tokenCookie = "cassfr_token"
	tokenQuery  = "token"
)

// loopbackOnly reports whether host means "this machine only".
func loopbackOnly(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "", "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// checkBindSettings refuses to expose the program to the network without a token.
func checkBindSettings(host, token string) error {
	if !loopbackOnly(host) && strings.TrimSpace(token) == "" {
		return errors.New("host=" + host + " would let other devices on the network use your Roblox account, " +
			"so access_token must be set in config.ini (any long random string). " +
			"Put the same value in the plugin's Token setting")
	}
	return nil
}

// withAccessControl requires the token on every request when one is configured.
// The token is accepted as the X-CassFr-Token header, as a cookie, or as ?token=
// (a valid ?token= sets the cookie so the dashboard keeps working in a browser).
// With a token set it also answers CORS preflights so a browser-based Studio
// can reach the program; without a token no CORS headers are ever sent.
func withAccessControl(token string, next http.Handler) http.Handler {
	token = strings.TrimSpace(token)
	if token == "" {
		return next
	}
	want := []byte(token)
	matches := func(got string) bool {
		return got != "" && subtle.ConstantTimeCompare([]byte(got), want) == 1
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Headers", tokenHeader+", Content-Type")
		h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		h.Set("Access-Control-Expose-Headers", "*")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		ok := matches(r.Header.Get(tokenHeader))
		if !ok {
			if c, err := r.Cookie(tokenCookie); err == nil {
				ok = matches(c.Value)
			}
		}
		if !ok && matches(r.URL.Query().Get(tokenQuery)) {
			ok = true
			http.SetCookie(w, &http.Cookie{
				Name:     tokenCookie,
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			})
		}
		if !ok {
			http.Error(w, "CassFr: missing or wrong access token", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// listenAddrs returns the addresses to listen on. The default (this machine only)
// covers both IPv4 and IPv6 loopback, because "localhost" can resolve to either.
func listenAddrs(host, port string) (required string, optional []string) {
	if loopbackOnly(host) {
		return net.JoinHostPort("127.0.0.1", port), []string{net.JoinHostPort("::1", port)}
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port), nil
}

func describeURL(host, port, path string) string {
	shown := host
	if loopbackOnly(host) {
		shown = "localhost"
	}
	return fmt.Sprintf("http://%s%s", net.JoinHostPort(strings.Trim(shown, "[]"), port), path)
}
