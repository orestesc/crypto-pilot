package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type AnthropicAdvisor struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

func NewAnthropicAdvisor(apiKey, model string) *AnthropicAdvisor {
	if model == "" {
		model = "claude-haiku-4-5-20251001"
	}
	return &AnthropicAdvisor{
		apiKey: apiKey,
		model:  model,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (a *AnthropicAdvisor) GetRecommendation(ctx context.Context, market MarketData, goal *Goal) (*Recommendation, error) {
	prompt := buildPrompt(market, goal)

	reqBody := map[string]any{
		"model":      a.model,
		"max_tokens": 1024,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"system": "You are a cryptocurrency trading advisor. Analyze the provided market data and give a clear recommendation. " +
			"Respond with a JSON object containing: action (buy/sell/hold), reasoning (1-2 sentences), " +
			"entry_price (suggested entry or 0), stop_loss (suggested stop or 0), take_profit (suggested target or 0). " +
			"Only output the JSON, no other text.",
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", a.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling Anthropic API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Anthropic API error (status %d): %s", resp.StatusCode, respBody)
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	if len(result.Content) == 0 {
		return nil, fmt.Errorf("empty response from Anthropic")
	}

	return parseRecommendation(result.Content[0].Text)
}

func (a *AnthropicAdvisor) GetDetailedRecommendation(ctx context.Context, market MarketData, goal *Goal) (*DetailedRecommendation, error) {
	prompt := buildDetailedPrompt(market, goal)

	reqBody := map[string]any{
		"model":      a.model,
		"max_tokens": 4096,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"system": detailedSystemPrompt,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", a.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling Anthropic API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Anthropic API error (status %d): %s", resp.StatusCode, respBody)
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	if len(result.Content) == 0 {
		return nil, fmt.Errorf("empty response from Anthropic")
	}

	return parseDetailedRecommendation(result.Content[0].Text)
}

const detailedSystemPrompt = `You are a cryptocurrency trading strategist. Analyze the provided market data and produce a detailed multi-order strategy using support/resistance levels.

Respond with a JSON object containing:
- summary: 1-2 sentence overview of the market situation
- trend: current trend direction (e.g. "bullish", "bearish", "neutral")
- orders: array of 2-4 order objects, each with:
  - action: "buy" or "sell"
  - price: the price level for this order (use support/resistance levels)
  - allocation: percentage of capital for this order (all allocations must sum to 100)
  - rationale: brief explanation for this order placement
- stop_loss: a single stop loss price below the lowest support
- risk_reward: risk/reward ratio as a string like "1:2.3"
- analysis: multi-paragraph detailed analysis of the trade setup, market conditions, and key levels

Only output the JSON, no other text.`

func buildDetailedPrompt(market MarketData, goal *Goal) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Market Data for %s:\n", market.Symbol)
	fmt.Fprintf(&b, "- Current Price: $%.2f\n", market.Price)
	fmt.Fprintf(&b, "- Trend: %s\n", market.Trend)

	if len(market.Supports) > 0 {
		b.WriteString("- Support Levels: ")
		for i, s := range market.Supports {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "$%.2f", s)
		}
		b.WriteString("\n")
	}

	if len(market.Resistances) > 0 {
		b.WriteString("- Resistance Levels: ")
		for i, r := range market.Resistances {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "$%.2f", r)
		}
		b.WriteString("\n")
	}

	if goal != nil {
		fmt.Fprintf(&b, "\nGoal: Accumulate %.4f %s (currently hold %.4f at avg $%.2f)\n",
			goal.TargetQty, goal.Symbol, goal.CurrentQty, goal.AvgPrice)
		fmt.Fprintf(&b, "Portion size: %.4f %s per trade\n", goal.PortionSize, goal.Symbol)
	}

	b.WriteString("\nProduce a detailed multi-order strategy as JSON. Place orders at support/resistance levels with allocation percentages summing to 100.")
	if market.Language != "" && market.Language != "en" {
		fmt.Fprintf(&b, "\nRespond entirely in %s.", languageName(market.Language))
	}
	return b.String()
}

