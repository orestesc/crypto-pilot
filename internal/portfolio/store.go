package portfolio

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Holding struct {
	Symbol      string
	Quantity    float64
	AvgPrice    float64
	RealizedPnL float64
}

type Transaction struct {
	ID        int64
	Symbol    string
	Side      string // "buy" or "sell"
	Quantity  float64
	Price     float64
	Timestamp time.Time
}

type Store struct {
	db *sql.DB
}

func NewStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating database: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS holdings (
			symbol   TEXT PRIMARY KEY,
			quantity REAL NOT NULL DEFAULT 0,
			avg_price REAL NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS transactions (
			id        INTEGER PRIMARY KEY AUTOINCREMENT,
			symbol    TEXT NOT NULL,
			side      TEXT NOT NULL,
			quantity  REAL NOT NULL,
			price     REAL NOT NULL,
			timestamp DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return err
	}

	return addColumnIfNotExists(db, "holdings", "realized_pnl", "REAL NOT NULL DEFAULT 0")
}

func addColumnIfNotExists(db *sql.DB, table, column, colDef string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dfltValue *string
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return err
		}
		if name == column {
			return nil // column already exists
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, colDef))
	return err
}

func (s *Store) GetHoldings() ([]Holding, error) {
	rows, err := s.db.Query("SELECT symbol, quantity, avg_price, realized_pnl FROM holdings WHERE quantity > 0 OR realized_pnl != 0 ORDER BY symbol")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var holdings []Holding
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.Symbol, &h.Quantity, &h.AvgPrice, &h.RealizedPnL); err != nil {
			return nil, err
		}
		holdings = append(holdings, h)
	}
	return holdings, rows.Err()
}

func (s *Store) GetHolding(symbol string) (*Holding, error) {
	var h Holding
	err := s.db.QueryRow("SELECT symbol, quantity, avg_price, realized_pnl FROM holdings WHERE symbol = ?", symbol).
		Scan(&h.Symbol, &h.Quantity, &h.AvgPrice, &h.RealizedPnL)
	if err == sql.ErrNoRows {
		return &Holding{Symbol: symbol}, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (s *Store) RecordBuy(symbol string, quantity, price float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Record transaction
	_, err = tx.Exec(
		"INSERT INTO transactions (symbol, side, quantity, price, timestamp) VALUES (?, 'buy', ?, ?, ?)",
		symbol, quantity, price, time.Now(),
	)
	if err != nil {
		return err
	}

	// Update holding with weighted average
	var currentQty, currentAvg float64
	err = tx.QueryRow("SELECT quantity, avg_price FROM holdings WHERE symbol = ?", symbol).
		Scan(&currentQty, &currentAvg)
	if err == sql.ErrNoRows {
		_, err = tx.Exec("INSERT INTO holdings (symbol, quantity, avg_price, realized_pnl) VALUES (?, ?, ?, 0)",
			symbol, quantity, price)
	} else if err == nil {
		newQty := currentQty + quantity
		newAvg := (currentQty*currentAvg + quantity*price) / newQty
		_, err = tx.Exec("UPDATE holdings SET quantity = ?, avg_price = ? WHERE symbol = ?",
			newQty, newAvg, symbol)
	}
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) RecordSell(symbol string, quantity, price float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Check current holding
	var currentQty, avgPrice, realizedPnL float64
	err = tx.QueryRow("SELECT quantity, avg_price, realized_pnl FROM holdings WHERE symbol = ?", symbol).
		Scan(&currentQty, &avgPrice, &realizedPnL)
	if err == sql.ErrNoRows || currentQty < quantity {
		return fmt.Errorf("insufficient holdings: have %.6f, want to sell %.6f", currentQty, quantity)
	}
	if err != nil {
		return err
	}

	// Record transaction
	_, err = tx.Exec(
		"INSERT INTO transactions (symbol, side, quantity, price, timestamp) VALUES (?, 'sell', ?, ?, ?)",
		symbol, quantity, price, time.Now(),
	)
	if err != nil {
		return err
	}

	// Update holding (avg_price stays the same on sell, accumulate realized PnL)
	newQty := currentQty - quantity
	sellPnL := (price - avgPrice) * quantity
	newRealizedPnL := realizedPnL + sellPnL
	_, err = tx.Exec("UPDATE holdings SET quantity = ?, realized_pnl = ? WHERE symbol = ?",
		newQty, newRealizedPnL, symbol)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) GetLastTransaction(symbol string) (*Transaction, error) {
	var t Transaction
	err := s.db.QueryRow(
		"SELECT id, symbol, side, quantity, price, timestamp FROM transactions WHERE symbol = ? ORDER BY timestamp DESC LIMIT 1",
		symbol,
	).Scan(&t.ID, &t.Symbol, &t.Side, &t.Quantity, &t.Price, &t.Timestamp)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) GetTransactions(symbol string, limit int) ([]Transaction, error) {
	query := "SELECT id, symbol, side, quantity, price, timestamp FROM transactions"
	var args []any
	if symbol != "" {
		query += " WHERE symbol = ?"
		args = append(args, symbol)
	}
	query += " ORDER BY timestamp DESC"
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var txns []Transaction
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(&t.ID, &t.Symbol, &t.Side, &t.Quantity, &t.Price, &t.Timestamp); err != nil {
			return nil, err
		}
		txns = append(txns, t)
	}
	return txns, rows.Err()
}
