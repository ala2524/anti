package provider

import (
	"math"
	"strings"
)

// ModelPricing holds reference USD prices per 1 million input and output tokens.
type ModelPricing struct {
	InputPerMillion  float64 `json:"input_per_million"`
	OutputPerMillion float64 `json:"output_per_million"`
	IsSubscription   bool    `json:"is_subscription,omitempty"`
}

type pricingRule struct {
	prefix string
	price  ModelPricing
}

var modelPricingRules = []pricingRule{
	// OpenAI GPT-6 / Codex family (API equivalent reference rates)
	{prefix: "gpt-6.2", price: ModelPricing{InputPerMillion: 2.50, OutputPerMillion: 15.00}},
	{prefix: "gpt-6.1", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 12.00}},
	{prefix: "gpt-6-astra", price: ModelPricing{InputPerMillion: 5.00, OutputPerMillion: 25.00}},
	{prefix: "gpt-6-luna", price: ModelPricing{InputPerMillion: 0.40, OutputPerMillion: 1.60}},
	{prefix: "gpt-6", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 12.00}},

	// OpenAI GPT-5 / Codex legacy family
	{prefix: "gpt-5.6-luna", price: ModelPricing{InputPerMillion: 0.30, OutputPerMillion: 1.20}},
	{prefix: "gpt-5.6", price: ModelPricing{InputPerMillion: 1.75, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.4", price: ModelPricing{InputPerMillion: 1.75, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.3", price: ModelPricing{InputPerMillion: 1.50, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.2", price: ModelPricing{InputPerMillion: 1.25, OutputPerMillion: 10.00}},
	{prefix: "gpt-5.1", price: ModelPricing{InputPerMillion: 1.25, OutputPerMillion: 10.00}},
	{prefix: "gpt-5", price: ModelPricing{InputPerMillion: 1.25, OutputPerMillion: 10.00}},
	{prefix: "codex-mini", price: ModelPricing{InputPerMillion: 1.50, OutputPerMillion: 6.00}},

	// OpenAI GPT-4 / o-series
	{prefix: "gpt-4.1-mini", price: ModelPricing{InputPerMillion: 0.40, OutputPerMillion: 1.60}},
	{prefix: "gpt-4.1-nano", price: ModelPricing{InputPerMillion: 0.10, OutputPerMillion: 0.40}},
	{prefix: "gpt-4.1", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 8.00}},
	{prefix: "gpt-4o-mini", price: ModelPricing{InputPerMillion: 0.15, OutputPerMillion: 0.60}},
	{prefix: "gpt-4o", price: ModelPricing{InputPerMillion: 2.50, OutputPerMillion: 10.00}},
	{prefix: "o4-mini", price: ModelPricing{InputPerMillion: 1.10, OutputPerMillion: 4.40}},
	{prefix: "o3-mini", price: ModelPricing{InputPerMillion: 1.10, OutputPerMillion: 4.40}},
	{prefix: "o3", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 8.00}},

	// Anthropic Claude
	{prefix: "claude-opus-4", price: ModelPricing{InputPerMillion: 15.00, OutputPerMillion: 75.00}},
	{prefix: "claude-sonnet-4", price: ModelPricing{InputPerMillion: 3.00, OutputPerMillion: 15.00}},
	{prefix: "claude-haiku", price: ModelPricing{InputPerMillion: 0.80, OutputPerMillion: 4.00}},
	{prefix: "claude-", price: ModelPricing{InputPerMillion: 3.00, OutputPerMillion: 15.00}},

	// DeepSeek
	{prefix: "deepseek-reasoner", price: ModelPricing{InputPerMillion: 0.55, OutputPerMillion: 2.19}},
	{prefix: "deepseek-r1", price: ModelPricing{InputPerMillion: 0.55, OutputPerMillion: 2.19}},
	{prefix: "deepseek", price: ModelPricing{InputPerMillion: 0.27, OutputPerMillion: 1.10}},

	// Google Gemini
	{prefix: "gemini-2.5-pro", price: ModelPricing{InputPerMillion: 1.25, OutputPerMillion: 10.00}},
	{prefix: "gemini-2.5-flash", price: ModelPricing{InputPerMillion: 0.15, OutputPerMillion: 0.60}},
	{prefix: "gemini-", price: ModelPricing{InputPerMillion: 1.25, OutputPerMillion: 5.00}},

	// Groq / Mistral / xAI
	{prefix: "llama-3.3", price: ModelPricing{InputPerMillion: 0.59, OutputPerMillion: 0.79}},
	{prefix: "qwen", price: ModelPricing{InputPerMillion: 0.29, OutputPerMillion: 0.59}},
	{prefix: "codestral", price: ModelPricing{InputPerMillion: 0.30, OutputPerMillion: 0.90}},
	{prefix: "mistral-large", price: ModelPricing{InputPerMillion: 2.00, OutputPerMillion: 6.00}},
	{prefix: "grok-3-mini", price: ModelPricing{InputPerMillion: 0.30, OutputPerMillion: 0.50}},
	{prefix: "grok-3", price: ModelPricing{InputPerMillion: 3.00, OutputPerMillion: 15.00}},
}

// LookupModelPricing returns reference USD/1M token pricing for a provider+model pair.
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
	for _, r := range modelPricingRules {
		if strings.HasPrefix(m, r.prefix) || strings.Contains(m, r.prefix) {
			out = r.price
			break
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
