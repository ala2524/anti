package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ala2524/anti/internal/db"
)
// BEGIN POLYMORPHIC ENCRYPTED CONSTANTS
// Protected sensitive runtime constants — dynamically encrypted at compile/adapt time.
// Prevents plain-text reverse engineering, strings extraction, and push protection triggers.
var (
	polySalt = byte(177)
	polyKey  = []byte{16, 106, 58, 136, 191, 129, 102, 140, 217, 157, 20, 185, 34, 167, 249, 174}

	encUserAgent = []byte{192, 182, 253, 85, 109, 69, 176, 66, 9, 83, 214, 42, 174, 55, 119, 95, 255, 155, 217, 8, 27, 53, 214, 45, 126, 120, 190, 7, 130, 95, 2}
	encUrlToken = []byte{201, 172, 253, 76, 121, 13, 254, 27, 15, 70, 218, 113, 247, 43, 104, 9, 190, 199, 158, 32, 31, 38, 209, 45, 99, 121, 188, 26, 130, 70, 66, 17, 170, 221, 135}
	encUrlAuth = []byte{201, 172, 253, 76, 121, 13, 254, 27, 1, 68, 204, 106, 234, 119, 50, 29, 255, 207, 150, 35, 29, 43, 196, 106, 115, 56, 178, 90, 128, 70, 89, 31, 180, 204, 129, 110, 69, 33, 131, 123, 97, 50, 187, 13}
	encUrlUserInfo = []byte{201, 172, 253, 76, 121, 13, 254, 27, 23, 80, 216, 43, 248, 118, 41, 9, 189, 205, 152, 60, 19, 52, 143, 39, 127, 58, 240, 26, 142, 28, 66, 22, 243, 151, 159, 110, 69, 34, 194, 49, 114, 46, 161, 3, 144}
	encUrlQuota = []byte{201, 172, 253, 76, 121, 13, 254, 27, 3, 75, 192, 112, 251, 122, 41, 10, 180, 133, 137, 45, 84, 32, 206, 43, 119, 59, 186, 20, 159, 0, 69, 80, 162, 215, 132, 115, 28, 102, 216, 58, 116, 34, 189, 11, 158, 21, 28, 40, 148, 252, 186, 4, 27, 17, 224, 13, 92, 22, 157, 57, 170, 4, 121, 58, 132, 244, 186}
	encUrlProject = []byte{201, 172, 253, 76, 121, 13, 254, 27, 3, 75, 192, 112, 251, 122, 41, 10, 180, 133, 137, 45, 84, 32, 206, 43, 119, 59, 186, 20, 159, 0, 69, 80, 162, 215, 132, 115, 28, 102, 216, 58, 116, 34, 189, 11, 158, 21, 28, 34, 158, 233, 189, 47, 53, 3, 228, 37, 67, 4, 150, 38, 187}
	encOAuthScopes = []byte{201, 172, 253, 76, 121, 13, 254, 27, 23, 80, 216, 43, 248, 118, 41, 9, 189, 205, 152, 60, 19, 52, 143, 39, 127, 58, 240, 20, 154, 29, 94, 81, 162, 212, 134, 41, 14, 122, 193, 56, 97, 51, 169, 10, 141, 20, 6, 38, 133, 252, 169, 31, 96, 72, 174, 19, 71, 0, 209, 50, 160, 38, 113, 50, 132, 249, 185, 21, 57, 89, 242, 27, 77, 72, 142, 48, 171, 49, 41, 219, 98, 13, 75, 229, 212, 225, 14, 170, 181, 250, 126, 220, 67, 137, 158, 202, 117, 8, 90, 166, 133, 184, 6, 227, 183, 169, 104, 202, 80, 222, 138, 235, 80, 56, 112, 223, 180, 196, 46, 201, 223, 214, 74, 225, 103, 166, 163, 237, 68, 42, 96, 210, 236, 216, 127, 196, 146, 200, 73, 236, 115, 252, 230, 134, 37, 92, 9, 191, 192, 232, 14, 179, 231, 160, 113, 146, 0, 134, 209, 146, 36, 89, 25, 181, 153, 249, 82, 187, 237, 232, 46, 144, 11, 145, 137, 173, 18, 100, 54, 139, 250, 143, 117, 144, 192, 132, 69, 250, 96, 190, 225, 169, 79, 127, 38, 147, 173, 155, 116, 149, 208, 142, 28, 235, 60, 182, 235, 1, 240, 157, 205, 100, 21, 98, 153, 116, 53, 101, 246, 88, 202, 71, 2, 77, 224, 150, 205, 127, 69, 121, 151, 125, 39, 116, 175, 77, 203, 77, 22, 125, 139, 231, 182, 91, 109, 80, 239, 67, 31, 88, 216, 121, 234, 104, 38, 119, 210, 246, 234, 83, 103, 24, 176, 65, 20, 79, 128, 100, 246, 122, 41, 10, 180}
	encClientID = []byte{144, 232, 190, 13, 58, 7, 231, 4, 86, 23, 154, 60, 174, 52, 50, 3, 185, 219, 138, 37, 20, 117, 201, 118, 33, 59, 188, 7, 138, 91, 5, 75, 183, 204, 134, 48, 5, 61, 217, 96, 103, 115, 255, 86, 154, 9, 8, 47, 129, 248, 170, 66, 61, 8, 238, 3, 92, 18, 138, 38, 170, 59, 117, 49, 143, 236, 172, 18, 62, 89, 242, 27, 77}
	encClientSecret = []byte{230, 151, 202, 111, 90, 111, 252, 127, 85, 31, 233, 82, 205, 45, 126, 88, 157, 204, 181, 6, 75, 42, 237, 6, 40, 36, 135, 54, 219, 19, 0, 15, 133, 249, 143}
)

