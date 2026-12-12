package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ala2524/anti/internal/browser"
	"github.com/ala2524/anti/internal/db"
)

const (
	codexClientID     = "app_EMoamEEZ73f0CkXaXp7hrann"
	codexCallbackPort = 1455
	codexCallbackPath = "/auth/callback"
	codexScope        = "openid profile email offline_access"
)

var (
	codexAuthorizeURLFn = func() string { return "https://auth.openai.com/oauth/authorize" }
	codexTokenURLFn     = func() string { return "https://auth.openai.com/oauth/token" }
	codexOpenBrowserFn  = browser.OpenURLWithTarget
)

// CodexLoginOptions configures interactive PKCE browser OAuth for OpenAI Codex.
type CodexLoginOptions struct {
	Email         string
	WorkspaceID   string
	Browser       string
	ProfileDir    string
	Incognito     bool
	NoBrowserOpen bool
	Timeout       time.Duration
}

// CodexAccountClaims holds identity & workspace metadata extracted from OpenAI id_token / access_token JWTs.
type CodexAccountClaims struct {
	Email            string
	ChatGPTAccountID string
	PlanType         string
	Workspaces       []db.WorkspaceInfo
}

// GeneratePKCE creates a cryptographically random PKCE verifier, S256 challenge, and OAuth state token.
func GeneratePKCE() (verifier, challenge, state string, err error) {
	vBytes := make([]byte, 32)
	if _, err := rand.Read(vBytes); err != nil {
		return "", "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(vBytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])

	sBytes := make([]byte, 16)
	if _, err := rand.Read(sBytes); err != nil {
		return "", "", "", err
	}
	state = hex.EncodeToString(sBytes)
	return verifier, challenge, state, nil
}

// DecodeJWTPayload decodes the JSON payload of a JWT without signature verification (claims inspection only).
func DecodeJWTPayload(token string) map[string]any {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(payload, &out) != nil {
		return nil
	}
	return out
}

// ExtractCodexClaims extracts email, active ChatGPT workspace ID, plan type, and organization list from OpenAI JWTs.
func ExtractCodexClaims(idToken, accessToken string) CodexAccountClaims {
	var claims CodexAccountClaims
	seenWS := map[string]int{}

	addWorkspace := func(ws db.WorkspaceInfo) {
		ws.ID = strings.TrimSpace(ws.ID)
		if ws.ID == "" {
			return
		}
		if idx, exists := seenWS[ws.ID]; exists {
			if claims.Workspaces[idx].Name == "" && ws.Name != "" {
				claims.Workspaces[idx].Name = ws.Name
			}
			if claims.Workspaces[idx].Role == "" && ws.Role != "" {
				claims.Workspaces[idx].Role = ws.Role
			}
			if claims.Workspaces[idx].PlanType == "" && ws.PlanType != "" {
				claims.Workspaces[idx].PlanType = ws.PlanType
			}
			if ws.IsDefault {
				claims.Workspaces[idx].IsDefault = true
			}
			return
		}
		seenWS[ws.ID] = len(claims.Workspaces)
		claims.Workspaces = append(claims.Workspaces, ws)
	}

	inspect := func(tok string) {
		m := DecodeJWTPayload(tok)
		if m == nil {
			return
		}
		if claims.Email == "" {
			if e, ok := m["email"].(string); ok && strings.TrimSpace(e) != "" {
				claims.Email = strings.TrimSpace(e)
			}
		}
		if authMap, ok := m["https://api.openai.com/auth"].(map[string]any); ok {
			if claims.ChatGPTAccountID == "" {
				if id, ok := authMap["chatgpt_account_id"].(string); ok && strings.TrimSpace(id) != "" {
					claims.ChatGPTAccountID = strings.TrimSpace(id)
				}
			}
			if claims.PlanType == "" {
				if pt, ok := authMap["chatgpt_plan_type"].(string); ok && strings.TrimSpace(pt) != "" {
					claims.PlanType = strings.ToLower(strings.TrimSpace(pt))
				}
			}
			if orgs, ok := authMap["organizations"].([]any); ok {
				for _, rawOrg := range orgs {
					org, ok := rawOrg.(map[string]any)
					if !ok {
						continue
					}
					id, _ := org["id"].(string)
					title, _ := org["title"].(string)
					if title == "" {
						title, _ = org["name"].(string)
					}
					role, _ := org["role"].(string)
					isDef, _ := org["is_default"].(bool)
					addWorkspace(db.WorkspaceInfo{
						ID:        id,
						Name:      strings.TrimSpace(title),
						Role:      strings.TrimSpace(role),
						IsDefault: isDef,
						Enabled:   true,
					})
				}
			}
		}
		if claims.ChatGPTAccountID == "" {
			if id, ok := m["account_id"].(string); ok && strings.TrimSpace(id) != "" {
				claims.ChatGPTAccountID = strings.TrimSpace(id)
			}
		}
		if claims.PlanType == "" {
			if pt, ok := m["plan_type"].(string); ok && strings.TrimSpace(pt) != "" {
				claims.PlanType = strings.ToLower(strings.TrimSpace(pt))
			}
		}
	}

	inspect(idToken)
	inspect(accessToken)

	if claims.ChatGPTAccountID != "" {
		addWorkspace(db.WorkspaceInfo{
			ID:        claims.ChatGPTAccountID,
			Name:      defaultWorkspaceLabel(claims.PlanType, claims.Workspaces),
			PlanType:  claims.PlanType,
			IsDefault: len(claims.Workspaces) == 0,
			Enabled:   true,
		})
	} else if len(claims.Workspaces) > 0 {
		claims.ChatGPTAccountID = claims.Workspaces[0].ID
		for _, ws := range claims.Workspaces {
			if ws.IsDefault {
				claims.ChatGPTAccountID = ws.ID
				break
			}
		}
	}

	return claims
}

func defaultWorkspaceLabel(planType string, existing []db.WorkspaceInfo) string {
	for _, ws := range existing {
		if ws.Name != "" {
			return ws.Name
		}
	}
	if planType != "" {
		return "Personal (" + strings.ToUpper(planType[:1]) + planType[1:] + ")"
	}
	return "Default Workspace"
}

// BuildCodexAuthorizeURL constructs the OpenAI PKCE authorization URL.
func BuildCodexAuthorizeURL(redirectURI, state, codeChallenge, loginHint string) string {
	v := url.Values{}
	v.Set("response_type", "code")
	v.Set("client_id", codexClientID)
	v.Set("redirect_uri", redirectURI)
	v.Set("scope", codexScope)
	v.Set("code_challenge", codeChallenge)
	v.Set("code_challenge_method", "S256")
	v.Set("id_token_add_organizations", "true")
	v.Set("codex_cli_simplified_flow", "true")
	v.Set("originator", "codex_cli_rs")
	v.Set("state", state)
	if hint := strings.TrimSpace(loginHint); hint != "" {
		v.Set("login_hint", hint)
	}
	return codexAuthorizeURLFn() + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}

// LoginCodexOAuth runs the browser PKCE OAuth flow on localhost:1455, exchanges the code,
// extracts workspace/plan claims, fetches initial usage, and saves an encrypted provider connection.
func LoginCodexOAuth(ctx context.Context, opts CodexLoginOptions, logOut io.Writer) (*db.ProviderConnection, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Minute
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", codexCallbackPort))
	if err != nil {
		return nil, fmt.Errorf("Codex OAuth callback portu (%d) meşgul — çalışan bir Codex/proxy varsa kapatıp tekrar deneyin: %w", codexCallbackPort, err)
	}
	defer ln.Close()

	redirectURI := fmt.Sprintf("http://localhost:%d%s", codexCallbackPort, codexCallbackPath)
	verifier, challenge, state, err := GeneratePKCE()
	if err != nil {
		return nil, fmt.Errorf("generate PKCE: %w", err)
	}
	authURL := BuildCodexAuthorizeURL(redirectURI, state, challenge, opts.Email)

	type cbResult struct {
		code string
		err  error
	}
	resCh := make(chan cbResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc(codexCallbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errMsg := q.Get("error"); errMsg != "" {
			desc := q.Get("error_description")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<html><body><h3>Codex OAuth hatası</h3><p>%s</p></body></html>", html.EscapeString(errMsg+" "+desc))
			select {
			case resCh <- cbResult{err: fmt.Errorf("oauth error: %s (%s)", errMsg, desc)}:
			default:
			}
			return
		}
		gotState := q.Get("state")
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "Invalid OAuth state")
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "Missing authorization code")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><body style="font-family:system-ui;padding:32px;background:#0b1116;color:#e6edf3"><h2>Codex OAuth Başarılı</h2><p>Bu pencereyi kapatıp anti / anti-gui uygulamasına dönebilirsiniz.</p></body></html>`)
		select {
		case resCh <- cbResult{code: code}:
		default:
		}
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	if logOut != nil {
		_, _ = fmt.Fprintf(logOut, "Codex OAuth URL (localhost:%d):\n%s\n\n", codexCallbackPort, authURL)
	}
	if !opts.NoBrowserOpen {
		openOpts := browser.OpenOptions{
			Browser:        opts.Browser,
			ProfileDir:     opts.ProfileDir,
			AutoMatchEmail: opts.Email,
			Incognito:      opts.Incognito,
		}
		if err := codexOpenBrowserFn(authURL, openOpts); err != nil && logOut != nil {
			_, _ = fmt.Fprintf(logOut, "Tarayıcı otomatik açılamadı (%v); yukarıdaki bağlantıyı manuel açın.\n", err)
		}
	}

	timer := time.NewTimer(opts.Timeout)
	defer timer.Stop()

	var code string
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, fmt.Errorf("Codex OAuth zaman aşımı (%s)", opts.Timeout)
	case res := <-resCh:
		if res.err != nil {
			return nil, res.err
		}
		code = res.code
	}

	tokResp, err := exchangeCodexAuthCode(ctx, code, redirectURI, verifier)
	if err != nil {
		return nil, err
	}
	return saveCodexTokenConnection(ctx, tokResp, opts.Email, opts.WorkspaceID)
}

type codexTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

func exchangeCodexAuthCode(ctx context.Context, code, redirectURI, verifier string) (*codexTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", codexClientID)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexTokenURLFn(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, msg := extractUpstreamErrorMessage(body, resp.StatusCode)
		return nil, fmt.Errorf("Codex token değişimi başarısız (%d): %s", resp.StatusCode, msg)
	}
	var out codexTokenResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse codex token response: %w", err)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return nil, fmt.Errorf("Codex token yanıtında access_token boş")
	}
	return &out, nil
}

func saveCodexTokenConnection(ctx context.Context, tok *codexTokenResponse, fallbackEmail, preferredWS string) (*db.ProviderConnection, error) {
	claims := ExtractCodexClaims(tok.IDToken, tok.AccessToken)
	email := claims.Email
	if email == "" {
		email = strings.TrimSpace(fallbackEmail)
	}
	wsID := strings.TrimSpace(preferredWS)
	if wsID == "" {
		wsID = claims.ChatGPTAccountID
	}
	wsName := ""
	for _, ws := range claims.Workspaces {
		if ws.ID == wsID {
			wsName = ws.Name
			break
		}
	}
	if wsName == "" && wsID != "" {
		wsName = defaultWorkspaceLabel(claims.PlanType, claims.Workspaces)
	}

	now := time.Now().Unix()
	exp := now + 3600
	if tok.ExpiresIn > 0 {
		exp = now + tok.ExpiresIn
	}
	label := email
	if label == "" {
		label = "codex-account"
	}

	preset, _ := GetPreset("codex")
	conn := &db.ProviderConnection{
		ProviderID:    "codex",
		Adapter:       "codex_oauth",
		Label:         label,
		Email:         email,
		BaseURL:       preset.DefaultBaseURL,
		WorkspaceID:   wsID,
		WorkspaceName: wsName,
		Workspaces:    claims.Workspaces,
		PlanType:      claims.PlanType,
		AuthType:      string(AuthOAuthPKCE),
		Models:        preset.DefaultModels,
		Status:        "active",
		Priority:      50,
		Enabled:       true,
		LastRefreshAt: now,
		Auth: &db.ConnectionAuth{
			AccessToken:     tok.AccessToken,
			RefreshToken:    tok.RefreshToken,
			IDToken:         tok.IDToken,
			ExpiryTimestamp: exp,
			ExpiresIn:       tok.ExpiresIn,
		},
	}

	saved, err := db.UpsertProviderConnection(conn)
	if err != nil {
		return nil, err
	}

	// Discover all active workspaces + initial per-workspace quotas with the single token (no extra OAuth).
	_, _ = DiscoverCodexWorkspaces(ctx, saved, nil)
	if refreshed, rErr := RefreshCodexWorkspacesQuotas(ctx, saved, nil); rErr == nil && refreshed != nil {
		return refreshed, nil
	}
	return db.GetProviderConnection(saved.ID)
}

// ImportCodexCLIAuth reads ~/.codex/auth.json (read-only) and imports the active Codex CLI session.
func ImportCodexCLIAuth(ctx context.Context) (*db.ProviderConnection, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	authPath := filepath.Join(home, ".codex", "auth.json")
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return nil, fmt.Errorf("Codex CLI oturum dosyası okunamadı (%s): %w", authPath, err)
	}
	var parsed struct {
		Tokens *struct {
			IDToken      string `json:"id_token"`
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			AccountID    string `json:"account_id"`
		} `json:"tokens"`
		OpenAIAPIKey string `json:"OPENAI_API_KEY"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse %s: %w", authPath, err)
	}
	if parsed.Tokens == nil || strings.TrimSpace(parsed.Tokens.AccessToken) == "" {
		return nil, fmt.Errorf("%s içinde geçerli Codex OAuth token bulunamadı", authPath)
	}
	expiresIn := int64(3600)
	if claims := DecodeJWTPayload(parsed.Tokens.AccessToken); claims != nil {
		if expVal, ok := claims["exp"].(float64); ok && expVal > 0 {
			rem := int64(expVal) - time.Now().Unix()
			if rem < 1 {
				rem = 1
			}
			expiresIn = rem
		}
	}
	tok := &codexTokenResponse{
		AccessToken:  parsed.Tokens.AccessToken,
		RefreshToken: parsed.Tokens.RefreshToken,
		IDToken:      parsed.Tokens.IDToken,
		ExpiresIn:    expiresIn,
	}
	return saveCodexTokenConnection(ctx, tok, "", parsed.Tokens.AccountID)
}
