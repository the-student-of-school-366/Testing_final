package storage

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/anand/itmo-shop/internal/model"
	_ "modernc.org/sqlite"
)

const schema = `CREATE TABLE IF NOT EXISTS orders (
  id VARCHAR(36) PRIMARY KEY,
  owner VARCHAR(30) NOT NULL,
  title VARCHAR(80) NOT NULL,
  quantity INT NOT NULL CHECK(quantity BETWEEN 1 AND 5),
  total_rub INT NOT NULL CHECK(total_rub > 0),
  status VARCHAR(16) NOT NULL CHECK(status IN ('NEW','CANCELLED'))
)`

// DB is a real SQLite database. A named in-memory DSN dies with the last connection,
// so anchor is held until Close — the same idea as the H2 anchor in the Java starter.
type DB struct {
	sql    *sql.DB
	anchor *sql.Conn
}

// MemoryDSN is an isolated in-memory database. name must be unique per test.
func MemoryDSN(name string) string {
	return "file:" + name + "?mode=memory&cache=shared&_pragma=busy_timeout(5000)"
}

// Open creates the orders table. The caller must Close the database.
func Open(dsn string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(4)
	ctx := context.Background()
	anchor, err := sqlDB.Conn(ctx)
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if _, err := anchor.ExecContext(ctx, schema); err != nil {
		_ = anchor.Close()
		_ = sqlDB.Close()
		return nil, err
	}
	return &DB{sql: sqlDB, anchor: anchor}, nil
}

// Connection is a pooled connection for direct SQL checks in DB tests.
func (d *DB) Connection(ctx context.Context) (*sql.Conn, error) {
	return d.sql.Conn(ctx)
}

// Close drops the anchor. After that the in-memory database is gone.
func (d *DB) Close() error {
	errAnchor := d.anchor.Close()
	errSQL := d.sql.Close()
	if errAnchor != nil {
		return errAnchor
	}
	return errSQL
}

func (d *DB) Insert(order model.Order) error {
	ctx := context.Background()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return fmt.Errorf("database insert failed: %w", err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, "INSERT INTO orders VALUES (?,?,?,?,?,?)")
	if err != nil {
		return fmt.Errorf("database insert failed: %w", err)
	}
	defer stmt.Close()
	_, err = stmt.ExecContext(ctx, order.ID, order.Owner, order.Title, order.Quantity, order.TotalRub, order.Status)
	if err != nil {
		return fmt.Errorf("database insert failed: %w", err)
	}
	return nil
}

func (d *DB) Find(id string) (model.Order, bool, error) {
	ctx := context.Background()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return model.Order{}, false, fmt.Errorf("database read failed: %w", err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, "SELECT id, owner, title, quantity, total_rub, status FROM orders WHERE id=?")
	if err != nil {
		return model.Order{}, false, fmt.Errorf("database read failed: %w", err)
	}
	defer stmt.Close()
	var order model.Order
	err = stmt.QueryRowContext(ctx, id).Scan(&order.ID, &order.Owner, &order.Title, &order.Quantity, &order.TotalRub, &order.Status)
	if err == sql.ErrNoRows {
		return model.Order{}, false, nil
	}
	if err != nil {
		return model.Order{}, false, fmt.Errorf("database read failed: %w", err)
	}
	return order, true, nil
}

func (d *DB) List(owner string) ([]model.Order, error) {
	ctx := context.Background()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("database list failed: %w", err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, "SELECT id, owner, title, quantity, total_rub, status FROM orders WHERE owner=? ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("database list failed: %w", err)
	}
	defer stmt.Close()
	rows, err := stmt.QueryContext(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("database list failed: %w", err)
	}
	defer rows.Close()
	orders := []model.Order{}
	for rows.Next() {
		var order model.Order
		if err := rows.Scan(&order.ID, &order.Owner, &order.Title, &order.Quantity, &order.TotalRub, &order.Status); err != nil {
			return nil, fmt.Errorf("database list failed: %w", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database list failed: %w", err)
	}
	return orders, nil
}

func (d *DB) Cancel(id, owner string) (bool, error) {
	ctx := context.Background()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("database update failed: %w", err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, "UPDATE orders SET status='CANCELLED' WHERE id=? AND owner=? AND status='NEW'")
	if err != nil {
		return false, fmt.Errorf("database update failed: %w", err)
	}
	defer stmt.Close()
	res, err := stmt.ExecContext(ctx, id, owner)
	if err != nil {
		return false, fmt.Errorf("database update failed: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("database update failed: %w", err)
	}
	return n == 1, nil
}