func parseDetailedRecommendation(text string) (*DetailedRecommendation, error) {
	cleaned := text
	if start := strings.Index(text, "{"); start >= 0 {
		if end := strings.LastIndex(text, "}"); end >= start {
			cleaned = text[start : end+1]
		}
	}

	var raw struct {
		Summary    string `json:"summary"`
		Trend      string `json:"trend"`
		Orders     []struct {
			Action     string  `json:"action"`
			Price      float64 `json:"price"`
			Allocation float64 `json:"allocation"`
			Rationale  string  `json:"rationale"`
		} `json:"orders"`
		StopLoss   float64 `json:"stop_loss"`
		RiskReward string  `json:"risk_reward"`
		Analysis   string  `json:"analysis"`
	}
	if err := json.Unmarshal([]byte(cleaned), &raw); err != nil {
		return nil, fmt.Errorf("parsing detailed recommendation: %w", err)
	}

	rec := &DetailedRecommendation{
		Summary:    raw.Summary,
		Trend:      raw.Trend,
		StopLoss:   raw.StopLoss,
		RiskReward: raw.RiskReward,
		Analysis:   raw.Analysis,
	}
	for _, o := range raw.Orders {
		rec.Orders = append(rec.Orders, Order{
			Action:     strings.ToLower(o.Action),
			Price:      o.Price,
			Allocation: o.Allocation,
			Rationale:  o.Rationale,
		})
	}
	return rec, nil
}

func buildPrompt(market MarketData, goal *Goal) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Market Data for %s:\n", market.Symbol)
	fmt.Fprintf(&b, "- Current Price: $%.2f\n", market.Price)
	fmt.Fprintf(&b, "- Trend: %s\n", market.Trend)

	if len(market.Supports) > 0 {
		b.WriteString("- Support Levels: ")
		for i, s := range market.Supports {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "$%.2f", s)
		}
		b.WriteString("\n")
	}

	if len(market.Resistances) > 0 {
		b.WriteString("- Resistance Levels: ")
		for i, r := range market.Resistances {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "$%.2f", r)
		}
		b.WriteString("\n")
	}

	if goal != nil {
		fmt.Fprintf(&b, "\nGoal: Accumulate %.4f %s (currently hold %.4f at avg $%.2f)\n",
			goal.TargetQty, goal.Symbol, goal.CurrentQty, goal.AvgPrice)
		fmt.Fprintf(&b, "Portion size: %.4f %s per trade\n", goal.PortionSize, goal.Symbol)
	}

	b.WriteString("\nGive your trading recommendation as JSON.")
	if market.Language != "" && market.Language != "en" {
		fmt.Fprintf(&b, "\nRespond entirely in %s.", languageName(market.Language))
	}
	return b.String()
}

func languageName(code string) string {
	switch code {
	case "es":
		return "Spanish"
	case "fr":
		return "French"
	case "de":
		return "German"
	case "pt":
		return "Portuguese"
	case "it":
		return "Italian"
	default:
		return code
	}
}

func parseRecommendation(text string) (*Recommendation, error) {
	// Try to extract JSON from the response (it might have markdown fences)
	cleaned := text
	if start := strings.Index(text, "{"); start >= 0 {
		if end := strings.LastIndex(text, "}"); end >= start {
			cleaned = text[start : end+1]
		}
	}

	var raw struct {
		Action     string  `json:"action"`
		Reasoning  string  `json:"reasoning"`
		EntryPrice float64 `json:"entry_price"`
		StopLoss   float64 `json:"stop_loss"`
		TakeProfit float64 `json:"take_profit"`
	}
	if err := json.Unmarshal([]byte(cleaned), &raw); err != nil {
		return &Recommendation{
			Action:    "hold",
			Reasoning: text,
		}, nil
	}

	return &Recommendation{
		Action:     strings.ToLower(raw.Action),
		Reasoning:  raw.Reasoning,
		EntryPrice: raw.EntryPrice,
		StopLoss:   raw.StopLoss,
		TakeProfit: raw.TakeProfit,
	}, nil
}
