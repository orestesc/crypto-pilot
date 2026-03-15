package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/orestes/crypto-pilot/internal/ai"
	"github.com/orestes/crypto-pilot/internal/analysis"
	"github.com/orestes/crypto-pilot/internal/binance"
	"github.com/orestes/crypto-pilot/internal/config"
	"github.com/orestes/crypto-pilot/internal/goal"
	"github.com/orestes/crypto-pilot/internal/notify"
	"github.com/orestes/crypto-pilot/internal/portfolio"
	"github.com/orestes/crypto-pilot/internal/telegram"
	"github.com/robfig/cron/v3"
	"github.com/spf13/cobra"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var langFlag string

func main() {
	rootCmd := &cobra.Command{
		Use:   "crypto-pilot",
		Short: "Cryptocurrency analysis and portfolio management tool",
	}

	rootCmd.PersistentFlags().StringVar(&langFlag, "lang", "", "Language for AI output (en, es, fr, de, pt, it)")

	analyzeCmd := &cobra.Command{
		Use:   "analyze [symbol]",
		Short: "Analyze a cryptocurrency (e.g., ETH, ETHUSDT)",
		Long:  "Fetch live market data from Binance and compute support/resistance levels.\nPass a symbol like ETH (resolved to ETHUSDT) or omit to analyze all configured symbols.",
		RunE:  runAnalyze,
	}

	var detailed bool

	adviseCmd := &cobra.Command{
		Use:   "advise [symbol]",
		Short: "Get AI trading advice for a cryptocurrency",
		Long:  "Send current market data and analysis to an AI advisor for a trade recommendation.\nRequires ai.provider and ai.api_key in config.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdvise(cmd, args, detailed)
		},
	}
	adviseCmd.Flags().BoolVarP(&detailed, "detailed", "d", false, "Get a detailed multi-order strategy based on S/R levels")

	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Run as a service, sending scheduled analysis to Telegram",
		Long:  "Starts a background service that sends periodic AI analysis to a Telegram bot.\nRequires telegram.bot_token and telegram.chat_id in config.",
		RunE:  runServe,
	}

	portfolioCmd := &cobra.Command{
		Use:   "portfolio",
		Short: "View portfolio holdings and value",
		RunE:  runPortfolio,
	}

	portfolioAddCmd := &cobra.Command{
		Use:   "add <symbol> <quantity> <price>",
		Short: "Record a buy (e.g., portfolio add ETH 0.01 1820.50)",
		Args:  cobra.ExactArgs(3),
		RunE:  runPortfolioAdd,
	}

	portfolioSellCmd := &cobra.Command{
		Use:   "sell <symbol> <quantity> <price>",
		Short: "Record a sell (e.g., portfolio sell ETH 0.01 1900.00)",
		Args:  cobra.ExactArgs(3),
		RunE:  runPortfolioSell,
	}

	portfolioHistoryCmd := &cobra.Command{
		Use:   "history [symbol]",
		Short: "Show transaction history (e.g., portfolio history ETH)",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runPortfolioHistory,
	}

	portfolioCmd.AddCommand(portfolioAddCmd)
	portfolioCmd.AddCommand(portfolioSellCmd)
	portfolioCmd.AddCommand(portfolioHistoryCmd)

	goalCmd := &cobra.Command{
		Use:   "goal",
		Short: "Show progress toward accumulation goals",
		RunE:  runGoal,
	}

	testNotifyCmd := &cobra.Command{
		Use:   "test-notify [symbol]",
		Short: "Test Telegram notification delivery",
		Long:  "Send a test message to Telegram to verify bot_token and chat_id.\nOptionally pass a symbol (e.g., ETH) to send a full analysis notification.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runTestNotify,
	}

	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(adviseCmd)
	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(portfolioCmd)
	rootCmd.AddCommand(goalCmd)
	rootCmd.AddCommand(testNotifyCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runAnalyze(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	client := binance.NewClient(cfg.Binance.BaseURL)

	symbols := cfg.Symbols
	if len(args) > 0 {
		symbols = make([]string, len(args))
		for i, arg := range args {
			symbols[i] = resolveSymbol(arg)
		}
	}

	for i, symbol := range symbols {
		if i > 0 {
			fmt.Println()
		}
		if err := analyzeSymbol(client, symbol); err != nil {
			fmt.Fprintf(os.Stderr, "Error analyzing %s: %v\n", symbol, err)
		}
	}

	return nil
}

func analyzeSymbol(client *binance.Client, symbol string) error {
	price, err := client.GetPrice(symbol)
	if err != nil {
		return err
	}

	klines, err := client.GetKlines(symbol, "4h", 100)
	if err != nil {
		return err
	}

	trend := analysis.DetectTrend(klines)
	supports, resistances := analysis.FindSupportResistance(klines, 5, 0.01)

	displayName := formatSymbol(symbol)

	fmt.Printf("=== %s Analysis ===\n", displayName)
	fmt.Printf("Current Price:  $%s\n", formatPrice(price))
	fmt.Printf("Trend:          %s\n", cases.Title(language.English).String(trend))

	fmt.Println()
	fmt.Println("Support Levels:")
	if len(supports) == 0 {
		fmt.Println("  (none detected)")
	}
	for i, s := range supports {
		fmt.Printf("  S%d: $%s\n", i+1, formatPrice(s))
	}

	fmt.Println()
	fmt.Println("Resistance Levels:")
	if len(resistances) == 0 {
		fmt.Println("  (none detected)")
	}
	for i, r := range resistances {
		fmt.Printf("  R%d: $%s\n", i+1, formatPrice(r))
	}

	return nil
}

func resolveLanguage(cfg *config.Config) string {
	if langFlag != "" {
		return langFlag
	}
	return cfg.AI.Language
}

func runAdvise(cmd *cobra.Command, args []string, detailed bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if cfg.AI.APIKey == "" {
		return fmt.Errorf("ai.api_key not configured — set it in config.yaml")
	}

	var advisor ai.Advisor
	switch strings.ToLower(cfg.AI.Provider) {
	case "openai":
		advisor = ai.NewOpenAIAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	case "anthropic", "":
		advisor = ai.NewAnthropicAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	default:
		return fmt.Errorf("unknown AI provider: %s", cfg.AI.Provider)
	}

	client := binance.NewClient(cfg.Binance.BaseURL)
	lang := resolveLanguage(cfg)

	symbols := cfg.Symbols
	if len(args) > 0 {
		symbols = make([]string, len(args))
		for i, arg := range args {
			symbols[i] = resolveSymbol(arg)
		}
	}

	for i, symbol := range symbols {
		if i > 0 {
			fmt.Println()
		}
		if detailed {
			if err := adviseSymbolDetailed(client, advisor, symbol, lang); err != nil {
				fmt.Fprintf(os.Stderr, "Error advising %s: %v\n", symbol, err)
			}
		} else {
			if err := adviseSymbol(client, advisor, symbol, lang); err != nil {
				fmt.Fprintf(os.Stderr, "Error advising %s: %v\n", symbol, err)
			}
		}
	}
	return nil
}

func adviseSymbol(client *binance.Client, advisor ai.Advisor, symbol, lang string) error {
	price, err := client.GetPrice(symbol)
	if err != nil {
		return err
	}

	klines, err := client.GetKlines(symbol, "4h", 100)
	if err != nil {
		return err
	}

	trend := analysis.DetectTrend(klines)
	supports, resistances := analysis.FindSupportResistance(klines, 5, 0.01)

	market := ai.MarketData{
		Symbol:      symbol,
		Price:       price,
		Trend:       trend,
		Supports:    supports,
		Resistances: resistances,
		Language:    lang,
	}

	// Enrich with goal context if available
	var aiGoal *ai.Goal
	cfg, err := config.Load()
	if err == nil {
		for _, gc := range cfg.Goals {
			if resolveSymbol(gc.Symbol) == symbol {
				store, storeErr := openStore()
				if storeErr == nil {
					holding, holdErr := store.GetHolding(symbol)
					store.Close()
					if holdErr == nil {
						aiGoal = &ai.Goal{
							Symbol:      gc.Symbol,
							TargetQty:   gc.TargetQty,
							PortionSize: gc.PortionSize,
							CurrentQty:  holding.Quantity,
							AvgPrice:    holding.AvgPrice,
						}
					}
				}
				break
			}
		}
	}

	rec, err := advisor.GetRecommendation(context.Background(), market, aiGoal)
	if err != nil {
		return fmt.Errorf("getting recommendation: %w", err)
	}

	displayName := formatSymbol(symbol)
	titleCaser := cases.Title(language.English)

	fmt.Printf("=== %s AI Advice ===\n", displayName)
	fmt.Printf("Action:     %s\n", titleCaser.String(rec.Action))
	fmt.Printf("Reasoning:  %s\n", rec.Reasoning)
	if rec.EntryPrice > 0 {
		fmt.Printf("Entry:      $%s\n", formatPrice(rec.EntryPrice))
	}
	if rec.StopLoss > 0 {
		fmt.Printf("Stop Loss:  $%s\n", formatPrice(rec.StopLoss))
	}
	if rec.TakeProfit > 0 {
		fmt.Printf("Take Profit: $%s\n", formatPrice(rec.TakeProfit))
	}

	return nil
}

func adviseSymbolDetailed(client *binance.Client, advisor ai.Advisor, symbol, lang string) error {
	price, err := client.GetPrice(symbol)
	if err != nil {
		return err
	}

	klines, err := client.GetKlines(symbol, "4h", 100)
	if err != nil {
		return err
	}

	trend := analysis.DetectTrend(klines)
	supports, resistances := analysis.FindSupportResistance(klines, 5, 0.01)

	market := ai.MarketData{
		Symbol:      symbol,
		Price:       price,
		Trend:       trend,
		Supports:    supports,
		Resistances: resistances,
		Language:    lang,
	}

	var aiGoal *ai.Goal
	cfg, err := config.Load()
	if err == nil {
		for _, gc := range cfg.Goals {
			if resolveSymbol(gc.Symbol) == symbol {
				store, storeErr := openStore()
				if storeErr == nil {
					holding, holdErr := store.GetHolding(symbol)
					store.Close()
					if holdErr == nil {
						aiGoal = &ai.Goal{
							Symbol:      gc.Symbol,
							TargetQty:   gc.TargetQty,
							PortionSize: gc.PortionSize,
							CurrentQty:  holding.Quantity,
							AvgPrice:    holding.AvgPrice,
						}
					}
				}
				break
			}
		}
	}

	rec, err := advisor.GetDetailedRecommendation(context.Background(), market, aiGoal)
	if err != nil {
		return fmt.Errorf("getting detailed recommendation: %w", err)
	}

	displayName := formatSymbol(symbol)
	titleCaser := cases.Title(language.English)

	fmt.Printf("=== %s Strategy ===\n", displayName)
	fmt.Printf("Summary:     %s\n", rec.Summary)
	fmt.Printf("Trend:       %s\n", titleCaser.String(rec.Trend))

	fmt.Println()
	fmt.Println("Orders:")
	for i, o := range rec.Orders {
		fmt.Printf("  %d. %s  %.0f%% @ $%s — %s\n",
			i+1,
			strings.ToUpper(o.Action),
			o.Allocation,
			formatPrice(o.Price),
			o.Rationale,
		)
	}

	fmt.Println()
	if rec.StopLoss > 0 {
		fmt.Printf("Stop Loss:   $%s\n", formatPrice(rec.StopLoss))
	}
	if rec.RiskReward != "" {
		fmt.Printf("Risk/Reward: %s\n", rec.RiskReward)
	}

	if rec.Analysis != "" {
		fmt.Println()
		fmt.Println("Analysis:")
		for _, line := range strings.Split(rec.Analysis, "\n") {
			fmt.Printf("  %s\n", line)
		}
	}

	return nil
}

func runServe(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if cfg.Telegram.BotToken == "" || cfg.Telegram.ChatID == "" {
		return fmt.Errorf("telegram.bot_token and telegram.chat_id must be configured")
	}
	if cfg.AI.APIKey == "" {
		return fmt.Errorf("ai.api_key not configured — set it in config.yaml")
	}

	var advisor ai.Advisor
	switch strings.ToLower(cfg.AI.Provider) {
	case "openai":
		advisor = ai.NewOpenAIAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	case "anthropic", "":
		advisor = ai.NewAnthropicAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	default:
		return fmt.Errorf("unknown AI provider: %s", cfg.AI.Provider)
	}

	client := binance.NewClient(cfg.Binance.BaseURL)
	tg := telegram.NewClient(cfg.Telegram.BotToken, cfg.Telegram.ChatID)
	lang := resolveLanguage(cfg)
	notifier := notify.NewNotifier(client, advisor, tg, cfg.Symbols, lang)

	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()
	notifier.SetStore(store)
	notifier.SetGoals(cfg.Goals)

	c := cron.New()

	if _, err := c.AddFunc(cfg.Schedule.Simple, func() {
		log.Println("Running simple analysis...")
		notifier.RunSimple()
	}); err != nil {
		return fmt.Errorf("invalid simple schedule %q: %w", cfg.Schedule.Simple, err)
	}

	if _, err := c.AddFunc(cfg.Schedule.Detailed, func() {
		log.Println("Running detailed analysis...")
		notifier.RunDetailed()
	}); err != nil {
		return fmt.Errorf("invalid detailed schedule %q: %w", cfg.Schedule.Detailed, err)
	}

	if _, err := c.AddFunc(cfg.Schedule.Portfolio, func() {
		log.Println("Running portfolio notification...")
		notifier.RunPortfolio()
	}); err != nil {
		return fmt.Errorf("invalid portfolio schedule %q: %w", cfg.Schedule.Portfolio, err)
	}

	if _, err := c.AddFunc(cfg.Schedule.Goals, func() {
		log.Println("Running goals notification...")
		notifier.RunGoals()
	}); err != nil {
		return fmt.Errorf("invalid goals schedule %q: %w", cfg.Schedule.Goals, err)
	}

	c.Start()

	log.Printf("Service started. Simple: %s | Detailed: %s | Portfolio: %s | Goals: %s",
		cfg.Schedule.Simple, cfg.Schedule.Detailed, cfg.Schedule.Portfolio, cfg.Schedule.Goals)
	log.Println("Running initial simple analysis...")
	notifier.RunSimple()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	log.Println("Shutting down...")
	c.Stop()
	return nil
}

func runTestNotify(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if cfg.Telegram.BotToken == "" || cfg.Telegram.ChatID == "" {
		return fmt.Errorf("telegram.bot_token and telegram.chat_id must be configured")
	}

	tg := telegram.NewClient(cfg.Telegram.BotToken, cfg.Telegram.ChatID)

	if len(args) == 0 {
		fmt.Println("Sending test message to Telegram...")
		if err := tg.SendMessage("✅ *crypto-pilot* connected successfully"); err != nil {
			return fmt.Errorf("sending test message: %w", err)
		}
		fmt.Println("Message sent successfully.")
		return nil
	}

	if cfg.AI.APIKey == "" {
		return fmt.Errorf("ai.api_key not configured — set it in config.yaml")
	}

	var advisor ai.Advisor
	switch strings.ToLower(cfg.AI.Provider) {
	case "openai":
		advisor = ai.NewOpenAIAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	case "anthropic", "":
		advisor = ai.NewAnthropicAdvisor(cfg.AI.APIKey, cfg.AI.Model)
	default:
		return fmt.Errorf("unknown AI provider: %s", cfg.AI.Provider)
	}

	symbol := resolveSymbol(args[0])
	client := binance.NewClient(cfg.Binance.BaseURL)
	lang := resolveLanguage(cfg)
	notifier := notify.NewNotifier(client, advisor, tg, nil, lang)

	fmt.Printf("Sending %s analysis to Telegram...\n", formatSymbol(symbol))
	if err := notifier.RunSimpleFor(symbol); err != nil {
		return fmt.Errorf("test notification for %s: %w", formatSymbol(symbol), err)
	}
	fmt.Println("Message sent successfully.")
	return nil
}

func openStore() (*portfolio.Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".config", "crypto-pilot")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	return portfolio.NewStore(filepath.Join(dir, "portfolio.db"))
}

