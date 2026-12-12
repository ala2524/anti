package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSecurityMiddlewareDefenseLayers(t *testing.T) {
	tok := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	app := NewApp(AppConfig{SessionToken: tok})
	mux := http.NewServeMux()
	app.registerRoutes(mux)

	uiFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html><head><title>anti</title></head><body>ok</body></html>")},
	}
	h := app.wrapSecurityHandler(mux, uiFS, 45678)

	// 1. DNS rebinding / untrusted Host header is blocked.
	reqHost := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	reqHost.Host = "evil.example.com:45678"
	reqHost.Header.Set(antiTokenHeader, tok)
	recHost := httptest.NewRecorder()
	h.ServeHTTP(recHost, reqHost)
	if recHost.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Host, got %d", recHost.Code)
	}

	// 2. Cross-origin Origin header is blocked.
	reqOrigin := httptest.NewRequest(http.MethodPost, "/api/shutdown", nil)
	reqOrigin.Host = "127.0.0.1:45678"
	reqOrigin.Header.Set("Origin", "https://attacker.example")
	reqOrigin.Header.Set(antiTokenHeader, tok)
	recOrigin := httptest.NewRecorder()
	h.ServeHTTP(recOrigin, reqOrigin)
	if recOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Origin, got %d", recOrigin.Code)
	}

	// 3. Missing X-Anti-Token on POST /api/* is rejected with 401.
	reqNoTok := httptest.NewRequest(http.MethodPost, "/api/backup/portable-zip", nil)
	reqNoTok.Host = "127.0.0.1:45678"
	recNoTok := httptest.NewRecorder()
	h.ServeHTTP(recNoTok, reqNoTok)
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without X-Anti-Token, got %d", recNoTok.Code)
	}

	// 4. GET / injects <meta name="anti-token"> and sets HttpOnly SameSite=Strict cookie.
	reqIndex := httptest.NewRequest(http.MethodGet, "/", nil)
	reqIndex.Host = "127.0.0.1:45678"
	recIndex := httptest.NewRecorder()
	h.ServeHTTP(recIndex, reqIndex)
	if recIndex.Code != http.StatusOK || !strings.Contains(recIndex.Body.String(), `<meta name="anti-token" content="`+tok+`"`) {
		t.Fatalf("expected injected meta token in index.html, got code=%d body=%s", recIndex.Code, recIndex.Body.String())
	}
	if setCookie := recIndex.Header().Get("Set-Cookie"); !strings.Contains(setCookie, "anti_session="+tok) || !strings.Contains(setCookie, "HttpOnly") {
		t.Fatalf("expected HttpOnly anti_session cookie, got %q", setCookie)
	}

	// 5. Valid Host + X-Anti-Token succeeds on /api/info.
	reqOK := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	reqOK.Host = "127.0.0.1:45678"
	reqOK.Header.Set(antiTokenHeader, tok)
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid Host and X-Anti-Token, got %d (%s)", recOK.Code, recOK.Body.String())
	}
}
