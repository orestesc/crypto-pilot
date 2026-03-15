package notify

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/orestes/crypto-pilot/internal/ai"
	"github.com/orestes/crypto-pilot/internal/analysis"
	"github.com/orestes/crypto-pilot/internal/binance"
	"github.com/orestes/crypto-pilot/internal/config"
	"github.com/orestes/crypto-pilot/internal/goal"
	"github.com/orestes/crypto-pilot/internal/portfolio"
	"github.com/orestes/crypto-pilot/internal/telegram"
)

type Notifier struct {
	client   *binance.Client
	advisor  ai.Advisor
	telegram *telegram.Client
	symbols  []string
	language string
	store    *portfolio.Store
	goals    []config.GoalConfig
}

func NewNotifier(client *binance.Client, advisor ai.Advisor, tg *telegram.Client, symbols []string, language string) *Notifier {
	return &Notifier{
		client:   client,
		advisor:  advisor,
		telegram: tg,
		symbols:  symbols,
		language: language,
	}
}

func (n *Notifier) RunSimple() {
	for _, symbol := range n.symbols {
		if err := n.RunSimpleFor(symbol); err != nil {
			log.Printf("Error (simple) %s: %v", symbol, err)
		}
	}
}

func (n *Notifier) RunSimpleFor(symbol string) error {
	text, err := n.simpleAdvice(symbol)
	if err != nil {
		return err
	}
	if err := n.telegram.SendMessage(text); err != nil {
		return fmt.Errorf("sending Telegram message: %w", err)
	}
	return nil
}

func (n *Notifier) RunDetailed() {
	for _, symbol := range n.symbols {
		text, err := n.detailedAdvice(symbol)
		if err != nil {
			log.Printf("Error (detailed) %s: %v", symbol, err)
			continue
		}
		if err := n.telegram.SendMessage(text); err != nil {
			log.Printf("Error sending Telegram message for %s: %v", symbol, err)
		}
	}
}

func (n *Notifier) SetStore(store *portfolio.Store) {
	n.store = store
}

func (n *Notifier) SetGoals(goals []config.GoalConfig) {
	n.goals = goals
}

func (n *Notifier) RunPortfolio() {
	if n.store == nil {
		log.Println("Portfolio notification skipped: no store configured")
		return
	}
	text, err := n.portfolioMessage()
	if err != nil {
		log.Printf("Error building portfolio message: %v", err)
		return
	}
	if err := n.telegram.SendMessage(text); err != nil {
		log.Printf("Error sending portfolio notification: %v", err)
	}
}

func (n *Notifier) portfolioMessage() (string, error) {
	tracker := portfolio.NewTracker(n.store, n.client)
	summary, err := tracker.Summary()
	if err != nil {
		return "", fmt.Errorf("fetching portfolio summary: %w", err)
	}

	if len(summary.Holdings) == 0 {
		return "💼 *Portfolio*\n\nNo holdings.", nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "💼 *Portfolio*\n\n")

	for _, h := range summary.Holdings {
		emoji := "🟢"
		if h.PnL < 0 {
			emoji = "🔴"
		}
		pnlSign := "+"
		if h.PnL < 0 {
			pnlSign = ""
		}
		fmt.Fprintf(&b, "%s *%s*: %.6f @ $%.2f (now $%.2f)\n",
			emoji, formatSymbol(h.Symbol), h.Quantity, h.AvgPrice, h.CurrentPrice)
		fmt.Fprintf(&b, "   💰 Value: $%.2f | PnL: %s$%.2f (%.1f%%)\n",
			h.Value, pnlSign, h.PnL, h.PnLPercent)
		if h.RealizedPnL != 0 {
			rpSign := "+"
			if h.RealizedPnL < 0 {
				rpSign = ""
			}
			fmt.Fprintf(&b, "   📈 Realized: %s$%.2f\n", rpSign, h.RealizedPnL)
		}
	}

	pnlSign := "+"
	if summary.TotalPnL < 0 {
		pnlSign = ""
	}
	fmt.Fprintf(&b, "\n📊 *Total:* $%.2f | Unrealized: %s$%.2f",
		summary.TotalValue, pnlSign, summary.TotalPnL)
	if summary.TotalRealizedPnL != 0 {
		rpSign := "+"
		if summary.TotalRealizedPnL < 0 {
			rpSign = ""
		}
		fmt.Fprintf(&b, " | Realized: %s$%.2f", rpSign, summary.TotalRealizedPnL)
	}

	return b.String(), nil
}

func (n *Notifier) RunGoals() {
	if n.store == nil || len(n.goals) == 0 {
		log.Println("Goals notification skipped: no store or goals configured")
		return
	}
	text, err := n.goalsMessage()
	if err != nil {
		log.Printf("Error building goals message: %v", err)
		return
	}
	if err := n.telegram.SendMessage(text); err != nil {
		log.Printf("Error sending goals notification: %v", err)
	}
}