func runPortfolio(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()

	client := binance.NewClient(cfg.Binance.BaseURL)
	tracker := portfolio.NewTracker(store, client)

	summary, err := tracker.Summary()
	if err != nil {
		return fmt.Errorf("fetching portfolio summary: %w", err)
	}

	if len(summary.Holdings) == 0 {
		fmt.Println("No holdings. Use 'crypto-pilot portfolio add <symbol> <qty> <price>' to record a buy.")
		return nil
	}

	fmt.Println("=== Portfolio ===")
	for _, h := range summary.Holdings {
		pnlSign := "+"
		if h.PnL < 0 {
			pnlSign = ""
		}
		fmt.Printf("  %s: %.6f @ avg $%s (now $%s) | Value: $%s | PnL: %s$%.2f (%.1f%%)",
			formatSymbol(h.Symbol),
			h.Quantity,
			formatPrice(h.AvgPrice),
			formatPrice(h.CurrentPrice),
			formatPrice(h.Value),
			pnlSign,
			h.PnL,
			h.PnLPercent,
		)
		if h.RealizedPnL != 0 {
			rpSign := "+"
			if h.RealizedPnL < 0 {
				rpSign = ""
			}
			fmt.Printf(" | Realized: %s$%.2f", rpSign, h.RealizedPnL)
		}
		if h.LastTxDate != nil {
			fmt.Printf(" | Last tx: %s", h.LastTxDate.Format("2006-01-02 15:04"))
		}
		fmt.Println()
	}
	fmt.Println()
	pnlSign := "+"
	if summary.TotalPnL < 0 {
		pnlSign = ""
	}
	fmt.Printf("Total Value: $%s | Unrealized PnL: %s$%.2f",
		formatPrice(summary.TotalValue), pnlSign, summary.TotalPnL)
	if summary.TotalRealizedPnL != 0 {
		rpSign := "+"
		if summary.TotalRealizedPnL < 0 {
			rpSign = ""
		}
		fmt.Printf(" | Realized PnL: %s$%.2f", rpSign, summary.TotalRealizedPnL)
	}
	fmt.Println()
	return nil
}

