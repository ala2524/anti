package api

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/db"
)

func setupAPITestDB(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ANTI_DATA_DIR", dir)
	t.Setenv("ANTI_DB_PATH", filepath.Join(dir, "cloud_accounts.db"))
	t.Setenv("AGYRED_DATA_DIR", "")
	t.Setenv("AGYRED_DB_PATH", "")
	t.Setenv("AGM_DATA_DIR", "")
	t.Setenv("AGM_DB_PATH", "")
	t.Setenv("ANTIGRAVITY_AGENT_DIR", "")
}

func saveAPIHooks(t *testing.T) {
	t.Helper()
	origToken := urlTokenFn
	origAuth := urlAuthFn
	origUserInfo := urlUserInfoFn
	origQuota := urlQuotaFn
	origProject := urlProjectFn
	origPorts := oauthPorts
	origTimeout := oauthTimeout
	origBrowser := browserOpenFn
	origIncog := browserIncognitoOpenFn
	t.Cleanup(func() {
		urlTokenFn = origToken
		urlAuthFn = origAuth
		urlUserInfoFn = origUserInfo
		urlQuotaFn = origQuota
		urlProjectFn = origProject
		oauthPorts = origPorts
		oauthTimeout = origTimeout
		browserOpenFn = origBrowser
		browserIncognitoOpenFn = origIncog
	})
}

func TestAuthURLWithState(t *testing.T) {
	u := AuthURLWithState("http://localhost:8888/oauth-callback", "state-123")
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := parsed.Query()
	if q.Get("state") != "state-123" {
		t.Fatalf("expected state-123, got %q", q.Get("state"))
	}
	if q.Get("redirect_uri") != "http://localhost:8888/oauth-callback" {
		t.Fatalf("unexpected redirect_uri: %q", q.Get("redirect_uri"))
	}
}

func TestExchangeCodeAndRefreshAccessToken(t *testing.T) {
	saveAPIHooks(t)

	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "empty_access":
			_, _ = w.Write([]byte(`{"expires_in":3600}`))
		case "error_status":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		default:
			_, _ = w.Write([]byte(`{"access_token":"new-acc","refresh_token":"rotated-ref","expires_in":3600,"id_token":"id-tok"}`))
		}
	}))
	defer srv.Close()
	urlTokenFn = func() string { return srv.URL }

	if _, err := ExchangeCode("", "http://localhost:8888/oauth-callback"); err == nil {
		t.Fatal("expected error for empty code")
	}
	if _, err := RefreshAccessToken(""); err == nil {
		t.Fatal("expected error for empty refresh token")
	}

	mode = "empty_access"
	if _, err := ExchangeCode("c1", "http://localhost:8888/oauth-callback"); err == nil {
		t.Fatal("expected error when ExchangeCode gets empty access_token")
	}
	if _, err := RefreshAccessToken("r1"); err == nil {
		t.Fatal("expected error when RefreshAccessToken gets empty access_token")
	}

	mode = "error_status"
	if _, err := RefreshAccessToken("r1"); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("expected 400 error, got: %v", err)
	}

	mode = "ok"
	tr, err := RefreshAccessToken("r1")
	if err != nil {
		t.Fatalf("RefreshAccessToken: %v", err)
	}
	if tr.AccessToken != "new-acc" || tr.RefreshToken != "rotated-ref" {
		t.Fatalf("unexpected token response: %+v", tr)
	}
}