func (n *Notifier) goalsMessage() (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "🎯 *Goal Progress*\n\n")

	for _, gc := range n.goals {
		symbol := resolveSymbol(gc.Symbol)
		holding, err := n.store.GetHolding(symbol)
		if err != nil {
			log.Printf("Error fetching holding for %s: %v", symbol, err)
			continue
		}

		g := goal.Goal{
			Symbol:      gc.Symbol,
			TargetQty:   gc.TargetQty,
			PortionSize: gc.PortionSize,
		}
		progress := goal.CalcProgress(g, holding.Quantity, holding.AvgPrice)

		emoji := "🟡"
		if progress.Percent >= 100 {
			emoji = "✅"
		} else if progress.Percent >= 50 {
			emoji = "🟢"
		}

		// Progress bar: 10 chars
		filled := int(progress.Percent / 10)
		if filled > 10 {
			filled = 10
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 10-filled)

		fmt.Fprintf(&b, "%s *%s* %s %.1f%%\n", emoji, formatSymbol(symbol), bar, progress.Percent)
		fmt.Fprintf(&b, "   📋 %.4f/%.4f (remaining: %.4f)\n", progress.CurrentQty, progress.Goal.TargetQty, progress.Remaining)
		if progress.AvgPrice > 0 {
			fmt.Fprintf(&b, "   💰 Avg price: $%.2f\n", progress.AvgPrice)
		}
	}

	return b.String(), nil
}

func resolveSymbol(input string) string {
	s := strings.ToUpper(input)
	if !strings.HasSuffix(s, "USDT") {
		s += "USDT"
	}
	return s
}

func (n *Notifier) simpleAdvice(symbol string) (string, error) {
	market, err := n.fetchMarket(symbol)
	if err != nil {
		return "", err
	}

	rec, err := n.advisor.GetRecommendation(context.Background(), market, nil)
	if err != nil {
		return "", fmt.Errorf("getting recommendation: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "📊 *%s*\n\n", formatSymbol(symbol))
	fmt.Fprintf(&b, "💰 Price: $%.2f\n", market.Price)
	fmt.Fprintf(&b, "📈 Trend: %s\n", market.Trend)
	fmt.Fprintf(&b, "\n%s *%s*\n", actionEmoji(rec.Action), strings.ToUpper(rec.Action))
	fmt.Fprintf(&b, "%s", rec.Reasoning)
	if rec.EntryPrice > 0 {
		fmt.Fprintf(&b, "\n\n🎯 Entry: $%.2f", rec.EntryPrice)
	}
	if rec.StopLoss > 0 {
		fmt.Fprintf(&b, "\n🛑 Stop: $%.2f", rec.StopLoss)
	}
	if rec.TakeProfit > 0 {
		fmt.Fprintf(&b, "\n✅ TP: $%.2f", rec.TakeProfit)
	}

	return b.String(), nil
}

func (n *Notifier) detailedAdvice(symbol string) (string, error) {
	market, err := n.fetchMarket(symbol)
	if err != nil {
		return "", err
	}

	rec, err := n.advisor.GetDetailedRecommendation(context.Background(), market, nil)
	if err != nil {
		return "", fmt.Errorf("getting detailed recommendation: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "📋 *%s Strategy*\n\n", formatSymbol(symbol))
	fmt.Fprintf(&b, "📈 Trend: %s\n", rec.Trend)
	fmt.Fprintf(&b, "%s\n", rec.Summary)

	b.WriteString("\n📝 *Orders:*\n")
	for i, o := range rec.Orders {
		fmt.Fprintf(&b, "%s %d. %s %.0f%% @ $%.2f — %s\n",
			actionEmoji(o.Action), i+1, strings.ToUpper(o.Action), o.Allocation, o.Price, o.Rationale)
	}

	if rec.StopLoss > 0 {
		fmt.Fprintf(&b, "\n🛑 Stop Loss: $%.2f", rec.StopLoss)
	}
	if rec.RiskReward != "" {
		fmt.Fprintf(&b, "\n⚖️ Risk/Reward: %s", rec.RiskReward)
	}
	if rec.Analysis != "" {
		fmt.Fprintf(&b, "\n\n💡 %s", rec.Analysis)
	}

	return b.String(), nil
}

func (n *Notifier) fetchMarket(symbol string) (ai.MarketData, error) {
	price, err := n.client.GetPrice(symbol)
	if err != nil {
		return ai.MarketData{}, fmt.Errorf("fetching price for %s: %w", symbol, err)
	}

	klines, err := n.client.GetKlines(symbol, "4h", 100)
	if err != nil {
		return ai.MarketData{}, fmt.Errorf("fetching klines for %s: %w", symbol, err)
	}

	trend := analysis.DetectTrend(klines)
	supports, resistances := analysis.FindSupportResistance(klines, 5, 0.01)

	return ai.MarketData{
		Symbol:      symbol,
		Price:       price,
		Trend:       trend,
		Supports:    supports,
		Resistances: resistances,
		Language:    n.language,
	}, nil
}

func actionEmoji(action string) string {
	switch strings.ToLower(action) {
	case "buy":
		return "🟢"
	case "sell":
		return "🔴"
	default:
		return "🟡"
	}
}

func formatSymbol(symbol string) string {
	s := strings.ToUpper(symbol)
	if strings.HasSuffix(s, "USDT") {
		return s[:len(s)-4] + "/USDT"
	}
	return s
}