func runPortfolioAdd(cmd *cobra.Command, args []string) error {
	symbol := resolveSymbol(args[0])
	qty, err := strconv.ParseFloat(args[1], 64)
	if err != nil {
		return fmt.Errorf("invalid quantity: %w", err)
	}
	price, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		return fmt.Errorf("invalid price: %w", err)
	}

	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()

	if err := store.RecordBuy(symbol, qty, price); err != nil {
		return fmt.Errorf("recording buy: %w", err)
	}

	fmt.Printf("Recorded: BUY %.6f %s @ $%s\n", qty, formatSymbol(symbol), formatPrice(price))
	return nil
}

func runPortfolioSell(cmd *cobra.Command, args []string) error {
	symbol := resolveSymbol(args[0])
	qty, err := strconv.ParseFloat(args[1], 64)
	if err != nil {
		return fmt.Errorf("invalid quantity: %w", err)
	}
	price, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		return fmt.Errorf("invalid price: %w", err)
	}

	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()

	if err := store.RecordSell(symbol, qty, price); err != nil {
		return fmt.Errorf("recording sell: %w", err)
	}

	fmt.Printf("Recorded: SELL %.6f %s @ $%s\n", qty, formatSymbol(symbol), formatPrice(price))
	return nil
}

func runPortfolioHistory(cmd *cobra.Command, args []string) error {
	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()

	symbol := ""
	if len(args) > 0 {
		symbol = resolveSymbol(args[0])
	}

	txns, err := store.GetTransactions(symbol, 20)
	if err != nil {
		return fmt.Errorf("fetching transactions: %w", err)
	}

	if len(txns) == 0 {
		fmt.Println("No transactions found.")
		return nil
	}

	fmt.Println("=== Transaction History ===")
	fmt.Printf("  %-19s  %-10s  %-4s  %12s  %12s\n", "Date", "Symbol", "Side", "Quantity", "Price")
	fmt.Printf("  %-19s  %-10s  %-4s  %12s  %12s\n", "---", "------", "----", "--------", "-----")
	for _, tx := range txns {
		fmt.Printf("  %-19s  %-10s  %-4s  %12.6f  $%s\n",
			tx.Timestamp.Format("2006-01-02 15:04:05"),
			formatSymbol(tx.Symbol),
			strings.ToUpper(tx.Side),
			tx.Quantity,
			formatPrice(tx.Price),
		)
	}
	return nil
}

