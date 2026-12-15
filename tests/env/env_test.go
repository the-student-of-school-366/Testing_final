package env

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/anand/itmo-shop/internal/model"
	"github.com/anand/itmo-shop/internal/testsupport"
)

func TestEnv_httpAndRealDatabase(t *testing.T) {
	stand := testsupport.New(t)
	res := stand.Request("GET", "/api/health", "", nil)
	if res.Status != 200 {
		t.Fatalf("health = %d %s", res.Status, res.Body)
	}
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(res.Body, &health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "UP" || health.Version != model.AppVersion {
		t.Fatalf("health = %+v", health)
	}

	ctx := context.Background()
	conn, err := stand.App.Database().Connection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM orders").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("orders = %d, want 0", n)
	}
}

func TestEnv_browserCanOpenApplication(t *testing.T) {
	stand := testsupport.New(t)
	page := stand.Page(t)
	title, err := page.Title()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Заказы · Учебный релиз" {
		t.Fatalf("title = %q", title)
	}
}

func TestEnv_pipelineSignal(t *testing.T) {
	if os.Getenv("DEMO_FAIL") == "true" {
		t.Fatal("Контролируемое падение CI: DEMO_FAIL=true")
	}
}