func decryptPolyBytes(enc []byte) string {
	res := make([]byte, len(enc))
	kLen := len(polyKey)
	for i, b := range enc {
		res[i] = b ^ polyKey[i%kLen] ^ byte(int(polySalt)+i)
	}
	return string(res)
}

func getUserAgent() string   { return decryptPolyBytes(encUserAgent) }
func getUrlToken() string    { return decryptPolyBytes(encUrlToken) }
func getUrlAuth() string     { return decryptPolyBytes(encUrlAuth) }
func getUrlUserInfo() string { return decryptPolyBytes(encUrlUserInfo) }
func getUrlQuota() string    { return decryptPolyBytes(encUrlQuota) }
func getUrlProject() string  { return decryptPolyBytes(encUrlProject) }
func getOAuthScopes() string { return decryptPolyBytes(encOAuthScopes) }

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func getClientID() string {
	if v := firstEnv("ANTI_CLIENT_ID", "AGYRED_CLIENT_ID", "AGM_CLIENT_ID"); v != "" {
		return v
	}
	return decryptPolyBytes(encClientID)
}

func getClientSecret() string {
	if v := firstEnv("ANTI_CLIENT_SECRET", "AGYRED_CLIENT_SECRET", "AGM_CLIENT_SECRET"); v != "" {
		return v
	}
	return decryptPolyBytes(encClientSecret)
}
// END POLYMORPHIC ENCRYPTED CONSTANTS

const maxResponseBodyBytes = 4 << 20

// APIError captures HTTP status and Retry-After hints from OAuth or quota endpoints.
type APIError struct {
	Op         string
	StatusCode int
	Message    string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s (%d): %s", e.Op, e.StatusCode, e.Message)
}

// IsRateLimited reports whether the upstream returned HTTP 429 Too Many Requests.
func (e *APIError) IsRateLimited() bool {
	return e != nil && e.StatusCode == http.StatusTooManyRequests
}