func TestFetchLiveQuotaEdgeCases(t *testing.T) {
	saveAPIHooks(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/project" {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-1"}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"models": {
				"exact-29": {"quotaInfo": {"remainingFraction": 0.29, "resetTime": "2026-01-01T00:00:00Z"}},
				"exact-57": {"quotaInfo": {"remainingFraction": 0.57}},
				"exhausted": {"quotaInfo": {"resetTime": "2026-01-01T00:00:00Z"}},
				"negative": {"quotaInfo": {"remainingFraction": -0.25}},
				"over-100": {"quotaInfo": {"remainingFraction": 1.5}},
				"null-info": {"quotaInfo": null}
			}
		}`))
	}))
	defer srv.Close()

	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	q, err := FetchLiveQuota("acc-token")
	if err != nil {
		t.Fatalf("FetchLiveQuota: %v", err)
	}
	if got := q.Models["exact-29"].Percentage; got != 29 {
		t.Fatalf("expected 29 for 0.29, got %d", got)
	}
	if got := q.Models["exact-57"].Percentage; got != 57 {
		t.Fatalf("expected 57 for 0.57, got %d", got)
	}
	if got := q.Models["exhausted"].Percentage; got != 0 {
		t.Fatalf("expected 0 for exhausted, got %d", got)
	}
	if got := q.Models["negative"].Percentage; got != 0 {
		t.Fatalf("expected 0 for clamped negative, got %d", got)
	}
	if got := q.Models["over-100"].Percentage; got != 100 {
		t.Fatalf("expected 100 for clamped >1, got %d", got)
	}
	if _, ok := q.Models["null-info"]; ok {
		t.Fatal("expected null-info model to be skipped")
	}
}

func TestLoginInteractivePortFallbackCSRFAndShutdown(t *testing.T) {
	saveAPIHooks(t)
	browserOpenFn = func(string) error { return nil }

	// Mock Google token + userinfo endpoints
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"tok-abc","refresh_token":"ref-abc","expires_in":3600}`))
		case "/userinfo":
			_, _ = w.Write([]byte(`{"id":"1","email":"tester@example.com","name":"Tester"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer apiSrv.Close()
	urlTokenFn = func() string { return apiSrv.URL + "/token" }
	urlUserInfoFn = func() string { return apiSrv.URL + "/userinfo" }

	// Grab two ephemeral free ports, keep the first occupied to force port fallback!
	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln1.Close()
	p1 := ln1.Addr().(*net.TCPAddr).Port

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p2 := ln2.Addr().(*net.TCPAddr).Port
	_ = ln2.Close()

	oauthPorts = []int{p1, p2}
	oauthTimeout = 5 * time.Second

	var callbackAddr string
	doneCh := make(chan struct{})
	tr, ui, err := LoginInteractive(func(authURL string) {
		parsed, err := url.Parse(authURL)
		if err != nil {
			t.Errorf("invalid authURL: %v", err)
			return
		}
		q := parsed.Query()
		redir := q.Get("redirect_uri")
		state := q.Get("state")
		if state == "" {
			t.Errorf("expected non-empty OAuth state")
			return
		}
		if !strings.Contains(redir, fmt.Sprintf(":%d/", p2)) {
			t.Errorf("expected fallback to port %d, got redirect_uri=%s", p2, redir)
			return
		}
		callbackAddr = fmt.Sprintf("127.0.0.1:%d", p2)

		go func() {
			defer close(doneCh)
			// 1. CSRF attempt with wrong state must fail with 400 and NOT abort login.
			resp1, err := http.Get(redir + "?code=evil&state=wrong-state")
			if err != nil {
				t.Errorf("csrf req failed: %v", err)
				return
			}
			_ = resp1.Body.Close()
			if resp1.StatusCode != http.StatusBadRequest {
				t.Errorf("expected 400 for CSRF state mismatch, got %d", resp1.StatusCode)
			}

			// 2. Legitimate callback with matching state succeeds.
			resp2, err := http.Get(redir + "?code=good-code&state=" + url.QueryEscape(state))
			if err != nil {
				t.Errorf("valid callback failed: %v", err)
				return
			}
			_ = resp2.Body.Close()
			if resp2.StatusCode != http.StatusOK {
				t.Errorf("expected 200 for valid callback, got %d", resp2.StatusCode)
			}
		}()
	})
	<-doneCh
	if err != nil {
		t.Fatalf("LoginInteractive: %v", err)
	}
	if tr.AccessToken != "tok-abc" || ui.Email != "tester@example.com" {
		t.Fatalf("unexpected login result: tr=%+v ui=%+v", tr, ui)
	}

	// Verify server shut down cleanly.
	if conn, dialErr := net.DialTimeout("tcp", callbackAddr, 200*time.Millisecond); dialErr == nil {
		_ = conn.Close()
		t.Fatalf("expected callback server on %s to be shut down", callbackAddr)
	}
}

func TestLoginInteractiveTimeoutAndErrorEscape(t *testing.T) {
	saveAPIHooks(t)
	browserOpenFn = func(string) error { return nil }

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	oauthPorts = []int{p}

	// 1. Timeout path
	oauthTimeout = 50 * time.Millisecond
	if _, _, err := LoginInteractive(nil); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got: %v", err)
	}

	// 2. Error response HTML escaping
	oauthTimeout = 5 * time.Second
	var bodyStr string
	_, _, err = LoginInteractive(func(authURL string) {
		parsed, _ := url.Parse(authURL)
		q := parsed.Query()
		redir := q.Get("redirect_uri")
		state := q.Get("state")
		go func() {
			resp, reqErr := http.Get(redir + "?error=" + url.QueryEscape("<script>xss</script>") + "&state=" + url.QueryEscape(state))
			if reqErr == nil {
				b, _ := readResponseBody(resp.Body)
				bodyStr = string(b)
				_ = resp.Body.Close()
			}
		}()
	})
	if err == nil || !strings.Contains(err.Error(), "oauth error") {
		t.Fatalf("expected oauth error, got: %v", err)
	}
	if strings.Contains(bodyStr, "<script>xss</script>") {
		t.Fatalf("expected HTML-escaped error body, got: %s", bodyStr)
	}
}

func TestRefreshAccountQuotaPersistsRotatedTokenOnQuotaFailure(t *testing.T) {
	setupAPITestDB(t)
	saveAPIHooks(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"fresh-acc","refresh_token":"rotated-ref","expires_in":3600}`))
		case "/quota":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`quota down`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	urlTokenFn = func() string { return srv.URL + "/token" }
	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	initial := &db.Token{AccessToken: "old-acc", RefreshToken: "old-ref", ExpiryTimestamp: 1}
	if err := db.UpsertAccount("rotate@example.com", "Rotate", "", initial, nil); err != nil {
		t.Fatal(err)
	}
	acc, err := db.FindAccount("rotate@example.com")
	if err != nil {
		t.Fatal(err)
	}

	if err := RefreshAccountQuota(acc); err == nil {
		t.Fatal("expected quota fetch error")
	}

	// Rotated refresh token MUST be saved even though quota fetch failed.
	reloaded, err := db.FindAccount("rotate@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Token.RefreshToken != "rotated-ref" || reloaded.Token.AccessToken != "fresh-acc" {
		t.Fatalf("expected rotated token saved, got: %+v", reloaded.Token)
	}

	// ValidateAccount nil check and non-expired short-circuit
	if _, _, err := ValidateAccount(nil); err == nil {
		t.Fatal("expected error for nil account")
	}
	valid, refreshed, err := ValidateAccount(reloaded)
	if err != nil || !valid || refreshed {
		t.Fatalf("expected valid=true refreshed=false err=nil, got valid=%v refreshed=%v err=%v", valid, refreshed, err)
	}
}

