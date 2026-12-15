package ui

import (
	"strings"
	"testing"

	"github.com/anand/itmo-shop/internal/testsupport"
	"github.com/mxschmitt/playwright-go"
)

func TestUI01_createAndCancelInBrowser(t *testing.T) {
	// Tag: ui, smoke. Real Chromium: create 3 items, see 2700 NEW, cancel, see CANCELLED.
	stand := testsupport.New(t)
	page := stand.Page(t)

	if err := page.Locator("#title").Fill("Книга"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#quantity").Fill("3"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#create button[type=submit]").Click(); err != nil {
		t.Fatal(err)
	}
	waitText(t, page, "#message", "Заказ создан")

	row := page.Locator("#orders tr")
	text := inner(t, row)
	for _, part := range []string{"Книга", "3", "2700", "NEW"} {
		if !strings.Contains(text, part) {
			t.Fatalf("row %q does not contain %q", text, part)
		}
	}

	if err := page.Locator("#orders tr").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Отменить"}).Click(); err != nil {
		t.Fatal(err)
	}
	waitText(t, page, "#message", "Заказ отменён")
	after := inner(t, page.Locator("#orders tr"))
	if !strings.Contains(after, "CANCELLED") {
		t.Fatalf("row after cancel = %q", after)
	}
	if strings.Contains(after, "NEW") {
		t.Fatalf("row still looks new: %q", after)
	}
}

func TestUI02_showServerValidationError(t *testing.T) {
	stand := testsupport.New(t)
	page := stand.Page(t)

	novalidate, err := page.Locator("#create").Evaluate("el => el.noValidate", nil)
	if err != nil {
		t.Fatal(err)
	}
	if novalidate != true {
		t.Fatalf("novalidate = %#v", novalidate)
	}

	if err := page.Locator("#title").Fill("   "); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#quantity").Fill("1"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#create button[type=submit]").Click(); err != nil {
		t.Fatal(err)
	}
	waitText(t, page, "#message", "Название: от 1 до 80 символов после удаления пробелов по краям")

	count, err := page.Locator("#orders tr").Count()
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("order rows = %d, want 0", count)
	}
}

func waitText(t *testing.T, page playwright.Page, selector, text string) {
	t.Helper()
	err := page.Locator(selector, playwright.PageLocatorOptions{HasText: text}).WaitFor()
	if err != nil {
		current, _ := page.Locator(selector).TextContent()
		t.Fatalf("wait %s %q: %v (now %q)", selector, text, err, current)
	}
}

func inner(t *testing.T, locator playwright.Locator) string {
	t.Helper()
	text, err := locator.InnerText()
	if err != nil {
		t.Fatal(err)
	}
	return text
}
