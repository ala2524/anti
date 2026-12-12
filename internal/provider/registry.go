package provider

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	regMu    sync.RWMutex
	adapters = map[string]Provider{}
)

// RegisterAdapter registers a provider adapter implementation by its AdapterID.
func RegisterAdapter(p Provider) {
	if p == nil || p.AdapterID() == "" {
		return
	}
	regMu.Lock()
	adapters[p.AdapterID()] = p
	regMu.Unlock()
}

// GetAdapter returns a registered provider adapter by ID.
func GetAdapter(adapterID string) (Provider, error) {
	regMu.RLock()
	p, ok := adapters[strings.TrimSpace(adapterID)]
	regMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown provider adapter %q", adapterID)
	}
	return p, nil
}

func init() {
	RegisterAdapter(NewCodexAdapter())
	RegisterAdapter(NewAntigravityACPAdapter())
	RegisterAdapter(NewOpenAICompatAdapter())
}

var builtInPresets = []Preset{
	{
		ID:                 "antigravity",
		Adapter:            "antigravity_acp",
		DisplayName:        "Google Antigravity (agy acp)",
		DefaultBaseURL:     "stdio://agy-acp",
		AuthKind:           AuthNone,
		SupportsWorkspaces: false,
		SupportsLiveQuota:  true,
		DefaultModels: []string{
			"gemini-4-neon-high",
			"gemini-4-hydrogen-high",
			"gemini-4-carbon-low",
			"claude-sonnet-5-5-medium",
			"claude-opus-5-5-high",
		},
		Description: "Resmi agy acp (Agent Client Protocol) üzerinden yerel OpenAI ve Anthropic API köprüsü; boş dizinde MCP'siz izole oturum havuzu.",
		RiskNote:    "Aktif agy CLI oturumunu kullanır; sessiz model düşüşü yapmaz ve 403/askı durumlarını otomatik blocked olarak kaydeder.",
	},
	{
		ID:                 "codex",
		Adapter:            "codex_oauth",
		DisplayName:        "OpenAI Codex (OAuth)",
		DefaultBaseURL:     "https://chatgpt.com/backend-api/codex",
		AuthKind:           AuthOAuthPKCE,
		SupportsWorkspaces: true,
		SupportsLiveQuota:  true,
		DefaultModels: []string{
			"gpt-6.2-astra",
			"gpt-6.2-sol",
			"gpt-6.1-terra",
			"gpt-6.1-sol",
			"gpt-6-astra",
			"gpt-6-sol",
			"gpt-6-luna",
			"gpt-5.6-luna",
		},
		Description: "ChatGPT / Codex OAuth (PKCE) + çoklu çalışma alanı (ChatGPT-Account-ID) ve 5s/haftalık canlı kota.",
		RiskNote:    "Dahili ChatGPT Codex uç noktalarını kullanır; kontrollü RPM, kota tabanı ve 429 cooldown ile kullanın.",
	},
	{
		ID:             "openai",
		Adapter:        "openai_compat",
		DisplayName:    "OpenAI Platform",
		DefaultBaseURL: "https://api.openai.com/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"gpt-4.1", "gpt-4.1-mini", "o4-mini", "gpt-4o"},
		Description:    "Resmi OpenAI Platform API anahtarı (/v1/chat/completions & /v1/responses).",
	},
	{
		ID:             "openrouter",
		Adapter:        "openai_compat",
		DisplayName:    "OpenRouter",
		DefaultBaseURL: "https://openrouter.ai/api/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"anthropic/claude-sonnet-4", "openai/gpt-4.1", "google/gemini-2.5-pro"},
		Description:    "Tek anahtarla yüzlerce OpenAI-uyumlu modele erişim ve fallback havuzu.",
	},
	{
		ID:             "deepseek",
		Adapter:        "openai_compat",
		DisplayName:    "DeepSeek",
		DefaultBaseURL: "https://api.deepseek.com/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"deepseek-chat", "deepseek-reasoner"},
		Description:    "DeepSeek Chat ve Reasoner OpenAI-uyumlu API.",
	},
	{
		ID:             "groq",
		Adapter:        "openai_compat",
		DisplayName:    "Groq",
		DefaultBaseURL: "https://api.groq.com/openai/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"llama-3.3-70b-versatile", "qwen/qwen3-32b"},
		Description:    "Düşük gecikmeli Groq OpenAI-uyumlu çıkarım API.",
	},
	{
		ID:             "mistral",
		Adapter:        "openai_compat",
		DisplayName:    "Mistral AI",
		DefaultBaseURL: "https://api.mistral.ai/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"codestral-latest", "mistral-large-latest"},
		Description:    "Mistral & Codestral OpenAI-uyumlu API.",
	},
	{
		ID:             "xai",
		Adapter:        "openai_compat",
		DisplayName:    "xAI (Grok)",
		DefaultBaseURL: "https://api.x.ai/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"grok-3", "grok-3-mini"},
		Description:    "xAI Grok OpenAI-uyumlu API.",
	},
	{
		ID:             "together",
		Adapter:        "openai_compat",
		DisplayName:    "Together AI",
		DefaultBaseURL: "https://api.together.xyz/v1",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{"Qwen/Qwen2.5-Coder-32B-Instruct"},
		Description:    "Together AI açık kaynak modeller için OpenAI-uyumlu API.",
	},
	{
		ID:             "ollama",
		Adapter:        "openai_compat",
		DisplayName:    "Ollama (Yerel)",
		DefaultBaseURL: "http://127.0.0.1:11434/v1",
		AuthKind:       AuthNone,
		DefaultModels:  []string{"qwen2.5-coder:latest", "llama3.2:latest"},
		Description:    "Yerel Ollama sunucusu (API anahtarı gerektirmez).",
	},
	{
		ID:             "lmstudio",
		Adapter:        "openai_compat",
		DisplayName:    "LM Studio (Yerel)",
		DefaultBaseURL: "http://127.0.0.1:1234/v1",
		AuthKind:       AuthNone,
		DefaultModels:  []string{},
		Description:    "Yerel LM Studio OpenAI-uyumlu sunucu.",
	},
	{
		ID:             "custom",
		Adapter:        "openai_compat",
		DisplayName:    "Özel OpenAI-Uyumlu",
		DefaultBaseURL: "",
		AuthKind:       AuthAPIKey,
		DefaultModels:  []string{},
		Description:    "Kendi OpenAI-uyumlu uç noktanız (vLLM, LiteLLM, Azure OpenAI proxy vb.).",
	},
}

// ListPresets returns a copy of all built-in provider presets.
func ListPresets() []Preset {
	out := make([]Preset, len(builtInPresets))
	copy(out, builtInPresets)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ID == "codex" {
			return true
		}
		if out[j].ID == "codex" {
			return false
		}
		return false
	})
	return out
}

// GetPreset finds a built-in provider preset by ID (case-insensitive).
func GetPreset(id string) (Preset, bool) {
	q := strings.ToLower(strings.TrimSpace(id))
	for _, p := range builtInPresets {
		if p.ID == q {
			return p, true
		}
	}
	return Preset{}, false
}