func runGoal(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if len(cfg.Goals) == 0 {
		fmt.Println("No goals configured. Add goals to config.yaml:")
		fmt.Println("  goals:")
		fmt.Println("    - symbol: ETH")
		fmt.Println("      target_qty: 0.2")
		fmt.Println("      portion_size: 0.01")
		return nil
	}

	store, err := openStore()
	if err != nil {
		return fmt.Errorf("opening portfolio: %w", err)
	}
	defer store.Close()

	fmt.Println("=== Goal Progress ===")
	for _, gc := range cfg.Goals {
		symbol := resolveSymbol(gc.Symbol)
		holding, err := store.GetHolding(symbol)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error fetching holding for %s: %v\n", symbol, err)
			continue
		}

		g := goal.Goal{
			Symbol:      gc.Symbol,
			TargetQty:   gc.TargetQty,
			PortionSize: gc.PortionSize,
		}
		progress := goal.CalcProgress(g, holding.Quantity, holding.AvgPrice)
		fmt.Printf("  %s\n", progress)
	}
	return nil
}

func resolveSymbol(input string) string {
	s := strings.ToUpper(input)
	if !strings.HasSuffix(s, "USDT") {
		s += "USDT"
	}
	return s
}

func formatSymbol(symbol string) string {
	s := strings.ToUpper(symbol)
	if strings.HasSuffix(s, "USDT") {
		base := s[:len(s)-4]
		return base + "/USDT"
	}
	return s
}

func formatPrice(price float64) string {
	if price >= 1000 {
		whole := int64(price)
		frac := price - float64(whole)
		s := fmt.Sprintf("%d", whole)
		// Add comma separators
		result := addCommas(s)
		return result + fmt.Sprintf("%.2f", frac)[1:]
	}
	if price >= 1 {
		return fmt.Sprintf("%.2f", price)
	}
	return fmt.Sprintf("%.6f", price)
}

func addCommas(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var result strings.Builder
	remainder := n % 3
	if remainder > 0 {
		result.WriteString(s[:remainder])
	}
	for i := remainder; i < n; i += 3 {
		if result.Len() > 0 {
			result.WriteByte(',')
		}
		result.WriteString(s[i : i+3])
	}
	return result.String()
}
