package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/anand/itmo-shop/internal/testsupport"
	"modernc.org/sqlite"
)

func TestDB01_savedOrderHasExpectedColumns(t *testing.T) {
	stand := testsupport.New(t)
	res := stand.Request("POST", "/api/orders", "alice", []byte(`{"title":"  Тетрадь  ","quantity":4}`))
	if res.Status != 201 {
		t.Fatalf("create = %d %s", res.Status, res.Body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body, &created); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	conn, err := stand.App.Database().Connection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, "SELECT owner, title, quantity, total_rub, status FROM orders WHERE id=?")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()

	var owner, title, status string
	var quantity, total int
	if err := stmt.QueryRowContext(ctx, created.ID).Scan(&owner, &title, &quantity, &total, &status); err != nil {
		t.Fatalf("select: %v", err)
	}
	if owner != "alice" || title != "Тетрадь" || quantity != 4 || total != 3600 || status != "NEW" {
		t.Fatalf("row = %s %s %d %d %s", owner, title, quantity, total, status)
	}
}

func TestDB02_databaseRejectsInvalidQuantity(t *testing.T) {
	stand := testsupport.New(t)
	ctx := context.Background()
	conn, err := stand.App.Database().Connection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	const id = "db02-quantity-zero"
	stmt, err := conn.PrepareContext(ctx, "INSERT INTO orders VALUES (?,?,?,?,?,?)")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	_, err = stmt.ExecContext(ctx, id, "alice", "Обход сервиса", 0, 1000, "NEW")
	if err == nil {
		t.Fatal("quantity 0 was inserted")
	}
	// SQLite reports SQLITE_CONSTRAINT_CHECK. H2 uses SQLState 23513 for the same CHECK.
	var sqlErr *sqlite.Error
	if !errors.As(err, &sqlErr) {
		t.Fatalf("error = %T %v, want *sqlite.Error", err, err)
	}
	if sqlErr.Code() != 275 && !strings.Contains(sqlErr.Error(), "CHECK") {
		t.Fatalf("code = %d, error = %v, want CHECK violation", sqlErr.Code(), sqlErr)
	}

	check, err := conn.PrepareContext(ctx, "SELECT COUNT(*) FROM orders WHERE id=?")
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var n int
	if err := check.QueryRowContext(ctx, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rows with rejected id = %d", n)
	}
}
