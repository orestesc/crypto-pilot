package portfolio

import (
	"fmt"
	"time"

	"github.com/orestes/crypto-pilot/internal/binance"
)

type PortfolioSummary struct {
	Holdings        []HoldingSummary
	TotalValue      float64
	TotalCost       float64
	TotalPnL        float64
	TotalRealizedPnL float64
}

type HoldingSummary struct {
	Symbol       string
	Quantity     float64
	AvgPrice     float64
	CurrentPrice float64
	Value        float64
	PnL          float64
	PnLPercent   float64
	RealizedPnL  float64
	LastTxDate   *time.Time
}

type Tracker struct {
	store  *Store
	client *binance.Client
}

func NewTracker(store *Store, client *binance.Client) *Tracker {
	return &Tracker{store: store, client: client}
}

func (t *Tracker) Summary() (*PortfolioSummary, error) {
	holdings, err := t.store.GetHoldings()
	if err != nil {
		return nil, fmt.Errorf("fetching holdings: %w", err)
	}

	summary := &PortfolioSummary{}

	for _, h := range holdings {
		price, err := t.client.GetPrice(h.Symbol)
		if err != nil {
			return nil, fmt.Errorf("fetching price for %s: %w", h.Symbol, err)
		}

		value := h.Quantity * price
		cost := h.Quantity * h.AvgPrice
		pnl := value - cost
		pnlPct := 0.0
		if cost > 0 {
			pnlPct = (pnl / cost) * 100
		}

		var lastTxDate *time.Time
		if lastTx, txErr := t.store.GetLastTransaction(h.Symbol); txErr == nil && lastTx != nil {
			lastTxDate = &lastTx.Timestamp
		}

		summary.Holdings = append(summary.Holdings, HoldingSummary{
			Symbol:       h.Symbol,
			Quantity:     h.Quantity,
			AvgPrice:     h.AvgPrice,
			CurrentPrice: price,
			Value:        value,
			PnL:          pnl,
			PnLPercent:   pnlPct,
			RealizedPnL:  h.RealizedPnL,
			LastTxDate:   lastTxDate,
		})

		summary.TotalValue += value
		summary.TotalCost += cost
		summary.TotalPnL += pnl
		summary.TotalRealizedPnL += h.RealizedPnL
	}

	return summary, nil
}

func (t *Tracker) Store() *Store {
	return t.store
}
