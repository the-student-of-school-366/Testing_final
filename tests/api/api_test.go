package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/anand/itmo-shop/internal/model"
	"github.com/anand/itmo-shop/internal/testsupport"
)

func TestAPI01_createOrderOverHttp(t *testing.T) {
	stand := testsupport.New(t)
	created := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"  Книга  ","quantity":1}`))
	if created.Status != 201 {
		t.Fatalf("status = %d, body = %s", created.Status, created.Body)
	}
	if ct := created.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type = %q", ct)
	}
	var order model.Order
	mustJSON(t, created.Body, &order)
	if order.Owner != "alice" || order.Title != "Книга" || order.Quantity != 1 || order.TotalRub != 1000 || order.Status != "NEW" {
		t.Fatalf("order = %+v", order)
	}
	if !uuidRe.MatchString(order.ID) {
		t.Fatalf("id = %q, want uuid", order.ID)
	}

	got := stand.Request(httpGet, "/api/orders/"+order.ID, "alice", nil)
	if got.Status != 200 {
		t.Fatalf("read status = %d, body = %s", got.Status, got.Body)
	}
	var again model.Order
	mustJSON(t, got.Body, &again)
	if again != order {
		t.Fatalf("stored = %+v, created = %+v", again, order)
	}
}

func TestAPI02_invalidQuantityIsRejected(t *testing.T) {
	stand := testsupport.New(t)
	res := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"Лишняя","quantity":6}`))
	if res.Status != 400 {
		t.Fatalf("status = %d, body = %s", res.Status, res.Body)
	}
	var problem model.ErrorBody
	mustJSON(t, res.Body, &problem)
	if problem.Code != "VALIDATION" || problem.Message != "Количество: целое число от 1 до 5" {
		t.Fatalf("error = %+v", problem)
	}
	if countOrders(t, stand, "alice") != 0 {
		t.Fatal("invalid quantity created a row")
	}
}

