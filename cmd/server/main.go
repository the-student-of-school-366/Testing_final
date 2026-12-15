package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/anand/itmo-shop/internal/app"
	"github.com/anand/itmo-shop/internal/config"
	"github.com/anand/itmo-shop/internal/storage"
)

func main() {
	port := flag.Int("port", config.EnvPort(8080), "localhost port")
	flag.Parse()

	application, err := app.Start(config.Config{
		Port: *port,
		DSN:  storage.MemoryDSN("workshop"),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Учебное приложение: %s — данные сбрасываются после остановки.\n", application.BaseURL())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	if err := application.Close(); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
