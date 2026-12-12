package provider

import (
	"math"
	"strings"
)

// ModelPricing holds official reference USD prices per 1 million input, cached input, and output tokens.
type ModelPricing struct {
	InputPerMillion       float64 `json:"input_per_million"`
	CachedInputPerMillion float64 `json:"cached_input_per_million,omitempty"`
	OutputPerMillion      float64 `json:"output_per_million"`
	IsSubscription        bool    `json:"is_subscription,omitempty"`
}

type pricingRule struct {
	prefix string
	price  ModelPricing
}

// Official standard-tier per-1M-token reference pricing (OpenAI, Anthropic, DeepSeek, Google, Groq, Mistral, xAI).
var modelPricingRules = []pricingRule{
	// OpenAI GPT-6 family (official standard API rates)
	{prefix: "gpt-6.3-astra", price: ModelPricing{InputPerMillion: 8.00, CachedInputPerMillion: 0.40, OutputPerMillion: 40.00}},
	{prefix: "gpt-6.2-astra", price: ModelPricing{InputPerMillion: 8.00, CachedInputPerMillion: 0.40, OutputPerMillion: 40.00}},
	{prefix: "gpt-6-astra", price: ModelPricing{InputPerMillion: 8.00, CachedInputPerMillion: 0.40, OutputPerMillion: 40.00}},
	{prefix: "gpt-6.2-sol", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.10, OutputPerMillion: 10.00}},
	{prefix: "gpt-6.1-sol", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.10, OutputPerMillion: 10.00}},
	{prefix: "gpt-6.1-terra", price: ModelPricing{InputPerMillion: 1.00, CachedInputPerMillion: 0.05, OutputPerMillion: 5.00}},
	{prefix: "gpt-6-luna", price: ModelPricing{InputPerMillion: 0.10, CachedInputPerMillion: 0.01, OutputPerMillion: 0.50}},
	{prefix: "gpt-6", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.10, OutputPerMillion: 10.00}},

	// OpenAI GPT-5 / Codex transition family
	{prefix: "gpt-5.6-luna", price: ModelPricing{InputPerMillion: 0.10, CachedInputPerMillion: 0.01, OutputPerMillion: 0.50}},
	{prefix: "gpt-5.6", price: ModelPricing{InputPerMillion: 1.75, CachedInputPerMillion: 0.175, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.4", price: ModelPricing{InputPerMillion: 1.75, CachedInputPerMillion: 0.175, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.3", price: ModelPricing{InputPerMillion: 1.50, CachedInputPerMillion: 0.15, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.2", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.125, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.1", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.125, OutputPerMillion: 10.00}},
	{prefix: "gpt-5", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.125, OutputPerMillion: 10.00}},
	{prefix: "codex-mini", price: ModelPricing{InputPerMillion: 1.50, CachedInputPerMillion: 0.375, OutputPerMillion: 6.00}},

	// OpenAI GPT-4.1 / GPT-4o / o-series (official standard rates)
	{prefix: "gpt-4.1-mini", price: ModelPricing{InputPerMillion: 0.70, CachedInputPerMillion: 0.175, OutputPerMillion: 2.80}},
	{prefix: "gpt-4.1-nano", price: ModelPricing{InputPerMillion: 0.20, CachedInputPerMillion: 0.05, OutputPerMillion: 0.80}},
	{prefix: "gpt-4.1", price: ModelPricing{InputPerMillion: 3.50, CachedInputPerMillion: 0.875, OutputPerMillion: 14.00}},
	{prefix: "gpt-4o-mini", price: ModelPricing{InputPerMillion: 0.15, CachedInputPerMillion: 0.075, OutputPerMillion: 0.60}},
	{prefix: "gpt-4o", price: ModelPricing{InputPerMillion: 2.50, CachedInputPerMillion: 1.25, OutputPerMillion: 10.00}},
	{prefix: "o4-mini", price: ModelPricing{InputPerMillion: 1.10, CachedInputPerMillion: 0.275, OutputPerMillion: 4.40}},
	{prefix: "o3-mini", price: ModelPricing{InputPerMillion: 1.10, CachedInputPerMillion: 0.55, OutputPerMillion: 4.40}},
	{prefix: "o3", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.50, OutputPerMillion: 8.00}},

	// Anthropic Claude 5.x / 4.x (official standard rates)
	{prefix: "claude-fable-5.2", price: ModelPricing{InputPerMillion: 8.00, CachedInputPerMillion: 0.20, OutputPerMillion: 40.00}},
	{prefix: "claude-fable-5.1", price: ModelPricing{InputPerMillion: 10.00, CachedInputPerMillion: 0.25, OutputPerMillion: 50.00}},
	{prefix: "claude-opus-5-5", price: ModelPricing{InputPerMillion: 4.50, CachedInputPerMillion: 0.20, OutputPerMillion: 22.00}},
	{prefix: "claude-opus-5", price: ModelPricing{InputPerMillion: 4.00, CachedInputPerMillion: 0.20, OutputPerMillion: 20.00}},
	{prefix: "claude-sonnet-5-5", price: ModelPricing{InputPerMillion: 2.25, CachedInputPerMillion: 0.10, OutputPerMillion: 11.00}},
	{prefix: "claude-sonnet-5", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.10, OutputPerMillion: 10.00}},
	{prefix: "claude-haiku-5", price: ModelPricing{InputPerMillion: 0.10, CachedInputPerMillion: 0.01, OutputPerMillion: 0.50}},
	{prefix: "claude-opus-4", price: ModelPricing{InputPerMillion: 15.00, CachedInputPerMillion: 1.50, OutputPerMillion: 75.00}},
	{prefix: "claude-sonnet-4", price: ModelPricing{InputPerMillion: 3.00, CachedInputPerMillion: 0.30, OutputPerMillion: 15.00}},
	{prefix: "claude-haiku", price: ModelPricing{InputPerMillion: 0.80, CachedInputPerMillion: 0.08, OutputPerMillion: 4.00}},
	{prefix: "claude-", price: ModelPricing{InputPerMillion: 2.00, CachedInputPerMillion: 0.10, OutputPerMillion: 10.00}},

	// DeepSeek (official peak standard rates)
	{prefix: "deepseek-v4-pro", price: ModelPricing{InputPerMillion: 1.32, CachedInputPerMillion: 0.044, OutputPerMillion: 3.96}},
	{prefix: "deepseek-reasoner", price: ModelPricing{InputPerMillion: 1.32, CachedInputPerMillion: 0.044, OutputPerMillion: 3.96}},
	{prefix: "deepseek-flash", price: ModelPricing{InputPerMillion: 0.30, CachedInputPerMillion: 0.006, OutputPerMillion: 1.20}},
	{prefix: "deepseek", price: ModelPricing{InputPerMillion: 0.30, CachedInputPerMillion: 0.006, OutputPerMillion: 1.20}},

	// Google Gemini (including Antigravity Gemini 4 family)
	{prefix: "gemini-4-hydrogen", price: ModelPricing{InputPerMillion: 2.50, CachedInputPerMillion: 0.31, OutputPerMillion: 12.00}},
	{prefix: "gemini-4-neon", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.31, OutputPerMillion: 5.00}},
	{prefix: "gemini-4-carbon", price: ModelPricing{InputPerMillion: 0.15, CachedInputPerMillion: 0.0375, OutputPerMillion: 0.60}},
	{prefix: "gemini-2.5-pro", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.31, OutputPerMillion: 10.00}},
	{prefix: "gemini-2.5-flash", price: ModelPricing{InputPerMillion: 0.15, CachedInputPerMillion: 0.0375, OutputPerMillion: 0.60}},
	{prefix: "gemini-", price: ModelPricing{InputPerMillion: 1.25, CachedInputPerMillion: 0.31, OutputPerMillion: 5.00}},

	// Groq / Mistral / xAI
	{prefix: "llama-3.3", price: ModelPricing{InputPerMillion: 0.59, OutputPerMillion: 0.79}},
	{prefix: "qwen", price: ModelPricing{InputPerMillion: 0.29, OutputPerMillion: 0.59}},
	{prefix: "codestral", price: ModelPricing{InputPerMillion: 0.30, OutputPerMillion: 0.90}},
	{prefix: "mistral-large", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 6.00}},
	{prefix: "grok-3-mini", price: ModelPricing{InputPerMillion: 0.30, OutputPerMillion: 0.50}},
	{prefix: "grok-3", price: ModelPricing{InputPerMillion: 3.00, OutputPerMillion: 15.00}},
}