func TestAPI03_anotherUserCannotRead(t *testing.T) {
	// Tag: api, smoke. Foreign read must be 403 and must not leak the title.
	stand := testsupport.New(t)
	const title = "Секретная-книга-API03"
	created := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"`+title+`","quantity":2}`))
	if created.Status != 201 {
		t.Fatalf("create status = %d, body = %s", created.Status, created.Body)
	}
	var order model.Order
	mustJSON(t, created.Body, &order)

	foreign := stand.Request(httpGet, "/api/orders/"+order.ID, "bob", nil)
	if foreign.Status != 403 {
		t.Fatalf("status = %d, body = %s", foreign.Status, foreign.Body)
	}
	var problem model.ErrorBody
	mustJSON(t, foreign.Body, &problem)
	if problem.Code != "FORBIDDEN" {
		t.Fatalf("code = %q", problem.Code)
	}
	if strings.Contains(string(foreign.Body), title) || strings.Contains(string(foreign.Body), order.ID) {
		t.Fatalf("forbidden body leaks order data: %s", foreign.Body)
	}
	var keys map[string]any
	mustJSON(t, foreign.Body, &keys)
	if len(keys) != 2 || keys["code"] == nil || keys["message"] == nil {
		t.Fatalf("forbidden JSON = %s", foreign.Body)
	}

	own := stand.Request(httpGet, "/api/orders/"+order.ID, "alice", nil)
	if own.Status != 200 {
		t.Fatalf("owner lost the order: %d %s", own.Status, own.Body)
	}
}

func TestExtra_cancelAuthAndList(t *testing.T) {
	stand := testsupport.New(t)

	health := stand.Request(httpGet, "/api/health", "", nil)
	if health.Status != 200 {
		t.Fatalf("health = %d", health.Status)
	}
	noToken := stand.Request(httpGet, "/api/orders", "", nil)
	unknown := stand.Request(httpGet, "/api/orders", "mallory", nil)
	if noToken.Status != 401 || unknown.Status != 401 {
		t.Fatalf("no token %d, unknown token %d", noToken.Status, unknown.Status)
	}

	alice := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"Алиса","quantity":4}`))
	bob := stand.Request(httpPost, "/api/orders", "bob", []byte(`{"title":"Борис","quantity":5}`))
	if alice.Status != 201 || bob.Status != 201 {
		t.Fatalf("create alice=%d bob=%d", alice.Status, bob.Status)
	}
	var aliceOrder, bobOrder model.Order
	mustJSON(t, alice.Body, &aliceOrder)
	mustJSON(t, bob.Body, &bobOrder)
	if aliceOrder.TotalRub != 3600 || bobOrder.TotalRub != 4500 {
		t.Fatalf("totals alice=%d bob=%d", aliceOrder.TotalRub, bobOrder.TotalRub)
	}

	list := stand.Request(httpGet, "/api/orders", "alice", nil)
	var rows []model.Order
	mustJSON(t, list.Body, &rows)
	if len(rows) != 1 || rows[0].ID != aliceOrder.ID {
		t.Fatalf("alice list = %+v", rows)
	}

	stolen := stand.Request(httpPost, "/api/orders/"+aliceOrder.ID+"/cancel", "bob", nil)
	if stolen.Status != 403 || strings.Contains(string(stolen.Body), "Алиса") {
		t.Fatalf("foreign cancel = %d %s", stolen.Status, stolen.Body)
	}
	still := stand.Request(httpGet, "/api/orders/"+aliceOrder.ID, "alice", nil)
	var fresh model.Order
	mustJSON(t, still.Body, &fresh)
	if fresh.Status != "NEW" {
		t.Fatalf("foreign cancel changed status to %s", fresh.Status)
	}

	missing := stand.Request(httpGet, "/api/orders/missing-id", "alice", nil)
	if missing.Status != 404 {
		t.Fatalf("missing = %d %s", missing.Status, missing.Body)
	}

	cancelled := stand.Request(httpPost, "/api/orders/"+aliceOrder.ID+"/cancel", "alice", nil)
	if cancelled.Status != 200 {
		t.Fatalf("cancel = %d %s", cancelled.Status, cancelled.Body)
	}
	var after model.Order
	mustJSON(t, cancelled.Body, &after)
	if after.Status != "CANCELLED" {
		t.Fatalf("status = %s", after.Status)
	}
	again := stand.Request(httpPost, "/api/orders/"+aliceOrder.ID+"/cancel", "alice", nil)
	var conflict model.ErrorBody
	mustJSON(t, again.Body, &conflict)
	if again.Status != 409 || conflict.Code != "ALREADY_CANCELLED" {
		t.Fatalf("second cancel = %d %+v", again.Status, conflict)
	}
}

func TestExtra_titleBounds(t *testing.T) {
	stand := testsupport.New(t)
	okTitle := strings.Repeat("я", 80)
	ok := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"`+okTitle+`","quantity":1}`))
	if ok.Status != 201 {
		t.Fatalf("80 chars: %d %s", ok.Status, ok.Body)
	}
	tooLong := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"`+strings.Repeat("я", 81)+`","quantity":1}`))
	blank := stand.Request(httpPost, "/api/orders", "alice", []byte(`{"title":"   ","quantity":1}`))
	if tooLong.Status != 400 || blank.Status != 400 {
		t.Fatalf("81=%d blank=%d", tooLong.Status, blank.Status)
	}
	if countOrders(t, stand, "alice") != 1 {
		t.Fatal("rejected titles were stored")
	}
}

const (
	httpGet  = "GET"
	httpPost = "POST"
)

func countOrders(t *testing.T, stand *testsupport.Support, user string) int {
	t.Helper()
	res := stand.Request(httpGet, "/api/orders", user, nil)
	if res.Status != 200 {
		t.Fatalf("list status = %d", res.Status)
	}
	var rows []model.Order
	mustJSON(t, res.Body, &rows)
	return len(rows)
}

func mustJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("json %s: %v", body, err)
	}
}
