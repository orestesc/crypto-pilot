package ai

import "context"

type MarketData struct {
	Symbol      string
	Price       float64
	Trend       string
	Supports    []float64
	Resistances []float64
	Language    string
}

type Goal struct {
	Symbol      string
	TargetQty   float64
	PortionSize float64
	CurrentQty  float64
	AvgPrice    float64
}

type Recommendation struct {
	Action     string // "buy", "sell", "hold"
	Reasoning  string
	EntryPrice float64
	StopLoss   float64
	TakeProfit float64
}

type Order struct {
	Action     string  // "buy" or "sell"
	Price      float64
	Allocation float64 // percentage, e.g. 40
	Rationale  string
}

type DetailedRecommendation struct {
	Summary    string
	Trend      string
	Orders     []Order
	StopLoss   float64
	RiskReward string
	Analysis   string
}

type Advisor interface {
	GetRecommendation(ctx context.Context, market MarketData, goal *Goal) (*Recommendation, error)
	GetDetailedRecommendation(ctx context.Context, market MarketData, goal *Goal) (*DetailedRecommendation, error)
}