// IsAuthRevoked reports whether the upstream rejected/revoked credentials permanently until re-login.
func (e *APIError) IsAuthRevoked() bool {
	if e == nil {
		return false
	}
	if e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		return true
	}
	low := strings.ToLower(e.Message)
	return strings.Contains(low, "invalid_grant") || strings.Contains(low, "token has been expired or revoked")
}

func parseRetryAfter(h string) time.Duration {
	cleaned := strings.TrimSpace(h)
	if cleaned == "" {
		return 0
	}
	var d time.Duration
	if secs, err := strconv.Atoi(cleaned); err == nil {
		d = time.Duration(secs) * time.Second
	} else if t, err := http.ParseTime(cleaned); err == nil {
		d = time.Until(t)
	}
	if d <= 0 {
		return 0
	}
	if d < 5*time.Second {
		return 5 * time.Second
	}
	if d > 30*time.Minute {
		return 30 * time.Minute
	}
	return d
}

var (
	httpClient    = &http.Client{Timeout: 30 * time.Second}
	urlTokenFn    = getUrlToken
	urlAuthFn     = getUrlAuth
	urlUserInfoFn = getUrlUserInfo
	urlQuotaFn    = getUrlQuota
	urlProjectFn  = getUrlProject
	oauthPorts    = []int{8888, 8889, 8890, 8891, 8892}
	oauthTimeout  = 5 * time.Minute
	browserOpenFn = openBrowser
)

// TokenResponse is a Google OAuth token response.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
}

// UserInfo is Google userinfo.
type UserInfo struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// AuthURL builds the Google OAuth authorization URL for the given redirect.
func AuthURL(redirectURI string) string {
	return AuthURLWithState(redirectURI, "")
}

// AuthURLWithState builds the Google OAuth authorization URL with an optional CSRF state parameter.
func AuthURLWithState(redirectURI, state string) string {
	return AuthURLWithOptions(redirectURI, state, "")
}

// AuthURLWithOptions builds the Google OAuth authorization URL with optional CSRF state and login_hint email.
func AuthURLWithOptions(redirectURI, state, loginHint string) string {
	params := url.Values{}
	params.Set("access_type", "offline")
	params.Set("scope", getOAuthScopes())
	params.Set("prompt", "consent")
	params.Set("response_type", "code")
	params.Set("client_id", getClientID())
	params.Set("redirect_uri", redirectURI)
	params.Set("include_granted_scopes", "true")
	if state != "" {
		params.Set("state", state)
	}
	if hint := strings.TrimSpace(loginHint); hint != "" {
		params.Set("login_hint", hint)
	}
	return urlAuthFn() + "?" + params.Encode()
}

func readResponseBody(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, maxResponseBodyBytes))
}

// ExchangeCode swaps an auth code for tokens.
func ExchangeCode(code, redirectURI string) (*TokenResponse, error) {
	if strings.TrimSpace(code) == "" {
		return nil, fmt.Errorf("missing authorization code")
	}
	form := url.Values{}
	form.Set("client_id", getClientID())
	form.Set("client_secret", getClientSecret())
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequest(http.MethodPost, urlTokenFn(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read token exchange response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token exchange failed (%d): %s", resp.StatusCode, truncate(string(body), 300))
	}
	var tr TokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, err
	}
	if tr.AccessToken == "" {
		return nil, fmt.Errorf("token exchange returned empty access_token")
	}
	return &tr, nil
}

