package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"yt-desktop-gif/internal/bridge"
)

func main() {
	configPath := flag.String("config", "config.json", "Optional advanced bridge configuration")
	flag.Parse()

	cfg, err := bridge.LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	controller := bridge.NewController(cfg, log.Default())
	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           bridge.NewHTTPHandler(cfg.APIKey, controller),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP shutdown: %v", err)
		}
	}()

	log.Printf("YouTube GIF bridge listening on %s", cfg.ListenAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(fmt.Errorf("serve: %w", err))
	}
}
