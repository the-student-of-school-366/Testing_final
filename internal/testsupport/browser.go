package testsupport

import (
	"os"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// Page opens the stand in real Chromium. Navigation waits for network idle,
// so the initial order list has finished before the test acts. No time.Sleep.
func (s *Support) Page(t *testing.T) playwright.Page {
	t.Helper()
	pw, err := playwright.Run()
	if err != nil {
		t.Fatalf("playwright: %v", err)
	}
	opts := playwright.BrowserTypeLaunchOptions{Headless: playwright.Bool(true)}
	if exe := os.Getenv("WORKSHOP_BROWSER"); exe != "" {
		opts.ExecutablePath = playwright.String(exe)
	}
	browser, err := pw.Chromium.Launch(opts)
	if err != nil {
		_ = pw.Stop()
		t.Fatalf("chromium: %v", err)
	}
	page, err := browser.NewPage()
	if err != nil {
		_ = browser.Close()
		_ = pw.Stop()
		t.Fatalf("page: %v", err)
	}
	page.SetDefaultTimeout(5000)
	t.Cleanup(func() {
		_ = page.Close()
		_ = browser.Close()
		_ = pw.Stop()
	})
	if _, err := page.Goto(s.App.BaseURL()+"/", playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
	}); err != nil {
		t.Fatalf("open ui: %v", err)
	}
	return page
}