// LookupModelPricing returns official reference USD/1M token pricing for a provider+model pair.
// Local providers (ollama, lmstudio) always return $0. Codex OAuth returns API-equivalent value with IsSubscription=true.
func LookupModelPricing(providerID, model string) ModelPricing {
	prov := strings.ToLower(strings.TrimSpace(providerID))
	if prov == "ollama" || prov == "lmstudio" {
		return ModelPricing{}
	}

	m := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndex(m, "/"); slash >= 0 {
		m = m[slash+1:]
	}

	out := ModelPricing{InputPerMillion: 1.00, OutputPerMillion: 4.00}
	matched := false
	for _, r := range modelPricingRules {
		if strings.HasPrefix(m, r.prefix) {
			out = r.price
			matched = true
			break
		}
	}
	if !matched {
		for _, r := range modelPricingRules {
			if strings.Contains(m, r.prefix) {
				out = r.price
				break
			}
		}
	}
	if prov == "codex" {
		out.IsSubscription = true
	}
	return out
}

// EstimateModelCostUSD computes estimated USD cost/value rounded to 6 decimal places.
func EstimateModelCostUSD(providerID, model string, promptTokens, completionTokens int) (float64, ModelPricing) {
	p := LookupModelPricing(providerID, model)
	if promptTokens <= 0 && completionTokens <= 0 {
		return 0, p
	}
	raw := (float64(promptTokens)*p.InputPerMillion + float64(completionTokens)*p.OutputPerMillion) / 1_000_000.0
	rounded := math.Round(raw*1_000_000) / 1_000_000
	return rounded, p
}