func TestParseCLIUsageJSON(t *testing.T) {
	raw := []byte(`{
		"status":"SUCCESS",
		"command":{
			"name":"usage",
			"data":{
				"groups":[
					{
						"name":"Gemini Models",
						"description":"Models within this group: Gemini 4 Neon",
						"buckets":[
							{"id":"gemini-weekly","name":"Weekly Limit Remaining","description":"refreshes in 3 days","window":"weekly","remaining_fraction":0.1338,"reset_time":"2026-12-13T13:16:05Z"},
							{"id":"gemini-5h","name":"Five Hour Limit Remaining","description":"refreshes in 3 hours","window":"5h","remaining_fraction":0.5865,"reset_time":"2026-12-09T16:56:23Z"}
						]
					},
					{
						"name":"Claude and GPT models",
						"buckets":[
							{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.9474,"reset_time":"2026-12-15T17:12:41Z"},
							{"id":"3p-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}
						]
					}
				]
			}
		}
	}`)

	groups, err := ParseCLIUsageJSON(raw)
	if err != nil {
		t.Fatalf("ParseCLIUsageJSON failed: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	if len(groups[0].Buckets) != 2 {
		t.Fatalf("expected 2 buckets in group 0, got %d", len(groups[0].Buckets))
	}
	w := groups[0].Buckets[0]
	if w.Window != "weekly" || w.RemainingPct != 13 || w.UsedPct != 87 || w.ResetTime != "2026-12-13T13:16:05Z" {
		t.Fatalf("unexpected weekly bucket: %+v", w)
	}
	h5 := groups[0].Buckets[1]
	if h5.Window != "5h" || h5.RemainingPct != 59 || h5.UsedPct != 41 {
		t.Fatalf("unexpected 5h bucket: %+v", h5)
	}
	c5 := groups[1].Buckets[1]
	if c5.RemainingPct != 100 || c5.UsedPct != 0 || c5.ResetTime != "" {
		t.Fatalf("expected epoch-0 reset_time stripped on 100%% bucket, got %+v", c5)
	}
}

func TestAuthURLWithOptionsLoginHint(t *testing.T) {
	u := AuthURLWithOptions("http://localhost:8888/oauth-callback", "st-1", "aliredpr1@gmail.com")
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if got := parsed.Query().Get("login_hint"); got != "aliredpr1@gmail.com" {
		t.Fatalf("expected login_hint=aliredpr1@gmail.com, got %q", got)
	}
	uNoHint := AuthURLWithOptions("http://localhost:8888/oauth-callback", "st-1", "   ")
	parsedNoHint, _ := url.Parse(uNoHint)
	if parsedNoHint.Query().Has("login_hint") {
		t.Fatalf("expected no login_hint when blank, got %q", parsedNoHint.Query().Get("login_hint"))
	}
}

func TestDetectTierAndFetchProjectAndTier(t *testing.T) {
	saveAPIHooks(t)

	if got := detectTierFromMetadata("g1-ultra-tier", "Google AI Ultra"); got != "ultra" {
		t.Fatalf("got %q want ultra", got)
	}
	if got := detectTierFromMetadata("", "Google AI Pro"); got != "pro" {
		t.Fatalf("got %q want pro", got)
	}
	if got := detectTierFromMetadata("student-pack"); got != "student" {
		t.Fatalf("got %q want student", got)
	}
	if got := detectTierFromMetadata("ai-plus"); got != "plus" {
		t.Fatalf("got %q want plus", got)
	}
	if got := detectTierFromMetadata("standard-free"); got != "free" {
		t.Fatalf("got %q want free", got)
	}
	if got := detectTierFromMetadata("unknown-tier"); got != "" {
		t.Fatalf("got %q want empty", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"cloudaicompanionProject":"proj-ultra",
			"paidTier":{"id":"g1-ultra-tier","name":"Google AI Ultra"},
			"currentTier":{"id":"free-tier","name":"Free"}
		}`))
	}))
	defer srv.Close()
	urlProjectFn = func() string { return srv.URL }

	proj, tier, err := fetchProjectAndTier("tok-123")
	if err != nil {
		t.Fatalf("fetchProjectAndTier: %v", err)
	}
	if proj != "proj-ultra" || tier != "ultra" {
		t.Fatalf("got proj=%q tier=%q, want proj-ultra / ultra", proj, tier)
	}
}

func TestRefreshAccountQuotaTokenReuseCooldownAndCircuitBreaker(t *testing.T) {
	setupAPITestDB(t)
	saveAPIHooks(t)

	var tokenCalls int
	var quotaMode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls++
			if quotaMode == "revoked" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"refreshed-acc","expires_in":3600}`))
		case "/quota":
			switch quotaMode {
			case "401_once":
				if r.Header.Get("Authorization") == "Bearer valid-acc" {
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`unauthorized`))
					return
				}
				_, _ = w.Write([]byte(`{"models":{"gemini-pro":{"quotaInfo":{"remainingFraction":0.8}}}}`))
			case "429":
				w.Header().Set("Retry-After", "45")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`rate limit exceeded`))
			default:
				_, _ = w.Write([]byte(`{"models":{"gemini-pro":{"quotaInfo":{"remainingFraction":0.9}}}}`))
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	urlTokenFn = func() string { return srv.URL + "/token" }
	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	// 1. Valid non-expired access token MUST NOT hit /token endpoint.
	tok := &db.Token{
		AccessToken:     "valid-acc",
		RefreshToken:    "ref-1",
		ExpiryTimestamp: time.Now().Add(30 * time.Minute).Unix(),
	}
	if err := db.UpsertAccount("reuse@example.com", "Reuse", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	acc, err := db.FindAccount("reuse@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := RefreshAccountQuota(acc); err != nil {
		t.Fatalf("RefreshAccountQuota (token reuse): %v", err)
	}
	if tokenCalls != 0 {
		t.Fatalf("expected 0 /token calls when access token is still valid, got %d", tokenCalls)
	}

	// 2. HTTP 401 on cached token triggers exactly 1 refresh + succeeds on retry.
	quotaMode = "401_once"
	if err := RefreshAccountQuota(acc); err != nil {
		t.Fatalf("RefreshAccountQuota (401 retry): %v", err)
	}
	if tokenCalls != 1 {
		t.Fatalf("expected 1 /token retry on 401, got %d", tokenCalls)
	}

	// 3. HTTP 429 sets CooldownUntil and short-circuits next call without hitting server.
	quotaMode = "429"
	if err := RefreshAccountQuota(acc); err == nil {
		t.Fatal("expected error on 429")
	}
	accAfter429, _ := db.FindAccount("reuse@example.com")
	if !accAfter429.IsInCooldown() {
		t.Fatalf("expected account in cooldown after 429, got CooldownUntil=%d", accAfter429.CooldownUntil)
	}
	prevCalls := tokenCalls
	if err := RefreshAccountQuota(accAfter429); err == nil || !strings.Contains(err.Error(), "cooldown") {
		t.Fatalf("expected immediate cooldown short-circuit error, got: %v", err)
	}
	if tokenCalls != prevCalls {
		t.Fatalf("expected no network calls during cooldown")
	}

	// 4. invalid_grant marks account status = reauth_required.
	quotaMode = "revoked"
	expiredTok := &db.Token{AccessToken: "old", RefreshToken: "bad-ref", ExpiryTimestamp: 1}
	if err := db.UpsertAccount("revoked@example.com", "Revoked", "", expiredTok, nil); err != nil {
		t.Fatal(err)
	}
	revAcc, _ := db.FindAccount("revoked@example.com")
	if err := RefreshAccountQuota(revAcc); err == nil {
		t.Fatal("expected error for invalid_grant")
	}
	revReloaded, _ := db.FindAccount("revoked@example.com")
	if revReloaded.Status != "reauth_required" {
		t.Fatalf("expected status=reauth_required after invalid_grant, got %q", revReloaded.Status)
	}
}

