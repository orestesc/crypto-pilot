package portfolio

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("creating store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestRecordBuy(t *testing.T) {
	store := testStore(t)

	if err := store.RecordBuy("ETHUSDT", 0.5, 1800); err != nil {
		t.Fatalf("recording buy: %v", err)
	}

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	if h.Quantity != 0.5 {
		t.Errorf("expected qty 0.5, got %f", h.Quantity)
	}
	if h.AvgPrice != 1800 {
		t.Errorf("expected avg price 1800, got %f", h.AvgPrice)
	}
}

func TestRecordBuy_WeightedAverage(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 1.0, 1000)
	store.RecordBuy("ETHUSDT", 1.0, 2000)

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	if h.Quantity != 2.0 {
		t.Errorf("expected qty 2.0, got %f", h.Quantity)
	}
	if h.AvgPrice != 1500 {
		t.Errorf("expected avg price 1500, got %f", h.AvgPrice)
	}
}

func TestRecordSell(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 1.0, 1800)
	if err := store.RecordSell("ETHUSDT", 0.5, 2000); err != nil {
		t.Fatalf("recording sell: %v", err)
	}

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	if h.Quantity != 0.5 {
		t.Errorf("expected qty 0.5, got %f", h.Quantity)
	}
}

func TestRecordSell_InsufficientHoldings(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 0.5, 1800)
	err := store.RecordSell("ETHUSDT", 1.0, 2000)
	if err == nil {
		t.Error("expected error for insufficient holdings")
	}
}

func TestGetHolding_NonExistent(t *testing.T) {
	store := testStore(t)

	h, err := store.GetHolding("BTCUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}
	if h.Quantity != 0 {
		t.Errorf("expected qty 0, got %f", h.Quantity)
	}
}

func TestGetHoldings_Empty(t *testing.T) {
	store := testStore(t)

	holdings, err := store.GetHoldings()
	if err != nil {
		t.Fatalf("getting holdings: %v", err)
	}
	if len(holdings) != 0 {
		t.Errorf("expected empty holdings, got %d", len(holdings))
	}
}

func TestGetTransactions(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 0.5, 1800)
	store.RecordBuy("ETHUSDT", 0.3, 1900)
	store.RecordSell("ETHUSDT", 0.2, 2000)

	txns, err := store.GetTransactions("ETHUSDT", 10)
	if err != nil {
		t.Fatalf("getting transactions: %v", err)
	}
	if len(txns) != 3 {
		t.Errorf("expected 3 transactions, got %d", len(txns))
	}
}

func TestRecordSell_RealizedPnL(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 1.0, 1000)
	store.RecordSell("ETHUSDT", 0.5, 1500)

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	// realized PnL = (1500 - 1000) * 0.5 = 250
	if h.RealizedPnL != 250 {
		t.Errorf("expected realized PnL 250, got %f", h.RealizedPnL)
	}
	if h.Quantity != 0.5 {
		t.Errorf("expected qty 0.5, got %f", h.Quantity)
	}
}

func TestRecordSell_RealizedPnL_Accumulates(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 2.0, 1000)
	store.RecordSell("ETHUSDT", 0.5, 1500) // PnL = (1500-1000)*0.5 = 250
	store.RecordSell("ETHUSDT", 0.5, 2000) // PnL = (2000-1000)*0.5 = 500

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	// accumulated = 250 + 500 = 750
	if h.RealizedPnL != 750 {
		t.Errorf("expected realized PnL 750, got %f", h.RealizedPnL)
	}
}

func TestRecordSell_RealizedPnL_Loss(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 1.0, 2000)
	store.RecordSell("ETHUSDT", 0.5, 1500)

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}

	// realized PnL = (1500 - 2000) * 0.5 = -250
	if h.RealizedPnL != -250 {
		t.Errorf("expected realized PnL -250, got %f", h.RealizedPnL)
	}
}

func TestGetLastTransaction(t *testing.T) {
	store := testStore(t)

	store.RecordBuy("ETHUSDT", 0.5, 1800)
	store.RecordBuy("ETHUSDT", 0.3, 1900)

	tx, err := store.GetLastTransaction("ETHUSDT")
	if err != nil {
		t.Fatalf("getting last transaction: %v", err)
	}
	if tx == nil {
		t.Fatal("expected transaction, got nil")
	}
	if tx.Quantity != 0.3 || tx.Price != 1900 {
		t.Errorf("expected last buy 0.3@1900, got %.6f@%.2f", tx.Quantity, tx.Price)
	}
}

func TestGetLastTransaction_NoTransactions(t *testing.T) {
	store := testStore(t)

	tx, err := store.GetLastTransaction("ETHUSDT")
	if err != nil {
		t.Fatalf("getting last transaction: %v", err)
	}
	if tx != nil {
		t.Errorf("expected nil, got %+v", tx)
	}
}

func TestMigration_AddsRealizedPnLColumn(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	// Create DB with old schema (no realized_pnl column)
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("opening db: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE holdings (
			symbol   TEXT PRIMARY KEY,
			quantity REAL NOT NULL DEFAULT 0,
			avg_price REAL NOT NULL DEFAULT 0
		);
		CREATE TABLE transactions (
			id        INTEGER PRIMARY KEY AUTOINCREMENT,
			symbol    TEXT NOT NULL,
			side      TEXT NOT NULL,
			quantity  REAL NOT NULL,
			price     REAL NOT NULL,
			timestamp DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		INSERT INTO holdings (symbol, quantity, avg_price) VALUES ('ETHUSDT', 1.0, 1800);
	`)
	if err != nil {
		t.Fatalf("creating old schema: %v", err)
	}
	db.Close()

	// Open via NewStore — migration should add column
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("opening store: %v", err)
	}
	defer store.Close()

	h, err := store.GetHolding("ETHUSDT")
	if err != nil {
		t.Fatalf("getting holding: %v", err)
	}
	if h.Quantity != 1.0 {
		t.Errorf("expected qty 1.0, got %f", h.Quantity)
	}
	if h.AvgPrice != 1800 {
		t.Errorf("expected avg price 1800, got %f", h.AvgPrice)
	}
	if h.RealizedPnL != 0 {
		t.Errorf("expected realized PnL 0, got %f", h.RealizedPnL)
	}
}

func TestNewStore_InvalidPath(t *testing.T) {
	_, err := NewStore(filepath.Join(os.DevNull, "impossible", "path.db"))
	if err == nil {
		t.Error("expected error for invalid path")
	}
}
