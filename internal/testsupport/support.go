package testsupport

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anand/itmo-shop/internal/app"
	"github.com/anand/itmo-shop/internal/config"
	"github.com/anand/itmo-shop/internal/storage"
)

// SmokeIDs is the regression selection: money boundary, foreign-order access, browser journey.
var SmokeIDs = []string{"UT02", "API03", "UI01"}

// Support is a fresh app: its own in-memory database and its own localhost port.
type Support struct {
	App    *app.App
	t      *testing.T
	client *http.Client
}

// New starts an isolated stand and closes it when the test ends.
func New(t *testing.T) *Support {
	t.Helper()
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		t.Fatal(err)
	}
	application, err := app.Start(config.Config{
		Port: 0,
		DSN:  storage.MemoryDSN("t" + hex.EncodeToString(buf[:])),
	})
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	t.Cleanup(func() { _ = application.Close() })
	return &Support{
		App:    application,
		t:      t,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// Response is one real HTTP exchange.
type Response struct {
	Status int
	Body   []byte
	Header http.Header
}

// Request sends a real HTTP call. user is "alice", "bob", or "" for no token.
// A nil body omits the entity. An empty non-nil slice sends an empty body.
func (s *Support) Request(method, path, user string, body []byte) Response {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequest(method, s.App.BaseURL()+path, reader)
	if err != nil {
		s.t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.Header.Set("Authorization", "Bearer student-"+user)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("read body: %v", err)
	}
	return Response{Status: resp.StatusCode, Body: data, Header: resp.Header.Clone()}
}