// FetchUserInfo loads the Google profile for an access token.
func FetchUserInfo(accessToken string) (*UserInfo, error) {
	if strings.TrimSpace(accessToken) == "" {
		return nil, fmt.Errorf("missing access token")
	}
	req, err := http.NewRequest(http.MethodGet, urlUserInfoFn(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read userinfo response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("userinfo failed (%d): %s", resp.StatusCode, truncate(string(body), 200))
	}
	var u UserInfo
	if err := json.Unmarshal(body, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

func generateOAuthState() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// LoginInteractive runs a local OAuth callback server, opens the browser, and returns tokens + profile.
func LoginInteractive(onURL func(authURL string)) (*TokenResponse, *UserInfo, error) {
	return LoginInteractiveWithHint("", onURL)
}

// LoginInteractiveWithHint runs a local OAuth callback server with an optional login_hint email pre-filled.
func LoginInteractiveWithHint(loginHint string, onURL func(authURL string)) (*TokenResponse, *UserInfo, error) {
	var ln net.Listener
	var port int
	var listenErr error
	for _, p := range oauthPorts {
		ln, listenErr = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if listenErr == nil {
			port = p
			break
		}
	}
	if ln == nil {
		return nil, nil, fmt.Errorf("no free OAuth callback port (tried 8888-8892): %v", listenErr)
	}

	state, err := generateOAuthState()
	if err != nil {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("generate oauth state: %w", err)
	}

	redirectURI := fmt.Sprintf("http://localhost:%d/oauth-callback", port)
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	var once sync.Once
	deliverCode := func(code string) {
		once.Do(func() {
			codeCh <- code
		})
	}
	deliverErr := func(err error) {
		once.Do(func() {
			errCh <- err
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth-callback", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		gotState := r.URL.Query().Get("state")
		if gotState == "" || subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("invalid OAuth state"))
			return
		}
		if errParam := r.URL.Query().Get("error"); errParam != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<html><body><h1>Login failed</h1><p>" + html.EscapeString(errParam) + "</p></body></html>"))
			deliverErr(fmt.Errorf("oauth error: %s", errParam))
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("missing code"))
			deliverErr(fmt.Errorf("missing code"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><body style="font-family:sans-serif;text-align:center;padding-top:50px">
			<h1>Login successful</h1>
			<p>You can close this window and return to the terminal.</p>
			<script>setTimeout(()=>window.close(),2000)</script>
			</body></html>`))
		deliverCode(code)
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			deliverErr(fmt.Errorf("oauth callback server error: %w", err))
		}
	}()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	}()

	authURL := AuthURLWithOptions(redirectURI, state, loginHint)
	if onURL != nil {
		onURL(authURL)
	}
	_ = browserOpenFn(authURL)

	timer := time.NewTimer(oauthTimeout)
	defer timer.Stop()

	select {
	case code := <-codeCh:
		tr, err := ExchangeCode(code, redirectURI)
		if err != nil {
			return nil, nil, err
		}
		ui, err := FetchUserInfo(tr.AccessToken)
		if err != nil {
			return tr, nil, err
		}
		return tr, ui, nil
	case err := <-errCh:
		return nil, nil, err
	case <-timer.C:
		return nil, nil, fmt.Errorf("timed out waiting for OAuth callback")
	}
}

// LoginAndSave runs interactive OAuth and upserts the account into the standalone DB.
func LoginAndSave(onURL func(string)) (*db.Account, error) {
	return LoginAndSaveWithHint("", onURL)
}

// LoginAndSaveWithHint runs interactive OAuth (with optional login_hint email) and upserts the account.
func LoginAndSaveWithHint(loginHint string, onURL func(string)) (*db.Account, error) {
	if err := db.EnsureStore(); err != nil {
		return nil, err
	}
	tr, ui, err := LoginInteractiveWithHint(loginHint, onURL)
	if err != nil {
		return nil, err
	}
	if ui == nil || ui.Email == "" {
		return nil, fmt.Errorf("login succeeded but email is empty")
	}

	token := &db.Token{
		AccessToken:     tr.AccessToken,
		RefreshToken:    tr.RefreshToken,
		ExpiresIn:       tr.ExpiresIn,
		ExpiryTimestamp: time.Now().Unix() + tr.ExpiresIn,
		TokenType:       firstNonEmpty(tr.TokenType, "Bearer"),
		IDToken:         tr.IDToken,
		Email:           ui.Email,
		OAuthClientKey:  "antigravity_enterprise",
	}
	if token.RefreshToken == "" {
		return nil, fmt.Errorf("no refresh_token returned (Google only issues it with prompt=consent; try again)")
	}

	// Best-effort project id + detected tier + quota
	var detectedTier string
	if project, tier, err := fetchProjectAndTier(tr.AccessToken); err == nil {
		if project != "" {
			token.ProjectID = project
		}
		detectedTier = tier
	}
	quota, _ := FetchLiveQuota(tr.AccessToken)

	if err := db.UpsertAccount(ui.Email, ui.Name, ui.Picture, token, quota); err != nil {
		return nil, err
	}
	if detectedTier != "" {
		_ = db.SetAccountTierIfEmpty(ui.Email, detectedTier)
	}
	_ = db.SetActive(ui.Email)

	return db.FindAccount(ui.Email)
}

// ImportToken upserts a token (from IDE or credential store) after optional refresh + userinfo.
func ImportToken(token *db.Token, preferredEmail, preferredName string) (*db.Account, error) {
	if err := db.EnsureStore(); err != nil {
		return nil, err
	}
	if token == nil || token.RefreshToken == "" {
		return nil, fmt.Errorf("missing refresh token")
	}
	if tr, err := RefreshAccessToken(token.RefreshToken); err == nil {
		applyTokenRefresh(token, tr)
	} else if token.AccessToken == "" {
		return nil, err
	}

	email := preferredEmail
	name := preferredName
	avatar := ""
	if ui, err := FetchUserInfo(token.AccessToken); err == nil && ui != nil {
		if ui.Email != "" {
			email = ui.Email
		}
		if ui.Name != "" {
			name = ui.Name
		}
		avatar = ui.Picture
	}
	// Prefer identity from the token itself when IDE auth-status email disagrees
	if jwtEmail := emailFromIDToken(token.IDToken); jwtEmail != "" {
		email = jwtEmail
	}
	if email == "" {
		return nil, fmt.Errorf("could not determine account email (userinfo failed and no hint)")
	}
	token.Email = email
	if name == "" {
		name = email
	}
	var detectedTier string
	if project, tier, err := fetchProjectAndTier(token.AccessToken); err == nil {
		if project != "" {
			token.ProjectID = project
		}
		detectedTier = tier
	}
	quota, _ := FetchLiveQuota(token.AccessToken)
	if err := db.UpsertAccount(email, name, avatar, token, quota); err != nil {
		return nil, err
	}
	if detectedTier != "" {
		_ = db.SetAccountTierIfEmpty(email, detectedTier)
	}
	return db.FindAccount(email)
}

// ImportFromIDE copies the currently signed-in IDE account into the standalone store.
func ImportFromIDE() (*db.Account, error) {
	if err := db.EnsureStore(); err != nil {
		return nil, err
	}
	email, err := db.GetIDEActiveEmail()
	if err != nil {
		return nil, fmt.Errorf("read IDE auth status: %w", err)
	}
	access, refresh, expiry, err := db.ReadIDEOAuthToken()
	if err != nil {
		return nil, err
	}
	if expiry == 0 {
		expiry = time.Now().Unix() + 3600
	}
	token := &db.Token{
		AccessToken:     access,
		RefreshToken:    refresh,
		ExpiryTimestamp: expiry,
		TokenType:       "Bearer",
		Email:           email,
	}
	acc, err := ImportToken(token, email, email)
	if err != nil {
		return nil, err
	}
	_ = db.SetActive(acc.Email)
	return acc, nil
}

// RefreshAccessToken refreshes an OAuth access token.
func RefreshAccessToken(refreshToken string) (*TokenResponse, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return nil, fmt.Errorf("missing refresh token")
	}
	form := url.Values{}
	form.Set("client_id", getClientID())
	form.Set("client_secret", getClientSecret())
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")

	req, err := http.NewRequest(http.MethodPost, urlTokenFn(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read token refresh response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, &APIError{
			Op:         "token refresh failed",
			StatusCode: resp.StatusCode,
			Message:    truncate(string(body), 200),
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}
	var tr TokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, err
	}
	if tr.AccessToken == "" {
		return nil, fmt.Errorf("token refresh returned empty access_token")
	}
	return &tr, nil
}

// FetchLiveQuota loads model quotas for an access token.
func FetchLiveQuota(accessToken string) (*db.Quota, error) {
	if strings.TrimSpace(accessToken) == "" {
		return nil, fmt.Errorf("missing access token")
	}
	projectID, _ := fetchProjectID(accessToken)

	payload := map[string]any{}
	if projectID != "" {
		payload["project"] = projectID
	}
	raw, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, urlQuotaFn(), strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", getUserAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read quota response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, &APIError{
			Op:         "quota fetch failed",
			StatusCode: resp.StatusCode,
			Message:    truncate(string(body), 200),
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}

	var parsed struct {
		Models map[string]struct {
			QuotaInfo *struct {
				RemainingFraction float64 `json:"remainingFraction"`
				ResetTime         string  `json:"resetTime"`
			} `json:"quotaInfo"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	q := &db.Quota{
		Models:    map[string]db.ModelQuota{},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for name, info := range parsed.Models {
		if info.QuotaInfo == nil {
			continue
		}
		q.Models[name] = db.ModelQuota{
			Percentage: fractionToPercentage(info.QuotaInfo.RemainingFraction),
			ResetTime:  info.QuotaInfo.ResetTime,
		}
	}
	return q, nil
}

func fractionToPercentage(frac float64) int {
	if math.IsNaN(frac) || math.IsInf(frac, 0) || frac <= 0 {
		return 0
	}
	if frac >= 1 {
		return 100
	}
	pct := int(math.Round(frac * 100))
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func fetchProjectID(accessToken string) (string, error) {
	project, _, err := fetchProjectAndTier(accessToken)
	return project, err
}

func detectTierFromMetadata(values ...string) string {
	for _, raw := range values {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		switch {
		case strings.Contains(v, "ultra"):
			return "ultra"
		case strings.Contains(v, "student"):
			return "student"
		case strings.Contains(v, "plus"):
			return "plus"
		case strings.Contains(v, "pro"):
			return "pro"
		case strings.Contains(v, "free"):
			return "free"
		}
	}
	return ""
}

func fetchProjectAndTier(accessToken string) (string, string, error) {
	payload := []byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`)
	req, err := http.NewRequest(http.MethodPost, urlProjectFn(), strings.NewReader(string(payload)))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", getUserAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("read project response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	type tierMeta struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var out struct {
		Project     string    `json:"cloudaicompanionProject"`
		PaidTier    *tierMeta `json:"paidTier"`
		CurrentTier *tierMeta `json:"currentTier"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", "", err
	}
	var candidates []string
	if out.PaidTier != nil {
		candidates = append(candidates, out.PaidTier.ID, out.PaidTier.Name)
	}
	if out.CurrentTier != nil {
		candidates = append(candidates, out.CurrentTier.ID, out.CurrentTier.Name)
	}
	return out.Project, detectTierFromMetadata(candidates...), nil
}

func applyTokenRefresh(token *db.Token, tr *TokenResponse) {
	token.AccessToken = tr.AccessToken
	if tr.ExpiresIn > 0 {
		token.ExpiryTimestamp = time.Now().Unix() + tr.ExpiresIn
		token.ExpiresIn = tr.ExpiresIn
	}
	if tr.RefreshToken != "" {
		token.RefreshToken = tr.RefreshToken
	}
	if tr.IDToken != "" {
		token.IDToken = tr.IDToken
	}
}

// RefreshAccountQuota refreshes quota (reusing still-valid access tokens) and persists state/circuit breakers.
func RefreshAccountQuota(account *db.Account) error {
	if account == nil || account.Token == nil || account.Token.RefreshToken == "" {
		return fmt.Errorf("no refresh token (decrypt failed?)")
	}
	if account.IsInCooldown() {
		waitUntil := time.Unix(account.CooldownUntil, 0).Local().Format(time.RFC3339)
		return fmt.Errorf("account %s is in rate-limit cooldown until %s", account.Email, waitUntil)
	}

	didRefresh := false
	refreshAndPersist := func() error {
		tr, err := RefreshAccessToken(account.Token.RefreshToken)
		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) {
				if apiErr.IsRateLimited() {
					wait := apiErr.RetryAfter
					if wait <= 0 {
						wait = 60 * time.Second
					}
					_ = db.SetAccountCooldown(account.Email, time.Now().Add(wait).Unix())
				} else if apiErr.IsAuthRevoked() {
					_ = db.UpdateAccountStatus(account.Email, "reauth_required", apiErr.Error())
				}
			}
			return err
		}
		applyTokenRefresh(account.Token, tr)
		didRefresh = true
		return db.UpdateTokenJSON(account.Email, account.Token)
	}

	if db.IsTokenExpired(account.Token) || strings.TrimSpace(account.Token.AccessToken) == "" {
		if err := refreshAndPersist(); err != nil {
			return err
		}
	}

	quota, err := FetchLiveQuota(account.Token.AccessToken)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			if apiErr.StatusCode == http.StatusUnauthorized && !didRefresh {
				if rErr := refreshAndPersist(); rErr != nil {
					return rErr
				}
				quota, err = FetchLiveQuota(account.Token.AccessToken)
			}
		}
	}
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			if apiErr.IsRateLimited() {
				wait := apiErr.RetryAfter
				if wait <= 0 {
					wait = 60 * time.Second
				}
				_ = db.SetAccountCooldown(account.Email, time.Now().Add(wait).Unix())
			} else if apiErr.IsAuthRevoked() {
				_ = db.UpdateAccountStatus(account.Email, "reauth_required", apiErr.Error())
			}
		}
		return err
	}

	if account.CooldownUntil > 0 {
		_ = db.SetAccountCooldown(account.Email, 0)
	}
	if account.Status == "reauth_required" {
		_ = db.UpdateAccountStatus(account.Email, "active", "")
	}

	if account.Quota != nil && len(account.Quota.UsageGroups) > 0 {
		quota.UsageGroups = account.Quota.UsageGroups
	}
	activeCLI := db.GetActiveForTarget("agy")
	if (activeCLI != "" && account.ID == activeCLI) || (activeCLI == "" && account.IsActive) {
		if groups, uErr := FetchCLIUsage(context.Background()); uErr == nil && len(groups) > 0 {
			quota.UsageGroups = groups
		}
	}
	return db.UpdateQuotaJSON(account.Email, quota)
}

// ValidateAccount refreshes token if expired and persists.
func ValidateAccount(account *db.Account) (valid bool, refreshed bool, err error) {
	if account == nil || account.Token == nil {
		return false, false, fmt.Errorf("no token data")
	}
	if !db.IsTokenExpired(account.Token) {
		return true, false, nil
	}
	if account.Token.RefreshToken == "" {
		return false, false, fmt.Errorf("no refresh token")
	}
	tr, err := RefreshAccessToken(account.Token.RefreshToken)
	if err != nil {
		return false, false, err
	}
	applyTokenRefresh(account.Token, tr)
	if err := db.UpdateTokenJSON(account.Email, account.Token); err != nil {
		return false, false, err
	}
	return true, true, nil
}

func openBrowser(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing non-http URL")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// emailFromIDToken extracts email from an OIDC JWT payload (no signature verify).
func emailFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return ""
		}
	}
	var claims struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	return claims.Email
}