func TestOpenBrowserRejectsNonHTTP(t *testing.T) {
	if err := openBrowser("javascript:alert(1)"); err == nil || !strings.Contains(err.Error(), "refusing non-http URL") {
		t.Fatalf("expected non-http URL rejection, got: %v", err)
	}
	if err := openBrowser("file:///C:/Windows/System32/calc.exe"); err == nil || !strings.Contains(err.Error(), "refusing non-http URL") {
		t.Fatalf("expected file URL rejection, got: %v", err)
	}
}

func TestBlockAndPaidDisabledDetection(t *testing.T) {
	setupAPITestDB(t)
	saveAPIHooks(t)

	mode := "blocked_403"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project":
			switch mode {
			case "blocked_403":
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Account has been suspended for policy violation","status":"PERMISSION_DENIED","details":[{"reason":"ACCOUNT_SUSPENDED"}]}}`))
			case "paid_disabled":
				_, _ = w.Write([]byte(`{
					"cloudaicompanionProject":"proj-free",
					"currentTier":{"id":"free-tier","name":"Free"}
				}`))
			case "healthy_pro":
				_, _ = w.Write([]byte(`{
					"cloudaicompanionProject":"proj-pro",
					"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},
					"currentTier":{"id":"free-tier","name":"Free"}
				}`))
			}
		case "/quota":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":0.9}}}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	validTok := func(access string) *db.Token {
		return &db.Token{
			AccessToken:     access,
			RefreshToken:    "ref-" + access,
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		}
	}

	// 1. 403 PERMISSION_DENIED on valid token -> status="blocked" with Turkish + server reason (NOT reauth_required).
	if err := db.UpsertAccount("blocked@example.com", "Blocked", "", validTok("blk"), nil); err != nil {
		t.Fatal(err)
	}
	blkAcc, _ := db.FindAccount("blocked@example.com")
	if err := RefreshAccountQuota(blkAcc); err == nil {
		t.Fatal("expected error for 403 blocked account")
	}
	blkReloaded, _ := db.FindAccount("blocked@example.com")
	if blkReloaded.Status != "blocked" {
		t.Fatalf("expected status=blocked, got %q (reason=%q)", blkReloaded.Status, blkReloaded.StatusReason)
	}
	if !strings.Contains(blkReloaded.StatusReason, "ACCOUNT_SUSPENDED") {
		t.Fatalf("expected server reason in StatusReason, got %q", blkReloaded.StatusReason)
	}

	// 2. Stored Pro account where server drops paidTier and returns free -> paid_disabled.
	mode = "paid_disabled"
	if err := db.UpsertAccount("expiredpro@example.com", "ProUser", "", validTok("pro"), nil); err != nil {
		t.Fatal(err)
	}
	_ = db.UpdateAccountTier("expiredpro@example.com", "pro")
	proAcc, _ := db.FindAccount("expiredpro@example.com")
	if err := RefreshAccountQuota(proAcc); err != nil {
		t.Fatalf("RefreshAccountQuota on downgraded pro: %v", err)
	}
	proReloaded, _ := db.FindAccount("expiredpro@example.com")
	if proReloaded.Status != "paid_disabled" {
		t.Fatalf("expected status=paid_disabled, got %q (reason=%q)", proReloaded.Status, proReloaded.StatusReason)
	}

	// 3. Stored Free account returning Free on server -> active (no false positive).
	if err := db.UpsertAccount("realfree@example.com", "FreeUser", "", validTok("free"), nil); err != nil {
		t.Fatal(err)
	}
	_ = db.UpdateAccountTier("realfree@example.com", "free")
	freeAcc, _ := db.FindAccount("realfree@example.com")
	if err := RefreshAccountQuota(freeAcc); err != nil {
		t.Fatalf("RefreshAccountQuota on free account: %v", err)
	}
	freeReloaded, _ := db.FindAccount("realfree@example.com")
	if freeReloaded.Status == "paid_disabled" || freeReloaded.Status == "blocked" {
		t.Fatalf("expected free account to stay active, got %q (%q)", freeReloaded.Status, freeReloaded.StatusReason)
	}

	// 4. Recovery when paidTier comes back.
	mode = "healthy_pro"
	if err := RefreshAccountQuota(proReloaded); err != nil {
		t.Fatalf("RefreshAccountQuota recovery: %v", err)
	}
	proRecovered, _ := db.FindAccount("expiredpro@example.com")
	if proRecovered.Status != "active" || proRecovered.StatusReason != "" {
		t.Fatalf("expected recovered pro status=active with empty reason, got %q (%q)", proRecovered.Status, proRecovered.StatusReason)
	}
}

