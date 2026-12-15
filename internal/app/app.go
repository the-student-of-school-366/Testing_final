package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/anand/itmo-shop/internal/config"
	"github.com/anand/itmo-shop/internal/handler"
	"github.com/anand/itmo-shop/internal/service"
	"github.com/anand/itmo-shop/internal/storage"
)

// SQLite must satisfy the service port. The check fails at compile time if a method drifts.
var _ service.Repository = (*storage.DB)(nil)

// App is the shop process: one SQLite database and one localhost HTTP server.
type App struct {
	db      *storage.DB
	server  *http.Server
	baseURL string
}

// Start listens on 127.0.0.1. Port 0 asks the OS for a free port — each test gets its own.
func Start(cfg config.Config) (*App, error) {
	db, err := storage.Open(cfg.DSN)
	if err != nil {
		return nil, err
	}
	svc := service.New(db)
	application := &App{db: db}
	application.server = &http.Server{
		Handler:           handler.New(svc, db),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.Port))
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	application.baseURL = "http://" + ln.Addr().String()
	go func() {
		if err := application.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Printf("serve: %v\n", err)
		}
	}()
	if err := waitReady(ln.Addr().String()); err != nil {
		_ = application.Close()
		return nil, err
	}
	return application, nil
}

func waitReady(addr string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("server %s did not accept connections: %w", addr, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// BaseURL is the localhost origin, including the actual port.
func (a *App) BaseURL() string { return a.baseURL }

// Database exposes the live SQL database for direct checks.
func (a *App) Database() *storage.DB { return a.db }

// Close stops HTTP and then drops the in-memory database.
func (a *App) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	errServer := a.server.Shutdown(ctx)
	errDB := a.db.Close()
	if errServer != nil {
		return errServer
	}
	return errDB
}
