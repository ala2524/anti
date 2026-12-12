package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	antiTokenHeader   = "X-Anti-Token"
	antiSessionCookie = "anti_session"
)

func generateSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func isAllowedLoopbackHostHeader(hostHeader string, allowedPort int) bool {
	h := strings.TrimSpace(hostHeader)
	if h == "" {
		return true
	}
	host := h
	portStr := ""
	if strings.Contains(h, ":") && (!strings.HasPrefix(h, "[") || strings.Contains(h, "]:")) {
		parsedHost, parsedPort, err := net.SplitHostPort(h)
		if err != nil {
			return false
		}
		host = parsedHost
		portStr = parsedPort
	}
	host = strings.Trim(host, "[]")
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	if allowedPort > 0 && portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil || p != allowedPort {
			return false
		}
	}
	return true
}

func isAllowedLoopbackOrigin(origin string, allowedPort int) bool {
	if strings.TrimSpace(origin) == "" {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := strings.Trim(u.Hostname(), "[]")
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	if allowedPort > 0 && u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p != allowedPort {
			return false
		}
	}
	return true
}

func tokenEqual(a, b string) bool {
	if a == "" || b == "" || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// wrapSecurityHandler protects the local GUI HTTP server against DNS rebinding, CSRF,
// cross-origin browser requests, and unauthenticated local API access.
func (a *App) wrapSecurityHandler(apiAndUI http.Handler, uiSub fs.FS, allowedPort int) http.Handler {
	cop := http.NewCrossOriginProtection()
	fileSrv := http.FileServer(http.FS(uiSub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedLoopbackHostHeader(r.Host, allowedPort) {
			writeError(w, http.StatusForbidden, "forbidden Host header")
			return
		}
		if !isAllowedLoopbackOrigin(r.Header.Get("Origin"), allowedPort) {
			writeError(w, http.StatusForbidden, "forbidden Origin header")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if err := cop.Check(r); err != nil {
				writeError(w, http.StatusForbidden, "cross-origin request blocked")
				return
			}
			if a.sessionToken != "" {
				hdrTok := strings.TrimSpace(r.Header.Get(antiTokenHeader))
				var cookieTok string
				if c, err := r.Cookie(antiSessionCookie); err == nil {
					cookieTok = strings.TrimSpace(c.Value)
				}
				// SSE EventSource & sendBeacon cannot set custom headers, so allow the SameSite=Strict HttpOnly cookie there.
				allowCookie := (r.Method == http.MethodGet || r.URL.Path == "/api/client-bye") &&
					!strings.HasPrefix(r.URL.Path, "/api/backup/")
				validHdr := tokenEqual(hdrTok, a.sessionToken)
				validCookie := allowCookie && tokenEqual(cookieTok, a.sessionToken)
				if !validHdr && !validCookie {
					writeError(w, http.StatusUnauthorized, "missing or invalid session token")
					return
				}
			}
			apiAndUI.ServeHTTP(w, r)
			return
		}

		// Serve index.html with injected per-launch X-Anti-Token meta tag + HttpOnly SameSite=Strict cookie.
		if a.sessionToken != "" && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
			rawHTML, err := fs.ReadFile(uiSub, "index.html")
			if err == nil {
				http.SetCookie(w, &http.Cookie{
					Name:     antiSessionCookie,
					Value:    a.sessionToken,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				metaTag := `<meta name="anti-token" content="` + a.sessionToken + `" />`
				htmlStr := strings.Replace(string(rawHTML), "</head>", "  "+metaTag+"\n  </head>", 1)
				_, _ = w.Write([]byte(htmlStr))
				return
			}
		}

		fileSrv.ServeHTTP(w, r)
	})
}