func TestValidationRequiredAndAccountChooser(t *testing.T) {
	setupAPITestDB(t)
	saveAPIHooks(t)

	longValURL := "https://accounts.google.com/signin/continue?sarp=1&scc=1&plt=" + strings.Repeat("test-payload-", 20)
	mode := "validation_needed"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project":
			if mode == "validation_needed" {
				_, _ = w.Write([]byte(`{
					"ineligibleTiers": [{
						"reasonCode": "VALIDATION_REQUIRED",
						"reasonMessage": "Verify your account before continuing",
						"validationUrl": "` + longValURL + `"
					}]
				}`))
			} else {
				_, _ = w.Write([]byte(`{
					"cloudaicompanionProject":"proj-verified",
					"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},
					"currentTier":{"id":"free-tier","name":"Free"}
				}`))
			}
		case "/quota":
			if mode == "validation_needed" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Verification required","status":"PERMISSION_DENIED"}}`))
			} else {
				_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":1.0}}}}`))
			}
		}
	}))
	defer srv.Close()
	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	tok := &db.Token{
		AccessToken:     "tok-verify",
		RefreshToken:    "ref-verify",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	if err := db.UpsertAccount("verifyme@example.com", "VerifyMe", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	acc, _ := db.FindAccount("verifyme@example.com")

	// 1. CheckAccountEligibilityWithURL detects validation_required and preserves untruncated ValidationURL.
	st, rsn, valURL, err := CheckAccountEligibilityWithURL(acc)
	if err != nil {
		t.Fatalf("CheckAccountEligibilityWithURL error: %v", err)
	}
	if st != "validation_required" {
		t.Fatalf("status = %q, want validation_required (reason=%q)", st, rsn)
	}
	if valURL != longValURL {
		t.Fatalf("ValidationURL truncated/mismatch: got %q", valURL)
	}

	// 2. RefreshAccountQuota preserves validation_required + full URL even when /quota returns 403.
	if err := RefreshAccountQuota(acc); err == nil {
		t.Fatal("expected error when /quota returns 403 during validation_required")
	}
	reloaded, _ := db.FindAccount("verifyme@example.com")
	if reloaded.Status != "validation_required" {
		t.Fatalf("DB status = %q, want validation_required", reloaded.Status)
	}
	if reloaded.ValidationURL != longValURL {
		t.Fatalf("DB ValidationURL = %q, want full %q", reloaded.ValidationURL, longValURL)
	}

	// 3. BuildAccountChooserURL targets the exact email.
	chooser := BuildAccountChooserURL("verifyme@example.com", reloaded.ValidationURL)
	if !strings.HasPrefix(chooser, "https://accounts.google.com/AccountChooser?") ||
		!strings.Contains(chooser, "Email=verifyme%40example.com") ||
		!strings.Contains(chooser, "continue=") {
		t.Fatalf("unexpected AccountChooser URL: %s", chooser)
	}

	// 4. Recovery after user completes validation in browser.
	mode = "verified"
	if err := RefreshAccountQuota(reloaded); err != nil {
		t.Fatalf("RefreshAccountQuota recovery: %v", err)
	}
	recovered, _ := db.FindAccount("verifyme@example.com")
	if recovered.Status != "active" || recovered.ValidationURL != "" {
		t.Fatalf("expected active with cleared ValidationURL, got status=%q url=%q", recovered.Status, recovered.ValidationURL)
	}
}

func TestIncognitoBrowserRouting(t *testing.T) {
	saveAPIHooks(t)

	var normalCalled, incogCalled string
	browserOpenFn = func(u string) error {
		normalCalled = u
		return nil
	}
	browserIncognitoOpenFn = func(u string) error {
		incogCalled = u
		return nil
	}

	if err := OpenBrowserIncognitoURL("file:///C:/Windows/calc.exe"); err == nil {
		t.Fatal("expected non-http scheme rejection")
	}
	if err := OpenBrowserIncognitoURL("https://accounts.google.com/ServiceLogin"); err != nil {
		t.Fatalf("OpenBrowserIncognitoURL failed: %v", err)
	}
	if incogCalled == "" || normalCalled != "" {
		t.Fatalf("expected incognito opener only, got normal=%q incog=%q", normalCalled, incogCalled)
	}

	// Verify LoginInteractiveWithOptions with Incognito routes through browserIncognitoOpenFn.
	incogCalled = ""
	oauthTimeout = 60 * time.Millisecond
	_, _, _ = LoginInteractiveWithOptions(LoginOptions{LoginHint: "incog@example.com", Incognito: true}, nil)
	if !strings.Contains(incogCalled, "login_hint=incog%40example.com") {
		t.Fatalf("expected LoginInteractiveWithOptions to call incognito browser with login_hint, got %q", incogCalled)
	}
}

func TestClassifyCLIErrorAndBlockedPreservation(t *testing.T) {
	setupAPITestDB(t)
	saveAPIHooks(t)

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"suspended_tr", "Hesabın erişimi durduruldu, itiraz edebilirsiniz", "blocked"},
		{"suspended_en", "Account access has been suspended. You can appeal.", "blocked"},
		{"http_403", "HTTP 403 PERMISSION_DENIED", "blocked"},
		{"rate_429", "HTTP 429 Too Many Requests", "cooldown"},
		{"auth_401", "401 invalid_grant", "reauth_required"},
		{"verify_url", "VALIDATION_REQUIRED https://accounts.google.com/verify", "validation_required"},
	}
	for _, tc := range cases {
		st, _, _ := ClassifyCLIError(tc.raw)
		if st != tc.want {
			t.Errorf("%s: ClassifyCLIError(%q) = %q, want %q", tc.name, tc.raw, st, tc.want)
		}
	}

	// Hard suspension inside ineligibleTiers must be detected even if ProjectID/CurrentTierID are populated.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project":
			_, _ = w.Write([]byte(`{
				"cloudaicompanionProject":"proj-1",
				"currentTier":{"id":"free-tier","name":"Free"},
				"ineligibleTiers":[{"reasonCode":"ACCOUNT_SUSPENDED","reasonMessage":"Your account has been suspended"}]
			}`))
		case "/quota":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":1.0}}}}`))
		}
	}))
	defer srv.Close()
	urlProjectFn = func() string { return srv.URL + "/project" }
	urlQuotaFn = func() string { return srv.URL + "/quota" }

	tok := &db.Token{
		AccessToken:     "tok-susp",
		RefreshToken:    "ref-susp",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	}
	if err := db.UpsertAccount("susp@example.com", "Susp", "", tok, nil); err != nil {
		t.Fatal(err)
	}
	acc, _ := db.FindAccount("susp@example.com")
	if err := RefreshAccountQuota(acc); err != nil {
		t.Fatalf("RefreshAccountQuota: %v", err)
	}
	reloaded, _ := db.FindAccount("susp@example.com")
	if reloaded.Status != "blocked" {
		t.Fatalf("expected status=blocked even with ProjectID present, got %q", reloaded.Status)
	}

	// Transient API-level block recovers when healthy /project + /quota return;
	// explicit [prompt] / [manual] blocks stay preserved until probe/unblock.
	srvHealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project":
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-1","currentTier":{"id":"free-tier","name":"Free"}}`))
		case "/quota":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":1.0}}}}`))
		}
	}))
	defer srvHealthy.Close()
	urlProjectFn = func() string { return srvHealthy.URL + "/project" }
	urlQuotaFn = func() string { return srvHealthy.URL + "/quota" }

	if err := RefreshAccountQuota(reloaded); err != nil {
		t.Fatalf("RefreshAccountQuota healthy server: %v", err)
	}
	recoveredAPI, _ := db.FindAccount("susp@example.com")
	if recoveredAPI.Status != "active" {
		t.Fatalf("expected transient API block to recover on healthy /project+/quota, got %q", recoveredAPI.Status)
	}

	_ = db.UpdateAccountStatus("susp@example.com", "blocked", "[prompt] Hesap askıya alındı")
	promptBlocked, _ := db.FindAccount("susp@example.com")
	if err := RefreshAccountQuota(promptBlocked); err != nil {
		t.Fatalf("RefreshAccountQuota prompt-blocked: %v", err)
	}
	stillBlocked, _ := db.FindAccount("susp@example.com")
	if stillBlocked.Status != "blocked" {
		t.Fatalf("expected RefreshAccountQuota to preserve [prompt] blocked status, got %q", stillBlocked.Status)
	}
}
